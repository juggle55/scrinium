package cache

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/mail/cache/queries"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/search"
)

// Scope limits a search.
type Scope struct {
	// MailboxID is the folder to search, or 0 for all folders of the enabled
	// accounts, except trash and junk.
	MailboxID int64
	// View limits the search to what a view across accounts shows, and AccountID to
	// one account in it. See Store.View.
	View      View
	AccountID int64
	// Keep lists messages that are included even if they do not match: those
	// the user has just opened, and those whose text matches.
	Keep []int64
}

// Search finds messages of a user, newest first.
func (s *Store) Search(ctx context.Context, userID int64, q search.Query, scope Scope, before string, limit int) (Page, error) {
	q, err := s.withTags(ctx, userID, q)
	if err != nil {
		return Page{}, err
	}
	var folders []int64
	if scope.View != "" {
		if folders, err = s.viewFolders(ctx, userID, scope.AccountID, scope.View); err != nil {
			return Page{}, err
		}
		if scope.View == Starred {
			q = append(slices.Clone(q), search.Condition{Kind: search.Flagged})
		}
	} else {
		boxes, err := s.searchFolders(ctx, userID, q, scope.MailboxID)
		if err != nil {
			return Page{}, err
		}
		for _, b := range boxes {
			folders = append(folders, b.ID)
		}
	}
	if len(q) == 0 || len(folders) == 0 {
		return Page{Messages: []Message{}}, nil
	}

	var where []string
	var args []any
	var match []string
	for _, c := range q {
		if c.IsText() && search.Indexed(c.Text) && !c.Not {
			match = append(match, matchTerm(c))
		} else if c.Kind != search.In { // see searchFolders
			sql, values := condition(s.readerOr(userID), c)
			where, args = append(where, not(c.Not)+sql), append(args, values...)
		}
	}
	if len(match) > 0 {
		where, args = append(where, inIndex), append(args, strings.Join(match, " AND "))
	}
	if len(where) == 0 {
		where = []string{"1"}
	}

	// First collect what the index finds, then walk through the messages by
	// date until the page is full. Sorting all matches would be slower for
	// common words, and asking the index about each message far slower for rare
	// ones. The plus signs keep SQLite from choosing another way.
	from := "messages AS m INDEXED BY messages_by_received"
	in := "+m.mailbox_id IN (SELECT value FROM json_each(?))"
	folderArg := any(jsonList(folders))
	tagged := slices.ContainsFunc(q, func(c search.Condition) bool { return c.Kind == search.Tag && !c.Not }) && len(scope.Keep) == 0
	if tagged { // few messages are
		from, in = "messages AS m INDEXED BY messages_tagged", "m.keywords <> '' AND "+in
	} else if len(folders) == 1 {
		from = "messages AS m INDEXED BY messages_by_mailbox_received"
		in, folderArg = "m.mailbox_id = ?", folders[0]
	}
	args = append(append([]any{s.readerOr(userID), folderArg}, args...), jsonList(scope.Keep))
	p, err := s.page(ctx, received, before, limit, `
		SELECT `+messageColumns+`, b.account_id
		FROM `+from+` CROSS JOIN mailboxes AS b ON b.id = m.mailbox_id
		WHERE `+in+` AND ((`+strings.Join(where, " AND ")+`) OR +m.id IN (SELECT value FROM json_each(?)))`, args...)
	if err == nil {
		err = s.describe(ctx, userID, &p, false) // the browser groups what it gets
	}
	return p, err
}

// hasKeyword is a condition for the message m, with the keyword as its parameter.
const hasKeyword = "instr(' ' || m.keywords || ' ', ' ' || ? || ' ') > 0"

// withTags fills in the keywords of the tags that a query names. A user types the name, or how it begins.
func (s *Store) withTags(ctx context.Context, userID int64, q search.Query) (search.Query, error) {
	if !slices.ContainsFunc(q, func(c search.Condition) bool { return c.Kind == search.Tag }) {
		return q, nil
	}
	names, err := s.q.TagNames(ctx, s.readerOr(userID))
	if err != nil {
		return nil, err
	}
	q = slices.Clone(q)
	for i, c := range q {
		if c.Kind != search.Tag {
			continue
		}
		var begin, exact []string
		for _, t := range names {
			name, text := strings.ToLower(t.Name), strings.ToLower(c.Text)
			if name == text {
				exact = append(exact, t.Keyword)
			} else if strings.HasPrefix(name, text) {
				begin = append(begin, t.Keyword)
			}
		}
		if q[i].Keywords = exact; len(exact) == 0 {
			q[i].Keywords = begin
		}
	}
	return q, nil
}

