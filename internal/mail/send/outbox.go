package send

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/retry"
)

// State of a message in the outbox, see migration 0005.
type State string

const (
	Queued  State = "queued"
	Sending State = "sending"
	Unclear State = "unclear" // the connection broke while handing over, so it may have been sent
	Failed  State = "failed"
	Sent    State = "sent" // only the copy in the Sent folder is missing
)

// Item is a message in the outbox as shown to the user.
type Item struct {
	ID            int64       `json:"id"`
	AccountID     int64       `json:"accountId"`
	To            string      `json:"to"` // all recipients, with blind copies
	Subject       string      `json:"subject"`
	State         State       `json:"state"`
	Error         phrase.Text `json:"error,omitempty"` // of the last attempt
	Attempts      int         `json:"attempts"`
	NextAttemptAt string      `json:"nextAttemptAt"`
	CreatedAt     string      `json:"createdAt"`
	// Editable is false for messages that Scrinium has written, such as the
	// answer to an invitation. They can only be sent or discarded.
	Editable bool `json:"editable"`
}

// SentSaver stores a message in the Sent folder of an account. It must not
// store the same message twice.
type SentSaver interface {
	SaveSent(ctx context.Context, accountID int64, raw []byte, messageID string) error
}

// Options are the limits and timing. Zero values mean the defaults.
type Options struct {
	MaxUpload  int64         // bytes of attachments per message
	MinBackoff time.Duration // before the first retry, doubles up to MaxBackoff
	MaxBackoff time.Duration
	Grace      time.Duration // for messages being sent when the program stops
}

// Service is the outbox with its worker.
type Service struct {
	db       *sql.DB
	accounts *accounts.Store
	sent     SentSaver
	hub      *events.Hub
	opts     Options

	wake   chan struct{}
	stop   context.CancelFunc // no new attempts
	abort  context.CancelFunc // ends running attempts
	worker sync.WaitGroup

	mu     sync.Mutex
	active map[int64]int64 // account by outbox id: what is being sent right now
}

func NewService(db *sql.DB, accounts *accounts.Store, sent SentSaver, hub *events.Hub, opts Options) *Service {
	if opts.MaxUpload == 0 {
		opts.MaxUpload = 25_000_000
	}
	if opts.MinBackoff == 0 {
		opts.MinBackoff = time.Minute
	}
	if opts.MaxBackoff == 0 {
		opts.MaxBackoff = time.Hour
	}
	if opts.Grace == 0 {
		opts.Grace = 5 * time.Second
	}
	return &Service{db: db, accounts: accounts, sent: sent, hub: hub, opts: opts,
		wake: make(chan struct{}, 1), active: map[int64]int64{}}
}

// MaxUpload is the limit for all attachments of a message, in bytes.
func (s *Service) MaxUpload() int64 { return s.opts.MaxUpload }

// Start begins sending.
func (s *Service) Start() error {
	// Whoever stopped us did so while a server had the message in hand.
	if _, err := s.db.Exec(`UPDATE outbox SET state = 'unclear', error_text = ? WHERE state = 'sending'`,
		toJSON(phrase.StoppedWhileSending.Say())); err != nil {
		return err
	}
	ctx, stop := context.WithCancel(context.Background())
	sending, abort := context.WithCancel(context.Background())
	s.stop, s.abort = stop, abort
	s.worker.Go(func() { s.run(ctx, sending) })
	return nil
}

// Close stops sending. A message that is on its way gets a moment to arrive.
func (s *Service) Close() {
	if s.stop == nil {
		return
	}
	s.stop()
	timer := time.AfterFunc(s.opts.Grace, s.abort)
	defer timer.Stop()
	s.worker.Wait()
	s.abort()
}

// Queue turns a draft into a message in the outbox.
func (s *Service) Queue(ctx context.Context, userID, draftID int64) (id int64, err error) {
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) (err error) {
		id, err = queue(ctx, tx, userID, draftID)
		return err
	})
	if err != nil {
		return 0, err
	}
	s.changed(userID)
	s.poke()
	return id, nil
}

