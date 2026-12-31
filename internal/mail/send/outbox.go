package send

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	"github.com/juggle55/scrinium/internal/mail/send/queries"
	"github.com/juggle55/scrinium/internal/phrase"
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
	pgp      *pgp.Service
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

func NewService(db *sql.DB, accounts *accounts.Store, mail Mail, keys *pgp.Service, hub *events.Hub, opts Options) *Service {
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
	return &Service{db: db, q: queries.New(db), accounts: accounts, mail: mail, pgp: keys, copies: newCopier(), hub: hub, opts: opts,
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
	ids, err := s.accounts.WithMail(ctx)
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
	// tooLate is how long after its time a scheduled message still goes out by
	// itself, for example because Scrinium was not running.
	tooLate = 24 * time.Hour
)

// Queue turns a draft into a message in the outbox. What would keep it from going
// out is found now, also for later. session is the login of the user, which may have the key for signing.
func (s *Service) Queue(ctx context.Context, userID, session, draftID int64, when When) (id int64, err error) {
	if !when.At.IsZero() {
		if err := invalid.CheckAhead(when.At); err != nil {
			return 0, err
		}
	}
	stored, err := getDraft(ctx, s.q, userID, draftID)
	if err != nil {
		return 0, err
	}
	seal, err := s.sealing(ctx, userID, session, stored)
	if err != nil {
		return 0, err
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
		if id, err = queue(ctx, q, userID, draftID, seal, when.At); err != nil {
			return err
		}
		// Whoever sends what they see wants this version, even if there is a newer one.
		if err := q.KeepThisVersion(ctx, draftID); err != nil {
			return err
		}
		if when.At.IsZero() {
			return q.SendFrom(ctx, queries.SendFromParams{NextAttemptAt: db.Timestamp(time.Now().Add(when.Wait)), ID: id})
		}
		if seal != nil {
			return q.ScheduleBuilt(ctx, queries.ScheduleBuiltParams{At: db.Timestamp(when.At), ID: id})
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

// at is when it goes out, if that is later: a message that is signed or encrypted is only built once.
func queue(ctx context.Context, q *queries.Queries, userID, draftID int64, seal *sealing, at time.Time) (id int64, err error) {
	d, err := getDraft(ctx, q, userID, draftID)
	if err != nil {
		return 0, err
	}
	l, err := finish(ctx, q, userID, d)
	if err != nil {
		return 0, err
	}
	if err := l.sealWith(d, seal, at); err != nil {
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
	seal *sealing // nil if it is neither encrypted nor signed
}

// sealing is how a message is encrypted and signed. It is made before the transaction in which the message is built: there is
// only one connection to the database.
type sealing struct {
	mime.Seal
	wish pgp.Wish
	key  mime.Attachment // the public key of the user
}

// sealing returns nil for a draft that is sent as it is.
func (s *Service) sealing(ctx context.Context, userID, session int64, d Draft) (*sealing, error) {
	if !d.Encrypt && !d.Sign {
		return nil, nil
	}
	l, err := finish(ctx, s.q, userID, d)
	if err != nil {
		return nil, err
	}
	if d.Encrypt && len(l.bcc) > 0 {
		return nil, invalid.New(phrase.NoBlindEncrypted.Say())
	}
	out := &sealing{wish: l.wish(d)}
	out.Seal, out.key, err = s.pgp.Sealer(ctx, userID, session, out.wish)
	return out, err
}

func (l *finished) wish(d Draft) pgp.Wish {
	return pgp.Wish{From: l.from.address, To: l.all, Encrypt: d.Encrypt, Sign: d.Sign}
}

// sealWith makes sure that a message is not sent in another way than its draft wants, which can have changed.
func (l *finished) sealWith(d Draft, seal *sealing, at time.Time) error {
	if !d.Encrypt && !d.Sign && seal == nil {
		return nil
	}
	if seal == nil || !reflect.DeepEqual(l.wish(d), seal.wish) {
		return pgp.ErrLocked // asks the user to try it again, or for the passphrase
	}
	l.seal = seal
	if !at.IsZero() {
		l.Date = at
	}
	return nil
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
			id, err := enqueue(ctx, q, userID, finished{Outgoing: l.Outgoing, from: from, bcc: l.Others, all: all}, sql.NullInt64{})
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
	if l.seal == nil {
		return l.Build()
	}
	l.Attachments = append(slices.Clone(l.Attachments), l.seal.key)
	if raw, err = l.Build(); err != nil {
		return nil, err
	}
	return l.seal.Seal.Seal(raw)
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
		if d.Encrypt || d.Sign {
			// It should have been built when the user has sent it. It never goes out in another way than they wanted.
			return invalid.New(phrase.UnlockFirst.Say())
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
			ID: r.ID, AccountID: r.AccountID, Subject: r.Subject, State: State(r.State), NextAttemptAt: r.NextAttemptAt,
			CreatedAt: r.CreatedAt, Editable: r.Editable, ScheduledAt: r.SendAt, SenderID: r.SenderID,
		}
		if r.ErrorText != "" {
			if err := json.Unmarshal([]byte(r.ErrorText), &i.Error); err != nil {
				return nil, err
			}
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
func (s *Service) Reschedule(ctx context.Context, userID, session, id int64, at time.Time) error {
	return s.whileIdle(userID, id, func() error {
		if err := s.maySend(ctx, userID, id); err != nil {
			return err
		}
		if err := invalid.CheckAhead(at); err != nil {
			return err
		}
		if again, err := s.sealAgain(ctx, userID, session, id, at); again || err != nil {
			return err
		}
		return one(s.q.Reschedule(ctx, queries.RescheduleParams{At: db.Timestamp(at), ID: id, UserID: userID}))
	})
}

// Retry sends it now.
func (s *Service) Retry(ctx context.Context, userID, session, id int64) error {
	return s.whileIdle(userID, id, func() error {
		if err := s.maySend(ctx, userID, id); err != nil {
			return err
		}
		if _, err := s.sealAgain(ctx, userID, session, id, time.Time{}); err != nil {
			return err
		}
		return one(s.q.Retry(ctx, queries.RetryParams{NextAttemptAt: db.Timestamp(time.Now()), ID: id, UserID: userID}))
	})
}

// sealAgain builds a message that is signed or encrypted for another time, because the date is in it. It returns false for others,
// and for those that have the right date.
func (s *Service) sealAgain(ctx context.Context, userID, session, id int64, at time.Time) (again bool, err error) {
	w, err := s.q.Waiting(ctx, queries.WaitingParams{ID: id, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) { // it has no draft
		return false, nil
	}
	if err != nil || !w.Sealed || State(w.State) == Sent || at.IsZero() && w.SendAt == "" {
		return false, err
	}
	d, err := getAnyDraft(ctx, s.q, userID, w.DraftID.Int64)
	if err != nil {
		return false, err
	}
	seal, err := s.sealing(ctx, userID, session, d)
	if err != nil {
		return false, err
	}
	return true, db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		l, err := finish(ctx, q, userID, d)
		if err != nil {
			return err
		}
		if err := l.sealWith(d, seal, at); err != nil {
			return err
		}
		l.MessageID = w.MessageID
		raw, err := l.build()
		if err != nil {
			return err
		}
		recipients, _ := json.Marshal(l.all)
		if err := q.SetMessage(ctx, queries.SetMessageParams{Sender: l.From.Addr, Recipients: string(recipients), BccHeader: mime.BccHeader(l.bcc), Message: raw, ID: id}); err != nil {
			return err
		}
		if at.IsZero() {
			return nil // see Retry
		}
		return one(q.RescheduleBuilt(ctx, queries.RescheduleBuiltParams{At: db.Timestamp(at), ID: id}))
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
