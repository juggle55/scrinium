package rules

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

var everything = Surroundings{
	Features: featuresOf([]string{"fileinto", "imap4flags", "mime", "vacation", "date", "relational", "include", "mailbox"}),
	Trash:    "Trash", From: `"Ann" <ann@x.test>`, Addresses: []string{"ann@x.test", "info@x.test"},
}

func rule(c Condition, t Then) Rule { return Rule{If: []Condition{c}, Then: t} }

// tokens splits a script as a server does (RFC 5228, section 2 and 8.1). It is written on its own
// and shares nothing with the code that writes scripts. Strings begin with a quotation mark.
func tokens(t *testing.T, script string) (out []string) {
	t.Helper()
	for i := 0; i < len(script); {
		switch c := script[i]; {
		case c == ' ' || c == '\r' || c == '\n':
			i++
		case c == '#':
			for i < len(script) && script[i] != '\n' {
				i++
			}
		case c == '"':
			text := []byte{'"'}
			for i++; script[i] != '"'; i++ {
				if script[i] == '\\' {
					i++
				}
				text = append(text, script[i])
			}
			out, i = append(out, string(text)), i+1
		case strings.IndexByte("()[]{},;", c) >= 0:
			out, i = append(out, string(c)), i+1
		default:
			start := i
			for i < len(script) && (script[i] == ':' || script[i] == '_' || script[i] >= '0' && script[i] <= '9' || script[i]|0x20 >= 'a' && script[i]|0x20 <= 'z') {
				i++
			}
			if i == start {
				t.Fatalf("unexpected %q in %s", c, script)
			}
			out = append(out, script[start:i])
		}
	}
	return out
}

