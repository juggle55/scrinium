// Package tags has the names and colours of the tags that a user gives to messages. Which message has one is on the mail
// server, as an IMAP keyword, so other mail programs know it, too.
package tags

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/tags/queries"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	// Max is how many a user can have. More would not fit into any menu.
	Max     = 50
	maxName = 40 // characters
)

var (
	// ErrNotFound means that there is no such tag.
	ErrNotFound = errors.New("no such tag")

	validColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)
)

// Look is what the user chooses for a tag.
type Look struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

// New is a tag to add.
type New struct {
	Look
	// Keyword is for one that is on the messages already. Otherwise, it follows from the name.
	Keyword string `json:"keyword,omitempty"`
}

// Tag is a mark for messages. A message has it if it has the keyword.
type Tag struct {
	ID int64 `json:"id"`
	Look
	// Keyword stays the same when the name changes.
	Keyword string `json:"keyword"`
}

// Store reads and writes them.
type Store struct {
	db *sql.DB
	q  *queries.Queries
}

func NewStore(database *sql.DB) *Store { return &Store{database, queries.New(database)} }

// List returns the tags of a user in their order, and the keywords of those that they have deleted and do not want
// to be offered again.
func (s *Store) List(ctx context.Context, userID int64) (list []Tag, unwanted []string, err error) {
	rows, err := s.q.Tags(ctx, userID)
	list = []Tag{} // not nil: it becomes [] in JSON
	for _, r := range rows {
		if r.Hidden {
			unwanted = append(unwanted, r.Keyword)
		} else {
			list = append(list, Tag{r.ID, Look{r.Name, r.Color}, r.Keyword})
		}
	}
	return list, unwanted, err
}

// Get returns one.
func (s *Store) Get(ctx context.Context, userID, id int64) (Tag, error) {
	list, _, err := s.List(ctx, userID)
	if err != nil {
		return Tag{}, err
	}
	i := slices.IndexFunc(list, func(t Tag) bool { return t.ID == id })
	if i < 0 {
		return Tag{}, ErrNotFound
	}
	return list[i], nil
}

// Add stores a new one, at the end.
func (s *Store) Add(ctx context.Context, userID int64, n New) (Tag, error) {
	if err := n.clean(); err != nil {
		return Tag{}, err
	}
	if n.Keyword == "" {
		n.Keyword = KeywordOf(n.Name)
	}
	if n.Keyword = strings.ToLower(n.Keyword); !Valid(n.Keyword) {
		return Tag{}, invalid.New(phrase.BadTagName.Say())
	}
	list, _, err := s.List(ctx, userID)
	if err != nil {
		return Tag{}, err
	}
	if slices.ContainsFunc(list, func(t Tag) bool { return t.Keyword == n.Keyword || strings.EqualFold(t.Name, n.Name) }) {
		return Tag{}, invalid.New(phrase.TagExists.Say(n.Name))
	}
	id, err := s.q.AddTag(ctx, queries.AddTagParams{UserID: userID, Keyword: n.Keyword, Name: n.Name, Color: n.Color, Max: Max})
	if errors.Is(err, sql.ErrNoRows) {
		err = invalid.New(phrase.TooManyTags.Say())
	}
	return Tag{id, n.Look, n.Keyword}, err
}

// Change gives one another name or colour. The messages keep it.
func (s *Store) Change(ctx context.Context, userID, id int64, l Look) error {
	if err := l.clean(); err != nil {
		return err
	}
	list, _, err := s.List(ctx, userID)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(list, func(t Tag) bool { return t.ID != id && strings.EqualFold(t.Name, l.Name) }) {
		return invalid.New(phrase.TagExists.Say(l.Name))
	}
	return found(s.q.ChangeTag(ctx, queries.ChangeTagParams{Name: l.Name, Color: l.Color, ID: id, UserID: userID}))
}

// Sort puts them into this order. Those that are not in it come after it.
func (s *Store) Sort(ctx context.Context, userID int64, order []int64) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		inside := Store{s.db, s.q.WithTx(tx)}
		list, _, err := inside.List(ctx, userID)
		if err != nil {
			return err
		}
		next := slices.Clone(order)
		for _, t := range list {
			if !slices.Contains(next, t.ID) {
				next = append(next, t.ID)
			}
		}
		for i, id := range next {
			if err := found(inside.q.PlaceTag(ctx, queries.PlaceTagParams{Position: int64(i + 1), ID: id, UserID: userID})); err != nil {
				return err
			}
		}
		return nil
	})
}

// Delete removes one. The messages keep the keyword.
func (s *Store) Delete(ctx context.Context, userID int64, t Tag) error {
	if t.Keyword[0] == '$' { // these are offered by themselves, see List
		return found(s.q.HideTag(ctx, queries.HideTagParams{ID: t.ID, UserID: userID}))
	}
	return found(s.q.DeleteTag(ctx, queries.DeleteTagParams{ID: t.ID, UserID: userID}))
}

func found(changed int64, err error) error {
	if err == nil && changed == 0 {
		return ErrNotFound
	}
	return err
}

func (l *Look) clean() error {
	l.Name = strings.Join(strings.Fields(strings.ToValidUTF8(l.Name, "")), " ")
	l.Color = strings.ToLower(l.Color)
	if l.Name == "" || utf8.RuneCountInString(l.Name) > maxName || strings.ContainsFunc(l.Name, unicode.IsControl) {
		return invalid.New(phrase.BadTagName.Say())
	}
	if !validColor.MatchString(l.Color) {
		return invalid.New(phrase.BadColor.Say())
	}
	return nil
}
