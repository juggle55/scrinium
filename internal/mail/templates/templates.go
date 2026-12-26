// Package templates keeps texts that a user needs again and again. They exist nowhere else.
package templates

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/rich"
	"github.com/juggle55/scrinium/internal/mail/templates/queries"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	// Max is how many a user can have. More would not be found again.
	Max        = 100
	maxName    = 100 // characters
	maxSubject = 1000
	maxText    = 100 << 10 // bytes
)

// ErrNotFound means that there is no such template.
var ErrNotFound = errors.New("no such template")

// Content is what the user writes.
type Content struct {
	Name    string `json:"name"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
	// Rich is the formatted text, or null. Then the plain text is made from it. It has no images.
	Rich *rich.Doc `json:"rich"`
}

// Template is a text to insert into a message.
type Template struct {
	ID int64 `json:"id"`
	Content
}

// Store reads and writes them.
type Store struct{ q *queries.Queries }

func NewStore(database *sql.DB) *Store { return &Store{queries.New(database)} }

// List returns the templates of a user by their names.
func (s *Store) List(ctx context.Context, userID int64) ([]Template, error) {
	rows, err := s.q.Templates(ctx, userID)
	list := []Template{}
	for _, r := range rows {
		t := Template{r.ID, Content{Name: r.Name, Subject: r.Subject, Text: r.Body}}
		if r.Rich.Valid {
			var d rich.Doc
			if err := json.Unmarshal([]byte(r.Rich.String), &d); err != nil {
				return nil, fmt.Errorf("template %d: %w", r.ID, err)
			}
			d = rich.Clean(d)
			t.Rich = &d
		}
		list = append(list, t)
	}
	return list, err
}

// Add stores a new one.
func (s *Store) Add(ctx context.Context, userID int64, c Content) (Template, error) {
	formatted, err := c.clean()
	if err != nil {
		return Template{}, err
	}
	id, err := s.q.AddTemplate(ctx, queries.AddTemplateParams{
		UserID: userID, Name: c.Name, Subject: c.Subject, Body: c.Text, Rich: formatted, Now: db.Timestamp(time.Now()), Max: Max,
	})
	if errors.Is(err, sql.ErrNoRows) {
		err = invalid.New(phrase.TooManyTemplates.Say())
	}
	return Template{id, c}, err
}

// Change replaces what is in one.
func (s *Store) Change(ctx context.Context, userID, id int64, c Content) error {
	formatted, err := c.clean()
	if err != nil {
		return err
	}
	return found(s.q.ChangeTemplate(ctx, queries.ChangeTemplateParams{
		Name: c.Name, Subject: c.Subject, Body: c.Text, Rich: formatted, UpdatedAt: db.Timestamp(time.Now()), ID: id, UserID: userID,
	}))
}

// Delete removes one.
func (s *Store) Delete(ctx context.Context, userID, id int64) error {
	return found(s.q.DeleteTemplate(ctx, queries.DeleteTemplateParams{ID: id, UserID: userID}))
}

func found(changed int64, err error) error {
	if err == nil && changed == 0 {
		return ErrNotFound
	}
	return err
}

// clean checks what comes from the browser, and returns how the formatted text is stored.
func (c *Content) clean() (formatted sql.NullString, err error) {
	c.Name, c.Subject = oneLine(c.Name), oneLine(c.Subject)
	if c.Name == "" || utf8.RuneCountInString(c.Name) > maxName {
		return formatted, invalid.New(phrase.TemplateName.Say())
	}
	if c.Rich != nil {
		if len(*c.Rich) > rich.MaxBlocks {
			return formatted, invalid.New(phrase.TooLong.Say())
		}
		d := rich.Clean(*c.Rich).KeepImages(func(*rich.Image) bool { return false })
		c.Rich, c.Text = &d, d.Text()
		b, err := json.Marshal(d)
		if err != nil {
			return formatted, err
		}
		formatted = sql.NullString{String: string(b), Valid: true}
	}
	if utf8.RuneCountInString(c.Subject) > maxSubject || len(c.Text) > maxText || len(formatted.String) > 4*maxText {
		return formatted, invalid.New(phrase.TooLong.Say())
	}
	return formatted, nil
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))), " ")
}

// FromMessage makes a template of what somebody has written in a message: without the signature,
// which belongs to the address, and without the message that is quoted or passed on.
func FromMessage(c Content) Content {
	if c.Rich != nil {
		d := rich.Clean(*c.Rich).Own()
		c.Rich = &d
		return c
	}
	c.Text = rich.FromText(c.Text).Own().Text()
	return c
}
