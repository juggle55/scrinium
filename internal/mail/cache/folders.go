package cache

import (
	"context"
	"database/sql"
	"strings"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/mail/cache/queries"
)

// Inside tells whether a folder is inside of another one, at any depth.
func (f Folder) Inside(parent string) bool {
	return f.Delimiter != "" && strings.HasPrefix(f.Name, parent+f.Delimiter)
}

// Folder returns a folder of a user, as it was at the last sync.
func (s *Store) Folder(ctx context.Context, userID, mailboxID int64) (accountID int64, f Folder, err error) {
	t, err := s.Target(ctx, userID, mailboxID)
	if err != nil {
		return 0, f, err
	}
	boxes, err := syncBoxes(ctx, s.q, t.AccountID)
	for _, b := range boxes {
		if b.ID == mailboxID {
			return t.AccountID, b.Folder, err
		}
	}
	if err == nil {
		err = ErrNoFolder
	}
	return 0, f, err
}

// FolderIDs returns the ids of the folders of an account by their names.
func (s *Store) FolderIDs(ctx context.Context, accountID int64) (map[string]int64, error) {
	boxes, err := syncBoxes(ctx, s.q, accountID)
	ids := map[string]int64{}
	for _, b := range boxes {
		ids[b.Name] = b.ID
	}
	return ids, err
}

// Rename records that a folder has another name on the server, and those inside of it, too.
// They keep their ids, and with them their messages and shares. What is known by the name of
// its folder follows: the archive that the user has chosen, the folder for later, and the copies of drafts.
func (s *Store) Rename(ctx context.Context, accountID int64, folder Folder, name string) error {
	prefix := folder.Name + "\n" // no name has that
	if folder.Delimiter != "" {
		prefix = folder.Name + folder.Delimiter
	}
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		boxes, err := syncBoxes(ctx, q, accountID)
		if err != nil {
			return err
		}
		// The server says that nothing else has the new names. What the cache still has under
		// them is gone.
		renamed := map[string]bool{}
		for _, b := range boxes {
			if b.Name == folder.Name || strings.HasPrefix(b.Name, prefix) {
				renamed[name+b.Name[len(folder.Name):]] = true
			}
		}
		for _, b := range boxes {
			if renamed[b.Name] && b.Name != folder.Name && !strings.HasPrefix(b.Name, prefix) {
				if err := q.DeleteMailbox(ctx, b.ID); err != nil {
					return err
				}
			}
		}
		if err := q.RenameMailboxes(ctx, queries.RenameMailboxesParams{NewName: name, OldName: folder.Name, AccountID: accountID, Prefix: prefix}); err != nil {
			return err
		}
		if err := q.RenameArchiveFolder(ctx, queries.RenameArchiveFolderParams{NewName: name, OldName: folder.Name, AccountID: accountID, Prefix: prefix}); err != nil {
			return err
		}
		if err := q.RenameLaterFolder(ctx, queries.RenameLaterFolderParams{NewName: name, OldName: folder.Name, AccountID: accountID, Prefix: prefix}); err != nil {
			return err
		}
		return q.RenameDraftCopies(ctx, queries.RenameDraftCopiesParams{NewName: name, OldName: folder.Name, AccountID: accountID, Prefix: prefix})
	})
}
