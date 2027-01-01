package cache

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/juggle55/scrinium/internal/db"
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
func (s *Store) View(ctx context.Context, userID, accountID int64, v View, grouped bool, part Part) (Page, error) {
	folders, err := s.viewFolders(ctx, userID, accountID, v)
	if err != nil {
		return Page{}, err
	}
	for _, cursor := range []string{part.Before, part.Until} {
		if cursor == "" {
			continue
		}
		if _, _, err := parseCursor(cursor); err != nil { // also if there is no folder
			return Page{}, err
		}
	}
	var p Page
	if v == Starred {
		p, err = s.page(ctx, listed, part, `SELECT `+messageColumns+`, b.account_id
			FROM `+starred, s.readerOr(userID), jsonList(folders))
	} else {
		p, err = s.merged(ctx, userID, folders, grouped, part)
	}
	if err == nil && grouped {
		err = s.describe(ctx, userID, &p, v != Starred)
	}
	if err == nil && v == Starred {
		p.Places, err = s.places(ctx, listed, part.Places, starred, jsonList(folders))
	} else if err == nil {
		p.Places, err = s.placesIn(ctx, folders, grouped, part.Places)
	}
	return p, err
}

// merged lists the newest messages of several folders. A single query would sort all
// of them.
func (s *Store) merged(ctx context.Context, userID int64, folders []int64, grouped bool, part Part) (Page, error) {
	limit := part.Limit
	part.Limit++
	all := []Message{}
	for _, id := range folders {
		p, err := s.folder(ctx, userID, id, grouped, part)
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

// What lists across folders are made of, without the columns.
const (
	starred = `messages AS m INDEXED BY messages_starred CROSS JOIN mailboxes AS b ON b.id = m.mailbox_id
		WHERE m.flagged = 1 AND +m.mailbox_id IN (SELECT value FROM json_each(?))`
	tagged = `messages AS m INDEXED BY messages_tagged CROSS JOIN mailboxes AS b ON b.id = m.mailbox_id
		WHERE m.keywords <> '' AND ` + hasKeyword + ` AND +m.mailbox_id IN (SELECT value FROM json_each(?))`
)

// placesIn finds the places in the list of some folders together.
func (s *Store) placesIn(ctx context.Context, folders []int64, grouped bool, every int) (*Places, error) {
	from := `json_each(?) AS f CROSS JOIN messages AS m ON m.mailbox_id = f.value WHERE 1`
	if grouped {
		from += newestOnly
	}
	return s.places(ctx, listed, every, from, jsonList(folders))
}

// places counts the rows of a list, and marks one after every so many. It reads only indexes: 100,000 messages take a tenth
// of a second. As the query of a page, it is put together here.
func (s *Store) places(ctx context.Context, by order, every int, from string, args ...any) (*Places, error) {
	if every <= 0 {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT at, id, n, total FROM (
			SELECT m.`+string(by)+` AS at, m.id AS id, count(*) OVER () AS total,
				row_number() OVER (ORDER BY m.`+string(by)+` DESC, m.id DESC) AS n
			FROM `+from+`)
		WHERE n % ? = 0 OR n = total ORDER BY n`, append(args, every)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	p := &Places{Every: every, Marks: []Mark{}}
	for rows.Next() {
		var at db.Time
		var id int64
		var n int
		if err := rows.Scan(&at, &id, &n, &p.Total); err != nil {
			return nil, err
		}
		if n < p.Total { // there is nothing below the last one
			p.Marks = append(p.Marks, Mark{cursorAt(at.Seconds(), id), at.Seconds()})
		}
	}
	return p, rows.Err()
}

// Tagged lists the messages with a keyword in all enabled accounts of a user, but not those in junk and trash. As the
// starred ones, they come from many folders, so each is an entry of its own.
func (s *Store) Tagged(ctx context.Context, userID int64, keyword string, grouped bool, part Part) (Page, error) {
	folders, err := s.viewFolders(ctx, userID, 0, Starred)
	if err != nil {
		return Page{}, err
	}
	p, err := s.page(ctx, received, part, `SELECT `+messageColumns+`, b.account_id
		FROM `+tagged, s.readerOr(userID), keyword, jsonList(folders))
	if err == nil && grouped {
		err = s.describe(ctx, userID, &p, false)
	}
	if err == nil {
		p.Places, err = s.places(ctx, received, part.Places, tagged, keyword, jsonList(folders))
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
