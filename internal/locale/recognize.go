package locale

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Recognize has the words of a language in what other programs wrote. Scrinium
// uses those of all languages, whatever the user's: a German mailbox has to be
// understood by someone who reads English. Case does not matter, except in
// HeaderLines.
type Recognize struct {
	// ReplyPrefixes and ForwardPrefixes stand in front of a subject, without the
	// colon.
	ReplyPrefixes   []string `json:"replyPrefixes"`
	ForwardPrefixes []string `json:"forwardPrefixes"`
	// OriginalLines stand between dashes above an earlier message.
	OriginalLines []string `json:"originalLines"`
	// ForwardedLines stand above a forwarded one.
	ForwardedLines []string `json:"forwardedLines"`
	// HeaderLines begin the header that Outlook puts above an earlier message:
	// its word for the sender, without the colon.
	HeaderLines []string `json:"headerLines"`
	// Folders are names of folders by purpose, for servers that do not say it.
	Folders map[string][]string `json:"folders"`
	// Contacts are the columns of exported contacts by meaning.
	Contacts map[string][]string `json:"contacts"`
}

func toRecognize(l *Language) (r Recognize, err error) {
	data, err := json.Marshal(l.content["recognize"])
	if err != nil {
		return r, err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return r, fmt.Errorf("%s.json: recognize: %w", l.Code, err)
	}
	return r, nil
}

// Recognize returns the lists of all languages, those of English first.
func (s *Set) Recognize() []Recognize { return s.recognize }

// Alternatives joins the words of all languages for a regular expression. If
// there are none, it matches nothing.
func (s *Set) Alternatives(list func(Recognize) []string) string {
	var words []string
	for _, r := range s.recognize {
		for _, word := range list(r) {
			words = append(words, regexp.QuoteMeta(word))
		}
	}
	if len(words) == 0 {
		return `[^\s\S]`
	}
	return "(?:" + strings.Join(words, "|") + ")"
}
