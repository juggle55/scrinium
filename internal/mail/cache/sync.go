package cache

// This file is for the sync engine. Its functions do not check whom a mailbox
// belongs to, unlike those for the API in cache.go.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/mail/cache/queries"
)

// Folder is a folder found on the server.
type Folder struct {
	Name      string
	Delimiter string
	Role      Role
}

// Bookmark is how far a mailbox is synced. Zero values mean "never".
type Bookmark struct {
	UIDValidity   uint32
	UIDNext       uint32
	HighestModSeq uint64
}

// SyncBox is a cached folder with its bookmark.
type SyncBox struct {
	ID int64
	Folder
	Bookmark
}

// Envelope is what the cache keeps of a message.
type Envelope struct {
	UID            uint32
	MessageID      string
	InReplyTo      string
	ThreadKey      string
	Subject        string
	From           Address
	To, Cc         []Address
	ReceivedAt     time.Time
	Size           int64
	Flags          Flags
	HasAttachments bool
	// Automatic means that a program has written it, such as a holiday reply.
	Automatic bool
	// Invitation is where a calendar object with a method is, as IMAP counts
	// parts. It is not stored, only used for notifications.
	Invitation []int
}

// Flags are the IMAP flags of a message.
type Flags []string

func (f Flags) has(flag string) bool {
	return slices.ContainsFunc(f, func(s string) bool { return strings.EqualFold(s, flag) })
}

