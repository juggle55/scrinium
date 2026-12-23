// Package phrase has everything the server says to users. The browser gets the
// English text together with a code and the details, and translates it: see
// web/src/i18n/server.de.ts.
package phrase

import (
	"regexp"
	"strings"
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
type Phrase struct{ code, english string }

var all []Phrase

func define(code, english string) Phrase {
	p := Phrase{code, english}
	all = append(all, p)
	return p
}

// All returns the English texts of all phrases by code, in order.
func All() (codes []string, english map[string]string) {
	english = map[string]string{}
	for _, p := range all {
		codes = append(codes, p.code)
		english[p.code] = p.english
	}
	return codes, english
}

var placeholder = regexp.MustCompile(`\{(\w+)\}`)

// Say fills in the placeholders, in the order in which they first appear. What
// comes from other servers has to pass through package quote before.
func (p Phrase) Say(details ...string) Text {
	s := Sentence{Code: p.code}
	s.Text = placeholder.ReplaceAllStringFunc(p.english, func(found string) string {
		name := strings.Trim(found, "{}")
		if _, known := s.Values[name]; !known && len(details) > 0 {
			if s.Values == nil {
				s.Values = map[string]string{}
			}
			s.Values[name], details = details[0], details[1:]
		}
		return s.Values[name]
	})
	return Text{s}
}
