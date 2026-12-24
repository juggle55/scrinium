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

// toCopy are drafts whose copy is missing or old.
const toCopy = `SELECT drafts.id, drafts.account_id, copy_at FROM drafts JOIN accounts AS a ON a.id = drafts.account_id
	WHERE a.enabled AND a.save_drafts AND edited = 1 AND superseded_by = 0 AND version <> copied AND notice <> 'copyUnknown'` + isOpen

// toDelete are copies that are not needed any more: the draft was sent, discarded
// or emptied, there is a newer copy, or the user does not want any. What another
// program has written only goes after something has changed here. at is when.
const toDelete = `SELECT c.id, c.account_id, c.draft_id, c.message_id, c.digest, c.mailbox, c.uidvalidity, c.uid,
		MAX(c.later, iif(d.edited = 0, d.copy_at, '')) AS at, NOT a.save_drafts
	FROM draft_copies AS c JOIN accounts AS a ON a.id = c.account_id
	LEFT JOIN drafts AS d ON d.id = c.draft_id LEFT JOIN accounts AS n ON n.id = d.account_id
	WHERE a.enabled AND (d.id IS NULL OR d.edited = 0
		OR NOT a.save_drafts AND (NOT c.adopted OR d.version <> d.copied)
		OR n.id <> a.id AND NOT n.save_drafts
		OR c.uid <> 0 AND EXISTS (SELECT 1 FROM draft_copies AS x WHERE x.draft_id = d.id AND x.account_id = n.id AND x.uid <> 0
			AND (x.id > c.id OR n.id <> a.id)))`

// toCompare are the drafts of an account whose copy the cache does not have any
// more, or which exist in a version that Scrinium has not written.
const toCompare = `SELECT drafts.id FROM drafts JOIN accounts AS a ON a.id = drafts.account_id
	WHERE a.id = ?1 AND a.enabled AND a.save_drafts AND superseded_by = 0 AND message_id <> '' AND notice <> 'copyUnknown'` + isOpen + `
	AND NOT EXISTS (SELECT 1 FROM draft_copies AS c JOIN mailboxes AS b ON b.account_id = c.account_id AND b.name = c.mailbox AND b.uidvalidity = c.uidvalidity
		LEFT JOIN messages AS m ON m.mailbox_id = b.id AND m.uid = c.uid
		WHERE c.draft_id = drafts.id AND c.uid <> 0 AND iif(m.id IS NULL, COALESCE(b.uidnext, 0) <= c.uid, (' ' || m.flags || ' ') NOT LIKE '% \Deleted %'))
	AND (EXISTS (SELECT 1 FROM draft_copies AS c WHERE c.draft_id = drafts.id AND c.uid <> 0)
		OR EXISTS (SELECT 1 FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
			WHERE m.message_id = drafts.message_id AND b.account_id = a.id AND b.role = 'drafts' AND (' ' || m.flags || ' ') NOT LIKE '% \Deleted %'))`

