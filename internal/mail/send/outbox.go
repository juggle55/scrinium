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
	"github.com/juggle55/scrinium/internal/mail/send/queries"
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
	// ScheduledAt is the time that the user has chosen, or empty.
	ScheduledAt string `json:"scheduledAt"`
	// SenderID is the address of the draft, 0 if there is none.
	SenderID int64 `json:"senderId"`
	// Blocked is why a scheduled message will not go out as things are now, or any
	// that waits in a read-only account.
	Blocked phrase.Text `json:"blocked,omitempty"`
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
	CopyDelay  time.Duration // from the last change of a draft until it is copied to the server
}

// Service is the outbox with its worker.
type Service struct {
	db       *sql.DB
	q        *queries.Queries
	accounts *accounts.Store
	mail     Mail
	hub      *events.Hub
	opts     Options

	wake   chan struct{}
	stop   context.CancelFunc // no new attempts
	abort  context.CancelFunc // ends running attempts
	worker sync.WaitGroup

	copies copier

	mu     sync.Mutex
	active map[int64]int64 // account by outbox id: what is being sent right now
}

func NewService(db *sql.DB, accounts *accounts.Store, mail Mail, hub *events.Hub, opts Options) *Service {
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
	if opts.CopyDelay == 0 {
		opts.CopyDelay = time.Minute
	}
	return &Service{db: db, q: queries.New(db), accounts: accounts, mail: mail, copies: newCopier(), hub: hub, opts: opts,
		wake: make(chan struct{}, 1), active: map[int64]int64{}}
}

// MaxUpload is the limit for all attachments of a message, in bytes.
func (s *Service) MaxUpload() int64 { return s.opts.MaxUpload }

// Start begins sending.
func (s *Service) Start() error {
	// Whoever stopped us did so while a server had the message in hand.
	if err := s.q.InterruptSending(context.Background(), toJSON(phrase.StoppedWhileSending.Say())); err != nil {
		return err
	}
	ctx, stop := context.WithCancel(context.Background())
	sending, abort := context.WithCancel(context.Background())
	s.stop, s.abort = stop, abort
	s.worker.Go(func() { s.run(ctx, sending) })
	ids, err := s.accounts.IDs(ctx)
	if err != nil {
		return err
	}
	s.copies.mu.Lock()
	for _, id := range ids {
		s.copies.look[id] = true
	}
	s.copies.mu.Unlock()
	s.hub.Listen(s.watchFolders)
	s.worker.Go(func() { s.runCopies(ctx) })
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

// When says when a message goes out. The zero value is now.
type When struct {
	At   time.Time     // the time that the user has chosen
	Wait time.Duration // in which it can be taken back, only without At
}

const (
	maxSchedule = 366 * 24 * time.Hour
	// tooLate is how long after its time a scheduled message still goes out by
	// itself, for example because Scrinium was not running.
	tooLate = 24 * time.Hour
)

func checkTime(at time.Time) error {
	// A clock may be a little behind, and dialogs take time.
	if left := time.Until(at); left < -5*time.Minute || left > maxSchedule {
		return invalid.New(phrase.BadSendTime.Say())
	}
	return nil
}

// Queue turns a draft into a message in the outbox. What would keep it from going
// out is found now, also for later.
func (s *Service) Queue(ctx context.Context, userID, draftID int64, when When) (id int64, err error) {
	if !when.At.IsZero() {
		if err := checkTime(when.At); err != nil {
			return 0, err
		}
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) (err error) {
		q := s.q.WithTx(tx)
		// Images can be back in the text that did not count when others were added.
		if d, err := getDraft(ctx, q, userID, draftID); err != nil {
			return err
		} else if d.size() > s.opts.MaxUpload {
			return ErrTooLarge
		} else if d.Remind != nil && d.Remind.At != "" {
			sent := time.Now().Add(when.Wait)
			if !when.At.IsZero() {
				sent = when.At
			}
			if at, err := time.Parse(time.RFC3339, d.Remind.At); err != nil || !at.After(sent) {
				return invalid.New(phrase.RemindsTooEarly.Say())
			}
		}
		if id, err = queue(ctx, q, userID, draftID); err != nil {
			return err
		}
		// Whoever sends what they see wants this version, even if there is a newer one.
		if err := q.KeepThisVersion(ctx, draftID); err != nil {
			return err
		}
		if when.At.IsZero() {
			return q.SendFrom(ctx, queries.SendFromParams{NextAttemptAt: db.Timestamp(time.Now().Add(when.Wait)), ID: id})
		}
		// It is built again when it is due, for the right date.
		return q.Schedule(ctx, queries.ScheduleParams{At: db.Timestamp(when.At), ID: id})
	})
	if err != nil {
		return 0, err
	}
	s.changed(userID)
	s.poke()
	return id, nil
}