// nasty has what could end a string, a comment or a pattern, or mean something in one.
var nasty = []string{`"`, `\`, `*`, `?`, "${", "}", "${hex:22}", "${unicode:22}", "${1}", "#", "/*", "*/", ";", `";`, `\"`, "text:", ".", "[", "]", "{", "{5}", "<", ">", ",", "'", " ", "a", "Ü", "ß", "🎄", "\u2028", "\u0085", "\u200b", "\ufeff", "stop;", "redirect", `"; redirect "x@y.z"; #`, mark}

func random(r *rand.Rand, more ...string) string {
	var b strings.Builder
	for range 1 + r.IntN(12) {
		if from := append(slices.Clone(nasty), more...); r.IntN(4) > 0 {
			b.WriteString(from[r.IntN(len(from))])
		} else if c := rune(r.IntN(0x3000)); utf8.ValidRune(c) {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// What a user types must never be more than one string of the script.
func TestTextsStayTexts(t *testing.T) {
	r := rand.New(rand.NewPCG(55, uint64(time.Now().UnixNano())))
	shape := func(s stored) []string {
		script, err := write(s, everything)
		if err != nil {
			t.Fatal(err)
		}
		return tokens(t, script)
	}
	tried := 0
	for tried < 10_000 {
		texts := make([]string, 7)
		for i := range texts {
			texts[i] = random(r)
		}
		reply := random(r, "\n", "\n.\n", "\r\n", "\t")
		build := func(x []string, reply string) stored {
			return stored{Content: Content{Include: x[5], Reply: Reply{On: true, Subject: x[6], Text: reply}, Rules: []Rule{
				{If: []Condition{{Field: Sender, Match: Contains, Text: x[0]}, {Field: List, Match: Is, Text: x[1]}, {Field: Subject, Match: Begins, Text: x[2]}, {Field: Recipient, Match: Is, Text: x[3]}}, Then: Then{Folder: x[4], Read: true}},
			}}, ReplyID: "id"}
		}
		s := build(texts, reply)
		if s.check() != nil {
			continue // it has control characters, for example
		}
		if s.Reply.Subject == "" {
			continue // then it is left out
		}
		tried++
		got, want := shape(s), shape(func() stored { s := build([]string{"a", "b", "c", "d", "e", "f", "g"}, "h"); s.check(); return s }()) //nolint:errcheck
		if len(got) != len(want) {
			t.Fatalf("%q, %q: %d tokens instead of %d", texts, reply, len(got), len(want))
		}
		for i := range got {
			if got[i] != want[i] && (got[i][0] != '"' || want[i][0] != '"') {
				t.Fatalf("%q, %q: %q instead of %q", texts, reply, got[i], want[i])
			}
		}
		c := s.Content
		for _, text := range []string{c.Rules[0].If[0].Text, c.Rules[0].If[3].Text, c.Rules[0].Then.Folder, c.Include, strings.ReplaceAll(c.Reply.Text, "\n", "\r\n")} {
			if !slices.Contains(got, `"`+text) {
				t.Fatalf("%q is missing", text)
			}
		}
		script, _ := write(s, everything)
		if back, intact := read(script); !intact || !reflect.DeepEqual(back, s) {
			t.Fatalf("not the same: %+v\n%+v", back, s)
		}
		// Servers may store it with other line ends.
		if _, intact := read(strings.ReplaceAll(script, "\r\n", "\n") + "\n"); !intact {
			t.Fatal("other line ends count as a change")
		}
		// Nothing makes these possible.
		if needs := got[:slices.Index(got, ";")]; slices.Contains(needs, `"variables`) || slices.Contains(needs, `"encoded-character`) || slices.Contains(got, "redirect") {
			t.Fatal(got)
		}
	}
}

func TestScript(t *testing.T) {
	s := stored{ReplyID: "7", Content: Content{
		Reply: Reply{On: true, From: "2026-12-24T18:00:00+01:00", Until: "2027-01-07T00:00:00+01:00", Subject: "Away", Text: "Back soon.\n\nAnn", Days: 3},
		Rules: []Rule{
			{Any: true, If: []Condition{{Field: Sender, Match: Contains, Text: "shop"}, {Field: Larger, Size: 500}}, Then: Then{Folder: "Büro/2026", Read: true, Stop: true}},
			{Off: true, If: []Condition{{Field: Attachment}}, Then: Then{Trash: true}},
			rule(Condition{Field: Attachment}, Then{Star: true, Tag: "b&apw-ro"}),
			rule(Condition{Field: List, Match: Is, Text: "news.x.test"}, Then{Trash: true}),
			rule(Condition{Field: Sender, Match: Begins, Text: "a*"}, Then{Stop: true}),
		}, Include: "old",
	}}
	if err := s.check(); err != nil {
		t.Fatal(err)
	}
	script, err := write(s, everything)
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(script, "}\r\n") // after the JSON
	want := `require ["date", "fileinto", "imap4flags", "include", "mailbox", "mime", "relational", "vacation"];
if allof (currentdate :zone "+0000" :value "ge" "iso8601" "2026-12-24T17:00:00", currentdate :zone "+0000" :value "lt" "iso8601" "2027-01-06T23:00:00") {
vacation :days 3 :subject "Away" :from "\"Ann\" <ann@x.test>" :addresses ["ann@x.test", "info@x.test"] :handle "scrinium-7" "Back soon.

Ann";
}
# 1
if allof (mailboxexists "Büro/2026", anyof (header :contains "from" "shop", size :over 500K)) {
  addflag "\\Seen";
  fileinto "Büro/2026";
  stop;
}
# 3
if header :mime :anychild :type :is "content-disposition" "attachment" {
  addflag "\\Flagged";
  addflag "b&apw-ro";
}
# 4
if allof (mailboxexists "Trash", anyof (header :is "list-id" "news.x.test", header :contains "list-id" "<news.x.test>")) {
  fileinto "Trash";
}
# 5
if anyof (header :matches ["from"] "a\\**", address :all :matches ["from"] "a\\**") {
  stop;
}
include :personal :optional "old";
`
	want = strings.ReplaceAll(want, `["from"]`, `"from"`)
	if got := strings.ReplaceAll(body, "\r\n", "\n"); got != want {
		t.Errorf("%s", got)
	}
}

func TestChangedByHand(t *testing.T) {
	s := stored{Content: Content{Rules: []Rule{rule(Condition{Field: Subject, Match: Is, Text: "x"}, Then{Star: true})}}}
	if err := s.check(); err != nil {
		t.Fatal(err)
	}
	script, _ := write(s, everything)
	for name, changed := range map[string]string{
		"the rules": strings.Replace(script, `:is "subject"`, `:contains "subject"`, 1), "something new": script + "discard;", "the comment": strings.Replace(script, `"any":false`, `"any":true`, 1),
	} {
		if changed == script {
			t.Fatal(name)
		}
		if back, intact := read(changed); intact || len(back.Rules) != 1 {
			t.Errorf("%s: %v, %+v", name, intact, back)
		}
	}
	for name, other := range map[string]string{"empty": "", "of someone else": "keep;", "cut off": script[:len(intro)+len(mark)+90], "another version": strings.Replace(script, mark, "# scrinium 2 ", 1), "bad rules": mark + `x {"rules":[{"if":[]}]}`} {
		if back, intact := read(other); intact || back.Rules == nil || len(back.Rules) != 0 {
			t.Errorf("%s: %v, %+v", name, intact, back)
		}
	}
}

func TestCheck(t *testing.T) {
	good := rule(Condition{Field: Subject, Match: Is, Text: "x"}, Then{Star: true})
	with := func(change func(*Rule)) Content {
		r := rule(good.If[0], good.Then)
		change(&r)
		return Content{Rules: []Rule{r}}
	}
	reply := func(r Reply) Content { r.On = true; return Content{Reply: r} }
	for name, c := range map[string]Content{
		"no condition":     with(func(r *Rule) { r.If = nil }),
		"unknown field":    with(func(r *Rule) { r.If[0].Field = "body" }),
		"unknown match":    with(func(r *Rule) { r.If[0].Match = "regex" }),
		"no text":          with(func(r *Rule) { r.If[0].Text = "  " }),
		"two lines":        with(func(r *Rule) { r.If[0].Text = "a\nb" }),
		"a zero":           with(func(r *Rule) { r.If[0].Text = "a\x00b" }),
		"no size":          with(func(r *Rule) { r.If[0] = Condition{Field: Larger} }),
		"nothing to do":    with(func(r *Rule) { r.Then = Then{} }),
		"two places":       with(func(r *Rule) { r.Then = Then{Folder: "x", Trash: true} }),
		"a bad folder":     with(func(r *Rule) { r.Then = Then{Folder: "x\r\n"} }),
		"a flag":           with(func(r *Rule) { r.Then = Then{Tag: `\Deleted`} }),
		"a bad tag":        with(func(r *Rule) { r.Then = Then{Tag: "a b"} }),
		"no UTF-8":         with(func(r *Rule) { r.Then = Then{Folder: "\xff"} }),
		"too many":         {Rules: slices.Repeat([]Rule{good}, maxRules+1)},
		"itself":           {Include: scriptName},
		"empty reply":      reply(Reply{Text: " \n"}),
		"reply until past": reply(Reply{Text: "x", From: "2026-01-02T00:00:00Z", Until: "2026-01-01T00:00:00Z"}),
		"no time":          reply(Reply{Text: "x", From: "soon"}),
		"a strange year":   reply(Reply{Text: "x", From: "0000-01-01T00:00:00Z"}),
		"too long":         reply(Reply{Text: strings.Repeat("x", maxReply+1)}),
		"days":             reply(Reply{Text: "x", Days: 31}),
		"subject":          reply(Reply{Text: "x", Subject: "a\r\nBcc: x"}),
	} {
		if c.check() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for _, by := range []Surroundings{{}, {Features: Features{Move: true}}} {
		if _, err := write(stored{Content: Content{Rules: []Rule{rule(good.If[0], Then{Trash: true})}}}, by); err == nil {
			t.Error("a server that cannot do it, or without a trash")
		}
	}
	if s, err := write(stored{Content: Content{Reply: Reply{On: true, Text: "x", Days: 1}}}, Surroundings{Features: featuresOf([]string{"vacation"})}); err != nil || strings.Contains(s, "currentdate") {
		t.Error(s, err)
	}
}

func TestANewReplyBeginsAgain(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	at := func(day int) string { return fmt.Sprintf("2026-12-%02dT00:00:00Z", day) }
	old := Reply{On: true, From: at(20), Until: at(30), Text: "a"}
	for name, x := range map[string]struct {
		old, next Reply
		want      bool
	}{
		"another text":     {old, Reply{On: true, From: at(20), Until: at(30), Text: "b"}, false},
		"longer":           {old, Reply{On: true, From: at(20), Until: at(31), Text: "a"}, false},
		"another time":     {old, Reply{On: true, From: at(28), Until: at(31), Text: "a"}, true},
		"it was off":       {Reply{From: at(20)}, old, true},
		"it was over":      {Reply{On: true, From: at(20), Until: at(22)}, Reply{On: true, From: at(20), Until: at(30)}, true},
		"it had no period": {Reply{On: true}, Reply{On: true, Text: "b"}, false},
	} {
		if got := begins(x.old, x.next, now); got != x.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
