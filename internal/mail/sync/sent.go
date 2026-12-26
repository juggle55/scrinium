package mailsync

import (
	"context"
	"slices"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
)

// SaveSent stores a message in the Sent folder, which is created if there is
// none. A message that is already there is not stored again: the last attempt
// may have failed after the server got it. The connection is not shared with
// anything, because uploading can take long.
func (m *Manager) SaveSent(ctx context.Context, accountID int64, raw []byte, messageID string) error {
	c, _, done, err := m.dial(ctx, accountID)
	if err != nil {
		return err
	}
	defer done()
	name, err := c.roleFolder(cache.Sent, "Sent")
	if err != nil {
		return err
	}
	if _, err := c.Select(name, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return err
	}
	found, err := searchMessageID(c.Client, messageID)
	if err != nil {
		return err
	}
	if err := writable(ctx, m.accounts, accountID); err != nil {
		return err // changed a moment ago
	}
	if len(found) == 0 {
		cmd := c.Append(name, int64(len(raw)), &imap.AppendOptions{Flags: []imap.Flag{imap.FlagSeen}})
		if _, err := cmd.Write(raw); err != nil {
			return err
		}
		if err := cmd.Close(); err != nil {
			return err
		}
		if _, err := cmd.Wait(); err != nil {
			return err
		}
	}
	c.Logout() //nolint:errcheck // the message is stored
	m.Poke(accountID)
	return nil
}

// dial opens a connection that is not shared with anything, to store something. done
// closes it. A read-only account gets none: the error is accounts.ErrReadOnly. If the
// account becomes read-only later, that does not end the connection, so ask writable
// again before each change.
func (m *Manager) dial(ctx context.Context, accountID int64) (c *conn, userID int64, done func(), err error) {
	account, err := m.accounts.ForSync(ctx, accountID)
	if account.ReadOnly {
		err = accounts.ErrReadOnly
	}
	if err != nil {
		return nil, 0, nil, err
	}
	dialCtx, cancelDial := context.WithTimeout(ctx, connectTimeout)
	defer cancelDial()
	client, err := connect.IMAP(dialCtx, account.IMAP, nil)
	if err != nil {
		return nil, 0, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, attemptTimeout)
	stop := context.AfterFunc(ctx, func() { client.Close() })
	return &conn{Client: client}, account.UserID, func() {
		stop()
		cancel()
		client.Close()
	}, nil
}

// roleFolder returns the folder with a role. If there is none, it creates one.
func (c *conn) roleFolder(role cache.Role, name string) (string, error) {
	folders, err := c.listFolders()
	if err != nil {
		return "", err
	}
	if i := slices.IndexFunc(folders, func(f cache.Folder) bool { return f.Role == role }); i >= 0 {
		return folders[i].Name, nil
	}
	return c.createFolder(name, folders)
}

// createFolder creates a folder at the top, or below the inbox if the server only allows that.
func (c *conn) createFolder(name string, folders []cache.Folder) (string, error) {
	if err := c.Create(name, nil).Wait(); err != nil {
		// Some servers only allow folders below the inbox.
		i := slices.IndexFunc(folders, func(f cache.Folder) bool { return f.Role == cache.Inbox && f.Delimiter != "" })
		if i < 0 {
			return "", err
		}
		name = "INBOX" + folders[i].Delimiter + name
		if c.Create(name, nil).Wait() != nil {
			return "", err // the first one says more
		}
	}
	c.Subscribe(name).Wait() //nolint:errcheck // only matters to other programs
	return name, nil
}
