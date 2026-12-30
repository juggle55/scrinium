package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// scriptName is that of ours on the server.
const scriptName = "scrinium"

var errPeriod = errors.New("no such time")

const (
	intro = "# Scrinium has written this. Change the rules there: it notices what is changed here, and asks before it replaces that."
	// mark begins the line with the checksum and the JSON. The number is that of the format.
	mark = "# scrinium 1 "
)

// Features are what a server can do. Nothing else goes into a script, because it would refuse that.
type Features struct {
	Move        bool `json:"move"`
	Flags       bool `json:"flags"`
	Attachments bool `json:"attachments"`
	Reply       bool `json:"reply"`
	// Period means that a reply can begin and end by itself.
	Period bool `json:"period"`
	// Include means that the script of another program can go on after ours.
	Include bool `json:"include"`
	// checks means that a script can ask whether a folder exists.
	checks bool
}

func featuresOf(extensions []string) Features {
	has := func(names ...string) bool {
		return !slices.ContainsFunc(names, func(n string) bool { return !slices.Contains(extensions, n) })
	}
	return Features{
		Move: has("fileinto"), Flags: has("imap4flags"), Attachments: has("mime"), Reply: has("vacation"),
		Period: has("vacation", "date", "relational"), Include: has("include"), checks: has("mailbox"),
	}
}

// Surroundings are what a script needs to know besides the rules.
type Surroundings struct {
	Features
	// Trash is the name of the folder.
	Trash string
	// From is the sender of replies, and Addresses are all to which mail for the user goes.
	From      string
	Addresses []string
}

// errLacks means that the server cannot do what a rule needs.
var errLacks = errors.New("the server does not support this")

// errNoTrash means that nobody knows which folder is the trash.
var errNoTrash = errors.New("the account has no trash")

// stored is the JSON in a script.
type stored struct {
	Content
	// ReplyID begins again with each period, so that everyone gets the reply of the next one, but
	// nobody gets one twice because of a typing mistake.
	ReplyID string `json:"replyId,omitempty"`
}

// write makes the script. Its texts come from users, so everything goes through quote.
func write(s stored, by Surroundings) (string, error) {
	w := writer{Surroundings: by, needs: map[string]bool{}}
	// First, because a rule can end the script.
	if s.Reply.On {
		if err := w.reply(s.Reply, s.ReplyID); err != nil {
			return "", err
		}
	}
	for i, r := range s.Rules {
		if r.Off {
			continue
		}
		w.line("# %d", i+1)
		if err := w.rule(r); err != nil {
			return "", err
		}
	}
	if s.Include != "" {
		if !w.Include {
			return "", errLacks
		}
		w.need("include")
		w.line("include :personal :optional %s;", quote(s.Include))
	}

	// JSON has no line ends and no other control characters in its strings.
	data, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	body := w.out.String()
	if len(w.needs) > 0 {
		var names []string
		for _, n := range slices.Sorted(maps.Keys(w.needs)) {
			names = append(names, quote(n))
		}
		body = "require [" + strings.Join(names, ", ") + "];\r\n" + body
	}
	return intro + "\r\n" + mark + checksum(string(data), body) + " " + string(data) + "\r\n" + body, nil
}