const inIndex = "+m.id IN (SELECT rowid FROM message_search WHERE message_search MATCH ?)"

func not(yes bool) string {
	if yes {
		return "NOT "
	}
	return ""
}

// condition returns what a message has to fulfil, without regard to c.Not.
func condition(userID int64, c search.Condition) (sql string, args []any) {
	switch c.Kind {
	case search.Unread:
		return "(m.seen = 0 AND NOT " + seenHere + ")", []any{userID}
	case search.Read:
		return "(m.seen = 1 OR " + seenHere + ")", []any{userID}
	case search.Flagged:
		return "(m.flagged = 1)", nil
	case search.Tag:
		var any []string
		for _, k := range c.Keywords {
			any, args = append(any, hasKeyword), append(args, k)
		}
		if len(any) == 0 {
			return "(0)", nil
		}
		return "(" + strings.Join(any, " OR ") + ")", args
	case search.Attachment:
		return "(m.has_attachments = 1)", nil
	case search.Before:
		return "(m.received_at < ?)", []any{formatTime(c.Time)}
	case search.After:
		return "(m.received_at >= ?)", []any{formatTime(c.Time)}
	}
	if search.Indexed(c.Text) {
		return "(" + inIndex + ")", []any{matchTerm(c)}
	}
	return like(c)
}

