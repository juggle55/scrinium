package cache

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/juggle55/scrinium/internal/mail/cache/queries"
)

// View is a list of messages across all accounts: those in the folders with a role,
// or the starred ones of all folders.
type View string

const (
	AllInboxes View = "inbox"
	Starred    View = "starred" // not those in the trash and junk
	AllSent    View = "sent"
	AllDrafts  View = "drafts"
	AllArchive View = "archive"
	AllJunk    View = "junk"
	AllTrash   View = "trash"
)

// views are all of them, in the order of the menu.
var views = []View{AllInboxes, Starred, AllSent, AllDrafts, AllArchive, AllJunk, AllTrash}

// ErrNoView means that there is no such view.
var ErrNoView = errors.New("no such view")

// has reports whether a view shows what is in a folder with this role.
func (v View) has(role Role) bool {
	if v == Starred {
		return role != Junk && role != Trash
	}
	return role == Role(v)
}

// ViewSummary is a view as shown in the menu.
type ViewSummary struct {
	View   View `json:"view"`
	Unread int  `json:"unread"`
	// Accounts are those that have something to show there.
	Accounts []ViewAccount `json:"accounts"`
	// Shared are the inboxes of others that the user wants among their own.
	Shared []ViewFolder `json:"shared,omitempty"`
}

// ViewFolder is one folder in a view.
type ViewFolder struct {
	MailboxID int64 `json:"mailboxId"`
	Unread    int   `json:"unread"`
}

// ViewAccount is the part that an account has in a view.
type ViewAccount struct {
	AccountID int64 `json:"accountId"`
	Unread    int   `json:"unread"`
}

