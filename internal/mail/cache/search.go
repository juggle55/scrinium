package cache

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/search"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Scope limits a search.
type Scope struct {
	// MailboxID is the folder to search, or 0 for all folders of the enabled
	// accounts, except trash and junk.
	MailboxID int64
	// Keep lists messages that are included even if they do not match: those
	// the user has just opened, and those whose text matches.
	Keep []int64
}

// Search finds messages of a user, newest first.
func (s *Store) Search(ctx context.Context, userID int64, q search.Query, scope Scope, before string, limit int) (Page, error) {
	boxes, err := s.searchFolders(ctx, userID, q, scope.MailboxID)
	if err != nil {
		return Page{}, err
	}
	folders := make([]int64, len(boxes))
	for i, b := range boxes {
		folders[i] = b.ID
	}
	if len(q) == 0 || len(folders) == 0 {
		return Page{Messages: []Message{}}, nil
	}

	var where []string
	var args []any
	var match []string
	for _, c := range q {
		if c.IsText() && indexed(c.Text) && !c.Not {
			match = append(match, matchTerm(c))
		} else if c.Kind != search.In { // see searchFolders
			sql, values := condition(c)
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
	if len(folders) == 1 {
		from = "messages AS m INDEXED BY messages_by_mailbox_received"
		in, folderArg = "m.mailbox_id = ?", folders[0]
	}
	args = append(append([]any{folderArg}, args...), jsonList(scope.Keep))
	return s.page(ctx, before, limit, `
		SELECT `+messageColumns+`, b.account_id
		FROM `+from+` CROSS JOIN mailboxes AS b ON b.id = m.mailbox_id
		WHERE `+in+` AND ((`+strings.Join(where, " AND ")+`) OR +m.id IN (SELECT value FROM json_each(?)))`, args...)
}

const inIndex = "+m.id IN (SELECT rowid FROM message_search WHERE message_search MATCH ?)"

func not(yes bool) string {
	if yes {
		return "NOT "
	}
	return ""
}

// condition returns what a message has to fulfil, without regard to c.Not.
func condition(c search.Condition) (sql string, args []any) {
	switch c.Kind {
	case search.Unread:
		return "(m.seen = 0)", nil
	case search.Read:
		return "(m.seen = 1)", nil
	case search.Flagged:
		return "(m.flagged = 1)", nil
	case search.Attachment:
		return "(m.has_attachments = 1)", nil
	case search.Before:
		return "(m.received_at < ?)", []any{formatTime(c.Time)}
	case search.After:
		return "(m.received_at >= ?)", []any{formatTime(c.Time)}
	}
	if indexed(c.Text) {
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
func (s *Store) MatchTexts(ctx context.Context, f Target, uidValidity uint32, q search.Query, found map[int][]uint32, limit int) (ids []int64, incomplete bool, err error) {
	var same bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mailboxes WHERE id = ? AND uidvalidity = ?)`,
		f.ID, uidValidity).Scan(&same); err != nil || !same {
		return nil, true, err // the next sync loads the folder again
	}

	where, args := []string{"m.mailbox_id = ?"}, []any{f.ID}
	var local []string // what Search asks for
	var localArgs []any
	var inTexts map[uint32]bool // the messages with all words in the text
	for i, c := range q {
		if c.Kind == search.In {
			continue
		}
		sql, values := condition(c)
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
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM json_each(?)
		WHERE value NOT IN (SELECT uid FROM messages WHERE mailbox_id = ?))`, string(list), f.ID).Scan(&incomplete)
	return ids, incomplete, err
}

// searchFolders returns the folders to search.
func (s *Store) searchFolders(ctx context.Context, userID int64, q search.Query, only int64) ([]Mailbox, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id, b.account_id, b.name, COALESCE(b.delimiter, ''), COALESCE(b.role, '')
		FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
		WHERE a.user_id = ?1 AND iif(?2 = 0, a.enabled, b.id = ?2)`, userID, only)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var boxes []Mailbox
	for rows.Next() {
		var b Mailbox
		if err := rows.Scan(&b.ID, &b.AccountID, &b.Name, &b.Delimiter, &b.Role); err != nil {
			return nil, err
		}
		boxes = append(boxes, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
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

// folderNames is what the sidebar calls folders with a purpose in languages
// other than English: see folders in web/src/i18n.
var folderNames = map[Role][]string{
	Inbox:   {"posteingang"},
	Drafts:  {"entwürfe"},
	Sent:    {"gesendet"},
	Archive: {"archiv"},
	Junk:    {"spam"},
	Trash:   {"papierkorb"},
}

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
	if b.Role != "" && strings.EqualFold(string(b.Role), name) || slices.Contains(folderNames[b.Role], strings.ToLower(name)) {
		return true
	}
	return strings.EqualFold(path, name) || strings.EqualFold(short, name) || strings.EqualFold(b.Name, name)
}

// indexed reports whether the index can find a text: it needs three
// characters, and drops accents that are characters of their own.
func indexed(text string) bool {
	n := 0
	for _, r := range text {
		if !unicode.Is(unicode.Mn, r) {
			n++
		}
	}
	return n >= 3
}

// matchTerm writes a condition in the language of FTS5. Inside quotes, nothing
// has a special meaning.
func matchTerm(c search.Condition) string {
	column := map[search.Kind]string{search.Subject: "subject : ", search.From: "sender : ", search.To: "recipients : "}[c.Kind]
	return column + `"` + strings.ReplaceAll(c.Text, `"`, `""`) + `"`
}

// like finds short texts without the index. LIKE only ignores the case of
// ASCII letters, so other ones are tried both ways.
func like(c search.Condition) (sql string, args []any) {
	patterns := []string{c.Text}
	for _, p := range []string{strings.ToLower(c.Text), strings.ToUpper(c.Text)} {
		if strings.ContainsFunc(p, func(r rune) bool { return r > unicode.MaxASCII }) && !slices.Contains(patterns, p) {
			patterns = append(patterns, p)
		}
	}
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
			p = "%" + escapeLike(p) + "%"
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

func jsonList(ids []int64) string {
	if ids == nil {
		ids = []int64{}
	}
	b, _ := json.Marshal(ids) // cannot fail for numbers
	return string(b)
}

// escapeLike makes LIKE ... ESCAPE '\' take a text literally.
func escapeLike(text string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text)
}
