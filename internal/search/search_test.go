package search

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/invalid"
)

func TestParse(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 7, 1, 0, 0, 0, 0, berlin)
	for input, want := range map[string]Query{
		"":                      nil,
		"  \t ":                 nil,
		"-":                     nil,
		"one  two":              {{Text: "one"}, {Text: "two"}},
		`"one two" three`:       {{Text: "one two"}, {Text: "three"}},
		`"never closed`:         {{Text: "never closed"}},
		`""`:                    nil,
		"-one":                  {{Text: "one", Not: true}},
		"e-mail":                {{Text: "e-mail"}},
		`From:bob -to:"A B"`:    {{Kind: From, Text: "bob"}, {Kind: To, Text: "A B", Not: true}},
		"subject:x in:archive":  {{Kind: Subject, Text: "x"}, {Kind: In, Text: "archive"}},
		"from: x":               {{Text: "x"}},
		"is:unread -is:FLAGGED": {{Kind: Unread}, {Kind: Flagged, Not: true}},
		"is:read":               {{Kind: Read}},
		"has:attachment":        {{Kind: Attachment}},
		"before:2026-07-01":     {{Kind: Before, Time: day}},
		"after:2026-07-01":      {{Kind: After, Time: day}},
		"https://x.test/a:b":    {{Text: "https://x.test/a:b"}},
		"foo:bar":               {{Text: "foo:bar"}},
		`a* AND NEAR(b c) x"y`:  {{Text: "a*"}, {Text: "AND"}, {Text: "NEAR(b"}, {Text: "c)"}, {Text: `x"y`}},
		"a\x00b":                {{Text: "a"}, {Text: "b"}},
		"für":                   {{Text: "für"}},
	} {
		got, err := Parse(input, berlin)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %+v %v, want %+v", input, got, err, want)
		}
	}
	for _, input := range []string{"is:new", "has:cake", "before:yesterday", "after:2026-02-30", strings.Repeat("x", 501)} {
		var wrong *invalid.Error
		if _, err := Parse(input, berlin); !errors.As(err, &wrong) || wrong.Reason == nil {
			t.Errorf("%q: %v", input, err)
		}
	}
}
