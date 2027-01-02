package send

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	"github.com/juggle55/scrinium/internal/mail/send/queries"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/retry"
)

// This file keeps copies of drafts in the Drafts folders of the mail servers. The
// drafts in SQLite are the ones that count. A new version is stored before the
// old one is deleted, and what other programs write is never deleted, unless the
// user goes on with it here. So whatever breaks, there are two versions at worst.

const (
	// expungeAgain is when to try again to delete a copy that the server can only
	// delete together with messages of others.
	expungeAgain = time.Hour
	// refusedPause is how long to leave an account alone after a refused login,
	// unless it is changed: trying again and again could lock it.
	refusedPause = 24 * time.Hour
)

// ErrWaiting means that a draft is in the outbox.
var ErrWaiting = errors.New("the draft is waiting in the outbox")

// Mail is what sending needs from the mail servers.
type Mail interface {
	SentSaver
	OpenDrafts(ctx context.Context, accountID int64) (*mailsync.DraftFolder, error)
}

// copier is the state of the background work.
type copier struct {
	wake chan struct{}

	mu     sync.Mutex
	busy   map[int64]bool  // accounts that are being worked on
	look   map[int64]bool  // accounts whose folders have changed
	paused map[int64]pause // accounts after an error
}

type pause struct {
	until    time.Time
	failures int
}

func newCopier() copier {
	return copier{wake: make(chan struct{}, 1), busy: map[int64]bool{}, look: map[int64]bool{}, paused: map[int64]pause{}}
}

func (s *Service) pokeCopies() {
	select {
	case s.copies.wake <- struct{}{}:
	default:
	}
}

// AccountChanged has to be called after the settings or addresses of an account
// have changed.
func (s *Service) AccountChanged(userID, accountID int64) {
	s.copies.mu.Lock()
	delete(s.copies.paused, accountID)
	s.copies.look[accountID] = true
	s.copies.mu.Unlock()
	s.pokeCopies()
	s.poke()
	s.changed(userID)
}

func (s *Service) draftsChanged(userID int64) {
	s.hub.Publish(userID, events.Event{Type: events.TypeDraftsChanged, Data: struct{}{}})
}

// watchFolders compares drafts with the server when the sync has found something.
func (s *Service) watchFolders(_ int64, e events.Event) {
	if c, ok := e.Data.(events.MailboxChanged); ok && e.Type == events.TypeMailboxChanged {
		s.copies.mu.Lock()
		s.copies.look[c.AccountID] = true
		s.copies.mu.Unlock()
		s.pokeCopies()
	}
}

func (s *Service) runCopies(ctx context.Context) {
	var jobs sync.WaitGroup
	defer jobs.Wait()
	for ctx.Err() == nil {
		wait, err := s.dispatchCopies(ctx, func(accountID int64, drafts []int64) {
			jobs.Go(func() {
				err := contain.Panics(func() error { return s.syncCopies(ctx, accountID, drafts) })
				s.finishCopies(ctx, accountID, err)
				s.pokeCopies()
			})
		})
		if err != nil && ctx.Err() == nil {
			slog.Error("cannot read the drafts to copy", "err", err)
			wait = time.Minute
		}
		select {
		case <-ctx.Done():
		case <-s.copies.wake:
		case <-time.After(wait):
		}
	}
}

func (s *Service) finishCopies(ctx context.Context, accountID int64, err error) {
	s.copies.mu.Lock()
	defer s.copies.mu.Unlock()
	delete(s.copies.busy, accountID)
	if err == nil || ctx.Err() != nil {
		delete(s.copies.paused, accountID)
		return
	}
	p := s.copies.paused[accountID]
	wait := retry.Delay(s.opts.MinBackoff, s.opts.MaxBackoff, p.failures)
	var refused *connect.Error
	if errors.As(err, &refused) && (refused.Kind == connect.Login || refused.Kind == connect.SignIn) {
		wait = refusedPause
	}
	s.copies.paused[accountID] = pause{time.Now().Add(wait), p.failures + 1}
	s.copies.look[accountID] = true
	slog.Warn("cannot copy drafts, will retry", "account", accountID, "err", err, "wait", wait)
}