// dispatchCopies starts one job for each account that has something to do, and
// returns how long there is nothing more.
func (s *Service) dispatchCopies(ctx context.Context, start func(accountID int64, drafts []int64)) (wait time.Duration, err error) {
	s.copies.mu.Lock()
	defer s.copies.mu.Unlock()
	wait = time.Hour
	now := time.Now()
	due := func(at string) bool {
		t, err := time.Parse(time.RFC3339, at)
		if err != nil || !t.After(now) { // empty is now
			return true
		}
		wait = min(wait, t.Sub(now))
		return false
	}
	work := map[int64][]int64{}

	rows, err := s.db.QueryContext(ctx, toCopy)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, account int64
		var at string
		if err := rows.Scan(&id, &account, &at); err != nil {
			return 0, err
		}
		if due(at) {
			work[account] = append(work[account], id)
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	rows.Close()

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
		ids, err := s.ids(ctx, toCompare, account)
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

func (s *Service) ids(ctx context.Context, query string, args ...any) (ids []int64, err error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// draftCopy is a message on the server, or one that may be there.
type draftCopy struct {
	id, accountID     int64
	draftID           sql.NullInt64
	messageID, digest string
	place             mailsync.DraftPlace
	at                string
	unwanted          bool // the user has turned the copies off
}

func (s *Service) oldCopies(ctx context.Context) (list []draftCopy, err error) {
	rows, err := s.db.QueryContext(ctx, toDelete)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c draftCopy
		if err := rows.Scan(&c.id, &c.accountID, &c.draftID, &c.messageID, &c.digest, &c.place.Mailbox, &c.place.UIDValidity, &c.place.UID, &c.at, &c.unwanted); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *Service) copiesOf(ctx context.Context, draftID, accountID int64) (list []draftCopy, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, digest, mailbox, uidvalidity, uid FROM draft_copies WHERE draft_id = ? AND account_id = ? ORDER BY id DESC`, draftID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		c := draftCopy{accountID: accountID}
		if err := rows.Scan(&c.id, &c.digest, &c.place.Mailbox, &c.place.UIDValidity, &c.place.UID); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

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

func (s *Service) source(ctx context.Context, q queryer, id int64) (d source, err error) {
	err = q.QueryRowContext(ctx, `SELECT user_id, version, copied, message_id, copy_digest, in_reply_to, refs FROM drafts WHERE id = ? AND superseded_by = 0`, id).
		Scan(&d.userID, &d.version, &d.copied, &d.messageID, &d.digest, &d.inReplyTo, &d.refs)
	if err != nil {
		return d, notFound(err)
	}
	d.Draft, err = getDraft(ctx, q, d.userID, id)
	return d, err
}

// copyDraft compares a draft with the server, and then stores a copy if there is
// something new. It does not delete the old one.
func (s *Service) copyDraft(ctx context.Context, folder *mailsync.DraftFolder, accountID, id int64) error {
	d, err := s.source(ctx, s.db, id)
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
	var gone []int64
	var unconfirmed []draftCopy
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
			gone = append(gone, c.id)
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
				if _, err := s.db.ExecContext(ctx, `INSERT INTO draft_copies (account_id, draft_id, message_id, digest, mailbox, uidvalidity, uid)
					SELECT account_id, id, message_id, copy_digest, ?, ?, ? FROM drafts WHERE id = ?`, place.Mailbox, place.UIDValidity, place.UID, id); err != nil {
					return err
				}
				here = true
				continue
			}
			others = append(others, foreign{place, raw, sum})
		}
	}
	for _, c := range unconfirmed {
		gone = append(gone, c.id)
	}
	lost := len(gone) > len(unconfirmed) && !here && len(others) == 0
	if err := s.forgetCopies(ctx, id, gone, here, lost); err != nil {
		return err
	}
	if !here && len(others) > 0 {
		if err := s.takeOver(ctx, d, others); err != nil {
			return err
		}
		if d, err = s.source(ctx, s.db, id); err != nil {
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
func (s *Service) isCopy(ctx context.Context, accountID int64, p mailsync.DraftPlace) (known bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM draft_copies WHERE account_id = ? AND mailbox = ? AND uidvalidity = ? AND uid = ?)`,
		accountID, p.Mailbox, p.UIDValidity, p.UID).Scan(&known)
	return known, err
}

// confirm notes where a copy is.
func (s *Service) confirm(ctx context.Context, id int64, p mailsync.DraftPlace) error {
	_, err := s.db.ExecContext(ctx, `UPDATE draft_copies SET mailbox = ?, uidvalidity = ?, uid = ? WHERE id = ?`, p.Mailbox, p.UIDValidity, p.UID, id)
	return err
}

// forgetCopies drops what is not on the server any more.
func (s *Service) forgetCopies(ctx context.Context, draftID int64, ids []int64, here, lost bool) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, `DELETE FROM draft_copies WHERE id = ?`, id); err != nil {
				return err
			}
		}
		var err error
		if lost {
			_, err = tx.ExecContext(ctx, `UPDATE drafts SET notice = ? WHERE id = ?`, NotOnServer, draftID)
		} else if here {
			_, err = tx.ExecContext(ctx, `UPDATE drafts SET notice = '' WHERE id = ? AND notice = ?`, draftID, NotOnServer)
		}
		return err
	})
}