// Keywords are those that can be tags: not the flags of IMAP, and not what mail programs keep for themselves. They are in
// small letters, because IMAP makes no difference. Migration 0050 has the same rules.
func (f Flags) Keywords() []string {
	var out []string
	for _, s := range f {
		if s = strings.ToLower(s); CanBeTag(s) {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

var (
	standardLabels = []string{"$label1", "$label2", "$label3", "$label4", "$label5"}
	programs       = []string{"junk", "nonjunk", "notjunk", "forwarded", "redirected"}
)

// CanBeTag reports whether a keyword in small letters is not one that mail programs use for something else. Those with
// a dollar are reserved, but the five standard tags of Thunderbird and others are among them.
func CanBeTag(keyword string) bool {
	if keyword == "" || keyword[0] == '\\' || slices.Contains(programs, keyword) {
		return false
	}
	return keyword[0] != '$' || slices.Contains(standardLabels, keyword)
}

func (f Flags) keywords() string { return strings.Join(f.Keywords(), " ") }

// Seen tells whether the message was read.
func (f Flags) Seen() bool { return f.has(`\Seen`) }

func (f Flags) String() string { return strings.Join(f, " ") }

// SyncFolders makes the cached folders match the server's. It returns all
// folders and the ids of those that appeared, disappeared or changed. The
// folder the user picked for archiving gets that role, and so does the one for later.
//
// Shares of folders that are gone end. Their owner learns of it, unless it was they who have
// deleted the folder here, see FoldersDeleted.
func (s *Store) SyncFolders(ctx context.Context, accountID int64, folders []Folder) (boxes []SyncBox, changed []int64, err error) {
	return s.syncFolders(ctx, accountID, folders, true)
}

// FoldersDeleted is SyncFolders after the user has changed the folders here.
func (s *Store) FoldersDeleted(ctx context.Context, accountID int64, folders []Folder) (changed []int64, err error) {
	_, changed, err = s.syncFolders(ctx, accountID, folders, false)
	return changed, err
}

func (s *Store) syncFolders(ctx context.Context, accountID int64, folders []Folder, elsewhere bool) (boxes []SyncBox, changed []int64, err error) {
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		archive, err := q.ArchiveFolder(ctx, accountID)
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(folders, func(f Folder) bool { return f.Name == archive }); i >= 0 && folders[i].Role == "" {
			for j := range folders {
				if folders[j].Role == Archive {
					folders[j].Role = Ordinary
				}
			}
			folders[i].Role = Archive
		}

		later, err := q.LaterFolder(ctx, accountID)
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(folders, func(f Folder) bool { return f.Name == later }); i >= 0 && folders[i].Role == "" {
			folders[i].Role = Later
		}

		old, err := syncBoxes(ctx, q, accountID)
		if err != nil {
			return err
		}
		for _, b := range old {
			if !slices.ContainsFunc(folders, func(f Folder) bool { return f.Name == b.Name }) {
				if elsewhere {
					if err := recordEnded(ctx, q, b.ID); err != nil {
						return err
					}
				}
				if err := q.DeleteMailbox(ctx, b.ID); err != nil {
					return err
				}
				changed = append(changed, b.ID)
			}
		}
		for _, f := range folders {
			i := slices.IndexFunc(old, func(b SyncBox) bool { return b.Name == f.Name })
			if i >= 0 && old[i].Folder == f {
				continue
			}
			id, err := q.PutMailbox(ctx, queries.PutMailboxParams{AccountID: accountID, Name: f.Name, Delimiter: text(f.Delimiter), Role: orNull(string(f.Role))})
			if err != nil {
				return err
			}
			changed = append(changed, id)
		}
		if boxes, err = syncBoxes(ctx, q, accountID); err != nil {
			return err
		}
		return nil
	})
	return boxes, changed, err
}

func syncBoxes(ctx context.Context, q *queries.Queries, accountID int64) (out []SyncBox, err error) {
	rows, err := q.SyncBoxes(ctx, accountID)
	for _, b := range rows {
		out = append(out, SyncBox{
			ID: b.ID, Folder: Folder{Name: b.Name, Delimiter: b.Delimiter, Role: Role(b.Role)}, Bookmark: bookmark(b.UIDValidity, b.UIDNext, b.HighestModSeq),
		})
	}
	return out, err
}

func bookmark(uidValidity, uidNext, highestModSeq int64) Bookmark {
	return Bookmark{UIDValidity: uint32(uidValidity), UIDNext: uint32(uidNext), HighestModSeq: uint64(highestModSeq)}
}

// Bookmark reads the current bookmark of a mailbox.
func (s *Store) Bookmark(ctx context.Context, mailboxID int64) (Bookmark, error) {
	b, err := s.q.Bookmark(ctx, mailboxID)
	return bookmark(b.UIDValidity, b.UIDNext, b.HighestModSeq), err
}

// SetBookmark records that a mailbox is synced up to b.
func (s *Store) SetBookmark(ctx context.Context, mailboxID int64, b Bookmark) error {
	return s.q.SetBookmark(ctx, queries.SetBookmarkParams{
		UIDValidity: number(b.UIDValidity), UIDNext: number(b.UIDNext), HighestModSeq: modSeqOrNull(b.HighestModSeq),
		LastSyncedAt: db.At(time.Now()).Some(), ID: mailboxID,
	})
}

// StartValidity records what the UIDs of a mailbox belong to, if that is not known
// yet. It has to be there before the first message, because a UID alone does not
// say which message it is.
func (s *Store) StartValidity(ctx context.Context, mailboxID int64, validity uint32) error {
	return s.q.StartValidity(ctx, queries.StartValidityParams{UIDValidity: number(validity), ID: mailboxID})
}

// LastSynced returns when any folder of an account was last synced, or "".
func (s *Store) LastSynced(ctx context.Context, accountID int64) (string, error) {
	at, err := s.q.LastSynced(ctx, accountID)
	return db.OrNone(at).Seconds(), err
}

// Evidence is a message that a folder is known by.
type Evidence struct {
	UID       uint32
	MessageID string
}

// Evidence returns some messages of a folder that have a Message-ID, at most 2 * each: the newest and the oldest.
func (s *Store) Evidence(ctx context.Context, mailboxID int64, each int) (out []Evidence, err error) {
	rows, err := s.q.Evidence(ctx, queries.EvidenceParams{MailboxID: mailboxID, Each: int64(each)})
	for _, r := range rows {
		out = append(out, Evidence(r))
	}
	return out, err
}

// BeginAgain forgets all messages and the bookmark of a mailbox, whose UIDs mean something else now, as validity says. If it still is the
// same folder, what was read in it here is kept until its messages are loaded again, see Loaded. Otherwise its
// shares end, because nobody has shared the new one.
func (s *Store) BeginAgain(ctx context.Context, mailboxID int64, validity uint32, same bool) error {
	s.left.clear(mailboxID)
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if same {
			if err := q.KeepSeen(ctx, mailboxID); err != nil {
				return err
			}
		} else {
			if err := recordEnded(ctx, q, mailboxID); err != nil {
				return err
			}
			if err := q.EndSharesOfMailbox(ctx, sql.NullInt64{Int64: mailboxID, Valid: true}); err != nil {
				return err
			}
			if err := q.ForgetSeen(ctx, mailboxID); err != nil {
				return err
			}
		}
		if err := q.ClearMailbox(ctx, mailboxID); err != nil {
			return err
		}
		if err := q.ClearBookmark(ctx, mailboxID); err != nil {
			return err
		}
		// At once, so that it is noticed if the folder is replaced again before it was loaded.
		return q.StartValidity(ctx, queries.StartValidityParams{UIDValidity: number(validity), ID: mailboxID})
	})
}