// dispatchCopies starts one job for each account that has something to do, and
// returns how long there is nothing more.
func (s *Service) dispatchCopies(ctx context.Context, start func(accountID int64, drafts []int64)) (wait time.Duration, err error) {
	s.copies.mu.Lock()
	defer s.copies.mu.Unlock()
	wait = time.Hour
	now := time.Now()
	due := func(at db.Time) bool { // none is 0, and so it is now
		left := at.Time().Sub(now)
		if left > 0 {
			wait = min(wait, left)
		}
		return left <= 0
	}
	work := map[int64][]int64{}

	drafts, err := s.q.DraftsToCopy(ctx)
	if err != nil {
		return 0, err
	}
	for _, d := range drafts {
		if due(d.CopyAt.Time) {
			work[d.AccountID] = append(work[d.AccountID], d.ID)
		}
	}

	old, err := s.oldCopies(ctx)
	if err != nil {
		return 0, err
	}
	for _, c := range old {
		if due(c.at) && work[c.accountID] == nil {
			work[c.accountID] = []int64{}
		}
	}

	for account := range s.copies.look {
		if s.copies.busy[account] {
			continue // the end of that job wakes us
		}
		if left := s.copies.paused[account].until.Sub(now); left > 0 {
			wait = min(wait, left)
			continue
		}
		ids, err := s.q.DraftsToCompare(ctx, account)
		if err != nil {
			return 0, err
		}
		delete(s.copies.look, account)
		for _, id := range ids {
			if !slices.Contains(work[account], id) {
				work[account] = append(work[account], id)
			}
		}
	}

	for account, drafts := range work {
		if s.copies.busy[account] {
			continue // the end of that job wakes us
		}
		if left := s.copies.paused[account].until.Sub(now); left > 0 {
			wait = min(wait, left)
			continue
		}
		s.copies.busy[account] = true
		start(account, drafts)
	}
	return wait, nil
}

// draftCopy is a message on the server, or one that may be there.
type draftCopy struct {
	id, accountID     int64
	draftID           sql.NullInt64
	messageID, digest string
	place             mailsync.DraftPlace
	at                db.Time // not before
	unwanted          bool    // the user has turned the copies off
}

func (s *Service) oldCopies(ctx context.Context) (list []draftCopy, err error) {
	rows, err := s.q.CopiesToDelete(ctx)
	for _, c := range rows {
		list = append(list, draftCopy{
			id: c.ID, accountID: c.AccountID, draftID: c.DraftID, messageID: c.MessageID, digest: c.Digest,
			place: mailsync.DraftPlace{Mailbox: c.Mailbox, UIDValidity: c.UIDValidity, UID: c.UID}, at: db.Time(c.At), unwanted: c.Unwanted,
		})
	}
	return list, err
}

func (s *Service) copiesOf(ctx context.Context, draftID, accountID int64) (list []draftCopy, err error) {
	rows, err := s.q.CopiesOfDraft(ctx, queries.CopiesOfDraftParams{DraftID: known(draftID), AccountID: accountID})
	for _, c := range rows {
		list = append(list, draftCopy{
			id: c.ID, accountID: accountID, digest: c.Digest, place: mailsync.DraftPlace{Mailbox: c.Mailbox, UIDValidity: c.UIDValidity, UID: c.UID},
		})
	}
	return list, err
}

// known is for columns that can be NULL.
func known(id int64) sql.NullInt64 { return sql.NullInt64{Int64: id, Valid: true} }

func digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// syncCopies does everything there is to do for an account.
func (s *Service) syncCopies(ctx context.Context, accountID int64, drafts []int64) error {
	folder, err := s.mail.OpenDrafts(ctx, accountID)
	if err != nil {
		return err
	}
	defer folder.Close()
	for _, id := range drafts {
		if err := s.copyDraft(ctx, folder, accountID, id); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return s.deleteCopies(ctx, folder, accountID)
}

// source is a draft with what its copy needs.
type source struct {
	Draft
	userID          int64
	version, copied int64
	messageID       string
	digest          string // of the last copy
	inReplyTo, refs string
}

// changed means that the user has written something since the last copy.
func (d source) changed() bool { return d.version != d.copied }

func (s *Service) source(ctx context.Context, q *queries.Queries, id int64) (d source, err error) {
	stored, err := q.DraftSource(ctx, id)
	if err != nil {
		return d, notFound(err)
	}
	d = source{
		userID: stored.UserID, version: stored.Version, copied: stored.Copied, messageID: stored.MessageID, digest: stored.CopyDigest,
		inReplyTo: stored.InReplyTo, refs: stored.Refs,
	}
	d.Draft, err = getDraft(ctx, q, d.userID, id)
	return d, err
}

// errMoved means that a copy got another place while we looked for it at the old one.
var errMoved = errors.New("the folder with the copy has another name by now")

// copyDraft compares a draft with the server, and then stores a copy if there is
// something new. It does not delete the old one.
func (s *Service) copyDraft(ctx context.Context, folder *mailsync.DraftFolder, accountID, id int64) (err error) {
	for range 3 { // once is enough, unless someone renames the folder again and again
		if err = s.copyDraftOnce(ctx, folder, accountID, id); !errors.Is(err, errMoved) {
			return err
		}
	}
	return err // later
}

func (s *Service) copyDraftOnce(ctx context.Context, folder *mailsync.DraftFolder, accountID, id int64) error {
	d, err := s.source(ctx, s.q, id)
	if err != nil {
		return err
	}
	if d.AccountID != accountID {
		return nil // changed a moment ago, and due for the other account
	}
	known, err := s.copiesOf(ctx, id, accountID)
	if err != nil {
		return err
	}
	var gone, unconfirmed []draftCopy
	here := false
	for _, c := range known {
		if c.place.UID == 0 {
			unconfirmed = append(unconfirmed, c)
			continue
		}
		ok, err := folder.Has(c.place)
		if err != nil {
			return err
		}
		if ok {
			here = true
		} else {
			gone = append(gone, c)
		}
	}
	var others []foreign
	if d.messageID != "" && (!here || len(unconfirmed) > 0) {
		found, err := folder.Find(d.messageID)
		if err != nil {
			return err
		}
		for _, place := range found {
			if mine, err := s.isCopy(ctx, accountID, place); err != nil {
				return err
			} else if mine {
				continue
			}
			raw, err := folder.Load(place)
			if errors.Is(err, mailsync.ErrGone) {
				continue
			} else if err != nil {
				return err
			}
			sum := digest(raw)
			// The last attempt was interrupted after the server got it.
			if i := slices.IndexFunc(unconfirmed, func(c draftCopy) bool { return c.digest == sum }); i >= 0 {
				if err := s.confirm(ctx, unconfirmed[i].id, place); err != nil {
					return err
				}
				unconfirmed = slices.Delete(unconfirmed, i, i+1)
				here = true
				continue
			}
			// The same as before in another place, for example back from the trash.
			if sum == d.digest {
				if err := s.q.AddCopyElsewhere(ctx, queries.AddCopyElsewhereParams{Mailbox: place.Mailbox, UIDValidity: place.UIDValidity, UID: place.UID, DraftID: id}); err != nil {
					return err
				}
				here = true
				continue
			}
			others = append(others, foreign{place, raw, sum, false})
		}
	}
	gone = append(gone, unconfirmed...)
	lost := len(gone) > len(unconfirmed) && !here && len(others) == 0
	if err := s.forgetCopies(ctx, id, gone, here, lost); err != nil {
		return err
	}
	if !here && len(others) > 0 {
		if err := s.takeOver(ctx, d, others); err != nil {
			return err
		}
		if d, err = s.source(ctx, s.q, id); err != nil {
			return err // usually there is nothing more to do, because a newer one takes its place
		}
	} else if lost || here && d.Notice == NotOnServer {
		s.draftsChanged(d.userID)
	}
	if !d.changed() || d.Notice == CopyUnknown {
		return nil
	}
	return s.storeCopy(ctx, folder, d)
}

// isCopy reports whether Scrinium knows a message.
func (s *Service) isCopy(ctx context.Context, accountID int64, p mailsync.DraftPlace) (bool, error) {
	return s.q.IsCopy(ctx, queries.IsCopyParams{AccountID: accountID, Mailbox: p.Mailbox, UIDValidity: p.UIDValidity, UID: p.UID})
}

// confirm notes where a copy is.
func (s *Service) confirm(ctx context.Context, id int64, p mailsync.DraftPlace) error {
	return s.q.PlaceCopy(ctx, queries.PlaceCopyParams{Mailbox: p.Mailbox, UIDValidity: p.UIDValidity, UID: p.UID, ID: id})
}

// forgetCopies drops what is not on the server any more. If one of them has another place by now, it drops none, and
// returns errMoved.
func (s *Service) forgetCopies(ctx context.Context, draftID int64, gone []draftCopy, here, lost bool) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		for _, c := range gone {
			if err := forgetCopy(ctx, q, c.id, c.place); err != nil {
				return err
			}
		}
		if lost {
			return q.SetNotice(ctx, queries.SetNoticeParams{Notice: string(NotOnServer), DraftID: draftID})
		} else if here {
			return q.ClearNotice(ctx, queries.ClearNoticeParams{DraftID: draftID, Notice: string(NotOnServer)})
		}
		return nil
	})
}

