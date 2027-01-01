package mailsync

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/mail/cache"
)

// This file creates, renames, deletes and empties folders.

const (
	// folderPart is how many messages one request removes from a folder. The browser asks again
	// until none is left, so nobody waits for a request that takes minutes.
	folderPart = 500
	// maxFolderName is the longest name in characters. Many servers allow less.
	maxFolderName = 250
)

var (
	// ErrFolderName means that no server could have a folder with this name.
	ErrFolderName = errors.New("the name of the folder is not valid")
	// ErrFolderExists means that there is one with this name.
	ErrFolderExists = errors.New("there is a folder with this name")
	// ErrFolderPlace means that a folder cannot be there: inside of itself, or on a
	// server that has no folders in folders.
	ErrFolderPlace = errors.New("the folder cannot be there")
	// ErrNameHasRole means that Scrinium would take the folder for the trash, for example.
	ErrNameHasRole = errors.New("a folder with this name has a purpose")
	// ErrRoleInside means that a folder with a purpose is inside.
	ErrRoleInside = errors.New("a folder with a purpose is inside")
	// ErrNotToEmpty means that only the trash and the junk folder can be emptied.
	ErrNotToEmpty = errors.New("the folder cannot be emptied")
)

// CreateFolder creates a folder inside of another one, or at the top if parent is 0. If the
// name says what it is for, it gets that role, unless there is already one.
func (m *Manager) CreateFolder(ctx context.Context, userID, accountID, parent int64, name string) (id int64, role cache.Role, err error) {
	inside, err := m.parentOf(ctx, userID, accountID, parent)
	if err != nil {
		return 0, "", err
	}
	err = m.changeFolders(ctx, accountID, func(c *conn, folders []cache.Folder) error {
		names, err := placeFor(folders, inside, name, false)
		if err != nil {
			return err
		}
		for _, n := range names {
			role := roleByName(n, delimiterOf(folders))
			if role != "" && slices.ContainsFunc(folders, func(f cache.Folder) bool { return f.Role == role }) {
				return ErrNameHasRole
			}
		}
		created, err := firstAllowed(names, func(n string) error { return c.Create(n, nil).Wait() })
		if err != nil {
			return err
		}
		c.Subscribe(created).Wait() //nolint:errcheck // only matters to other programs
		name = created
		return nil
	})
	if err != nil {
		return 0, "", err
	}
	ids, err := m.cache.FolderIDs(ctx, accountID)
	if err != nil {
		return 0, "", err
	}
	if ids[name] == 0 {
		return 0, "", cache.ErrNoFolder // the server calls it something else
	}
	target, err := m.cache.Target(ctx, userID, ids[name])
	return target.ID, target.Role, err
}

