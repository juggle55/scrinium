package mailsync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/mail/cache"
)

// ErrDraftRefused means that the server does not want to store a draft.
var ErrDraftRefused = errors.New("the server does not accept the draft")

// DraftPlace is where a message is on the server. It never means another one:
// if the folder is made anew, UIDValidity changes.
type DraftPlace struct {
	Mailbox     string
	UIDValidity uint32
	UID         uint32
}

// DraftFolder is the folder for drafts of an account, over a connection of its
// own, because uploading can take long.
type DraftFolder struct {
	m         *Manager
	ctx       context.Context
	accountID int64
	userID    int64
	conn      *conn
	done      func()
	folders   []cache.Folder
	open      string // the selected folder
	validity  uint32
	next      uint32
	changed   bool
}

// OpenDrafts connects to an account. Close has to be called.
func (m *Manager) OpenDrafts(ctx context.Context, accountID int64) (*DraftFolder, error) {
	c, userID, done, err := m.dial(ctx, accountID)
	if err != nil {
		return nil, err
	}
	f := &DraftFolder{m: m, ctx: ctx, accountID: accountID, userID: userID, conn: c, done: done}
	if f.folders, err = c.listFolders(); err != nil {
		done()
		return nil, err
	}
	return f, nil
}

// Close ends the connection, and lets the sync look at what has changed.
func (f *DraftFolder) Close() {
	f.done()
	if f.changed {
		f.m.Poke(f.accountID)
	}
}

func (f *DraftFolder) role(role cache.Role) string {
	i := slices.IndexFunc(f.folders, func(x cache.Folder) bool { return x.Role == role })
	if i < 0 {
		return ""
	}
	return f.folders[i].Name
}

// enter opens a folder. ok is false if there is none with this name.
func (f *DraftFolder) enter(name string) (ok bool, err error) {
	if f.open == name {
		return true, nil
	}
	f.open = ""
	sel, err := f.conn.Select(name, nil).Wait()
	if missing, err := skippable(err); missing || err != nil {
		return false, err
	}
	f.open, f.validity, f.next = name, sel.UIDValidity, uint32(sel.UIDNext)
	return true, nil
}

// present returns which of the messages in a folder are still there. Those that
// are marked as deleted only wait for being removed. It fetches instead of
// searching: with some servers, a search does not find what was just stored.
func (f *DraftFolder) present(mailbox string, validity uint32, uids imap.UIDSet) (found, marked imap.UIDSet, err error) {
	if ok, err := f.enter(mailbox); !ok || err != nil || f.validity != validity {
		return nil, nil, err
	}
	list, err := f.conn.Fetch(uids, &imap.FetchOptions{UID: true, Flags: true}).Collect()
	if err != nil {
		return nil, nil, err
	}
	for _, m := range list {
		if !uids.Contains(m.UID) {
			continue
		}
		if slices.Contains(m.Flags, imap.FlagDeleted) {
			marked.AddNum(m.UID)
		} else {
			found.AddNum(m.UID)
		}
	}
	return found, marked, nil
}

// Has reports whether a message is still there.
func (f *DraftFolder) Has(p DraftPlace) (bool, error) {
	found, _, err := f.present(p.Mailbox, p.UIDValidity, imap.UIDSetNum(imap.UID(p.UID)))
	return found.Contains(imap.UID(p.UID)), err
}

// Find returns the drafts with a Message-ID.
func (f *DraftFolder) Find(messageID string) ([]DraftPlace, error) {
	name := f.role(cache.Drafts)
	if name == "" {
		return nil, nil
	}
	if ok, err := f.enter(name); !ok || err != nil {
		return nil, err
	}
	uids, err := searchMessageID(f.conn.Client, messageID)
	if err != nil || len(uids) == 0 {
		return nil, err
	}
	list, err := f.conn.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{UID: true, Flags: true, Envelope: true}).Collect()
	if err != nil {
		return nil, err
	}
	var out []DraftPlace
	for _, m := range list {
		// Servers also find parts of an id.
		if m.UID != 0 && m.Envelope != nil && m.Envelope.MessageID == messageID && !slices.Contains(m.Flags, imap.FlagDeleted) {
			out = append(out, DraftPlace{name, f.validity, uint32(m.UID)})
		}
	}
	return out, nil
}

// Load returns a message, or ErrGone.
func (f *DraftFolder) Load(p DraftPlace) ([]byte, error) {
	ok, err := f.enter(p.Mailbox)
	if err != nil {
		return nil, err
	}
	if !ok || f.validity != p.UIDValidity {
		return nil, ErrGone
	}
	return fetchMessage(f.conn.Client, imap.UID(p.UID))
}