// forgetCopy drops one that was looked for at a place, or returns errMoved.
func forgetCopy(ctx context.Context, q *queries.Queries, id int64, p mailsync.DraftPlace) error {
	n, err := q.ForgetCopyAt(ctx, queries.ForgetCopyAtParams{ID: id, Mailbox: p.Mailbox, UIDValidity: p.UIDValidity, UID: p.UID})
	if err == nil && n == 0 {
		err = errMoved
	}
	return err
}

// Loaded is a message from the server. Open is what it says, if it was encrypted.
type Loaded struct{ Raw, Open []byte }

// errOtherSender means that a draft has changed while its copy was prepared.
var errOtherSender = errors.New("the draft comes from another address by now")

// draftSeal encrypts the copy of a draft, if the user wants that. It is made before the transaction: there is only one connection
// to the database.
type draftSeal struct {
	mime.Seal
	from string
}

func (s *Service) draftSeal(ctx context.Context, d source) (*draftSeal, error) {
	if !d.Encrypt {
		return nil, nil
	}
	from, err := getSender(ctx, s.q, d.userID, d.SenderID)
	if err == nil && from.id == 0 {
		from, err = mainSender(ctx, s.q, d.AccountID)
	}
	if err != nil {
		return nil, err
	}
	seal, err := s.pgp.DraftSealer(ctx, d.userID, from.address)
	return &draftSeal{seal, from.address}, err
}

// storeCopy puts a new version next to the old one.
func (s *Service) storeCopy(ctx context.Context, folder *mailsync.DraftFolder, d source) error {
	seal, err := s.draftSeal(ctx, d)
	if errors.Is(err, pgp.ErrNoOwnKey) {
		// Better none than one that everybody at the provider can read. The next change tries again.
		if d.Notice != CopyRefused {
			defer s.draftsChanged(d.userID)
		}
		return s.q.CopyFailed(ctx, queries.CopyFailedParams{Copied: d.version, Notice: string(CopyRefused), DraftID: d.ID})
	} else if err != nil {
		return err
	}
	err = s.storeSealed(ctx, folder, d, seal)
	if errors.Is(err, errOtherSender) {
		s.pokeCopies() // it is due again
		return nil
	}
	return err
}

