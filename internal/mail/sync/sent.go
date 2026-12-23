package mailsync

import (
	"context"
	"slices"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
)

// SaveSent stores a message in the Sent folder, which is created if there is
// none. A message that is already there is not stored again: the last attempt
// may have failed after the server got it. The connection is not shared with
// anything, because uploading can take long.
func (m *Manager) SaveSent(ctx context.Context, accountID int64, raw []byte, messageID string) error {
	account, err := m.accounts.ForSync(ctx, accountID)
	if err != nil {
		return err
	}
	dialCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	client, err := connect.IMAP(dialCtx, account.IMAP, nil)
	if err != nil {
		return err
	}
	defer client.Close()
	ctx, cancel = context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	defer context.AfterFunc(ctx, func() { client.Close() })()

	c := &conn{Client: client}
	name, err := c.roleFolder(roleSent, "Sent")
	if err != nil {
		return err
	}
	if _, err := c.Select(name, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return err
	}
	found, err := c.UIDSearch(&imap.SearchCriteria{
		Header: []imap.SearchCriteriaHeaderField{{Key: "Message-Id", Value: messageID}},
	}, nil).Wait()
	if err != nil {
		return err
	}
	if len(found.AllUIDs()) == 0 {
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

// roleFolder returns the folder with a role. If there is none, it creates one.
func (c *conn) roleFolder(role, name string) (string, error) {
	folders, err := c.listFolders()
	if err != nil {
		return "", err
	}
	if i := slices.IndexFunc(folders, func(f cache.Folder) bool { return f.Role == role }); i >= 0 {
		return folders[i].Name, nil
	}
	if err = c.Create(name, nil).Wait(); err != nil {
		// Some servers only allow folders below the inbox.
		i := slices.IndexFunc(folders, func(f cache.Folder) bool { return f.Role == roleInbox && f.Delimiter != "" })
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