// Views counts what is unread in each view, in the enabled accounts of a user. Views
// without any folder are left out.
func (s *Store) Views(ctx context.Context, userID int64) ([]ViewSummary, error) {
	folders, err := s.q.UnreadByRole(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.UnreadStarred(ctx, userID)
	if err != nil {
		return nil, err
	}
	starred := map[int64]int{}
	for _, r := range rows {
		starred[r.AccountID] = int(r.Unread)
	}
	inboxes, err := s.q.SharedInboxes(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := []ViewSummary{}
	for _, v := range views {
		sum := ViewSummary{View: v}
		for _, f := range folders { // by account
			if !v.has(Role(f.Role)) {
				continue
			}
			if v == Starred {
				if n := len(sum.Accounts); n == 0 || sum.Accounts[n-1].AccountID != f.AccountID {
					sum.Accounts = append(sum.Accounts, ViewAccount{f.AccountID, starred[f.AccountID]})
				}
				continue
			}
			sum.Accounts = append(sum.Accounts, ViewAccount{f.AccountID, int(f.Unread)})
		}
		for _, a := range sum.Accounts {
			sum.Unread += a.Unread
		}
		if v == AllInboxes {
			for _, b := range inboxes {
				sum.Shared = append(sum.Shared, ViewFolder{b.ID, int(b.Unread)})
				sum.Unread += int(b.Unread)
			}
		}
		if len(sum.Accounts)+len(sum.Shared) > 0 {
			out = append(out, sum)
		}
	}
	return out, nil
}

// viewFolders returns the folders that a view shows: those of all enabled accounts, or
// of one account if its id is not 0. Among all inboxes, there are also those of others that
// the user wants there.
func (s *Store) viewFolders(ctx context.Context, userID, accountID int64, v View) ([]int64, error) {
	if !slices.Contains(views, v) {
		return nil, ErrNoView
	}
	rows, err := s.q.ViewFolders(ctx, queries.ViewFoldersParams{UserID: userID, AccountID: accountID})
	var ids []int64
	for _, b := range rows {
		if v.has(Role(b.Role)) {
			ids = append(ids, b.ID)
		}
	}
	if err == nil && v == AllInboxes && accountID == 0 {
		var shared []queries.SharedInboxesRow
		shared, err = s.q.SharedInboxes(ctx, userID)
		for _, b := range shared {
			ids = append(ids, b.ID)
		}
	}
	return ids, err
}

// View lists the messages of all enabled accounts of a user in one view, or their
// conversations, newest first. With an account, it lists only what is there.
//
// The starred messages come from many folders, so as in a search, each is an entry of
// its own, and the browser groups them.
func (s *Store) View(ctx context.Context, userID, accountID int64, v View, grouped bool, before string, limit int) (Page, error) {
	folders, err := s.viewFolders(ctx, userID, accountID, v)
	if err != nil {
		return Page{}, err
	}
	if before != "" {
		if _, _, err := parseCursor(before); err != nil { // also if there is no folder
			return Page{}, err
		}
	}
	var p Page
	if v == Starred {
		p, err = s.page(ctx, listed, before, limit, `SELECT `+messageColumns+`, b.account_id
			FROM messages AS m INDEXED BY messages_starred CROSS JOIN mailboxes AS b ON b.id = m.mailbox_id
			WHERE m.flagged = 1 AND +m.mailbox_id IN (SELECT value FROM json_each(?))`, s.readerOr(userID), jsonList(folders))
	} else {
		p, err = s.merged(ctx, userID, folders, grouped, before, limit)
	}
	if err == nil && grouped {
		err = s.describe(ctx, userID, &p, v != Starred)
	}
	return p, err
}

// merged lists the newest messages of several folders. A single query would sort all
// of them.
func (s *Store) merged(ctx context.Context, userID int64, folders []int64, grouped bool, before string, limit int) (Page, error) {
	all := []Message{}
	for _, id := range folders {
		p, err := s.folder(ctx, userID, id, grouped, before, limit+1)
		if err != nil {
			return Page{}, err
		}
		all = append(all, p.Messages...)
	}
	slices.SortFunc(all, func(a, b Message) int {
		return cmp.Or(cmp.Compare(listed.of(b), listed.of(a)), cmp.Compare(b.ID, a.ID))
	})
	return cut(all, listed, limit), nil
}

// Tagged lists the messages with a keyword in all enabled accounts of a user, but not those in junk and trash. As the
// starred ones, they come from many folders, so each is an entry of its own.
func (s *Store) Tagged(ctx context.Context, userID int64, keyword string, grouped bool, before string, limit int) (Page, error) {
	folders, err := s.viewFolders(ctx, userID, 0, Starred)
	if err != nil {
		return Page{}, err
	}
	p, err := s.page(ctx, received, before, limit, `SELECT `+messageColumns+`, b.account_id
		FROM messages AS m INDEXED BY messages_tagged CROSS JOIN mailboxes AS b ON b.id = m.mailbox_id
		WHERE m.keywords <> '' AND `+hasKeyword+` AND +m.mailbox_id IN (SELECT value FROM json_each(?))`, s.readerOr(userID), keyword, jsonList(folders))
	if err == nil && grouped {
		err = s.describe(ctx, userID, &p, false)
	}
	return p, err
}

// UnreadByKeyword counts what is unread in the lists of Tagged.
func (s *Store) UnreadByKeyword(ctx context.Context, userID int64) (map[string]int, error) {
	rows, err := s.q.UnreadTagged(ctx, userID)
	counts, seen := map[string]int{}, map[string]bool{}
	for _, r := range rows {
		for _, k := range strings.Fields(r.Keywords) {
			// Gmail has every message in "All Mail", too.
			if r.MessageID != "" && seen[k+" "+r.MessageID] {
				continue
			}
			seen[k+" "+r.MessageID] = true
			counts[k]++
		}
	}
	return counts, err
}

// KeywordsInUse returns all that the messages of a user have.
func (s *Store) KeywordsInUse(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.q.KeywordsInUse(ctx, userID)
	var all []string
	for _, r := range rows {
		all = append(all, strings.Fields(r)...)
	}
	slices.Sort(all)
	return slices.Compact(all), err
}

// TaggedWith returns the ids of all messages of a user with a keyword, also of those in the trash.
func (s *Store) TaggedWith(ctx context.Context, userID int64, keyword string) ([]int64, error) {
	return s.q.TaggedWith(ctx, queries.TaggedWithParams{UserID: userID, Keyword: keyword})
}