// RenameFolder gives a folder another name, and moves it into another one, or to the top if
// parent is 0. With nil, it stays where it is. It keeps its id, and so do the folders inside.
func (m *Manager) RenameFolder(ctx context.Context, userID, mailboxID int64, parent *int64, name string) error {
	accountID, folder, err := m.cache.Folder(ctx, userID, mailboxID)
	if err != nil {
		return err
	}
	if folder.Role != "" && folder.Role != cache.Later { // that one is known by its id
		return ErrHasRole
	}
	inside := around(folder)
	if parent != nil {
		if inside, err = m.parentOf(ctx, userID, accountID, *parent); err != nil {
			return err
		}
	}
	if inside == folder.Name || (cache.Folder{Name: inside, Delimiter: folder.Delimiter}).Inside(folder.Name) {
		return ErrFolderPlace
	}
	return m.changeFolders(ctx, accountID, func(c *conn, folders []cache.Folder) error {
		i := slices.IndexFunc(folders, func(f cache.Folder) bool { return f.Name == folder.Name })
		if i < 0 {
			return cache.ErrNoFolder
		}
		folder.Delimiter = folders[i].Delimiter
		others := slices.DeleteFunc(slices.Clone(folders), func(f cache.Folder) bool { return f.Name == folder.Name })
		names, err := placeFor(others, inside, name, belowInbox(folder.Name, folder.Delimiter) != "")
		if err != nil {
			return err
		}
		if slices.Contains(names, folder.Name) {
			return nil // as it is
		}
		for _, n := range names {
			if roleByName(n, folder.Delimiter) != "" {
				return ErrNameHasRole
			}
		}
		renamed, err := firstAllowed(names, func(n string) error { return c.Rename(folder.Name, n, nil).Wait() })
		if err != nil {
			var refused *imap.Error
			if errors.As(err, &refused) {
				return err
			}
			// The connection broke, and nobody knows whether the server did it.
			if renamed = m.renamedTo(ctx, accountID, folder.Name, names); renamed == "" {
				return err
			}
		}
		if err := m.cache.Rename(ctx, accountID, folder, renamed); err != nil {
			return err
		}
		for _, f := range folders {
			if f.Name == folder.Name || f.Inside(folder.Name) {
				c.Unsubscribe(f.Name).Wait()                            //nolint:errcheck // only matters to other programs
				c.Subscribe(renamed + f.Name[len(folder.Name):]).Wait() //nolint:errcheck
			}
		}
		return nil
	})
}

// renamedTo asks over a new connection which of the names a folder has by now, or "" if it
// still has the old one.
func (m *Manager) renamedTo(ctx context.Context, accountID int64, old string, names []string) string {
	c, _, done, err := m.dial(ctx, accountID)
	if err != nil {
		return ""
	}
	defer done()
	folders, err := c.listFolders()
	has := func(name string) bool {
		return slices.ContainsFunc(folders, func(f cache.Folder) bool { return f.Name == name })
	}
	if err != nil || has(old) {
		return ""
	}
	if i := slices.IndexFunc(names, has); i >= 0 {
		return names[i]
	}
	return ""
}

// changeFolders runs change with a connection of its own and the folders on the server, while
// nothing else syncs the account. Otherwise, a sync that has just asked for the folders would
// take a new name for a new folder. Whatever comes of it, the cache then has what is there.
func (m *Manager) changeFolders(ctx context.Context, accountID int64, change func(c *conn, folders []cache.Folder) error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), openTimeout)
	defer cancel()
	var changed []int64
	var owner int64
	err := m.hold(accountID, func() error {
		c, userID, done, err := m.dial(ctx, accountID)
		if err != nil {
			return err
		}
		defer done()
		owner = userID
		folders, err := c.listFolders()
		if err != nil {
			return err
		}
		// What other programs have done comes first, because only that is news for the user.
		renamed, err := recognizeFolders(ctx, m.cache, accountID, c, folders)
		if err != nil {
			return err
		}
		_, before, err := m.cache.SyncFolders(ctx, accountID, folders)
		if err != nil {
			return err
		}
		result := change(c, folders)
		if folders, err = c.listFolders(); err == nil {
			changed, err = m.cache.FoldersDeleted(ctx, accountID, folders)
		}
		changed = slices.Concat(renamed, before, changed)
		if err != nil { // that does not undo the change, and the next sync asks again
			slog.Warn("cannot list the folders after a change", "account", accountID, "err", err)
		}
		return result
	})
	for _, id := range append(changed, 0) { // 0 for new names, which change no folder
		if owner != 0 {
			m.changed(owner, accountID, id)
		}
	}
	return err
}

// parentOf returns the name of the folder that something should be inside of, or "".
func (m *Manager) parentOf(ctx context.Context, userID, accountID, parent int64) (string, error) {
	if parent == 0 {
		return "", nil
	}
	target, err := m.cache.Target(ctx, userID, parent)
	if err == nil && target.AccountID != accountID {
		err = ErrOtherAccount
	}
	return target.Name, err
}

