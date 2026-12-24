package contacts

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strings"
	"unicode"

	"github.com/juggle55/scrinium/internal/contacts/queries"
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
func (s *Store) Suggest(ctx context.Context, userID int64, text string, limit int) ([]Suggestion, error) {
	out := []Suggestion{}
	if text = strings.TrimSpace(text); text == "" {
		return out, nil
	}
	fromContacts, err := s.suggestContacts(ctx, userID, text, limit)
	if err != nil {
		return nil, err
	}
	fromMail, err := s.suggestMail(ctx, userID, text, limit)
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

func (s *Store) suggestContacts(ctx context.Context, userID int64, text string, limit int) (list []candidate, err error) {
	rows, err := s.q.SuggestContacts(ctx, queries.SuggestContactsParams{
		UserID: userID, First: text, Last: text + string(unicode.MaxRune), // nothing is sorted after that
		Words: words(text), MaxHits: maxCandidates, Max: int64(limit),
	})
	for _, r := range rows {
		list = append(list, candidate{Suggestion: Suggestion{Name: r.Name, Addr: r.Addr}, contact: true, written: r.Written, last: r.Last})
	}
	return list, err
}

func (s *Store) suggestMail(ctx context.Context, userID int64, text string, limit int) (list []candidate, err error) {
	rows, err := s.q.SuggestMail(ctx, queries.SuggestMailParams{UserID: userID, Start: likeEscapes.Replace(text) + "%", Max: int64(limit)})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		c := candidate{Suggestion: Suggestion{Name: r.Name, Addr: r.Addr}, written: r.Written, last: r.Last}
		// The contact may not match itself, for example with another name.
		name, err := s.q.ContactName(ctx, queries.ContactNameParams{UserID: userID, Addr: r.Addr})
		if err == nil {
			c.Name, c.contact = name, true
		} else if err != sql.ErrNoRows {
			return nil, err
		}
		list = append(list, c)
	}
	return list, nil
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
