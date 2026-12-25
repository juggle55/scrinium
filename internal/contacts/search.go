package contacts

import (
	"context"
	"strings"
	"unicode"

	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/search"
)

// Search finds contacts with all words of the query, those with the words in
// their name first. Hidden address books are left out. more means that there
// are others.
func (s *Store) Search(ctx context.Context, userID int64, q search.Query, limit int) (found []Contact, more bool, err error) {
	if q = q.Words(false); q == nil {
		return []Contact{}, false, nil
	}
	where, args := conditions(q, "name", "other")
	inName, nameArgs := conditions(q, "name")
	args = append(args, nameArgs...)
	found, err = s.contacts(ctx, davstore.Searchable, ` AND (`+where+`) ORDER BY (`+inName+`) DESC, k.name COLLATE NOCASE, k.object_id LIMIT ?`, userID, append(args, limit+1)...)
	if len(found) > limit {
		return found[:limit], true, err
	}
	return found, false, err
}

// conditions looks for each word in some columns of the index. Neighbouring
// words of digits and signs may also be one phone number.
func conditions(q search.Query, columns ...string) (sql string, args []any) {
	var all []string
	for len(q) > 0 {
		number, n := takeNumber(q)
		var words []string
		var values []any
		for _, c := range q[:n] {
			one, a := search.Find("contact_search", "k.object_id", c.Text, columns...)
			if c.Not {
				one = "NOT " + one
			}
			words, values = append(words, one), append(values, a...)
		}
		q = q[n:]
		part := strings.Join(words, " AND ")
		if number != "" {
			one, a := search.Find("contact_search", "k.object_id", number, "numbers")
			part, values = "("+part+" OR "+one+")", append(values, a...)
		}
		all, args = append(all, part), append(args, values...)
	}
	return strings.Join(all, " AND "), args
}

// takeNumber returns how many conditions belong together at the beginning of a
// query, and the digits of the phone number they may be, without zeros at the
// start: 0170 is +49 170 for everyone else.
func takeNumber(q search.Query) (number string, n int) {
	for n < len(q) && !q[n].Not && !strings.ContainsFunc(q[n].Text, func(r rune) bool { return !strings.ContainsRune("0123456789+()/.- ", r) }) {
		number += digits(q[n].Text)
		n++
	}
	if number = strings.TrimLeft(number, "0"); len(number) < 2 {
		return "", max(n, 1)
	}
	return number, n
}

// digitsOf returns the digits of each phone number in a line of its own.
func digitsOf(numbers []string) string {
	out := make([]string, len(numbers))
	for i, n := range numbers {
		out[i] = digits(n)
	}
	return strings.Join(out, "\n")
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r > unicode.MaxASCII || !unicode.IsDigit(r) {
			return -1
		}
		return r
	}, s)
}