func queue(ctx context.Context, q *queries.Queries, userID, draftID int64) (id int64, err error) {
	d, err := getDraft(ctx, q, userID, draftID)
	if err != nil {
		return 0, err
	}
	l, err := finish(ctx, q, userID, d)
	if err != nil {
		return 0, err
	}
	return enqueue(ctx, q, userID, l, orNull(draftID))
}

// finished is everything a message is made of.
type finished struct {
	mime.Outgoing
	from sender
	bcc  []mime.Address
	all  []string // recipients
}

// finish checks a draft for sending it.
func finish(ctx context.Context, q *queries.Queries, userID int64, d Draft) (l finished, err error) {
	l.Outgoing = mime.Outgoing{Date: time.Now(), Subject: d.Subject, Text: d.Text, Rich: d.Rich}
	for _, f := range []struct {
		name phrase.Phrase
		in   string
		out  *[]mime.Address
	}{{phrase.InTo, d.To, &l.To}, {phrase.InCc, d.Cc, &l.Cc}, {phrase.InBcc, d.Bcc, &l.bcc}} {
		if *f.out, err = parseAddresses(f.name, f.in); err != nil {
			return l, err
		}
		for _, a := range *f.out {
			if !slices.ContainsFunc(l.all, func(b string) bool { return strings.EqualFold(a.Addr, b) }) {
				l.all = append(l.all, a.Addr)
			}
		}
	}
	if len(l.all) == 0 {
		return l, invalid.New(phrase.NoRecipient.Say())
	}

	answers, err := q.References(ctx, d.ID)
	if err != nil {
		return l, err
	}
	l.InReplyTo = answers.InReplyTo
	if l.from, err = getSender(ctx, q, userID, d.SenderID); err != nil {
		return l, err
	}
	if l.from.id == 0 {
		return l, invalid.New(phrase.NoSender.Say())
	}
	if l.from.readOnly {
		return l, accounts.ErrReadOnly
	}
	l.References = strings.Fields(answers.Refs)
	l.Attachments, l.Images, err = files(ctx, q, d.ID)
	return l, err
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
		q := s.q.WithTx(tx)
		from, err := getSender(ctx, q, userID, senderID)
		if err != nil {
			return err
		}
		if from.id == 0 {
			return invalid.New(phrase.NoSender.Say())
		}
		if from.readOnly {
			return accounts.ErrReadOnly
		}
		for _, l := range letters {
			var all []string
			for _, a := range l.To {
				all = append(all, a.Addr)
			}
			l.Date = time.Now()
			id, err := enqueue(ctx, q, userID, finished{l.Outgoing, from, l.Others, all}, sql.NullInt64{})
			if err != nil {
				return err
			}
			if l.NoCopy {
				if err := q.SaveNoCopy(ctx, id); err != nil {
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
func enqueue(ctx context.Context, q *queries.Queries, userID int64, l finished, draftID sql.NullInt64) (id int64, err error) {
	raw, err := l.build()
	if err != nil {
		return 0, err
	}
	recipients, _ := json.Marshal(l.all) // cannot fail for strings
	return q.Enqueue(ctx, queries.EnqueueParams{
		UserID: userID, AccountID: l.from.accountID, DraftID: draftID, MessageID: l.MessageID, Sender: l.From.Addr, Recipients: string(recipients),
		Subject: l.Subject, BccHeader: mime.BccHeader(l.bcc), Message: raw, Now: db.Timestamp(time.Now()),
	})
}

// build writes the message. It gets an id unless it has one.
func (l *finished) build() (raw []byte, err error) {
	l.From = mime.Address{Name: l.from.name, Addr: l.from.address}
	if _, err := parseAddresses(phrase.BadSender, l.From.Addr); err != nil {
		return nil, err
	}
	if l.MessageID == "" {
		if l.MessageID, err = mime.NewMessageID(l.From.Addr); err != nil {
			return nil, err
		}
	}
	return l.Build()
}

// buildNow makes a message of its draft at the moment of sending.
func (s *Service) buildNow(ctx context.Context, m *message) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		d, err := getAnyDraft(ctx, q, m.userID, m.draftID)
		if err != nil {
			return err
		}
		l, err := finish(ctx, q, m.userID, d)
		if err != nil {
			return err
		}
		l.MessageID = m.messageID
		if m.raw, err = l.build(); err != nil {
			return err
		}
		m.sender, m.recipients, m.bccHeader = l.From.Addr, l.all, mime.BccHeader(l.bcc)
		recipients, _ := json.Marshal(l.all)
		return q.SetMessage(ctx, queries.SetMessageParams{Sender: m.sender, Recipients: string(recipients), BccHeader: m.bccHeader, Message: m.raw, ID: m.id})
	})
}

// files returns the attachments of a draft, and the images for its text.
func files(ctx context.Context, q *queries.Queries, draftID int64) (list []mime.Attachment, images []mime.InlineImage, err error) {
	all, err := q.UploadedFiles(ctx, draftID)
	for _, f := range all {
		if f.InText {
			images = append(images, mime.InlineImage{Upload: f.ID, Type: f.Type, Width: int(f.Width), Data: f.Data})
		} else {
			list = append(list, mime.Attachment{Name: f.Name, Type: f.Type, Data: f.Data})
		}
	}
	return list, images, err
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
	rows, err := s.q.Outbox(ctx, userID)
	if err != nil {
		return nil, err
	}
	list := []Item{}
	for _, r := range rows {
		i := Item{
			ID: r.ID, AccountID: r.AccountID, Subject: r.Subject, State: State(r.State), Attempts: r.Attempts, NextAttemptAt: r.NextAttemptAt,
			CreatedAt: r.CreatedAt, Editable: r.Editable, ScheduledAt: r.SendAt, SenderID: r.SenderID,
		}
		if r.ErrorText != "" {
			if err := json.Unmarshal([]byte(r.ErrorText), &i.Error); err != nil {
				return nil, err
			}
		} else if r.Error != "" {
			i.Error = phrase.Untranslated(r.Error)
		}
		var to []string
		if err := json.Unmarshal([]byte(r.Recipients), &to); err != nil {
			return nil, err
		}
		i.To = strings.Join(to, ", ")
		if r.ReadOnly && i.State == Queued {
			i.Blocked = phrase.WaitsForWriting.Say()
		} else if i.ScheduledAt != "" && i.State == Queued {
			if !r.Enabled {
				i.Blocked = phrase.WaitsForAccount.Say()
			} else if i.SenderID == 0 {
				i.Blocked = phrase.WaitsForSender.Say()
			}
		}
		list = append(list, i)
	}
	for i := range list {
		if list[i].ScheduledAt == "" || list[i].State != Queued || list[i].Blocked != nil {
			continue
		}
		if _, err := s.accounts.ForSync(ctx, list[i].AccountID); err != nil {
			list[i].Blocked = accounts.Explain(err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range list {
		// The result can be there before the attempt is over. Nothing can be done
		// with the message until then, see whileIdle.
		if _, busy := s.active[list[i].ID]; busy && list[i].State != Sent {
			list[i].State = Sending
		}
	}
	return list, nil
}

// Reschedule chooses another time.
func (s *Service) Reschedule(ctx context.Context, userID, id int64, at time.Time) error {
	return s.whileIdle(userID, id, func() error {
		if err := s.maySend(ctx, userID, id); err != nil {
			return err
		}
		if err := checkTime(at); err != nil {
			return err
		}
		return one(s.q.Reschedule(ctx, queries.RescheduleParams{At: db.Timestamp(at), ID: id, UserID: userID}))
	})
}

// Retry sends it now.
func (s *Service) Retry(ctx context.Context, userID, id int64) error {
	return s.whileIdle(userID, id, func() error {
		if err := s.maySend(ctx, userID, id); err != nil {
			return err
		}
		return one(s.q.Retry(ctx, queries.RetryParams{NextAttemptAt: db.Timestamp(time.Now()), ID: id, UserID: userID}))
	})
}

// maySend returns accounts.ErrReadOnly if nothing goes out from the account of a
// message. It also counts for a missing copy in the Sent folder.
func (s *Service) maySend(ctx context.Context, userID, id int64) error {
	writable, err := s.q.MaySend(ctx, queries.MaySendParams{ID: id, UserID: userID})
	if err == nil && !writable {
		return accounts.ErrReadOnly
	}
	return notFound(err)
}

// Discard gives a message up. If it was sent already, only the copy in the
// Sent folder is given up.
func (s *Service) Discard(ctx context.Context, userID, id int64) error {
	return s.whileIdle(userID, id, func() error { return s.remove(ctx, userID, id) })
}

// Edit takes a message out of the outbox and returns the draft it came from.
func (s *Service) Edit(ctx context.Context, userID, id int64) (draftID int64, err error) {
	err = s.whileIdle(userID, id, func() error {
		draft, err := s.q.TakeOut(ctx, queries.TakeOutParams{ID: id, UserID: userID})
		draftID = draft.Int64
		return notFound(err)
	})
	return draftID, err
}

// whileIdle runs f unless the message is being sent, and prevents that it is
// sent meanwhile.
func (s *Service) whileIdle(userID, id int64, f func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, busy := s.active[id]; busy {
		own, err := s.q.IsInOutbox(context.Background(), queries.IsInOutboxParams{ID: id, UserID: userID})
		if err != nil {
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
	s.pokeCopies() // a draft may be back, or gone
	return nil
}

// remove deletes a message together with its draft.
func (s *Service) remove(ctx context.Context, userID, id int64) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteDraftOf(ctx, queries.DeleteDraftOfParams{ID: id, UserID: userID}); err != nil {
			return err
		}
		return one(q.DeleteFromOutbox(ctx, queries.DeleteFromOutboxParams{ID: id, UserID: userID}))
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
				userID := s.attempt(sending, id)
				s.mu.Lock()
				delete(s.active, id)
				s.mu.Unlock()
				if userID != 0 {
					s.changed(userID) // only now, because until then it is shown as being sent
				}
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
	messages, err := s.q.ToSend(ctx)
	if err != nil {
		return 0, err
	}
	wait = time.Hour
	busy := map[int64]bool{}
	var missed []int64
	for _, account := range s.active {
		busy[account] = true
	}
	for _, m := range messages {
		if busy[m.AccountID] {
			continue // the end of that attempt wakes us
		}
		due, err := time.Parse(time.RFC3339, m.NextAttemptAt)
		if err != nil {
			return 0, err
		}
		if left := time.Until(due); left > 0 {
			// While the computer sleeps, timers stand still.
			wait = min(wait, left, time.Minute)
			break // the others are later
		}
		if m.Scheduled && time.Since(due) > tooLate {
			missed = append(missed, m.ID)
			continue
		}
		s.active[m.ID], busy[m.AccountID] = m.AccountID, true
		start(m.ID)
	}
	return wait, s.askAgain(ctx, missed)
}

// askAgain leaves it to the user whether messages still go out that should have
// long ago.
func (s *Service) askAgain(ctx context.Context, ids []int64) error {
	for _, id := range ids {
		userID, err := s.q.TooLate(ctx, queries.TooLateParams{ErrorText: toJSON(phrase.TooLateToSend.Say()), ID: id})
		if err != nil {
			return err
		}
		s.changed(userID)
	}
	return nil
}

type message struct {
	id, userID, accountID int64
	draftID               int64
	state                 State
	messageID, sender     string
	recipients            []string
	bccHeader, raw        []byte
	attempts              int
	saveCopy              bool
}

func (s *Service) load(ctx context.Context, id int64) (m message, err error) {
	o, err := s.q.Outgoing(ctx, id)
	if err != nil {
		return m, notFound(err)
	}
	m = message{
		id: o.ID, userID: o.UserID, accountID: o.AccountID, draftID: o.DraftID, state: State(o.State), messageID: o.MessageID, sender: o.Sender,
		bccHeader: o.BccHeader, raw: o.Message, attempts: o.Attempts, saveCopy: o.SaveCopy,
	}
	return m, json.Unmarshal([]byte(o.Recipients), &m.recipients)
}

// attempt sends one message, or stores its copy if it is sent already. It returns
// whose message it is, or 0 if there is none.
func (s *Service) attempt(ctx context.Context, id int64) (userID int64) {
	log := slog.With("outbox", id)
	// The result must be stored even if ctx ends.
	store := context.WithoutCancel(ctx)
	m, err := s.load(store, id)
	if err != nil {
		if !errors.Is(err, ErrNotFound) { // discarded a moment ago
			log.Error("cannot read a message from the outbox", "err", err)
		}
		return 0
	}
	userID = m.userID
	s.changed(m.userID) // shows it as being sent

	defer s.pokeCopies() // the draft may be gone
	account, err := s.accounts.ForSync(ctx, m.accountID)
	saveSent := account.SaveSent && m.saveCopy
	if m.state == Queued {
		if account.ReadOnly { // since it was put here
			err = accounts.ErrReadOnly
		}
		if err == nil && len(m.raw) == 0 {
			err = s.buildNow(store, &m)
			var wrong *invalid.Error
			if errors.As(err, &wrong) {
				err = &failure{Failed, wrong.Reason, err}
			}
		}
		if err == nil {
			err = contain.Panics(func() error { return s.transmit(ctx, account.SMTP, m) })
			var panicked *contain.PanicError
			if errors.As(err, &panicked) {
				err = &failure{Unclear, phrase.FailedWhileSending.Say(), err}
			}
		}
		if err != nil {
			s.storeFailure(store, ctx, m, err, log)
			return userID
		}
		log.Info("message sent", "account", m.accountID)
		if err := s.storeSuccess(store, m, saveSent); err != nil {
			log.Error("cannot store that a message was sent", "err", err)
			return userID
		}
		m.attempts = 0
	}
	if err == nil && !saveSent {
		if err := s.remove(store, m.userID, m.id); err != nil && !errors.Is(err, ErrNotFound) {
			log.Error("cannot remove a message from the outbox", "err", err)
		}
		return userID
	}
	if err == nil {
		err = contain.Panics(func() error {
			return s.mail.SaveSent(ctx, m.accountID, append(slices.Clone(m.bccHeader), m.raw...), m.messageID)
		})
	}
	if err == nil {
		err = s.remove(store, m.userID, m.id)
	} else if ctx.Err() != nil {
		return userID // the program stops, so it is nobody's fault
	} else {
		log.Warn("cannot store a copy of a sent message, will retry", "err", err)
		err = s.postpone(store, m, Sent, explain(err))
	}
	if err != nil {
		log.Error("cannot update the outbox", "err", err)
	}
	return userID
}

// storeSuccess removes the draft. The message goes as well, unless its copy
// is still to be stored.
func (s *Service) storeSuccess(ctx context.Context, m message, saveSent bool) error {
	if err := s.q.NoteUnsubscribed(ctx, queries.NoteUnsubscribedParams{At: db.Timestamp(time.Now()), ID: m.id}); err != nil {
		slog.Error("cannot note that a newsletter was ended", "err", err) // the message is sent all the same
	}
	if n, err := s.q.AwaitAnswer(ctx, queries.AwaitAnswerParams{Now: db.Timestamp(time.Now()), ID: m.id}); err != nil {
		slog.Error("cannot note that a message waits for an answer", "err", err)
	} else if n > 0 {
		s.hub.Publish(m.userID, events.Event{Type: events.TypeLaterChanged, Data: struct{}{}})
	}
	if !saveSent {
		return s.remove(ctx, m.userID, m.id)
	}
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteDraftOfSent(ctx, m.id); err != nil {
			return err
		}
		return q.SetSent(ctx, m.id)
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
		err = s.q.SetFailed(store, queries.SetFailedParams{State: string(state), ErrorText: toJSON(explain(cause)), ID: m.id})
	}
	if err != nil {
		log.Error("cannot update the outbox", "err", err)
	}
}

func (s *Service) postpone(ctx context.Context, m message, state State, reason phrase.Text) error {
	wait := retry.Delay(s.opts.MinBackoff, s.opts.MaxBackoff, m.attempts)
	return s.q.Postpone(ctx, queries.PostponeParams{State: string(state), ErrorText: toJSON(reason), NextAttemptAt: db.Timestamp(time.Now().Add(wait)), ID: m.id})
}

// toJSON returns a text for the column error_text.
func toJSON(text phrase.Text) string {
	data, _ := json.Marshal(text) // strings and maps of them
	return string(data)
}
