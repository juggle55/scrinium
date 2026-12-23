package contacts

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strings"
	"unicode"
)

// Suggestion is someone to write to.
type Suggestion struct {
	Name string `json:"name"`
	Addr string `json:"addr"`
}

const (
	maxWords = 8
	// maxCandidates bounds the work if nearly everyone matches, as after the
	// first letter.
	maxCandidates = 1000
)

// candidate is a match with what decides about its place.
type candidate struct {
	Suggestion
	contact, written bool
	last             string // when mail was exchanged, empty if never
}

// Suggest finds the addresses of contacts and those known from mail. It looks
// at the beginning of the address, of its domain and of each part of the name;
// for contacts also of the nickname and the organisation. Those the user has
// written to come first, then contacts, then all others.
func (s *Store) Suggest(ctx context.Context, userID int64, query string, limit int) ([]Suggestion, error) {
	out := []Suggestion{}
	if query = strings.TrimSpace(query); query == "" {
		return out, nil
	}
	fromContacts, err := s.suggestContacts(ctx, userID, query, limit)
	if err != nil {
		return nil, err
	}
	fromMail, err := s.suggestMail(ctx, userID, query, limit)
	if err != nil {
		return nil, err
	}
	// Both lists are in order, so a stable sort only has to put them together.
	all := append(fromContacts, fromMail...)
	slices.SortStableFunc(all, func(a, b candidate) int {
		if a.written && b.written {
			return cmp.Compare(b.last, a.last)
		}
		return cmp.Compare(a.rank(), b.rank())
	})
	seen := map[string]bool{}
	for _, c := range all {
		if key := strings.ToLower(c.Addr); !seen[key] && len(out) < limit {
			seen[key] = true
			out = append(out, c.Suggestion)
		}
	}
	return out, nil
}

func (c candidate) rank() int {
	switch {
	case c.written:
		return 0
	case c.contact:
		return 1
	}
	return 2
}

// ofUser are the addresses that the user has exchanged mail with.
const ofUser = `addresses AS x JOIN accounts AS a ON a.id = x.account_id AND a.user_id = ?1`

func (s *Store) suggestContacts(ctx context.Context, userID int64, query string, limit int) ([]candidate, error) {
	// A range uses the index, which LIKE does not. Nothing is sorted after the
	// last character of Unicode.
	return s.candidates(ctx, true, `
		WITH hits (object_id, addr, position) AS (
			SELECT object_id, addr, position FROM contact_emails WHERE addr >= ?2 AND addr < ?3
			UNION SELECT object_id, addr, position FROM contact_emails WHERE domain >= ?2 AND domain < ?3
			UNION SELECT e.object_id, e.addr, e.position FROM contact_words AS w JOIN contact_emails AS e ON e.object_id = w.rowid WHERE contact_words MATCH ?4
		), mine AS (
			SELECT k.name, h.addr, h.object_id, h.position FROM hits AS h JOIN contacts AS k ON k.object_id = h.object_id
			JOIN dav_collections AS c ON c.id = k.collection_id AND c.user_id = ?1 LIMIT ?5
		)
		SELECT m.name, m.addr, COALESCE((SELECT MAX(x.written) FROM `+ofUser+` WHERE x.addr = m.addr), 0) AS written,
			COALESCE((SELECT MAX(x.last_at) FROM `+ofUser+` WHERE x.addr = m.addr), '') AS last
		FROM mine AS m ORDER BY written DESC, CASE WHEN written THEN last END DESC, m.name COLLATE NOCASE, m.object_id, m.position LIMIT ?6`,
		userID, query, query+string(unicode.MaxRune), words(query), maxCandidates, limit)
}

func (s *Store) suggestMail(ctx context.Context, userID int64, query string, limit int) ([]candidate, error) {
	list, err := s.candidates(ctx, false, `
		SELECT x.name, x.addr, MAX(x.written) AS written, MAX(x.last_at) AS last FROM `+ofUser+`
		WHERE x.addr LIKE ?2 ESCAPE '\' OR x.addr LIKE '%@' || ?2 ESCAPE '\' OR x.name LIKE ?2 ESCAPE '\' OR x.name LIKE '% ' || ?2 ESCAPE '\'
		GROUP BY x.addr ORDER BY written DESC, last DESC, x.addr LIMIT ?3`, userID, likeEscapes.Replace(query)+"%", limit)
	if err != nil {
		return nil, err
	}
	for i := range list {
		// The contact may not match itself, for example with another name.
		err := s.db.QueryRowContext(ctx, `SELECT k.name FROM contact_emails AS e JOIN contacts AS k ON k.object_id = e.object_id
			JOIN dav_collections AS c ON c.id = k.collection_id WHERE c.user_id = ? AND e.addr = ? ORDER BY k.name COLLATE NOCASE, k.object_id LIMIT 1`,
			userID, list[i].Addr).Scan(&list[i].Name)
		if err == nil {
			list[i].contact = true
		} else if err != sql.ErrNoRows {
			return nil, err
		}
	}
	return list, nil
}

func (s *Store) candidates(ctx context.Context, contact bool, query string, args ...any) ([]candidate, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []candidate
	for rows.Next() {
		c := candidate{contact: contact}
		if err := rows.Scan(&c.Name, &c.Addr, &c.written, &c.last); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

var likeEscapes = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// words turns what the user typed into a search for the beginnings of words.
// Everything is in quotes, so that nothing in it is an operator.
func words(query string) string {
	var out []string
	for _, word := range strings.Fields(query) {
		if strings.ContainsFunc(word, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) && len(out) < maxWords {
			out = append(out, `"`+strings.ReplaceAll(word, `"`, `""`)+`"*`)
		}
	}
	if len(out) == 0 {
		return `""` // finds nothing
	}
	return strings.Join(out, " ")
}
