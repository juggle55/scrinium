// Package phrase has everything the server says to users. The texts are in
// web/locales. The browser gets the English one together with a code and the
// details, and translates it.
package phrase

import (
	"strings"

	"github.com/juggle55/scrinium/internal/locale"
)

// Text is what to tell the user: one or more sentences, or nil for nothing.
type Text []Sentence

// Sentence is one of the phrases in this package, with its details filled in.
type Sentence struct {
	// Code names the phrase. It is empty for texts that are not translated.
	Code   string            `json:"code,omitempty"`
	Values map[string]string `json:"values,omitempty"` // for the {placeholders}
	Text   string            `json:"text"`             // in English
}

// String returns the text in English, for the log and for tests.
func (t Text) String() string {
	texts := make([]string, len(t))
	for i, s := range t {
		texts[i] = s.Text
	}
	return strings.Join(texts, " ")
}

// Join puts texts behind each other.
func Join(texts ...Text) (all Text) {
	for _, t := range texts {
		all = append(all, t...)
	}
	return all
}

// Untranslated is for errors that only show up while developing, and for texts
// from a time before there were codes.
func Untranslated(text string) Text { return Text{{Text: text}} }

// Phrase is a sentence that may have {placeholders}.
type Phrase struct{ code string }

var all []Phrase

func define(code string) Phrase {
	p := Phrase{code}
	all = append(all, p)
	return p
}

// Say fills in the placeholders, in the order in which they first appear in the
// English text. What comes from other servers has to pass through package quote
// before.
func (p Phrase) Say(details ...string) Text {
	key := "server." + p.code
	s := Sentence{Code: p.code}
	args := locale.Args{}
	// Not the order of a corrected text from the data directory.
	if m := locale.Current().BuiltIn().Message(key); m != nil && len(m.Order) > 0 {
		s.Values = map[string]string{}
		for i, name := range m.Order {
			if i < len(details) {
				s.Values[name] = details[i]
			}
			args[name] = s.Values[name]
		}
	}
	s.Text = locale.In(locale.Source).Text(key, args)
	return Text{s}
}
