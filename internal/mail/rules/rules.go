// Package rules keeps the rules that sort mail, and the reply while the user is away, in a script
// on the mail server. The server carries them out, also when Scrinium is off.
//
// The script is the only place where they are: as Sieve (RFC 5228) for the server, and as a line of
// JSON in a comment for Scrinium.
package rules

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/tags"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Content is everything that a user can set.
type Content struct {
	// Rules are carried out from the first to the last.
	Rules []Rule `json:"rules"`
	Reply Reply  `json:"reply"`
	// Include is the script of another program that goes on after the rules. It is empty without one.
	Include string `json:"include"`
}

// Rule is what to do with a message, and when.
type Rule struct {
	Off bool `json:"off"`
	// Any means that one of the conditions is enough. Otherwise, all have to be true.
	Any  bool        `json:"any"`
	If   []Condition `json:"if"`
	Then Then        `json:"then"`
}

// Field is what a condition looks at.
type Field string

const (
	Sender     Field = "sender"
	Recipient  Field = "recipient"
	Subject    Field = "subject"
	List       Field = "list" // the List-Id of a mailing list or newsletter
	Larger     Field = "larger"
	Attachment Field = "attachment"
)

// Match is how a condition compares texts. Upper and lower case are the same.
type Match string

const (
	Contains Match = "contains"
	Is       Match = "is"
	Begins   Match = "begins"
)

// Condition is one of a rule.
type Condition struct {
	Field Field `json:"field"`
	// Match and Text are for the fields that have a text.
	Match Match  `json:"match,omitempty"`
	Text  string `json:"text,omitempty"`
	// Size is in kilobytes, for larger.
	Size int `json:"size,omitempty"`
}

// Then is what happens to a message.
type Then struct {
	// Folder is where it goes, by the name that the server uses. If the folder is gone, nothing of
	// the rule happens.
	Folder string `json:"folder,omitempty"`
	// Trash moves it to the trash instead.
	Trash bool `json:"trash"`
	Read  bool `json:"read"`
	Star  bool `json:"star"`
	// Tag is the keyword of a tag, or empty.
	Tag string `json:"tag,omitempty"`
	// Stop means that the rules after this one do not count for it.
	Stop bool `json:"stop"`
}

// Reply is what everyone gets who writes while the user is away.
type Reply struct {
	On bool `json:"on"`
	// From and Until are moments (RFC 3339). Without one, it is open at that end.
	From    string `json:"from,omitempty"`
	Until   string `json:"until,omitempty"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
	// Days have to pass until the same sender gets it again.
	Days int `json:"days"`
}

const (
	maxRules      = 200
	maxConditions = 20
	maxText       = 500 // characters of a condition
	maxSubject    = 200
	maxReply      = 10_000
	maxDays       = 30
	maxSize       = 1 << 20 // kilobytes
	maxFolder     = 1000    // bytes
)

// check cleans up what the browser sent, and says what is wrong.
func (c *Content) check() error {
	if len(c.Rules) > maxRules {
		return invalid.New(phrase.TooManyRules.Say())
	}
	c.Rules = append([]Rule{}, c.Rules...) // the caller keeps its own
	for i := range c.Rules {
		if err := c.Rules[i].check(); err != nil {
			return err
		}
	}
	if !oneLine(c.Include, maxFolder) || c.Include == scriptName {
		return invalid.New(phrase.BadRule.Say())
	}
	return c.Reply.check()
}

func (r *Rule) check() error {
	bad := invalid.New(phrase.BadRule.Say())
	if len(r.If) == 0 || len(r.If) > maxConditions {
		return bad
	}
	r.If = slices.Clone(r.If)
	for i := range r.If {
		c := &r.If[i]
		switch c.Field {
		case Sender, Recipient, Subject, List:
			c.Text, c.Size = strings.TrimSpace(c.Text), 0
			if c.Match != Contains && c.Match != Is && c.Match != Begins {
				return bad
			}
			if c.Text == "" || !oneLine(c.Text, 4*maxText) || utf8.RuneCountInString(c.Text) > maxText {
				return invalid.New(phrase.BadRuleText.Say())
			}
		case Larger:
			c.Match, c.Text = "", ""
			if c.Size < 1 || c.Size > maxSize {
				return bad
			}
		case Attachment:
			*c = Condition{Field: Attachment}
		default:
			return bad
		}
	}
	t := r.Then
	switch {
	case t.Trash && t.Folder != "", !oneLine(t.Folder, maxFolder), t.Tag != "" && !tags.Valid(t.Tag):
		return bad
	case !t.Trash && t.Folder == "" && !t.Read && !t.Star && t.Tag == "" && !t.Stop:
		return invalid.New(phrase.RuleDoesNothing.Say())
	}
	return nil
}

func (r *Reply) check() error {
	r.Subject = strings.TrimSpace(r.Subject)
	r.Text = strings.TrimRight(strings.ReplaceAll(strings.ReplaceAll(r.Text, "\r\n", "\n"), "\r", "\n"), " \n")
	if r.Days == 0 {
		r.Days = 7
	}
	bad := strings.ContainsFunc(r.Text, func(c rune) bool { return unicode.IsControl(c) && c != '\n' && c != '\t' })
	if bad || !utf8.ValidString(r.Text) || !oneLine(r.Subject, 4*maxSubject) || utf8.RuneCountInString(r.Subject) > maxSubject || r.Days < 1 || r.Days > maxDays {
		return invalid.New(phrase.BadReply.Say())
	}
	if utf8.RuneCountInString(r.Text) > maxReply {
		return invalid.New(phrase.TooLong.Say())
	}
	from, until, err := r.period()
	if err != nil {
		return invalid.New(phrase.BadReply.Say())
	}
	if !until.IsZero() && !until.After(from) {
		return invalid.New(phrase.ReplyEndsEarly.Say())
	}
	if r.On && strings.TrimSpace(r.Text) == "" {
		return invalid.New(phrase.ReplyNeedsText.Say())
	}
	return nil
}

// period is zero at an open end.
func (r Reply) period() (from, until time.Time, err error) {
	for _, x := range []struct {
		text string
		at   *time.Time
	}{{r.From, &from}, {r.Until, &until}} {
		if x.text != "" {
			if *x.at, err = time.Parse(time.RFC3339, x.text); err != nil {
				return from, until, err
			}
			*x.at = x.at.UTC()
			if y := x.at.Year(); y < 1970 || y > 9999 {
				return from, until, errPeriod
			}
		}
	}
	return from, until, nil
}

// oneLine tells whether a text has no control characters. It can be empty.
func oneLine(s string, max int) bool {
	return len(s) <= max && utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl)
}
