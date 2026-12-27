package send

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/send/queries"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/retry"
)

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