func queue(ctx context.Context, tx *sql.Tx, userID, draftID int64) (id int64, err error) {
	d, err := getDraft(ctx, tx, userID, draftID)
	if err != nil {
		return 0, err
	}
	o := mime.Outgoing{Date: time.Now(), Subject: d.Subject, Text: d.Text, Rich: d.Rich}
	var bcc []mime.Address
	var all []string
	for _, f := range []struct {
		name phrase.Phrase
		in   string
		out  *[]mime.Address
	}{{phrase.InTo, d.To, &o.To}, {phrase.InCc, d.Cc, &o.Cc}, {phrase.InBcc, d.Bcc, &bcc}} {
		if *f.out, err = parseAddresses(f.name, f.in); err != nil {
			return 0, err
		}
		for _, a := range *f.out {
			if !slices.ContainsFunc(all, func(b string) bool { return strings.EqualFold(a.Addr, b) }) {
				all = append(all, a.Addr)
			}
		}
	}
	if len(all) == 0 {
		return 0, invalid.New(phrase.NoRecipient.Say())
	}

	var refs string
	if err := tx.QueryRowContext(ctx, `SELECT in_reply_to, refs FROM drafts WHERE id = ?`, draftID).Scan(&o.InReplyTo, &refs); err != nil {
		return 0, err
	}
	from, err := getSender(ctx, tx, userID, d.SenderID)
	if err != nil {
		return 0, err
	}
	if from.id == 0 {
		return 0, invalid.New(phrase.NoSender.Say())
	}
	o.References = strings.Fields(refs)
	if o.Attachments, err = attachments(ctx, tx, draftID); err != nil {
		return 0, err
	}
	return enqueue(ctx, tx, userID, from, o, bcc, all, orNull(draftID))
}

// Letter is a message that Scrinium has written itself, to one person.
type Letter struct {
	mime.Outgoing
	// NoCopy leaves the Sent folder alone, if another letter says the same. That
	// one names the others who got it.
	NoCopy bool
	Others []mime.Address
}