func recordEnded(ctx context.Context, q *queries.Queries, mailboxID int64) error {
	return q.RecordEndedShares(ctx, queries.RecordEndedSharesParams{At: db.At(time.Now()), MailboxID: mailboxID})
}

// Loaded says that all messages of a mailbox are here. What was read of it and has not come back is forgotten.
func (s *Store) Loaded(ctx context.Context, mailboxID int64) error {
	return s.q.ForgetSeen(ctx, mailboxID)
}

// Boxes returns the cached folders of an account.
func (s *Store) Boxes(ctx context.Context, accountID int64) ([]SyncBox, error) {
	return syncBoxes(ctx, s.q, accountID)
}

// Count returns the number of cached messages in a mailbox.
func (s *Store) Count(ctx context.Context, mailboxID int64) (int, error) {
	n, err := s.q.CountMessages(ctx, mailboxID)
	return int(n), err
}

// UIDs returns the UIDs of all cached messages in a mailbox.
func (s *Store) UIDs(ctx context.Context, mailboxID int64) (map[uint32]struct{}, error) {
	list, err := s.q.UIDs(ctx, mailboxID)
	if err != nil {
		return nil, err
	}
	uids := make(map[uint32]struct{}, len(list))
	for _, uid := range list {
		uids[uid] = struct{}{}
	}
	return uids, nil
}

// Save adds messages. For known ones only the flags are updated, the rest of
// a message never changes in IMAP. It reports whether anything changed.
func (s *Store) Save(ctx context.Context, mailboxID int64, messages []Envelope) (changed bool, err error) {
	if err := s.saveAddresses(ctx, mailboxID, messages); err != nil {
		return false, err
	}
	if len(messages) == 0 {
		return false, nil
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := queries.New(db.Prepare(tx))
		last, err := q.LastMessage(ctx)
		if err != nil {
			return err
		}
		for _, m := range messages {
			if s.left.has(mailboxID, m.UID) {
				continue // it was moved away since the folder was asked
			}
			rows, err := q.SaveMessage(ctx, queries.SaveMessageParams{
				MailboxID: mailboxID, UID: m.UID,
				MessageID: orNull(m.MessageID), InReplyTo: orNull(m.InReplyTo), ThreadKey: orNull(m.ThreadKey),
				Subject: text(m.Subject), FromName: text(m.From.Name), FromAddr: text(m.From.Addr),
				ToJSON: text(addressJSON(m.To)), CcJSON: text(addressJSON(m.Cc)),
				ReceivedAt: inList(m.ReceivedAt), Size: number(m.Size),
				Flags: m.Flags.String(), Seen: m.Flags.has(`\Seen`), Flagged: m.Flags.has(`\Flagged`), HasAttachments: m.HasAttachments, Automatic: m.Automatic, Keywords: m.Flags.keywords(),
			})
			if err != nil {
				return err
			}
			changed = changed || rows > 0
		}
		return q.IndexAfter(ctx, last)
	})
	if err != nil || !changed {
		return false, err
	}
	if err := s.q.SeenAgain(ctx, mailboxID); err != nil {
		return changed, err
	}
	return changed, s.joinNew(ctx, mailboxID)
}

