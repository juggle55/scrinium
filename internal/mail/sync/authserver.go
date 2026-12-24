package mailsync

import (
	"context"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/mime"
)

const (
	authSample     = 50 // the newest messages
	authMinimum    = 5  // of them must have the name,
	authDomains    = 3  // from this many domains
	authServerTime = 30 * time.Second
)

// AuthServer is how the mail server of an account signs its checks of senders.
type AuthServer struct {
	// Server is the name, see mime.AuthResults. It is empty if there is none, or
	// if it is not clear.
	Server   string `json:"server"`
	Messages int    `json:"messages"` // that were looked at
	Named    int    `json:"named"`    // with this name on top
}

var authHeaders = &imap.FetchItemBodySection{
	Specifier: imap.PartSpecifierHeader, HeaderFields: []string{"Authentication-Results", "From"}, Peek: true,
}

// FindAuthServer looks at the newest messages in the inbox. The server's name is
// on top of nearly all of them, whoever has sent them. A single sender cannot
// forge that. unnamed also accepts a server without a name.
func (m *Manager) FindAuthServer(ctx context.Context, accountID int64, unnamed bool) (AuthServer, error) {
	inbox, uids, err := m.cache.Newest(ctx, accountID, cache.Inbox, authSample)
	if err != nil || len(uids) == 0 {
		return AuthServer{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, authServerTime)
	defer cancel()
	var heads [][]byte
	err = m.opener.account(accountID).do(ctx, inbox, func(c *imapclient.Client) error {
		var set imap.UIDSet
		for _, uid := range uids {
			set.AddNum(imap.UID(uid))
		}
		list, err := c.Fetch(set, &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{authHeaders}}).Collect()
		heads = nil
		for _, msg := range list {
			heads = append(heads, msg.FindBodySection(authHeaders))
		}
		return err
	})
	if err != nil {
		return AuthServer{}, err
	}
	return judgeAuthServer(heads, unnamed), nil
}

func judgeAuthServer(heads [][]byte, unnamed bool) AuthServer {
	count, domains, signed := map[string]int{}, map[string]map[string]bool{}, 0
	for _, head := range heads {
		msg := mime.Parse(head)
		server, ok := msg.AuthServer()
		if !ok {
			continue
		}
		signed++
		count[server]++
		if domains[server] == nil {
			domains[server] = map[string]bool{}
		}
		if len(msg.From) == 1 {
			domains[server][strings.ToLower(msg.From[0].Addr[strings.LastIndexByte(msg.From[0].Addr, '@')+1:])] = true
		}
	}
	out := AuthServer{Messages: len(heads)}
	for server, n := range count {
		if n < authMinimum || len(domains[server]) < authDomains || n*10 < signed*9 || n*2 < len(heads) || (server == mime.UnnamedServer && !unnamed) {
			continue
		}
		out.Server, out.Named = server, n
	}
	return out
}
