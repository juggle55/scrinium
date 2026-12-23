package cache

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"github.com/juggle55/scrinium/internal/mail/search"
)

// Scope limits a search.
type Scope struct {
	// MailboxID is the folder to search, or 0 for all folders of the enabled
	// accounts, except trash and junk.
	MailboxID int64
	// Keep lists messages that are included even if they do not match any
	// more, because the user has just opened them.
	Keep []int64
}

// Search finds messages of a user, newest first.
func (s *Store) Search(ctx context.Context, userID int64, q search.Query, scope Scope, before string, limit int) (Page, error) {
	folders, err := s.searchFolders(ctx, userID, q, scope.MailboxID)
	if err != nil {
		return Page{}, err
	}
	if len(q) == 0 || len(folders) == 0 {
		return Page{Messages: []Message{}}, nil
	}

	var where []string
	var args []any
	add := func(sql string, not bool, values ...any) {
		if not {
			sql = "NOT " + sql
		}
		where, args = append(where, sql), append(args, values...)
	}
	var match []string
	for _, c := range q {
		switch c.Kind {
		case search.In: // see searchFolders
		case search.Unread:
			add("(m.seen = 0)", c.Not)
		case search.Read:
			add("(m.seen = 1)", c.Not)
		case search.Flagged:
			add("(m.flagged = 1)", c.Not)
		case search.Attachment:
			add("(m.has_attachments = 1)", c.Not)
		case search.Before:
			add("(m.received_at < ?)", c.Not, formatTime(c.Time))
		case search.After:
			add("(m.received_at >= ?)", c.Not, formatTime(c.Time))
		default:
			switch {
			case !indexed(c.Text):
				sql, values := like(c)
				add(sql, c.Not, values...)
			case c.Not:
				add(inIndex, true, matchTerm(c))
			default:
				match = append(match, matchTerm(c))
			}
		}
	}
	if len(match) > 0 {
		add(inIndex, false, strings.Join(match, " AND "))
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

// searchFolders returns the ids of the folders to search.
func (s *Store) searchFolders(ctx context.Context, userID int64, q search.Query, only int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id, b.name, COALESCE(b.delimiter, ''), COALESCE(b.role, '')
		FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
		WHERE a.user_id = ?1 AND iif(?2 = 0, a.enabled, b.id = ?2)`, userID, only)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var boxes []Mailbox
	for rows.Next() {
		var b Mailbox
		if err := rows.Scan(&b.ID, &b.Name, &b.Delimiter, &b.Role); err != nil {
			return nil, err
		}
		boxes = append(boxes, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if only != 0 && len(boxes) == 0 {
		return nil, ErrNotFound
	}

	all := slices.Clone(boxes)
	named := only != 0
	for _, c := range q {
		if c.Kind != search.In {
			continue
		}
		called := func(b Mailbox) bool { return b.isCalled(c.Text) }
		if only == 0 && !slices.ContainsFunc(all, called) {
			return nil, &search.InvalidError{Reason: "There is no folder called " + c.Text + "."}
		}
		boxes = slices.DeleteFunc(boxes, func(b Mailbox) bool { return called(b) == c.Not })
		named = named || !c.Not
	}
	ids := []int64{}
	for _, b := range boxes {
		if named || b.Role != "trash" && b.Role != "junk" {
			ids = append(ids, b.ID)
		}
	}
	return ids, nil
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
	return b.Role != "" && strings.EqualFold(b.Role, name) ||
		strings.EqualFold(path, name) || strings.EqualFold(short, name) || strings.EqualFold(b.Name, name)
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
			p = "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(p) + "%"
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