// storeCopy puts a new version next to the old one.
func (s *Service) storeCopy(ctx context.Context, folder *mailsync.DraftFolder, d source) error {
	var raw []byte
	var copyID int64
	var date time.Time
	err := db.Transaction(ctx, s.db, func(tx *sql.Tx) (err error) {
		// Something may have changed while we looked at the server.
		if d, err = s.source(ctx, tx, d.ID); err != nil {
			return err
		}
		if date, err = time.Parse(time.RFC3339, d.UpdatedAt); err != nil {
			return err
		}
		from, err := getSender(ctx, tx, d.userID, d.SenderID)
		if err != nil {
			return err
		}
		if from.id == 0 { // the address was removed, and the user has not chosen another one
			if from, err = mainSender(ctx, tx, d.AccountID); err != nil {
				return err
			}
		}
		if d.messageID == "" {
			if d.messageID, err = mime.NewMessageID(from.address); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE drafts SET message_id = ? WHERE id = ?`, d.messageID, d.ID); err != nil {
				return err
			}
		}
		o := mime.Outgoing{MessageID: d.messageID, Date: date, From: mime.Address{Name: from.name, Addr: from.address},
			Subject: d.Subject, Text: d.Text, Rich: d.Rich, InReplyTo: d.inReplyTo, References: strings.Fields(d.refs)}
		if o.Attachments, err = attachments(ctx, tx, d.ID); err != nil {
			return err
		}
		if raw, err = o.BuildDraft(mime.Recipients{To: d.To, Cc: d.Cc, Bcc: d.Bcc}); err != nil {
			return err
		}
		// Before the server gets it, so that nothing is there that nobody knows.
		return tx.QueryRowContext(ctx, `INSERT INTO draft_copies (account_id, draft_id, message_id, digest) VALUES (?, ?, ?, ?) RETURNING id`,
			d.AccountID, d.ID, d.messageID, digest(raw)).Scan(&copyID)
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
		if notice != NoNotice {
			if _, err := tx.ExecContext(store, `DELETE FROM draft_copies WHERE id = ?`, copyID); err != nil {
				return err
			}
			_, err := tx.ExecContext(store, `UPDATE drafts SET copied = ?, notice = ? WHERE id = ?`, d.version, notice, d.ID)
			return err
		}
		if _, err := tx.ExecContext(store, `UPDATE draft_copies SET mailbox = ?, uidvalidity = ?, uid = ? WHERE id = ?`, place.Mailbox, place.UIDValidity, place.UID, copyID); err != nil {
			return err
		}
		_, err := tx.ExecContext(store, `UPDATE drafts SET copied = ?, copy_digest = ?, notice = iif(notice IN (?, ?), '', notice) WHERE id = ?`,
			d.version, digest(raw), NotOnServer, CopyRefused, d.ID)
		return err
	})
	if notice != d.Notice {
		s.draftsChanged(d.userID)
	}
	return err
}

func mainSender(ctx context.Context, q queryer, accountID int64) (from sender, err error) {
	err = q.QueryRowContext(ctx, `SELECT id, account_id, address, COALESCE(name, '') FROM senders WHERE account_id = ? AND main = 1`, accountID).
		Scan(&from.id, &from.accountID, &from.address, &from.name)
	return from, notFound(err)
}

// deleteCopies removes what is not needed any more from the server.
func (s *Service) deleteCopies(ctx context.Context, folder *mailsync.DraftFolder, accountID int64) error {
	all, err := s.oldCopies(ctx)
	if err != nil {
		return err
	}
	now := db.Timestamp(time.Now())
	var list []draftCopy
	var places []mailsync.DraftPlace
	for _, c := range all {
		// One that could not be deleted yet gets another try with every version.
		if c.accountID != accountID || c.place.UID == 0 && c.at > now {
			continue
		}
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
	return db.Transaction(store, s.db, func(tx *sql.Tx) error {
		for _, c := range list {
			if c.unwanted && c.draftID.Valid { // in case the user turns them on again
				if _, err := tx.ExecContext(store, `UPDATE drafts SET copied = -1 WHERE id = ?`, c.draftID); err != nil {
					return err
				}
			}
			query, args := `DELETE FROM draft_copies WHERE id = ?`, []any{c.id}
			if others != nil && c.place.UID != 0 {
				query, args = `UPDATE draft_copies SET later = ? WHERE id = ?`, []any{db.Timestamp(time.Now().Add(expungeAgain)), c.id}
			}
			if _, err := tx.ExecContext(store, query, args...); err != nil {
				return err
			}
		}
		return nil
	})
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
}

// takeOver makes drafts of the versions that another program has stored in place
// of the copy. If the user has written something meanwhile, both are kept.
// Otherwise the old draft is hidden: it may still be open in a window.
func (s *Service) takeOver(ctx context.Context, d source, versions []foreign) error {
	defer s.draftsChanged(d.userID)
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		now, err := s.source(ctx, tx, d.ID)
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
			n, err := s.adopt(ctx, tx, d.userID, d.AccountID, v, messageID, notice)
			if errors.Is(err, mime.ErrNotWhole) || errors.Is(err, ErrTooLarge) {
				notice = ChangedTwice // it stays where it is
				continue
			} else if err != nil {
				return err
			}
			newest = n
		}
		if notice == ChangedElsewhere {
			_, err = tx.ExecContext(ctx, `UPDATE drafts SET superseded_by = ?, superseded_at = ?, message_id = '', copied = -1, copy_digest = '', notice = '' WHERE id = ?`,
				newest, db.Timestamp(time.Now()), d.ID)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE drafts SET message_id = '', copied = -1, copy_digest = '', notice = ? WHERE id = ?`, notice, d.ID)
		}
		return err
	})
}