func (s *Service) storeSealed(ctx context.Context, folder *mailsync.DraftFolder, d source, seal *draftSeal) error {
	var raw []byte
	var copyID int64
	var date time.Time
	err := db.Transaction(ctx, s.db, func(tx *sql.Tx) (err error) {
		// Something may have changed while we looked at the server.
		q := s.q.WithTx(tx)
		if d, err = s.source(ctx, q, d.ID); err != nil {
			return err
		}
		if date, err = time.Parse(time.RFC3339, d.UpdatedAt); err != nil {
			return err
		}
		from, err := getSender(ctx, q, d.userID, d.SenderID)
		if err != nil {
			return err
		}
		if from.id == 0 { // the address was removed, and the user has not chosen another one
			if from, err = mainSender(ctx, q, d.AccountID); err != nil {
				return err
			}
		}
		if d.Encrypt && (seal == nil || seal.from != from.address) {
			return errOtherSender
		}
		if d.messageID == "" {
			if d.messageID, err = mime.NewMessageID(from.address); err != nil {
				return err
			}
			if err := q.SetMessageID(ctx, queries.SetMessageIDParams{MessageID: d.messageID, DraftID: d.ID}); err != nil {
				return err
			}
		}
		o := mime.Outgoing{MessageID: d.messageID, Date: date, From: mime.Address{Name: from.name, Addr: from.address},
			Subject: d.Subject, Text: d.Text, Rich: d.Rich, InReplyTo: d.inReplyTo, References: strings.Fields(d.refs)}
		if o.Attachments, o.Images, err = files(ctx, q, d.ID); err != nil {
			return err
		}
		if raw, err = o.BuildDraft(mime.Recipients{To: d.To, Cc: d.Cc, Bcc: d.Bcc}); err != nil {
			return err
		}
		if d.Encrypt {
			if raw, err = seal.Seal.Seal(raw); err != nil {
				return err
			}
		}
		// Before the server gets it, so that nothing is there that nobody knows.
		copyID, err = q.AddCopy(ctx, queries.AddCopyParams{AccountID: d.AccountID, DraftID: known(d.ID), MessageID: d.messageID, Digest: digest(raw)})
		return err
	})
	if err != nil {
		return err
	}
	place, err := folder.Store(raw, d.messageID, date)
	notice := NoNotice
	switch {
	case errors.Is(err, mailsync.ErrDraftRefused):
		slog.Warn("the server refuses a copy of a draft", "account", d.AccountID, "err", err)
		notice = CopyRefused
	case err != nil:
		return err // it may be there, see copyDraft
	case place.UID == 0:
		// Another version could not be exchanged for this one, so it stays the only one.
		slog.Warn("the server does not tell where a copy of a draft is", "account", d.AccountID)
		notice = CopyUnknown
	}
	// From here on, a new version of the draft must not get the state of this one.
	store := context.WithoutCancel(ctx)
	err = db.Transaction(store, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if notice != NoNotice {
			if err := q.ForgetCopy(store, copyID); err != nil {
				return err
			}
			return q.CopyFailed(store, queries.CopyFailedParams{Copied: d.version, Notice: string(notice), DraftID: d.ID})
		}
		if err := q.PlaceCopy(store, queries.PlaceCopyParams{Mailbox: place.Mailbox, UIDValidity: place.UIDValidity, UID: place.UID, ID: copyID}); err != nil {
			return err
		}
		return q.Copied(store, queries.CopiedParams{Copied: d.version, CopyDigest: digest(raw), DraftID: d.ID})
	})
	if notice != d.Notice {
		s.draftsChanged(d.userID)
	}
	return err
}

func mainSender(ctx context.Context, q *queries.Queries, accountID int64) (sender, error) {
	from, err := q.MainSender(ctx, accountID)
	return sender{id: from.ID, accountID: from.AccountID, address: from.Address, name: from.Name}, notFound(err)
}

// deleteCopies removes what is not needed any more from the server.
func (s *Service) deleteCopies(ctx context.Context, folder *mailsync.DraftFolder, accountID int64) error {
	all, err := s.oldCopies(ctx)
	if err != nil {
		return err
	}
	now := db.At(time.Now())
	var list []draftCopy
	var places []mailsync.DraftPlace
	noted := map[int64]mailsync.DraftPlace{} // where they were when we began
	for _, c := range all {
		// One that could not be deleted yet gets another try with every version.
		if c.accountID != accountID || c.place.UID == 0 && c.at > now {
			continue
		}
		noted[c.id] = c.place
		if c.place.UID == 0 { // the last attempt was interrupted
			if c.place, err = s.locate(ctx, folder, c); err != nil {
				return err
			}
		}
		list = append(list, c)
		if c.place.UID != 0 {
			places = append(places, c.place)
		}
	}
	if len(list) == 0 {
		return nil
	}
	err = folder.Remove(places)
	var others *mailsync.ErrOthersDeleted
	if err != nil && !errors.As(err, &others) {
		return err
	}
	store := context.WithoutCancel(ctx)
	moved := false
	err = db.Transaction(store, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		for _, c := range list {
			if c.unwanted && c.draftID.Valid { // in case the user turns them on again
				if err := q.ForgetCopied(store, c.draftID.Int64); err != nil {
					return err
				}
			}
			var err error
			if others != nil && c.place.UID != 0 {
				err = q.DeleteCopyLater(store, queries.DeleteCopyLaterParams{Later: db.At(time.Now().Add(expungeAgain)).Some(), ID: c.id})
			} else {
				err = forgetCopy(store, q, c.id, noted[c.id])
			}
			if errors.Is(err, errMoved) {
				moved = true // it is still there, under the new name of the folder
			} else if err != nil {
				return err
			}
		}
		return nil
	})
	if moved {
		defer s.pokeCopies()
	}
	return err
}

