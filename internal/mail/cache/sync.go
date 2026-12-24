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
	ModSeq         uint64
	MessageID      string
	InReplyTo      string
	ThreadKey      string
	Subject        string
	From           Address
	To, Cc         []Address
	SentAt         time.Time // zero if there is no valid Date header
	ReceivedAt     time.Time
	Size           int64
	Flags          Flags
	HasAttachments bool
	// Invitation is where a calendar object with a method is, as IMAP counts
	// parts. It is not stored, only used for notifications.
	Invitation []int
}

// Flags are the IMAP flags of a message.
type Flags []string

func (f Flags) has(flag string) bool {
	return slices.ContainsFunc(f, func(s string) bool { return strings.EqualFold(s, flag) })
}

// Seen tells whether the message was read.
func (f Flags) Seen() bool { return f.has(`\Seen`) }

func (f Flags) String() string { return strings.Join(f, " ") }

// SyncFolders makes the cached folders match the server's. It returns all
// folders and the ids of those that appeared, disappeared or changed. The
// folder the user picked for archiving gets that role.
func (s *Store) SyncFolders(ctx context.Context, accountID int64, folders []Folder) (boxes []SyncBox, changed []int64, err error) {
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		var archive string
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(archive_folder, '') FROM accounts WHERE id = ?`, accountID).Scan(&archive); err != nil {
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

		old, err := syncBoxes(ctx, tx, accountID)
		if err != nil {
			return err
		}
		for _, b := range old {
			if !slices.ContainsFunc(folders, func(f Folder) bool { return f.Name == b.Name }) {
				if _, err := tx.ExecContext(ctx, `DELETE FROM mailboxes WHERE id = ?`, b.ID); err != nil {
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
			var id int64
			if err := tx.QueryRowContext(ctx, `
				INSERT INTO mailboxes (account_id, name, delimiter, role) VALUES (?, ?, ?, NULLIF(?, ''))
				ON CONFLICT (account_id, name) DO UPDATE SET delimiter = excluded.delimiter, role = excluded.role
				RETURNING id`, accountID, f.Name, f.Delimiter, f.Role).Scan(&id); err != nil {
				return err
			}
			changed = append(changed, id)
		}
		if boxes, err = syncBoxes(ctx, tx, accountID); err != nil {
			return err
		}
		return nil
	})
	return boxes, changed, err
}

func syncBoxes(ctx context.Context, tx *sql.Tx, accountID int64) ([]SyncBox, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, name, COALESCE(delimiter, ''), COALESCE(role, ''),
			COALESCE(uidvalidity, 0), COALESCE(uidnext, 0), COALESCE(highestmodseq, 0)
		FROM mailboxes WHERE account_id = ? ORDER BY id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SyncBox
	for rows.Next() {
		var b SyncBox
		if err := rows.Scan(&b.ID, &b.Name, &b.Delimiter, &b.Role, &b.UIDValidity, &b.UIDNext, &b.HighestModSeq); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Bookmark reads the current bookmark of a mailbox.
func (s *Store) Bookmark(ctx context.Context, mailboxID int64) (b Bookmark, err error) {
	err = s.db.QueryRowContext(ctx, `
		SELECT COALESCE(uidvalidity, 0), COALESCE(uidnext, 0), COALESCE(highestmodseq, 0)
		FROM mailboxes WHERE id = ?`, mailboxID).Scan(&b.UIDValidity, &b.UIDNext, &b.HighestModSeq)
	return b, err
}

// SetBookmark records that a mailbox is synced up to b.
func (s *Store) SetBookmark(ctx context.Context, mailboxID int64, b Bookmark) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE mailboxes SET uidvalidity = ?, uidnext = ?, highestmodseq = NULLIF(?, 0), last_synced_at = ?
		WHERE id = ?`, b.UIDValidity, b.UIDNext, int64(b.HighestModSeq), formatTime(time.Now()), mailboxID)
	return err
}

// StartValidity records what the UIDs of a mailbox belong to, if that is not known
// yet. It has to be there before the first message, because a UID alone does not
// say which message it is.
func (s *Store) StartValidity(ctx context.Context, mailboxID int64, validity uint32) error {
	_, err := s.db.ExecContext(ctx, `UPDATE mailboxes SET uidvalidity = ? WHERE id = ? AND uidvalidity IS NULL`, validity, mailboxID)
	return err
}

// LastSynced returns when any folder of an account was last synced, or "".
func (s *Store) LastSynced(ctx context.Context, accountID int64) (at string, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(last_synced_at), '') FROM mailboxes WHERE account_id = ?`, accountID).Scan(&at)
	return at, err
}

// Clear forgets all messages and the bookmark of a mailbox.
func (s *Store) Clear(ctx context.Context, mailboxID int64) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM messages WHERE mailbox_id = ?`, mailboxID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			`UPDATE mailboxes SET uidvalidity = NULL, uidnext = NULL, highestmodseq = NULL WHERE id = ?`, mailboxID)
		return err
	})
}

// Count returns the number of cached messages in a mailbox.
func (s *Store) Count(ctx context.Context, mailboxID int64) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM messages WHERE mailbox_id = ?`, mailboxID).Scan(&n)
	return n, err
}

// UIDs returns the UIDs of all cached messages in a mailbox.
func (s *Store) UIDs(ctx context.Context, mailboxID int64) (map[uint32]struct{}, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT uid FROM messages WHERE mailbox_id = ?`, mailboxID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	uids := map[uint32]struct{}{}
	for rows.Next() {
		var uid uint32
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		uids[uid] = struct{}{}
	}
	return uids, rows.Err()
}