// TextFolders returns the folders in which to search message texts, inboxes
// first.
func (s *Store) TextFolders(ctx context.Context, userID int64, q search.Query, mailboxID int64) ([]Target, error) {
	boxes, err := s.searchFolders(ctx, userID, q, mailboxID)
	if err != nil {
		return nil, err
	}
	list := make([]Target, len(boxes))
	for i, b := range boxes {
		list[i] = Target{ID: b.ID, AccountID: b.AccountID, Name: b.Name, Role: b.Role}
	}
	slices.SortStableFunc(list, func(a, b Target) int {
		switch {
		case a.Role != Inbox && b.Role == Inbox:
			return 1
		case a.Role == Inbox && b.Role != Inbox:
			return -1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return list, nil
}

// MatchTexts combines what a server found in the texts of a folder with what
// is cached. found has the UIDs of the messages whose text contains q[i], for
// each word. A word may as well be in the subject or in a name. Messages that
// Search finds without the texts are left out. The newest come first.
//
// incomplete means that the server found messages that are not cached.
func (s *Store) MatchTexts(ctx context.Context, userID int64, f Target, uidValidity uint32, q search.Query, found map[int][]uint32, limit int) (ids []int64, incomplete bool, err error) {
	same, err := s.q.HasValidity(ctx, queries.HasValidityParams{ID: f.ID, UIDValidity: number(uidValidity)})
	if err != nil || !same {
		return nil, true, err // the next sync loads the folder again
	}

	if q, err = s.withTags(ctx, userID, q); err != nil {
		return nil, false, err
	}
	where, args := []string{"m.mailbox_id = ?"}, []any{f.ID}
	var local []string // what Search asks for
	var localArgs []any
	var inTexts map[uint32]bool // the messages with all words in the text
	for i, c := range q {
		if c.Kind == search.In {
			continue
		}
		sql, values := condition(s.readerOr(userID), c)
		if c.Kind == search.Any {
			if !c.Not {
				local, localArgs = append(local, sql), append(localArgs, values...)
				both := map[uint32]bool{}
				for _, uid := range found[i] {
					if inTexts == nil || inTexts[uid] {
						both[uid] = true
					}
				}
				inTexts = both
			}
			list, _ := json.Marshal(found[i]) // cannot fail for numbers
			sql, values = "("+sql+" OR +m.uid IN (SELECT value FROM json_each(?)))", append(slices.Clone(values), string(list))
		}
		where, args = append(where, not(c.Not)+sql), append(args, values...)
	}
	if len(local) == 0 {
		return nil, false, nil
	}
	where, args = append(where, "NOT ("+strings.Join(local, " AND ")+")"), append(args, localArgs...)

	// Not in a .sql file, because the conditions depend on the query.
	rows, err := s.db.QueryContext(ctx, `SELECT m.id FROM messages AS m INDEXED BY messages_by_mailbox_received
		WHERE `+strings.Join(where, " AND ")+` ORDER BY m.received_at DESC, m.id DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, false, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}

	for i, c := range q {
		if c.Kind == search.Any && c.Not {
			for _, uid := range found[i] {
				delete(inTexts, uid)
			}
		}
	}
	list, _ := json.Marshal(slices.Collect(maps.Keys(inTexts)))
	incomplete, err = s.q.MissesUIDs(ctx, queries.MissesUIDsParams{UIDs: string(list), MailboxID: f.ID})
	return ids, incomplete, err
}

// searchFolders returns the folders to search.
func (s *Store) searchFolders(ctx context.Context, userID int64, q search.Query, only int64) ([]Mailbox, error) {
	rows, err := s.q.FoldersToSearch(ctx, queries.FoldersToSearchParams{UserID: userID, MailboxID: only})
	if err != nil {
		return nil, err
	}
	var boxes []Mailbox
	for _, b := range rows {
		boxes = append(boxes, Mailbox{ID: b.ID, AccountID: b.AccountID, Name: b.Name, Delimiter: b.Delimiter, Role: Role(b.Role)})
	}
	if only != 0 && len(boxes) == 0 {
		return nil, ErrNoFolder
	}

	all := slices.Clone(boxes)
	named := only != 0
	for _, c := range q {
		if c.Kind != search.In {
			continue
		}
		called := func(b Mailbox) bool { return b.isCalled(c.Text) }
		if only == 0 && !slices.ContainsFunc(all, called) {
			return nil, invalid.New(phrase.NoFolderCalled.Say(c.Text))
		}
		boxes = slices.DeleteFunc(boxes, func(b Mailbox) bool { return called(b) == c.Not })
		named = named || !c.Not
	}
	if !named {
		boxes = slices.DeleteFunc(boxes, func(b Mailbox) bool { return b.Role == Trash || b.Role == Junk })
	}
	return boxes, nil
}

// folderNames is what the sidebar calls folders with a purpose, in all
// languages.
var folderNames = locale.Cached(func(set *locale.Set) map[Role][]string {
	names := map[Role][]string{}
	for _, role := range []Role{Inbox, Drafts, Sent, Archive, Junk, Trash} {
		names[role] = set.Names(string(role))
	}
	return names
})

// isCalled compares a folder with what the user calls it: its purpose, or its
// name with "/" between parent folders. As in the sidebar, a leading INBOX may
// be left out.
func (b Mailbox) isCalled(name string) bool {
	path := b.Name
	if b.Delimiter != "" {
		path = strings.ReplaceAll(path, b.Delimiter, "/")
	}
	short := path
	if len(path) > 6 && strings.EqualFold(path[:6], "INBOX/") {
		short = path[6:]
	}
	if b.Role != "" && strings.EqualFold(string(b.Role), name) || slices.Contains(folderNames()[b.Role], strings.ToLower(name)) {
		return true
	}
	return strings.EqualFold(path, name) || strings.EqualFold(short, name) || strings.EqualFold(b.Name, name)
}

// matchTerm writes a condition in the language of FTS5.
func matchTerm(c search.Condition) string {
	column := map[search.Kind]string{search.Subject: "subject : ", search.From: "sender : ", search.To: "recipients : "}[c.Kind]
	return column + search.Term(c.Text)
}

// like finds short texts without the index.
func like(c search.Condition) (sql string, args []any) {
	patterns := search.Patterns(c.Text)
	// Looking at the JSON as a whole first is much faster, but it may write
	// anything except letters and digits in another way.
	plain := !strings.ContainsFunc(c.Text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	const people = `(m.% LIKE ? ESCAPE '\' AND EXISTS (SELECT 1 FROM json_each(m.%) AS j WHERE json_extract(j.value, '$.name') LIKE ? ESCAPE '\' OR json_extract(j.value, '$.addr') LIKE ? ESCAPE '\'))`
	columns := map[search.Kind][]string{
		search.Subject: {"m.subject"},
		search.From:    {"m.from_name", "m.from_addr"},
		search.To:      {"to_json", "cc_json"},
		search.Any:     {"m.subject", "m.from_name", "m.from_addr", "m.snippet", "to_json", "cc_json"},
	}[c.Kind]
	var parts []string
	for _, column := range columns {
		for _, p := range patterns {
			if strings.HasSuffix(column, "_json") {
				first := p
				if !plain {
					first = "%"
				}
				parts, args = append(parts, strings.ReplaceAll(people, "%", column)), append(args, first, p, p)
			} else {
				parts, args = append(parts, "COALESCE("+column+`, '') LIKE ? ESCAPE '\'`), append(args, p)
			}
		}
	}
	return "(" + strings.Join(parts, " OR ") + ")", args
}

// jsonList is how a query takes a list of ids.
func jsonList[ID int64 | uint32](ids []ID) string {
	if ids == nil {
		ids = []ID{}
	}
	b, _ := json.Marshal(ids) // cannot fail for numbers
	return string(b)
}
