package mailsync

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/mail/cache"
)

// This file has what package later needs of the mail servers. It decides when something
// happens, and this package does it.

// laterName is the folder for what is put away. Whoever has one with this name already wants that
// one. It can be renamed afterwards.
const laterName = "Later"

// laterFolder returns the folder for what is put away, and creates it if necessary. After that,
// the connection of the opener is another one.
func (m *Manager) laterFolder(ctx context.Context, accountID int64) (cache.Target, error) {
	target, err := m.cache.RoleTarget(ctx, accountID, cache.Later)
	if !errors.Is(err, cache.ErrNoFolder) {
		return target, err
	}
	if err := m.changeFolders(ctx, accountID, func(c *conn, folders []cache.Folder) error {
		var name string
		for _, f := range folders {
			if f.Role == "" && strings.EqualFold(f.Name[len(belowInbox(f.Name, f.Delimiter)):], laterName) {
				name = f.Name
			}
		}
		if name == "" {
			var err error
			if name, err = c.createFolder(laterName, folders); err != nil {
				return err
			}
		}
		return m.cache.SetLater(ctx, accountID, name)
	}); err != nil {
		return target, err
	}
	return m.cache.RoleTarget(ctx, accountID, cache.Later)
}

// Unclear tells whether a server may have done what it was asked to, although there was an error.
func Unclear(err error) bool {
	var final finalError
	var refused *imap.Error
	return errors.As(err, &final) && !errors.As(err, &refused) || errors.Is(err, context.DeadlineExceeded)
}

// Has asks the server whether a message is in the folder with a role. Without such a folder, it
// is not.
func (m *Manager) Has(ctx context.Context, accountID int64, role cache.Role, messageID string) (bool, error) {
	target, err := m.cache.RoleTarget(ctx, accountID, role)
	if errors.Is(err, cache.ErrNoFolder) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return m.HasIn(ctx, target, messageID)
}

// HasIn asks the same about any folder.
func (m *Manager) HasIn(ctx context.Context, folder cache.Target, messageID string) (found bool, err error) {
	if messageID == "" {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	conn := m.opener.account(folder.AccountID)
	err = conn.do(ctx, cache.Location{}, func(c *imapclient.Client) error {
		uids, err := searchIn(conn, folder.Name, messageID)
		found = len(uids) > 0
		return err
	})
	return found, err
}

// searchIn looks for a message in another folder than the one that is open. The next request opens
// its folder again.
func searchIn(conn *openConn, folder, messageID string) ([]imap.UID, error) {
	conn.selected = ""
	if _, err := conn.client.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return nil, err
	}
	return searchMessageID(conn.client, messageID)
}

// markUnread makes those unread that should be, before they move.
func (a *action) markUnread(c *imapclient.Client, messages []cache.Location) error {
	var set imap.UIDSet
	for i, l := range messages {
		if slices.Contains(a.Unread, l.ID) && l.Seen() {
			set.AddNum(imap.UID(l.UID))
			messages[i] = l.Unseen()
		}
	}
	if len(set) == 0 {
		return nil
	}
	return c.Store(set, &imap.StoreFlags{Op: imap.StoreFlagsDel, Silent: true, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close()
}

// withoutCopies takes care of a server without MOVE where putting away or returning has broken off
// between the two steps: what is at home already is only removed here. It is left out of the messages that
// are returned. The next sync finds it.
func (a *action) withoutCopies(ctx context.Context, conn *openConn, messages []cache.Location, uids imap.UIDSet) ([]cache.Location, imap.UIDSet, error) {
	c := conn.client
	if c.Caps().Has(imap.CapMove) {
		return messages, uids, nil
	}
	var there, rest []cache.Location
	var copied, left imap.UIDSet
	for _, l := range messages {
		found := []imap.UID{}
		var err error
		if l.MessageID != "" {
			if found, err = searchIn(conn, a.target.Name, l.MessageID); err != nil {
				return nil, nil, err
			}
		}
		if len(found) > 0 {
			there = append(there, l)
			copied.AddNum(imap.UID(l.UID))
		} else {
			rest = append(rest, l)
			left.AddNum(imap.UID(l.UID))
		}
	}
	from := a.messages[0]
	if _, err := c.Select(from.Mailbox, nil).Wait(); err != nil {
		return nil, nil, err
	}
	conn.selected = from.Mailbox
	if len(there) > 0 {
		if err := expunge(c, copied); err != nil {
			return nil, nil, finalError{err}
		}
		if err := a.forget(ctx, there); err != nil {
			return nil, nil, err
		}
		for _, l := range there {
			a.results[l.ID] = Result{ID: l.ID}
		}
		a.manager.Poke(from.AccountID)
	}
	return rest, left, nil
}