// checksum is of both parts. Servers may change the line ends, and add one at the end.
func checksum(data, body string) string {
	body = strings.TrimRight(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	sum := sha256.Sum256([]byte(data + "\n" + body))
	return hex.EncodeToString(sum[:])
}

// read finds the rules in a script. It is not intact if someone has changed it. Then the rules are
// those from before, if they can still be read.
func read(script string) (s stored, intact bool) {
	s.Rules = []Rule{}
	i := strings.Index("\n"+script, "\n"+mark)
	if i < 0 {
		return s, false
	}
	line, body, _ := strings.Cut(script[i+len(mark):], "\n")
	sum, data, _ := strings.Cut(strings.TrimSuffix(line, "\r"), " ")
	var found stored
	if json.Unmarshal([]byte(data), &found) != nil || found.check() != nil {
		return s, false
	}
	return found, sum == checksum(data, body)
}

type writer struct {
	Surroundings
	out   strings.Builder
	needs map[string]bool
}

func (w *writer) need(names ...string) {
	for _, n := range names {
		w.needs[n] = true
	}
}

func (w *writer) line(format string, args ...any) {
	fmt.Fprintf(&w.out, format+"\r\n", args...)
}

func (w *writer) rule(r Rule) error {
	folder := r.Then.Folder
	if r.Then.Trash {
		if folder = w.Trash; folder == "" {
			return errNoTrash
		}
	}
	if folder != "" && !w.Move || (r.Then.Read || r.Then.Star || r.Then.Tag != "") && !w.Flags {
		return errLacks
	}
	var tests []string
	for _, c := range r.If {
		t, err := w.condition(c)
		if err != nil {
			return err
		}
		tests = append(tests, t)
	}
	kind := "allof"
	if r.Any {
		kind = "anyof"
	}
	test := join(kind, tests)
	if folder != "" && w.checks {
		// Otherwise, the server gives up the whole script for this message.
		w.need("mailbox")
		test = join("allof", []string{"mailboxexists " + quote(folder), test})
	}
	w.line("if %s {", test)
	for _, f := range []struct {
		set  bool
		flag string
	}{{r.Then.Read, `\Seen`}, {r.Then.Star, `\Flagged`}, {r.Then.Tag != "", r.Then.Tag}} {
		if f.set {
			w.need("imap4flags")
			w.line("  addflag %s;", quote(f.flag))
		}
	}
	if folder != "" {
		w.need("fileinto")
		w.line("  fileinto %s;", quote(folder))
	}
	if r.Then.Stop {
		w.line("  stop;")
	}
	w.line("}")
	return nil
}

func join(kind string, tests []string) string {
	if len(tests) == 1 {
		return tests[0]
	}
	return kind + " (" + strings.Join(tests, ", ") + ")"
}

func (w *writer) condition(c Condition) (string, error) {
	switch c.Field {
	case Larger:
		return fmt.Sprintf("size :over %dK", c.Size), nil
	case Attachment:
		if !w.Attachments {
			return "", errLacks
		}
		w.need("mime")
		return `header :mime :anychild :type :is "content-disposition" "attachment"`, nil
	case List:
		// It is "Name <id>", or only the id.
		switch c.Match {
		case Is:
			return fmt.Sprintf(`anyof (header :is "list-id" %s, header :contains "list-id" %s)`, quote(c.Text), quote("<"+strings.Trim(c.Text, "<>")+">")), nil
		case Begins:
			return fmt.Sprintf(`header :matches "list-id" [%s, %s]`, quote(plain(c.Text)+"*"), quote("*<"+plain(c.Text)+"*")), nil
		}
	}
	headers, address := map[Field]string{Sender: `"from"`, Recipient: `["to", "cc"]`, Subject: `"subject"`, List: `"list-id"`}[c.Field], c.Field == Sender || c.Field == Recipient
	switch {
	case c.Match == Contains: // the header has the name, too
		return fmt.Sprintf("header :contains %s %s", headers, quote(c.Text)), nil
	case c.Match == Is && address:
		return fmt.Sprintf("address :all :is %s %s", headers, quote(c.Text)), nil
	case c.Match == Is:
		return fmt.Sprintf("header :is %s %s", headers, quote(c.Text)), nil
	}
	begins := quote(plain(c.Text) + "*")
	test := fmt.Sprintf("header :matches %s %s", headers, begins)
	if address {
		test = fmt.Sprintf("anyof (%s, address :all :matches %s %s)", test, headers, begins)
	}
	return test, nil
}

// inUTC is how the test currentdate names a moment with the zone +0000, without what comes after the seconds.
const inUTC = "2006-01-02T15:04:05"

func (w *writer) reply(r Reply, id string) error {
	from, until, err := r.period()
	if err != nil {
		return err
	}
	if !w.Reply || !w.Period && (!from.IsZero() || !until.IsZero()) {
		return errLacks
	}
	w.need("vacation")
	var tests []string
	for _, t := range []struct {
		at      time.Time
		compare string
	}{{from, "ge"}, {until, "lt"}} {
		if !t.at.IsZero() {
			w.need("date", "relational")
			tests = append(tests, fmt.Sprintf(`currentdate :zone "+0000" :value %s "iso8601" %s`, quote(t.compare), quote(t.at.Format(inUTC))))
		}
	}
	if len(tests) > 0 {
		w.line("if %s {", join("allof", tests))
	}
	args := fmt.Sprintf("vacation :days %d", r.Days)
	if r.Subject != "" {
		args += " :subject " + quote(r.Subject)
	}
	if w.From != "" {
		args += " :from " + quote(w.From)
	}
	if len(w.Addresses) > 0 {
		var list []string
		for _, a := range w.Addresses {
			list = append(list, quote(a))
		}
		args += " :addresses [" + strings.Join(list, ", ") + "]"
	}
	w.line("%s :handle %s %s;", args, quote("scrinium-"+id), quote(strings.ReplaceAll(r.Text, "\n", "\r\n")))
	if len(tests) > 0 {
		w.line("}")
	}
	return nil
}

// quote writes a string of Sieve. Only a quotation mark ends it, and only a backslash changes what
// comes next. ${} would mean something after require "variables", and so would ${hex:} after
// "encoded-character", which no script of ours has.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// plain keeps a text from being a pattern of :matches.
func plain(s string) string { return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`).Replace(s) }