// FlagUpdate is the current flags of a message.
type FlagUpdate struct {
	UID   uint32
	Flags Flags
}

// UpdateFlags changes the flags of cached messages and ignores others. It
// reports whether anything changed.
func (s *Store) UpdateFlags(ctx context.Context, mailboxID int64, updates []FlagUpdate) (changed bool, err error) {
	return s.each(ctx, len(updates), func(q *queries.Queries, i int) (int64, error) {
		u := updates[i]
		return q.UpdateFlags(ctx, queries.UpdateFlagsParams{
			Flags: u.Flags.String(), Seen: u.Flags.has(`\Seen`), Flagged: u.Flags.has(`\Flagged`), Keywords: u.Flags.keywords(),
			MailboxID: mailboxID, UID: u.UID,
		})
	})
}

// saveAddresses remembers who appears in messages, to suggest them as
// recipients. Senders of junk mail are of no interest, and in drafts addresses
// may be half typed.
func (s *Store) saveAddresses(ctx context.Context, mailboxID int64, messages []Envelope) error {
	type seen struct {
		Address
		at       db.Time
		receiver bool
	}
	var all []seen
	for _, m := range messages {
		at := inList(m.ReceivedAt)
		all = append(all, seen{m.From, at, false})
		for _, a := range slices.Concat(m.To, m.Cc) {
			all = append(all, seen{a, at, true})
		}
	}
	all = slices.DeleteFunc(all, func(a seen) bool { return !strings.Contains(a.Addr, "@") })
	_, err := s.each(ctx, len(all), func(q *queries.Queries, i int) (int64, error) {
		a := all[i]
		return q.SaveAddress(ctx, queries.SaveAddressParams{Addr: a.Addr, Name: a.Name, Receiver: a.receiver, At: int64(a.at), MailboxID: mailboxID})
	})
	return err
}

// each runs one statement n times in a transaction and reports whether any
// row changed.
func (s *Store) each(ctx context.Context, n int, run func(q *queries.Queries, i int) (rows int64, err error)) (changed bool, err error) {
	if n == 0 {
		return false, nil
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := queries.New(db.Prepare(tx))
		for i := range n {
			rows, err := run(q, i)
			if err != nil {
				return err
			}
			changed = changed || rows > 0
		}
		return nil
	})
	return changed, err
}

// Delete removes messages that are gone from the server.
func (s *Store) Delete(ctx context.Context, mailboxID int64, uids []uint32) error {
	return s.q.DeleteMessages(ctx, queries.DeleteMessagesParams{MailboxID: mailboxID, UIDs: jsonList(uids)})
}

// Forget does the same for a folder by its name, if it is still the one that the
// UIDs belong to. It returns the id of the folder, or 0.
func (s *Store) Forget(ctx context.Context, accountID int64, folder string, uidValidity uint32, uids []uint32) (mailboxID int64, err error) {
	mailboxID, err = s.q.MailboxWithValidity(ctx, queries.MailboxWithValidityParams{AccountID: accountID, Name: folder, UIDValidity: number(uidValidity)})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return mailboxID, s.Delete(ctx, mailboxID, uids)
}

// inList is a time that messages are sorted by. It has no fractions of a second, as in IMAP: cursors have none either, and
// would skip messages.
func inList(t time.Time) db.Time { return db.At(t.Truncate(time.Second)) }

func addressJSON(list []Address) string {
	if list == nil {
		list = []Address{}
	}
	b, _ := json.Marshal(list) // cannot fail for strings
	return string(b)
}