// around returns the name of what a folder is inside of, or "" at the top. The server may not
// list it: some have names that only lead to other folders.
func around(f cache.Folder) string {
	i := -1
	if f.Delimiter != "" {
		i = strings.LastIndex(f.Name, f.Delimiter)
	}
	if i < 0 || i+len(f.Delimiter) == len(belowInbox(f.Name, f.Delimiter)) {
		return ""
	}
	return f.Name[:i]
}

func delimiterOf(folders []cache.Folder) string {
	for _, f := range folders {
		if f.Delimiter != "" {
			return f.Delimiter
		}
	}
	return ""
}

// placeFor returns the full names that a folder can get, the first choice first. At the top,
// there are two, because some servers only allow folders below the inbox. Nobody sees the
// difference, so neither may exist.
func placeFor(folders []cache.Folder, inside, name string, preferInbox bool) ([]string, error) {
	name = strings.TrimSpace(name)
	delimiter := delimiterOf(folders)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxFolderName || strings.ContainsFunc(name, unicode.IsControl) ||
		delimiter != "" && strings.Contains(name, delimiter) {
		return nil, ErrFolderName
	}
	names := []string{name}
	switch {
	case inside != "" && delimiter == "":
		return nil, ErrFolderPlace
	case inside != "":
		names[0] = inside + delimiter + name
	case delimiter != "":
		names = append(names, "INBOX"+delimiter+name)
		if preferInbox {
			slices.Reverse(names)
		}
	}
	for _, f := range folders {
		if slices.ContainsFunc(names, func(n string) bool { return n == f.Name || strings.EqualFold(n, "INBOX") }) {
			return nil, ErrFolderExists
		}
	}
	return names, nil
}

// firstAllowed tries the names in turn until the server accepts one. If it accepts none, the
// reason for the first one says more.
func firstAllowed(names []string, try func(name string) error) (string, error) {
	var first error
	for _, name := range names {
		err := try(name)
		if err == nil {
			return name, nil
		}
		var refused *imap.Error
		if first = cmp.Or(first, err); !errors.As(err, &refused) {
			return "", err
		}
	}
	return "", first
}

// Contents is what the server has in a folder.
type Contents struct {
	// Messages are those in the folder, and in the folders inside.
	Messages int
	// Inside are the names of the folders inside, without that of the folder.
	Inside []string
	// UIDValidity and UIDNext say which messages were there, see EmptyFolder.
	UIDValidity, UIDNext uint32
	// KeepsMessages is set for Gmail, where a folder is a label: without it, the
	// messages stay in "All Mail".
	KeepsMessages bool
}

// FolderContents asks the server what is in a folder, because the cache may not have
// everything yet.
func (m *Manager) FolderContents(ctx context.Context, userID, mailboxID int64) (out Contents, err error) {
	accountID, folder, err := m.cache.Folder(ctx, userID, mailboxID)
	if err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	err = m.opener.account(accountID).do(ctx, cache.Location{}, func(client *imapclient.Client) error {
		c := &conn{Client: client}
		out = Contents{Inside: []string{}, KeepsMessages: isGmail(client)}
		tree, err := c.tree(folder.Name)
		if err != nil {
			return err
		}
		for _, f := range tree {
			status, err := count(client, f.Name)
			if err != nil {
				return err
			}
			out.Messages += int(*status.NumMessages)
			if f.Name == folder.Name {
				out.UIDValidity, out.UIDNext = status.UIDValidity, uint32(status.UIDNext)
			} else {
				out.Inside = append(out.Inside, f.Name[len(folder.Name)+len(f.Delimiter):])
			}
		}
		return nil
	})
	return out, err
}

func isGmail(c *imapclient.Client) bool { return c.Caps().Has("X-GM-EXT-1") }