// Store adds a draft to the folder, which is created if there is none. The UID
// is 0 if the server has it, but does not tell where.
func (f *DraftFolder) Store(raw []byte, messageID string, date time.Time) (DraftPlace, error) {
	if err := writable(f.ctx, f.m.accounts, f.accountID); err != nil {
		return DraftPlace{}, err
	}
	name, err := f.conn.roleFolder(cache.Drafts, "Drafts")
	if err != nil {
		return DraftPlace{}, refusedDraft(err)
	}
	if f.role(cache.Drafts) == "" {
		f.folders = append(f.folders, cache.Folder{Name: name, Role: cache.Drafts})
	}
	f.open = "" // for the current UIDNEXT
	if ok, err := f.enter(name); err != nil {
		return DraftPlace{}, err
	} else if !ok {
		return DraftPlace{}, ErrDraftRefused
	}
	next := f.next

	f.changed = true
	cmd := f.conn.Append(name, int64(len(raw)), &imap.AppendOptions{Flags: []imap.Flag{imap.FlagDraft, imap.FlagSeen}})
	if _, err := cmd.Write(raw); err != nil {
		return DraftPlace{}, refusedDraft(err)
	}
	if err := cmd.Close(); err != nil {
		return DraftPlace{}, refusedDraft(err)
	}
	data, err := cmd.Wait()
	if err != nil {
		return DraftPlace{}, refusedDraft(err)
	}
	if data.UID != 0 {
		return DraftPlace{name, data.UIDValidity, uint32(data.UID)}, nil
	}

	// Without UIDPLUS, it is one of those that came since. Some servers change the
	// Message-ID, but hardly the date as well.
	f.open = ""
	if ok, err := f.enter(name); !ok || err != nil {
		return DraftPlace{}, err
	}
	list, err := f.conn.Fetch(imap.UIDSet{{Start: imap.UID(max(next, 1)), Stop: 0}}, &imap.FetchOptions{UID: true, Envelope: true}).Collect()
	if err != nil {
		return DraftPlace{}, err
	}
	place := DraftPlace{Mailbox: name, UIDValidity: f.validity}
	for _, m := range list {
		if m.Envelope == nil || uint32(m.UID) < next {
			continue
		}
		if m.Envelope.MessageID == messageID || m.Envelope.Date.Equal(date.Truncate(time.Second)) {
			place.UID = max(place.UID, uint32(m.UID))
		}
	}
	return place, nil
}

// refusedDraft tells a refusal from a lost connection.
func refusedDraft(err error) error {
	var refused *imap.Error
	if errors.As(err, &refused) && refused.Type != imap.StatusResponseTypeBye {
		return fmt.Errorf("%w: %w", ErrDraftRefused, err)
	}
	return err
}

// Remove deletes messages for good, and nothing else. Without UIDPLUS, that is
// not possible while others in the folder are marked as deleted. Then these are
// only marked as well, and the error is ErrOthersDeleted. Those that are gone
// already do not matter.
func (f *DraftFolder) Remove(places []DraftPlace) error {
	if err := writable(f.ctx, f.m.accounts, f.accountID); err != nil {
		return err
	}
	type folder struct {
		name     string
		validity uint32
	}
	groups := map[folder][]uint32{}
	for _, p := range places {
		key := folder{p.Mailbox, p.UIDValidity}
		groups[key] = append(groups[key], p.UID)
	}
	var left error
	for in, uids := range groups {
		var all imap.UIDSet
		for _, uid := range uids {
			all.AddNum(imap.UID(uid))
		}
		found, marked, err := f.present(in.name, in.validity, all)
		if err != nil {
			return err
		}
		found.AddSet(marked)
		if len(found) > 0 {
			f.changed = true
			err := f.remove(found)
			var others *ErrOthersDeleted
			if errors.As(err, &others) {
				left = err
				continue
			} else if err != nil {
				return err
			}
		}
		// Before anyone looks for drafts that nobody knows.
		id, err := f.m.cache.Forget(f.ctx, f.accountID, in.name, in.validity, uids)
		if err != nil {
			return err
		}
		if id != 0 {
			f.m.changed(f.userID, f.accountID, id)
		}
	}
	return left
}

func (f *DraftFolder) remove(uids imap.UIDSet) error {
	c := f.conn.Client
	// In Gmail, a message without a folder stays in "All Mail". Only the trash
	// takes it away from there, too.
	if trash := f.role(cache.Trash); trash != "" && trash != f.open && c.Caps().Has("X-GM-EXT-1") && c.Caps().Has(imap.CapMove) {
		_, err := c.Move(uids, trash).Wait()
		return err
	}
	if err := othersDeleted(c, uids); err != nil {
		var others *ErrOthersDeleted
		if errors.As(err, &others) {
			store := &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}
			if err := c.Store(uids, store, nil).Close(); err != nil {
				return err
			}
		}
		return err
	}
	return expunge(c, uids)
}