// Save adds messages. For known ones only the flags are updated, the rest of
// a message never changes in IMAP. It reports whether anything changed.
func (s *Store) Save(ctx context.Context, mailboxID int64, messages []Envelope) (changed bool, err error) {
	if err := s.saveAddresses(ctx, mailboxID, messages); err != nil {
		return false, err
	}
	changed, err = s.each(ctx, len(messages), `
		INSERT INTO messages (mailbox_id, uid, modseq, message_id, in_reply_to, thread_key, subject, from_name, from_addr,
			to_json, cc_json, sent_at, received_at, size, flags, seen, flagged, has_attachments)
		VALUES (?, ?, NULLIF(?, 0), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?)
		ON CONFLICT (mailbox_id, uid) DO UPDATE SET
			modseq = excluded.modseq, flags = excluded.flags, seen = excluded.seen, flagged = excluded.flagged
		WHERE flags <> excluded.flags`,
		func(i int) []any {
			m := messages[i]
			var sent string
			if !m.SentAt.IsZero() {
				sent = formatTime(m.SentAt)
			}
			return []any{mailboxID, m.UID, int64(m.ModSeq), m.MessageID, m.InReplyTo, m.ThreadKey, m.Subject, m.From.Name, m.From.Addr,
				addressJSON(m.To), addressJSON(m.Cc), sent, formatTime(m.ReceivedAt), m.Size,
				m.Flags.String(), m.Flags.has(`\Seen`), m.Flags.has(`\Flagged`), m.HasAttachments}
		})
	if err != nil || !changed {
		return changed, err
	}
	return changed, s.joinNew(ctx, mailboxID)
}

// FlagUpdate is the current flags of a message.
type FlagUpdate struct {
	UID    uint32
	ModSeq uint64
	Flags  Flags
}

// UpdateFlags changes the flags of cached messages and ignores others. It
// reports whether anything changed.
func (s *Store) UpdateFlags(ctx context.Context, mailboxID int64, updates []FlagUpdate) (changed bool, err error) {
	return s.each(ctx, len(updates), `
		UPDATE messages SET modseq = NULLIF(?, 0), flags = ?, seen = ?, flagged = ?
		WHERE mailbox_id = ? AND uid = ? AND flags <> ?`,
		func(i int) []any {
			u := updates[i]
			flags := u.Flags.String()
			return []any{int64(u.ModSeq), flags, u.Flags.has(`\Seen`), u.Flags.has(`\Flagged`), mailboxID, u.UID, flags}
		})
}

// saveAddresses remembers who appears in messages, to suggest them as
// recipients. Senders of junk mail are of no interest, and in drafts addresses
// may be half typed.
func (s *Store) saveAddresses(ctx context.Context, mailboxID int64, messages []Envelope) error {
	type seen struct {
		Address
		at       string
		receiver bool
	}
	var all []seen
	for _, m := range messages {
		at := formatTime(m.ReceivedAt)
		all = append(all, seen{m.From, at, false})
		for _, a := range slices.Concat(m.To, m.Cc) {
			all = append(all, seen{a, at, true})
		}
	}
	all = slices.DeleteFunc(all, func(a seen) bool { return !strings.Contains(a.Addr, "@") })
	_, err := s.each(ctx, len(all), `
		INSERT INTO addresses (account_id, addr, name, written, last_at)
		SELECT account_id, ?, ?, ? AND COALESCE(role, '') = 'sent', ? FROM mailboxes
		WHERE id = ? AND COALESCE(role, '') NOT IN ('junk', 'drafts')
		ON CONFLICT (account_id, addr) DO UPDATE SET
			name = iif(name = '' OR (excluded.name <> '' AND excluded.last_at > last_at), excluded.name, name),
			written = MAX(written, excluded.written), last_at = MAX(last_at, excluded.last_at)
		WHERE excluded.last_at > last_at OR excluded.written > written OR name = ''`,
		func(i int) []any { return []any{all[i].Addr, all[i].Name, all[i].receiver, all[i].at, mailboxID} })
	return err
}

// each runs one statement n times in a transaction and reports whether any
// row changed.
func (s *Store) each(ctx context.Context, n int, query string, args func(i int) []any) (changed bool, err error) {
	if n == 0 {
		return false, nil
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, query)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for i := range n {
			row, err := db.Changed(stmt.ExecContext(ctx, args(i)...))
			if err != nil {
				return err
			}
			changed = changed || row
		}
		return nil
	})
	return changed, err
}

// Delete removes messages that are gone from the server.
func (s *Store) Delete(ctx context.Context, mailboxID int64, uids []uint32) error {
	list, err := json.Marshal(uids)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`DELETE FROM messages WHERE mailbox_id = ? AND uid IN (SELECT value FROM json_each(?))`, mailboxID, string(list))
	return err
}

// Forget does the same for a folder by its name, if it is still the one that the
// UIDs belong to. It returns the id of the folder, or 0.
func (s *Store) Forget(ctx context.Context, accountID int64, folder string, uidValidity uint32, uids []uint32) (mailboxID int64, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT id FROM mailboxes WHERE account_id = ? AND name = ? AND uidvalidity = ?`,
		accountID, folder, uidValidity).Scan(&mailboxID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return mailboxID, s.Delete(ctx, mailboxID, uids)
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func addressJSON(list []Address) string {
	if list == nil {
		list = []Address{}
	}
	b, _ := json.Marshal(list) // cannot fail for strings
	return string(b)
}