// tree returns a folder on the server and those inside of it, the deepest first.
func (c *conn) tree(name string) ([]cache.Folder, error) {
	folders, err := c.listFolders()
	if err != nil {
		return nil, err
	}
	tree := slices.DeleteFunc(folders, func(f cache.Folder) bool { return f.Name != name && !f.Inside(name) })
	if !slices.ContainsFunc(tree, func(f cache.Folder) bool { return f.Name == name }) {
		return nil, cache.ErrNoFolder
	}
	slices.SortFunc(tree, func(a, b cache.Folder) int { return cmp.Compare(b.Name, a.Name) }) // "a/b" comes before "a"
	return tree, nil
}

func count(c *imapclient.Client, folder string) (*imap.StatusData, error) {
	status, err := c.Status(folder, &imap.StatusOptions{NumMessages: true, UIDNext: true, UIDValidity: true}).Wait()
	if err == nil && status.NumMessages == nil {
		err = errInvalidUIDs
	}
	return status, err
}

// EmptyFolder deletes messages in the trash or the junk folder for good, a part of them with
// each call. It returns how many are left. Only those below the UID before go, so what arrives
// after the user has agreed stays.
func (m *Manager) EmptyFolder(ctx context.Context, userID, mailboxID int64, validity, before uint32, allowExpunge bool) (left int, err error) {
	accountID, folder, err := m.cache.Folder(ctx, userID, mailboxID)
	if err != nil {
		return 0, err
	}
	if folder.Role != cache.Trash && folder.Role != cache.Junk {
		return 0, ErrNotToEmpty
	}
	if before <= 1 {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), openTimeout)
	defer cancel()
	server, err := m.opener.toChange(ctx, accountID)
	if err != nil {
		return 0, err
	}
	err = server.do(ctx, cache.Location{Mailbox: folder.Name, UIDValidity: validity}, func(c *imapclient.Client) error {
		if err := c.Noop().Wait(); err != nil { // does the connection still work?
			return err
		}
		all, err := searchUIDs(c, &imap.SearchCriteria{UID: []imap.UIDSet{{{Start: 1, Stop: imap.UID(before - 1)}}}})
		if err != nil {
			return err
		}
		all = slices.DeleteFunc(all, func(uid imap.UID) bool { return uint32(uid) >= before })
		if left = len(all); left == 0 {
			return nil
		}
		if !allowExpunge { // the later parts count as agreed to
			if err := othersDeleted(c, imap.UIDSetNum(all...)); err != nil {
				return err
			}
		}
		part := all[:min(len(all), folderPart)]
		if err := expunge(c, imap.UIDSetNum(part...)); err != nil {
			return finalError{err}
		}
		left -= len(part)
		return m.cache.Delete(ctx, mailboxID, plain(part))
	})
	m.changed(userID, accountID, mailboxID)
	if err != nil || left == 0 {
		m.Poke(accountID) // whatever the server did
	}
	return left, err
}

func plain(uids []imap.UID) []uint32 {
	out := make([]uint32, len(uids))
	for i, uid := range uids {
		out[i] = uint32(uid)
	}
	return out
}

// DeleteFolder deletes a folder with those inside. Their messages go to the trash first, a part
// of them with each call. It returns how many are left; with 0, the folder is gone. On Gmail,
// the messages stay where they are, because they are in "All Mail", too: moving them to the
// trash would take them out of there. onlyEmpty is for taking back a new folder.
func (m *Manager) DeleteFolder(ctx context.Context, userID, mailboxID int64, onlyEmpty bool) (left int, err error) {
	accountID, folder, err := m.cache.Folder(ctx, userID, mailboxID)
	if err != nil {
		return 0, err
	}
	if folder.Role != "" {
		return 0, ErrHasRole
	}
	left, err = m.clearFolder(ctx, userID, accountID, folder, onlyEmpty)
	if err != nil || left > 0 {
		return left, err
	}
	err = m.changeFolders(ctx, accountID, func(c *conn, _ []cache.Folder) error {
		tree, err := c.tree(folder.Name)
		if err != nil {
			return err
		}
		for _, f := range tree {
			if !isGmail(c.Client) { // something may have arrived
				status, err := count(c.Client, f.Name)
				if err != nil {
					return err
				}
				left += int(*status.NumMessages)
			}
		}
		if left > 0 {
			return nil
		}
		for _, f := range tree {
			if err := c.Client.Delete(f.Name).Wait(); err != nil {
				return err
			}
			c.Unsubscribe(f.Name).Wait() //nolint:errcheck // only matters to other programs
		}
		return nil
	})
	m.Poke(accountID)
	return left, err
}