// locate finds a copy whose place is not known.
func (s *Service) locate(ctx context.Context, folder *mailsync.DraftFolder, c draftCopy) (mailsync.DraftPlace, error) {
	found, err := folder.Find(c.messageID)
	if err != nil {
		return mailsync.DraftPlace{}, err
	}
	for _, p := range found {
		if known, err := s.isCopy(ctx, c.accountID, p); err != nil {
			return mailsync.DraftPlace{}, err
		} else if known {
			continue
		}
		raw, err := folder.Load(p)
		if err != nil && !errors.Is(err, mailsync.ErrGone) {
			return mailsync.DraftPlace{}, err
		}
		if err == nil && digest(raw) == c.digest {
			return p, nil
		}
	}
	return mailsync.DraftPlace{}, nil
}

// --- what other programs write ----------------------------------------------------

type foreign struct {
	place  mailsync.DraftPlace
	raw    []byte
	digest string
	secret bool // it was encrypted, and raw is what was in it
}

// takeOver makes drafts of the versions that another program has stored in place
// of the copy. If the user has written something meanwhile, both are kept.
// Otherwise the old draft is hidden: it may still be open in a window.
func (s *Service) takeOver(ctx context.Context, d source, versions []foreign) error {
	defer s.draftsChanged(d.userID)
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		now, err := s.source(ctx, q, d.ID)
		if err != nil {
			return err // sent or discarded a moment ago
		}
		notice, newest := ChangedElsewhere, int64(0)
		if now.changed() {
			notice = ChangedTwice
		}
		for i, v := range versions {
			messageID := d.messageID
			if i > 0 {
				messageID = "" // a new one with the next copy
			}
			n, err := s.adopt(ctx, q, d.userID, d.AccountID, v, messageID, notice)
			if errors.Is(err, mime.ErrNotWhole) || errors.Is(err, ErrTooLarge) {
				notice = ChangedTwice // it stays where it is
				continue
			} else if err != nil {
				return err
			}
			newest = n
		}
		if notice == ChangedElsewhere {
			return q.Supersede(ctx, queries.SupersedeParams{SupersededBy: newest, SupersededAt: db.At(time.Now()).Some(), DraftID: d.ID})
		}
		return q.Separate(ctx, queries.SeparateParams{Notice: string(notice), DraftID: d.ID})
	})
}

// adopt makes a draft of a message on the server.
func (s *Service) adopt(ctx context.Context, q *queries.Queries, userID, accountID int64, v foreign, messageID string, notice Notice) (id int64, err error) {
	u, err := mime.ReadDraft(v.raw)
	if err != nil {
		return 0, err
	}
	var size int64
	for _, a := range u.Attachments {
		size += int64(len(a.Data))
	}
	for _, i := range u.InText {
		size += int64(len(i.Data))
	}
	if size > s.opts.MaxUpload {
		return 0, ErrTooLarge
	}
	senderID, err := senderOf(ctx, q, accountID, u.From.Addr)
	if err != nil {
		return 0, err
	}
	text, formatted := u.Text, sql.NullString{}
	if u.Rich != nil {
		if text, formatted, err = store(u.Rich); err != nil {
			return 0, err
		}
	}
	at := u.Date
	if at.IsZero() || at.After(time.Now()) {
		at = time.Now()
	}
	if id, err = q.AdoptDraft(ctx, queries.AdoptDraftParams{
		UserID: userID, AccountID: known(accountID), SenderID: orNull(senderID),
		ToText: u.Typed.To, CcText: u.Typed.Cc, BccText: u.Typed.Bcc, Subject: u.Subject, Body: text, Rich: formatted,
		InReplyTo: u.InReplyTo, Refs: strings.Join(u.References, " "), CreatedAt: db.At(time.Now()), UpdatedAt: db.At(at),
		Encrypt: v.secret,
	}); err != nil {
		return 0, err
	}
	if err := q.AdoptedFrom(ctx, queries.AdoptedFromParams{MessageID: messageID, CopyDigest: v.digest, Notice: string(notice), DraftID: id}); err != nil {
		return 0, err
	}
	for _, a := range u.Attachments {
		if _, err := s.addUpload(ctx, q, id, a); err != nil {
			return 0, err
		}
	}
	if len(u.InText) > 0 {
		if err := s.adoptImages(ctx, q, id, u); err != nil {
			return 0, err
		}
	}
	return id, q.AddAdoptedCopy(ctx, queries.AddAdoptedCopyParams{
		AccountID: accountID, DraftID: known(id), MessageID: messageID, Digest: v.digest,
		Mailbox: v.place.Mailbox, UIDValidity: v.place.UIDValidity, UID: v.place.UID,
	})
}

