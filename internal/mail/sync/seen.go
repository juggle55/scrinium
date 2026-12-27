package mailsync

import (
	"context"
	"slices"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/mail/cache"
)

// This file marks all messages of a folder as read, and takes that back.

const (
	// SeenPart is how many messages one request marks. The browser asks again until none is left.
	SeenPart = 2000
	// seenCommand is how many of them one command names, so that its line does not get too long.
	seenCommand = 1000
)

// Limit says which messages of a folder are meant: those below UIDNext, so what arrives later
// is not. The zero value means all that are there now.
type Limit struct{ UIDValidity, UIDNext uint32 }

// Marked is a part of the messages that were marked as read.
type Marked struct {
	Limit
	// UIDs are those that the user had not read before. They go back to take it back.
	UIDs []uint32
	Left int
}

// MarkFolder marks messages of a folder as read, a part of them with each call. The server is asked
// which are unread, because the cache may not have everything yet. actorID is who does it, who
// need not be the owner.
func (m *Manager) MarkFolder(ctx context.Context, owner, actorID, mailboxID int64, limit Limit) (out Marked, err error) {
	accountID, folder, err := m.cache.Folder(ctx, owner, mailboxID)
	if err != nil {
		return out, err
	}
	out.Limit = limit
	var part []imap.UID
	found := false // a second try goes on with the same part: some of it may be read already
	err = m.changeFlags(ctx, accountID, func(server *openConn) error {
		if out.UIDNext == 0 {
			if err := server.do(ctx, cache.Location{}, func(c *imapclient.Client) error {
				status, err := count(c, folder.Name)
				if err == nil {
					out.Limit = Limit{status.UIDValidity, uint32(status.UIDNext)}
				}
				return err
			}); err != nil {
				return err
			}
		}
		if out.UIDNext <= 1 {
			return nil
		}
		return server.do(ctx, cache.Location{Mailbox: folder.Name, UIDValidity: out.UIDValidity}, func(c *imapclient.Client) error {
			if !found {
				if err := c.Noop().Wait(); err != nil { // does the connection still work?
					return err
				}
				all, err := searchUIDs(c, &imap.SearchCriteria{
					UID: []imap.UIDSet{{{Start: 1, Stop: imap.UID(out.UIDNext - 1)}}}, NotFlag: []imap.Flag{imap.FlagSeen},
				})
				if err != nil {
					return err
				}
				all = slices.DeleteFunc(all, func(uid imap.UID) bool { return uint32(uid) >= out.UIDNext })
				part = all[:min(len(all), SeenPart)]
				out.Left, found = len(all)-len(part), true
			}
			return m.storeSeen(ctx, c, mailboxID, part, true)
		})
	})
	if err != nil {
		return Marked{}, err
	}
	if len(part) > 0 {
		m.changed(owner, accountID, mailboxID)
	}
	// Those from when the folder could only be read were read already, for this user.
	here, err := m.cache.SeenHere(ctx, actorID, mailboxID)
	if err != nil {
		return Marked{}, err
	}
	out.UIDs = slices.DeleteFunc(plain(part), func(uid uint32) bool { return here[uid] })
	return out, nil
}

// UnmarkFolder marks messages as unread again.
func (m *Manager) UnmarkFolder(ctx context.Context, owner, mailboxID int64, validity uint32, uids []uint32) error {
	accountID, folder, err := m.cache.Folder(ctx, owner, mailboxID)
	if err != nil || len(uids) == 0 {
		return err
	}
	err = m.changeFlags(ctx, accountID, func(server *openConn) error {
		return server.do(ctx, cache.Location{Mailbox: folder.Name, UIDValidity: validity}, func(c *imapclient.Client) error {
			list := make([]imap.UID, len(uids))
			for i, uid := range uids {
				list[i] = imap.UID(uid)
			}
			return m.storeSeen(ctx, c, mailboxID, list, false)
		})
	})
	if err == nil {
		m.changed(owner, accountID, mailboxID)
	}
	return err
}

// changeFlags runs f with a connection, and again if the account changed meanwhile. f has to do no
// harm twice.
func (m *Manager) changeFlags(ctx context.Context, accountID int64, f func(*openConn) error) error {
	for try := 1; ; try++ {
		server, err := m.opener.toChange(ctx, accountID)
		if err != nil {
			return err
		}
		if err := f(server); !server.dropped(ctx, err, try) {
			return err
		}
	}
}

// storeSeen changes messages of the open folder on the server, and then in the cache.
func (m *Manager) storeSeen(ctx context.Context, c *imapclient.Client, mailboxID int64, uids []imap.UID, seen bool) error {
	op := imap.StoreFlagsAdd
	if !seen {
		op = imap.StoreFlagsDel
	}
	for some := range slices.Chunk(uids, seenCommand) {
		set := imap.UIDSetNum(some...)
		if err := c.Store(set, &imap.StoreFlags{Op: op, Silent: true, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close(); err != nil {
			return err
		}
		// What the server says now, which may include changes made elsewhere.
		fetched, err := c.Fetch(set, &imap.FetchOptions{UID: true, Flags: true}).Collect()
		if err != nil {
			return err
		}
		var updates []cache.FlagUpdate
		for _, f := range fetched {
			if f.UID != 0 {
				updates = append(updates, cache.FlagUpdate{UID: uint32(f.UID), Flags: toFlags(f.Flags)})
			}
		}
		if _, err := m.cache.UpdateFlags(ctx, mailboxID, updates); err != nil {
			return err
		}
	}
	return nil
}

// MarkFolderHere is MarkFolder for who may only read a folder. The server hears nothing of it, and so
// it is about the messages that are in the cache.
func (m *Manager) MarkFolderHere(ctx context.Context, owner, userID, mailboxID int64, limit Limit) (out Marked, err error) {
	accountID, _, err := m.cache.Folder(ctx, owner, mailboxID)
	if err != nil {
		return out, err
	}
	out.Limit = limit
	if out.UIDNext == 0 {
		if out.UIDValidity, out.UIDNext, err = m.cache.Reach(ctx, mailboxID); err != nil {
			return out, err
		}
	}
	out.UIDs, out.Left, err = m.cache.MarkFolderHere(ctx, userID, mailboxID, out.UIDValidity, out.UIDNext, SeenPart)
	if err == nil && len(out.UIDs) > 0 {
		m.changed(userID, accountID, mailboxID)
	}
	return out, err
}

// UnmarkFolderHere takes that back.
func (m *Manager) UnmarkFolderHere(ctx context.Context, owner, userID, mailboxID int64, validity uint32, uids []uint32) error {
	accountID, _, err := m.cache.Folder(ctx, owner, mailboxID)
	if err != nil {
		return err
	}
	if err := m.cache.UnmarkFolderHere(ctx, userID, mailboxID, validity, uids); err != nil {
		return err
	}
	m.changed(userID, accountID, mailboxID)
	return nil
}