// clearFolder moves a part of the messages in a folder and those inside to the trash. It
// returns how many are left.
func (m *Manager) clearFolder(ctx context.Context, userID, accountID int64, folder cache.Folder, onlyEmpty bool) (left int, err error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), openTimeout)
	defer cancel()
	server, err := m.opener.toChange(ctx, accountID)
	if err != nil {
		return 0, err
	}
	ids, err := m.cache.FolderIDs(ctx, accountID)
	if err != nil {
		return 0, err
	}
	type full struct {
		name     string
		validity uint32
	}
	var next full // the first one with messages
	err = server.do(ctx, cache.Location{}, func(client *imapclient.Client) error {
		tree, err := (&conn{Client: client}).tree(folder.Name)
		if err != nil {
			return err
		}
		left, next = 0, full{}
		for _, f := range tree {
			role := f.Role
			if role == "" && ids[f.Name] != 0 { // the archive may only be known here
				t, err := m.cache.Target(ctx, userID, ids[f.Name])
				if err != nil {
					return err
				}
				role = t.Role
			}
			if role != "" {
				return ErrRoleInside
			}
			status, err := count(client, f.Name)
			if err != nil {
				return err
			}
			if n := int(*status.NumMessages); n > 0 {
				left += n
				next = full{f.Name, status.UIDValidity}
			}
		}
		if isGmail(client) && !onlyEmpty {
			left = 0
		}
		return nil
	})
	if err != nil || left == 0 || onlyEmpty {
		return left, err
	}
	trash, err := m.roleTarget(ctx, accountID, cache.Trash, "Trash")
	if err != nil {
		return left, err
	}
	if server, err = m.opener.toChange(ctx, accountID); err != nil { // see roleTarget
		return left, err
	}
	err = server.do(ctx, cache.Location{Mailbox: next.name, UIDValidity: next.validity}, func(c *imapclient.Client) error {
		if err := c.Noop().Wait(); err != nil {
			return err
		}
		all, err := searchUIDs(c, &imap.SearchCriteria{})
		if err != nil || len(all) == 0 {
			return err
		}
		part, err := nextPart(c, all)
		if err != nil {
			return err
		}
		if _, _, err := transfer(c, imap.UIDSetNum(part...), trash.Name); err != nil {
			return finalError{err}
		}
		left -= len(part)
		return m.cache.Delete(ctx, ids[next.name], plain(part))
	})
	m.changed(userID, accountID, ids[next.name])
	if err != nil {
		m.Poke(accountID)
	}
	return max(left, 0), err
}

// nextPart picks messages to move. Without MOVE and UIDPLUS, the server then removes everything
// that is marked as deleted, so these have to be among them.
func nextPart(c *imapclient.Client, all []imap.UID) ([]imap.UID, error) {
	if caps := c.Caps(); caps.Has(imap.CapMove) || caps.Has(imap.CapUIDPlus) {
		return all[:min(len(all), folderPart)], nil
	}
	part, err := searchUIDs(c, &imap.SearchCriteria{Flag: []imap.Flag{imap.FlagDeleted}})
	if err != nil {
		return nil, err
	}
	marked := map[imap.UID]bool{}
	for _, uid := range part {
		marked[uid] = true
	}
	for _, uid := range all {
		if len(part) >= folderPart {
			break
		}
		if !marked[uid] {
			part = append(part, uid)
		}
	}
	return part, nil
}