// QueueLetters puts letters into the outbox: all of them or none.
func (s *Service) QueueLetters(ctx context.Context, userID, senderID int64, letters ...Letter) error {
	err := db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		from, err := getSender(ctx, tx, userID, senderID)
		if err != nil {
			return err
		}
		if from.id == 0 {
			return invalid.New(phrase.NoSender.Say())
		}
		for _, l := range letters {
			var all []string
			for _, a := range l.To {
				all = append(all, a.Addr)
			}
			l.Date = time.Now()
			id, err := enqueue(ctx, tx, userID, from, l.Outgoing, l.Others, all, sql.NullInt64{})
			if err != nil {
				return err
			}
			if l.NoCopy {
				if _, err := tx.ExecContext(ctx, `UPDATE outbox SET save_copy = 0 WHERE id = ?`, id); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.changed(userID)
	s.poke()
	return nil
}

// enqueue builds a message and stores it for all recipients.
func enqueue(ctx context.Context, tx *sql.Tx, userID int64, from sender, o mime.Outgoing, bcc []mime.Address, all []string, draftID sql.NullInt64) (id int64, err error) {
	o.From = mime.Address{Name: from.name, Addr: from.address}
	if _, err := parseAddresses(phrase.BadSender, o.From.Addr); err != nil {
		return 0, err
	}
	if o.MessageID, err = mime.NewMessageID(o.From.Addr); err != nil {
		return 0, err
	}
	raw, err := o.Build()
	if err != nil {
		return 0, err
	}
	recipients, _ := json.Marshal(all) // cannot fail for strings
	now := db.Timestamp(time.Now())
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO outbox (user_id, account_id, draft_id, message_id, sender, recipients, subject, bcc_header, message, next_attempt_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		userID, from.accountID, draftID, o.MessageID, o.From.Addr, string(recipients), o.Subject, mime.BccHeader(bcc), raw, now, now).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

func attachments(ctx context.Context, tx *sql.Tx, draftID int64) (list []mime.Attachment, err error) {
	rows, err := tx.QueryContext(ctx, `SELECT name, type, data FROM uploads WHERE draft_id = ? ORDER BY id`, draftID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a mime.Attachment
		if err := rows.Scan(&a.Name, &a.Type, &a.Data); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// parseAddresses puts where in front of a problem.
func parseAddresses(where phrase.Phrase, input string) ([]mime.Address, error) {
	list, err := mime.ParseAddresses(input)
	var wrong *mime.AddressError
	if errors.As(err, &wrong) {
		return nil, invalid.New(phrase.Join(where.Say(), wrong.Reason))
	}
	return list, err
}

// Outbox lists the user's messages that are not sent yet, oldest first.
func (s *Service) Outbox(ctx context.Context, userID int64) ([]Item, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, account_id, recipients, subject, state, error, error_text, attempts, next_attempt_at, created_at, draft_id IS NOT NULL AND state <> 'sent'
		FROM outbox WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Item{}
	for rows.Next() {
		var i Item
		var recipients, oldError, errorText string
		if err := rows.Scan(&i.ID, &i.AccountID, &recipients, &i.Subject, &i.State, &oldError, &errorText, &i.Attempts, &i.NextAttemptAt, &i.CreatedAt, &i.Editable); err != nil {
			return nil, err
		}
		if errorText != "" {
			if err := json.Unmarshal([]byte(errorText), &i.Error); err != nil {
				return nil, err
			}
		} else if oldError != "" {
			i.Error = phrase.Untranslated(oldError)
		}
		var to []string
		if err := json.Unmarshal([]byte(recipients), &to); err != nil {
			return nil, err
		}
		i.To = strings.Join(to, ", ")
		list = append(list, i)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range list {
		if _, busy := s.active[list[i].ID]; busy && list[i].State == Queued {
			list[i].State = Sending
		}
	}
	return list, rows.Err()
}

// Retry tries again now.
func (s *Service) Retry(ctx context.Context, userID, id int64) error {
	return s.whileIdle(userID, id, func() error {
		return s.changeOne(ctx, `UPDATE outbox SET state = iif(state = 'sent', 'sent', 'queued'), next_attempt_at = ? WHERE id = ? AND user_id = ?`,
			db.Timestamp(time.Now()), id, userID)
	})
}

// Discard gives a message up. If it was sent already, only the copy in the
// Sent folder is given up.
func (s *Service) Discard(ctx context.Context, userID, id int64) error {
	return s.whileIdle(userID, id, func() error { return s.remove(ctx, userID, id) })
}

// Edit takes a message out of the outbox and returns the draft it came from.
func (s *Service) Edit(ctx context.Context, userID, id int64) (draftID int64, err error) {
	err = s.whileIdle(userID, id, func() error {
		return notFound(s.db.QueryRowContext(ctx, `DELETE FROM outbox WHERE id = ? AND user_id = ? AND state <> 'sent' AND draft_id IS NOT NULL
			RETURNING draft_id`, id, userID).Scan(&draftID))
	})
	return draftID, err
}

// whileIdle runs f unless the message is being sent, and prevents that it is
// sent meanwhile.
func (s *Service) whileIdle(userID, id int64, f func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, busy := s.active[id]; busy {
		var own bool
		if err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM outbox WHERE id = ? AND user_id = ?)`, id, userID).Scan(&own); err != nil {
			return err
		} else if !own {
			return ErrNotFound
		}
		return ErrBusy
	}
	if err := f(); err != nil {
		return err
	}
	s.changed(userID)
	s.poke()
	return nil
}

// remove deletes a message together with its draft.
func (s *Service) remove(ctx context.Context, userID, id int64) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM drafts WHERE id = (SELECT draft_id FROM outbox WHERE id = ? AND user_id = ?)`, id, userID); err != nil {
			return err
		}
		return one(tx.ExecContext(ctx, `DELETE FROM outbox WHERE id = ? AND user_id = ?`, id, userID))
	})
}

func (s *Service) changed(userID int64) {
	s.hub.Publish(userID, events.Event{Type: events.TypeOutboxChanged, Data: struct{}{}})
}

func (s *Service) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// --- worker --------------------------------------------------------------------

func (s *Service) run(ctx, sending context.Context) {
	var attempts sync.WaitGroup
	defer attempts.Wait()
	for ctx.Err() == nil {
		wait, err := s.dispatch(ctx, func(id int64) {
			attempts.Go(func() {
				s.attempt(sending, id)
				s.mu.Lock()
				delete(s.active, id)
				s.mu.Unlock()
				s.poke()
			})
		})
		if err != nil && ctx.Err() == nil {
			slog.Error("cannot read the outbox", "err", err)
			wait = time.Minute
		}
		select {
		case <-ctx.Done():
		case <-s.wake:
		case <-time.After(wait):
		}
	}
}

// dispatch starts what is due, one message per account at a time, and returns
// how long there is nothing more to do.
func (s *Service) dispatch(ctx context.Context, start func(id int64)) (wait time.Duration, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, account_id, next_attempt_at FROM outbox WHERE state IN ('queued', 'sent') ORDER BY next_attempt_at, id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	wait = time.Hour
	busy := map[int64]bool{}
	for _, account := range s.active {
		busy[account] = true
	}
	for rows.Next() {
		var id, account int64
		var at string
		if err := rows.Scan(&id, &account, &at); err != nil {
			return 0, err
		}
		if busy[account] {
			continue // the end of that attempt wakes us
		}
		due, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return 0, err
		}
		if left := time.Until(due); left > 0 {
			wait = min(wait, left)
			break // the others are later
		}
		s.active[id], busy[account] = account, true
		start(id)
	}
	return wait, rows.Err()
}

type message struct {
	id, userID, accountID int64
	state                 State
	messageID, sender     string
	recipients            []string
	bccHeader, raw        []byte
	attempts              int
	saveCopy              bool
}

func (s *Service) load(ctx context.Context, id int64) (m message, err error) {
	var recipients string
	err = s.db.QueryRowContext(ctx, `
		SELECT id, user_id, account_id, state, message_id, sender, recipients, bcc_header, message, attempts, save_copy FROM outbox WHERE id = ?`, id).
		Scan(&m.id, &m.userID, &m.accountID, &m.state, &m.messageID, &m.sender, &recipients, &m.bccHeader, &m.raw, &m.attempts, &m.saveCopy)
	if err != nil {
		return m, notFound(err)
	}
	return m, json.Unmarshal([]byte(recipients), &m.recipients)
}

// attempt sends one message, or stores its copy if it is sent already.
func (s *Service) attempt(ctx context.Context, id int64) {
	log := slog.With("outbox", id)
	// The result must be stored even if ctx ends.
	store := context.WithoutCancel(ctx)
	m, err := s.load(store, id)
	if err != nil {
		if !errors.Is(err, ErrNotFound) { // discarded a moment ago
			log.Error("cannot read a message from the outbox", "err", err)
		}
		return
	}
	defer s.changed(m.userID)
	s.changed(m.userID) // shows it as being sent

	account, err := s.accounts.ForSync(ctx, m.accountID)
	saveSent := account.SaveSent && m.saveCopy
	if m.state == Queued {
		if err == nil {
			err = contain.Panics(func() error { return s.transmit(ctx, account.SMTP, m) })
			var panicked *contain.PanicError
			if errors.As(err, &panicked) {
				err = &failure{Unclear, phrase.FailedWhileSending.Say(), err}
			}
		}
		if err != nil {
			s.storeFailure(store, ctx, m, err, log)
			return
		}
		log.Info("message sent", "account", m.accountID)
		if err := s.storeSuccess(store, m, saveSent); err != nil {
			log.Error("cannot store that a message was sent", "err", err)
			return
		}
		m.attempts = 0
	}
	if err == nil && !saveSent {
		if err := s.remove(store, m.userID, m.id); err != nil && !errors.Is(err, ErrNotFound) {
			log.Error("cannot remove a message from the outbox", "err", err)
		}
		return
	}
	if err == nil {
		err = contain.Panics(func() error {
			return s.sent.SaveSent(ctx, m.accountID, append(slices.Clone(m.bccHeader), m.raw...), m.messageID)
		})
	}
	if err == nil {
		err = s.remove(store, m.userID, m.id)
	} else if ctx.Err() != nil {
		return // the program stops, so it is nobody's fault
	} else {
		log.Warn("cannot store a copy of a sent message, will retry", "err", err)
		err = s.postpone(store, m, Sent, explain(err))
	}
	if err != nil {
		log.Error("cannot update the outbox", "err", err)
	}
}

// storeSuccess removes the draft. The message goes as well, unless its copy
// is still to be stored.
func (s *Service) storeSuccess(ctx context.Context, m message, saveSent bool) error {
	if !saveSent {
		return s.remove(ctx, m.userID, m.id)
	}
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM drafts WHERE id = (SELECT draft_id FROM outbox WHERE id = ?)`, m.id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE outbox SET state = 'sent', error = '', error_text = '', attempts = 0 WHERE id = ?`, m.id)
		return err
	})
}

