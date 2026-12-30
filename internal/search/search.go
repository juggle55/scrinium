// Package search reads what users type into the search field.
package search

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Kind is what a condition looks at.
type Kind int

const (
	Any Kind = iota // subject, people and preview
	Subject
	From
	To // also Cc
	In // a folder
	Unread
	Read
	Flagged
	Attachment
	Before // Time, not included
	After  // Time, included
	Tag    // the beginning of its name
)

// Condition is one part of a query.
type Condition struct {
	Kind Kind
	Not  bool
	Text string    // for the first five kinds and Tag
	Time time.Time // for Before and After
	// Keywords are those of the tags with this name. Whoever knows the tags of the user fills them in.
	Keywords []string
}

// IsText reports whether the condition looks for a text in a message.
func (c Condition) IsText() bool { return c.Kind <= To }

// Query is a list of conditions that must all be true.
type Query []Condition

// NeedsTexts reports whether a query can match because of message texts. It
// cannot if it only has filters, or words that must not occur.
func (q Query) NeedsTexts() bool {
	return slices.ContainsFunc(q, func(c Condition) bool { return c.Kind == Any && !c.Not })
}

// Words returns the conditions for things that are no messages: words, and with
// dates also before and after. It returns nothing if a filter only makes sense
// for messages, or if there is no word to look for.
func (q Query) Words(dates bool) Query {
	for _, c := range q {
		if c.Kind != Any && !(dates && (c.Kind == Before || c.Kind == After)) {
			return nil
		}
	}
	if !q.NeedsTexts() {
		return nil
	}
	return q
}

const maxLength = 500

var textFilters = map[string]Kind{"from": From, "to": To, "subject": Subject, "in": In, "tag": Tag}

// Parse reads a query. Days begin at midnight in loc. Filters without a value
// are ignored, because the user is probably still typing.
func Parse(input string, loc *time.Location) (Query, error) {
	if utf8.RuneCountInString(input) > maxLength {
		return nil, invalid.New(phrase.SearchTooLong.Say(strconv.Itoa(maxLength)))
	}
	rest := []rune(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, input))
	var q Query
	for {
		for len(rest) > 0 && unicode.IsSpace(rest[0]) {
			rest = rest[1:]
		}
		if len(rest) == 0 {
			return q, nil
		}
		var c Condition
		if rest[0] == '-' {
			c.Not, rest = true, rest[1:]
		}
		filter := takeFilter(&rest)
		value := takeValue(&rest)
		if value == "" {
			continue
		}
		if err := c.set(filter, value, loc); err != nil {
			return nil, err
		}
		q = append(q, c)
	}
}

// takeFilter removes the name of a known filter and its colon.
func takeFilter(rest *[]rune) string {
	end := slices.IndexFunc(*rest, func(r rune) bool { return !unicode.IsLetter(r) })
	if end < 1 || (*rest)[end] != ':' {
		return ""
	}
	name := strings.ToLower(string((*rest)[:end]))
	switch name {
	case "from", "to", "subject", "in", "is", "has", "before", "after", "tag":
		*rest = (*rest)[end+1:]
		return name
	}
	return ""
}

// takeValue removes a word, or a text in quotes. The last quote may be missing.
func takeValue(rest *[]rune) string {
	r := *rest
	if len(r) > 0 && r[0] == '"' {
		r = r[1:]
		end := slices.Index(r, '"')
		if end < 0 {
			end = len(r)
		}
		*rest = r[min(end+1, len(r)):]
		return strings.TrimSpace(string(r[:end]))
	}
	end := slices.IndexFunc(r, unicode.IsSpace)
	if end < 0 {
		end = len(r)
	}
	*rest = r[end:]
	return string(r[:end])
}

func (c *Condition) set(filter, value string, loc *time.Location) error {
	switch filter {
	case "":
		c.Kind, c.Text = Any, value
	case "is":
		switch strings.ToLower(value) {
		case "unread":
			c.Kind = Unread
		case "read":
			c.Kind = Read
		case "flagged":
			c.Kind = Flagged
		default:
			return invalid.New(phrase.AfterIs.Say())
		}
	case "has":
		if !strings.EqualFold(value, "attachment") {
			return invalid.New(phrase.AfterHas.Say())
		}
		c.Kind = Attachment
	case "before", "after":
		t, err := time.ParseInLocation(time.DateOnly, value, loc)
		if err != nil {
			return invalid.New(phrase.AfterDate.Say(filter))
		}
		c.Kind, c.Time = After, t
		if filter == "before" {
			c.Kind = Before
		}
	default:
		c.Kind, c.Text = textFilters[filter], value
	}
	return nil
}