// adopt makes a draft of a message on the server.
func (s *Service) adopt(ctx context.Context, tx *sql.Tx, userID, accountID int64, v foreign, messageID string, notice Notice) (id int64, err error) {
	u, err := mime.ReadDraft(v.raw)
	if err != nil {
		return 0, err
	}
	var size int64
	for _, a := range u.Attachments {
		size += int64(len(a.Data))
	}
	if size > s.opts.MaxUpload {
		return 0, ErrTooLarge
	}
	senderID, err := senderOf(ctx, tx, accountID, u.From.Addr)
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
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO drafts (user_id, account_id, sender_id, to_text, cc_text, bcc_text, subject, body, rich, in_reply_to, refs, edited, created_at, updated_at,
			message_id, version, copied, copy_digest, notice)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, 1, 1, ?, ?) RETURNING id`,
		userID, accountID, orNull(senderID), u.Typed.To, u.Typed.Cc, u.Typed.Bcc, u.Subject, text, formatted, u.InReplyTo, strings.Join(u.References, " "),
		db.Timestamp(time.Now()), db.Timestamp(at), messageID, v.digest, notice).Scan(&id); err != nil {
		return 0, err
	}
	for _, a := range u.Attachments {
		if _, err := s.addUpload(ctx, tx, id, a); err != nil {
			return 0, err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO draft_copies (account_id, draft_id, message_id, digest, mailbox, uidvalidity, uid, adopted) VALUES (?, ?, ?, ?, ?, ?, ?, 1)`,
		accountID, id, messageID, v.digest, v.place.Mailbox, v.place.UIDValidity, v.place.UID)
	return id, err
}

// senderOf finds the address that a draft was written from, or 0 if the account
// does not have it. Then the user has to choose one.
func senderOf(ctx context.Context, tx *sql.Tx, accountID int64, address string) (int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, address FROM senders WHERE account_id = ? ORDER BY is_default DESC, id`, accountID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var similar int64
	for rows.Next() {
		var id int64
		var own string
		if err := rows.Scan(&id, &own); err != nil {
			return 0, err
		}
		if address == "" || strings.EqualFold(address, own) {
			return id, nil // without an address, it is the default one
		}
		if similar == 0 && mime.BelongsTo(address, own) {
			similar = id
		}
	}
	return similar, rows.Err()
}

// Continue returns the draft for a message in the Drafts folder. If it was
// written by another program, a draft is made of it, and load has to return the
// message. Nothing changes on the server until the user changes the draft.
func (s *Service) Continue(ctx context.Context, userID, accountID int64, place mailsync.DraftPlace, load func() ([]byte, error)) (d Draft, err error) {
	if id, err := s.draftAt(ctx, s.db, accountID, place); err != nil {
		return d, err
	} else if id != 0 {
		return s.Draft(ctx, userID, id)
	}
	raw, err := load()
	if err != nil {
		return d, err
	}
	created := false
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		id, err := s.draftAt(ctx, tx, accountID, place) // another window may have been faster
		if err != nil {
			return err
		}
		if id == 0 {
			u, err := mime.ReadDraft(raw)
			if err != nil {
				return err
			}
			var taken bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM drafts WHERE message_id = ? AND account_id = ?)`, u.MessageID, accountID).Scan(&taken); err != nil {
				return err
			}
			if taken {
				u.MessageID = ""
			}
			if id, err = s.adopt(ctx, tx, userID, accountID, foreign{place, raw, digest(raw)}, u.MessageID, NoNotice); err != nil {
				return err
			}
			created = true
		}
		d, err = getDraft(ctx, tx, userID, id)
		return err
	})
	if err == nil && created {
		s.draftsChanged(userID)
	}
	return d, err
}

// draftAt returns the draft that a message is a copy of, or 0.
func (s *Service) draftAt(ctx context.Context, q queryer, accountID int64, p mailsync.DraftPlace) (int64, error) {
	var id sql.NullInt64
	var waiting bool
	err := q.QueryRowContext(ctx, `SELECT draft_id, EXISTS (SELECT 1 FROM outbox WHERE draft_id = c.draft_id) FROM draft_copies AS c
		WHERE account_id = ? AND mailbox = ? AND uidvalidity = ? AND uid = ?`, accountID, p.Mailbox, p.UIDValidity, p.UID).Scan(&id, &waiting)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, nil
	case err != nil:
		return 0, err
	case waiting:
		return 0, ErrWaiting
	case !id.Valid: // sent or discarded, and about to be deleted
		return 0, ErrNotFound
	}
	return id.Int64, nil
}