func (s *Service) storeFailure(store, ctx context.Context, m message, cause error, log *slog.Logger) {
	var f *failure
	state := Queued
	if errors.As(cause, &f) {
		state = f.state
	} else if accounts.Explain(cause) != nil {
		state = Failed
	}
	if ctx.Err() != nil && state != Unclear {
		return // the program stops; it stays queued
	}
	log.Warn("message not sent", "account", m.accountID, "state", state, "err", cause)
	var err error
	if state == Queued {
		err = s.postpone(store, m, Queued, explain(cause))
	} else {
		_, err = s.db.ExecContext(store, `UPDATE outbox SET state = ?, error_text = ?, attempts = attempts + 1 WHERE id = ?`, state, toJSON(explain(cause)), m.id)
	}
	if err != nil {
		log.Error("cannot update the outbox", "err", err)
	}
}

func (s *Service) postpone(ctx context.Context, m message, state State, reason phrase.Text) error {
	wait := retry.Delay(s.opts.MinBackoff, s.opts.MaxBackoff, m.attempts)
	_, err := s.db.ExecContext(ctx, `UPDATE outbox SET state = ?, error_text = ?, attempts = attempts + 1, next_attempt_at = ? WHERE id = ?`,
		state, toJSON(reason), db.Timestamp(time.Now().Add(wait)), m.id)
	return err
}

// toJSON returns a text for the column error_text.
func toJSON(text phrase.Text) string {
	data, _ := json.Marshal(text) // strings and maps of them
	return string(data)
}