// adoptImages stores the images of a text, which are known by their uploads from then on.
func (s *Service) adoptImages(ctx context.Context, q *queries.Queries, id int64, u mime.Unfinished) error {
	uploads := map[string]int64{}
	for _, i := range u.Rich.Images() {
		if uploads[i.Part] == 0 {
			stored, err := s.addImage(ctx, q, id, u.InText[i.Part])
			if err != nil {
				return err
			}
			uploads[i.Part] = stored.ID
		}
		i.Upload = uploads[i.Part]
	}
	text, formatted, err := store(u.Rich)
	if err != nil {
		return err
	}
	return q.SetText(ctx, queries.SetTextParams{Body: text, Rich: formatted, ID: id})
}

// senderOf finds the address that a draft was written from, or 0 if the account
// does not have it. Then the user has to choose one.
func senderOf(ctx context.Context, q *queries.Queries, accountID int64, address string) (similar int64, err error) {
	own, err := q.SenderAddresses(ctx, accountID)
	if err != nil {
		return 0, err
	}
	for _, s := range own {
		if address == "" || strings.EqualFold(address, s.Address) {
			return s.ID, nil // without an address, it is the default one
		}
		if similar == 0 && mime.BelongsTo(address, s.Address) {
			similar = s.ID
		}
	}
	return similar, nil
}

// Continue returns the draft for a message in the Drafts folder. If it was
// written by another program, a draft is made of it, and load has to return the
// message. Nothing changes on the server until the user changes the draft.
func (s *Service) Continue(ctx context.Context, userID, accountID int64, place mailsync.DraftPlace, load func() (Loaded, error)) (d Draft, err error) {
	if id, err := s.draftAt(ctx, s.q, accountID, place); err != nil {
		return d, err
	} else if id != 0 {
		return s.Draft(ctx, userID, id)
	}
	found, err := load()
	if err != nil {
		return d, err
	}
	raw, secret := found.Raw, found.Open != nil
	if secret {
		raw = found.Open
	}
	created := false
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		id, err := s.draftAt(ctx, q, accountID, place) // another window may have been faster
		if err != nil {
			return err
		}
		if id == 0 {
			u, err := mime.ReadDraft(raw)
			if err != nil {
				return err
			}
			taken, err := q.HasDraft(ctx, queries.HasDraftParams{MessageID: u.MessageID, AccountID: known(accountID)})
			if err != nil {
				return err
			}
			if taken {
				u.MessageID = ""
			}
			if id, err = s.adopt(ctx, q, userID, accountID, foreign{place, raw, digest(found.Raw), secret}, u.MessageID, NoNotice); err != nil {
				return err
			}
			created = true
		}
		d, err = getDraft(ctx, q, userID, id)
		return err
	})
	if err == nil && created {
		s.draftsChanged(userID)
	}
	return d, err
}

// draftAt returns the draft that a message is a copy of, or 0.
func (s *Service) draftAt(ctx context.Context, q *queries.Queries, accountID int64, p mailsync.DraftPlace) (int64, error) {
	d, err := q.DraftAt(ctx, queries.DraftAtParams{AccountID: accountID, Mailbox: p.Mailbox, UIDValidity: p.UIDValidity, UID: p.UID})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, nil
	case err != nil:
		return 0, err
	case d.Waiting:
		return 0, ErrWaiting
	case !d.DraftID.Valid: // sent or discarded, and about to be deleted
		return 0, ErrNotFound
	}
	return d.DraftID.Int64, nil
}
