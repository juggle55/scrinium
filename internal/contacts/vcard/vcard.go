// Package vcard reads and changes contacts in the versions 2.1, 3.0 and 4.0 of vCard, as
// the programs of Apple, Google, Microsoft and others write them.
package vcard

import (
	"encoding/base64"
	"errors"
	"hash/fnv"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/quote"
)

// Card is a contact. Every text is valid UTF-8 without control characters, and
// only the note and the streets have more than one line.
type Card struct {
	UID string `json:"-"` // may be missing
	// Group means that this is a list of other contacts.
	Group bool `json:"-"`
	// Members are those of a group: a UID as Ref returns it, or an address after "mailto:".
	Members []string `json:"-"`
	// Categories are the names of groups that other programs write into each contact.
	Categories []string `json:"-"`
	// Name is what to show. It is only empty if there is nothing to take one
	// from.
	Name     string `json:"name"`
	First    string `json:"firstName"`
	Last     string `json:"lastName"`
	Middle   string `json:"middleName"` // all other first names
	Prefix   string `json:"prefix"`     // such as Dr.
	Suffix   string `json:"suffix"`
	Nickname string `json:"nickname"`
	// Organization is the first part, Department everything behind it.
	Organization string `json:"organization"`
	Department   string `json:"department"`
	Title        string `json:"title"`
	// Emails and the other lists begin with the preferred one. The others are in
	// the order of the text.
	Emails    []Entry   `json:"emails"`
	Phones    []Entry   `json:"phones"`
	Websites  []Entry   `json:"websites"`
	Addresses []Address `json:"addresses"`
	// Birthday is a day like 1990-12-10, or --12-10 without a year.
	Birthday string `json:"birthday"`
	Note     string `json:"note"`

	photo string // base64
}

// Affiliation returns the organisation and the department in one line.
func (c *Card) Affiliation() string { return join(", ", c.Organization, c.Department) }

// Entry is an email address, a phone number or a website.
type Entry struct {
	// ID finds the entry again in the text it was read from. It stays the same
	// until its line changes.
	ID    string `json:"id"`
	Value string `json:"value"`
	Label
}

// Label says what an entry is for.
type Label struct {
	Kind Kind `json:"kind"`
	// Text is a name that the user has chosen instead of a kind.
	Text      string `json:"label"`
	Preferred bool   `json:"preferred"`
}

// Kind is one of the usual names.
type Kind string

const (
	NoKind Kind = "" // or a name of its own
	Home   Kind = "home"
	Work   Kind = "work"
	Mobile Kind = "mobile"
	Fax    Kind = "fax"
	Pager  Kind = "pager"
	Main   Kind = "main"
	Other  Kind = "other"
)

// Address is a postal address.
type Address struct {
	ID      string `json:"id"`     // see Entry
	Street  string `json:"street"` // can have several lines
	City    string `json:"city"`
	Region  string `json:"region"`
	Code    string `json:"code"`
	Country string `json:"country"`
	Label
}

const (
	maxSize = 10 << 20
	maxList = 100 // entries of one sort
	// maxMembers is of a group.
	maxMembers = 10_000
	maxText    = 300  // characters in one line
	maxEntry   = 2000 // such as a long address of a website
	maxNote    = 100_000
	oldCard    = "2.1"
	appleOwn   = "_$!<" // begins the names that programs translate
)

// ErrTooLarge means that the contact is larger than Scrinium reads.
var ErrTooLarge = errors.New("contact too large")

// Parse reads the first contact in data.
func Parse(data string) (*Card, error) {
	if len(data) > maxSize {
		return nil, ErrTooLarge
	}
	c, err := contentline.Read(data, contentline.Card)
	if err != nil {
		return nil, err
	}
	return readCard(c), nil
}

func readCard(c *contentline.Component) *Card {
	r := reader{old: isOld(c), labels: map[string]string{}}
	for _, p := range c.Parts {
		if p.Prop != nil && p.Prop.Name == "X-ABLABEL" && p.Group != "" {
			r.labels[strings.ToLower(p.Group)] = r.line(p.Prop)
		}
	}
	for _, p := range c.Parts {
		if p.Prop != nil {
			r.read(p)
		}
	}
	return r.finish()
}

func isOld(c *contentline.Component) bool { return strings.TrimSpace(c.Value("VERSION")) == oldCard }

// idOf returns the ID of the entry in a line.
func idOf(p contentline.Part) string {
	h := fnv.New64a()
	io.WriteString(h, strings.ReplaceAll(p.Raw, "\r\n ", "")) //nolint:errcheck // a hash has no errors
	return strconv.FormatUint(h.Sum64(), 36)
}

// reader collects what is in a card.
type reader struct {
	Card
	old     bool              // version 2.1
	labels  map[string]string // by group
	parts   [5]string         // of the name
	ranks   map[*[]Entry][]int
	homes   []int // ranks of the addresses
	members map[string]bool
}

func (r *reader) read(part contentline.Part) {
	p := part.Prop
	first := func(to *string, value string) {
		if *to == "" {
			*to = value
		}
	}
	switch p.Name {
	case "UID":
		first(&r.UID, r.line(p))
	case "KIND", "X-ADDRESSBOOKSERVER-KIND":
		r.Group = r.Group || strings.EqualFold(r.line(p), "group")
	case "FN":
		first(&r.Name, r.line(p))
	case "N":
		if r.parts == [5]string{} {
			copy(r.parts[:], r.fields(p))
		}
	case "NICKNAME":
		first(&r.Nickname, r.line(p))
	case "ORG":
		if units := r.fields(p); r.Organization == "" && r.Department == "" {
			r.Organization, r.Department = units[0], join(", ", units[1:]...)
		}
	case "TITLE":
		first(&r.Title, r.line(p))
	case "EMAIL":
		r.add(&r.Emails, part, mailScheme)
	case "TEL":
		r.add(&r.Phones, part, phoneScheme)
	case "URL":
		r.add(&r.Websites, part, "")
	case "ADR":
		r.address(part)
	case "BDAY":
		first(&r.Birthday, birthday(p))
	case "NOTE":
		first(&r.Note, cut(strings.TrimSpace(contentline.Clean(r.text(p))), maxNote))
	case "MEMBER", "X-ADDRESSBOOKSERVER-MEMBER":
		if m := member(r.text(p)); m != "" && len(r.Members) < maxMembers && !r.members[m] {
			if r.members == nil {
				r.members = map[string]bool{}
			}
			r.members[m] = true
			r.Members = append(r.Members, m)
		}
	case "CATEGORIES":
		for _, name := range split(r.raw(p), ',') {
			if name = cut(contentline.Line(r.unescape(name)), maxText); name != "" && name != everyone && len(r.Categories) < maxList && !slices.Contains(r.Categories, name) {
				r.Categories = append(r.Categories, name)
			}
		}
	case "PHOTO":
		first(&r.photo, embedded(p))
	}
}

// everyone is what Google writes into each contact.
const everyone = "myContacts"

// Schemes that some programs write in front of the value.
const (
	mailScheme  = "mailto:"
	phoneScheme = "tel:"
)

// value returns an entry as it is shown.
func value(s, scheme string) string {
	s = strings.ReplaceAll(cut(contentline.Line(s), maxEntry), `\:`, ":") // Google escapes the one in https:
	if scheme != "" && len(s) >= len(scheme) && strings.EqualFold(s[:len(scheme)], scheme) {
		s = strings.TrimSpace(s[len(scheme):])
		if scheme == phoneScheme {
			s, _, _ = strings.Cut(s, ";") // such as ;ext=5
		}
	}
	return s
}

func (r *reader) add(list *[]Entry, part contentline.Part, scheme string) {
	value := value(r.text(part.Prop), scheme)
	if value == "" || len(*list) >= maxList || slices.ContainsFunc(*list, func(e Entry) bool { return strings.EqualFold(e.Value, value) }) {
		return
	}
	label, rank := r.label(part.Group, part.Prop)
	*list = append(*list, Entry{idOf(part), value, label})
	if r.ranks == nil {
		r.ranks = map[*[]Entry][]int{}
	}
	r.ranks[list] = append(r.ranks[list], rank)
}

func (r *reader) address(part contentline.Part) {
	var f [7]string // box, addition, street, city, region, code, country
	copy(f[:], r.fields(part.Prop, true))
	a := Address{Street: join("\n", f[2], f[1], f[0]), City: f[3], Region: f[4], Code: f[5], Country: f[6]}
	if a == (Address{}) || len(r.Addresses) >= maxList {
		return
	}
	var rank int
	a.ID = idOf(part)
	a.Label, rank = r.label(part.Group, part.Prop)
	r.Addresses = append(r.Addresses, a)
	r.homes = append(r.homes, rank)
}

func (r *reader) finish() *Card {
	r.Last, r.First, r.Middle, r.Prefix, r.Suffix = r.parts[0], r.parts[1], r.parts[2], r.parts[3], r.parts[4]
	for _, list := range []*[]Entry{&r.Emails, &r.Phones, &r.Websites} {
		if i := best(r.ranks[list]); i >= 0 {
			e := (*list)[i]
			e.Preferred = true
			*list = slices.Insert(slices.Delete(*list, i, i+1), 0, e)
		}
	}
	if i := best(r.homes); i >= 0 {
		a := r.Addresses[i]
		a.Preferred = true
		r.Addresses = slices.Insert(slices.Delete(r.Addresses, i, i+1), 0, a)
	}
	if r.Name == "" {
		r.Name = r.otherName()
	}
	return &r.Card
}

// otherName is what to show without an FN.
func (c *Card) otherName() string {
	for _, name := range []string{c.fullName(), c.Affiliation(), firstOf(c.Emails), c.Nickname, firstOf(c.Phones)} {
		if name != "" {
			return cut(name, maxText)
		}
	}
	return ""
}

func (c *Card) fullName() string { return join(" ", c.Prefix, c.First, c.Middle, c.Last, c.Suffix) }

func firstOf(list []Entry) string {
	if len(list) == 0 {
		return ""
	}
	return list[0].Value
}

// best returns the index of the entry that is preferred the most, or -1.
func best(ranks []int) int {
	found := -1
	for i, rank := range ranks {
		if rank > 0 && (found < 0 || rank < ranks[found]) {
			found = i
		}
	}
	return found
}

// --- texts ----------------------------------------------------------------------

// raw returns the value without its encoding, but with its escapes.
func (r *reader) raw(p *ical.Prop) string {
	if !hasEncoding(p, "QUOTED-PRINTABLE") {
		return p.Value // a CHARSET means nothing here: servers send UTF-8
	}
	return ToUTF8(decodeQuoted(p.Value), p.Params.Get("CHARSET"))
}

func (r *reader) text(p *ical.Prop) string { return r.unescape(r.raw(p)) }

func (r *reader) line(p *ical.Prop) string { return cut(contentline.Line(r.text(p)), maxText) }

// unescape knows that version 2.1 has fewer escapes: "C:\new" has no line break.
func (r *reader) unescape(s string) string {
	if r.old {
		return oldEscapes.Replace(s)
	}
	return contentline.Unescape(s)
}

var oldEscapes = strings.NewReplacer(`\;`, ";", `\,`, ",", `\:`, ":", `\\`, `\`)

// fields splits a value with several parts. Only streets keep their lines.
func (r *reader) fields(p *ical.Prop, lines ...bool) (out []string) {
	for _, field := range split(r.raw(p), ';') {
		var words []string
		list := []string{field}
		if !r.old { // where a comma is only a comma
			list = split(field, ',') // such as two middle names
		}
		for _, word := range list {
			words = append(words, contentline.Line(r.unescape(word)))
		}
		separator := " "
		if len(lines) > 0 {
			separator = ", "
			if strings.Contains(r.unescape(field), "\n") {
				words, separator = nil, "\n"
				for line := range strings.SplitSeq(r.unescape(field), "\n") {
					words = append(words, contentline.Line(line))
				}
			}
		}
		out = append(out, cut(join(separator, words...), maxText))
	}
	return out
}

// split ignores separators that are escaped.
func split(s string, separator byte) (out []string) {
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case separator:
			if out = append(out, s[start:i]); len(out) == maxList {
				return out
			}
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// join leaves out what is empty.
func join(separator string, list ...string) string {
	return strings.Join(slices.DeleteFunc(slices.Clone(list), func(s string) bool { return s == "" }), separator)
}

func cut(s string, length int) string {
	if short := quote.Cut(s, length); short != s {
		return strings.TrimSpace(short)
	}
	return s
}

// --- kinds ----------------------------------------------------------------------

// kinds has the names of all programs. An empty one says nothing about what an
// entry is for.
var kinds = map[string]Kind{
	"home": Home, "work": Work, "cell": Mobile, "mobile": Mobile, "fax": Fax, "homefax": Fax, "workfax": Fax, "otherfax": Fax,
	"pager": Pager, "main": Main, "other": Other,
	"": "", "pref": "", "internet": "", "voice": "", "text": "", "msg": "", "video": "", "textphone": "", "x400": "", "homepage": "",
	"dom": "", "intl": "", "postal": "", "parcel": "", "bbs": "", "modem": "", "isdn": "", "pcs": "", "x-internet": "",
	"quoted-printable": "", "base64": "", "b": "", "8bit": "", "7bit": "", "uri": "",
}

// strength decides between several kinds: a fax at home is a fax.
var strength = map[Kind]int{"": 0, Other: 1, Main: 2, Home: 3, Work: 3, Pager: 4, Mobile: 5, Fax: 6}

// label finds out what an entry is for. rank is 0 if it is not preferred, and
// otherwise lower for a stronger preference.
func (r *reader) label(group string, p *ical.Prop) (l Label, rank int) {
	for name, values := range p.Params {
		if name == "PREF" && len(values) > 0 {
			if n, err := strconv.Atoi(strings.TrimSpace(values[0])); err == nil && n >= 1 && n <= 100 {
				rank = n
			}
		}
	}
	for _, name := range types(p) {
		if strings.EqualFold(name, "pref") && rank == 0 {
			rank = 1
		}
		kind, known := kinds[strings.ToLower(name)]
		if !known {
			l.Text = cut(contentline.Line(trimX(name)), maxText)
		} else if strength[kind] > strength[l.Kind] {
			l.Kind = kind
		}
	}
	if text := r.labels[strings.ToLower(group)]; group != "" && text != "" {
		// Apple writes "_$!<Mobile>!$_" for its own names.
		own, isOwn := strings.CutPrefix(text, appleOwn)
		own = strings.TrimSuffix(own, ">!$_")
		if kind, known := kinds[strings.ToLower(own)]; known {
			l.Text = ""
			if kind != "" {
				l.Kind = kind
			}
		} else if l.Text = text; isOwn {
			l.Text = own
		}
	}
	return l, rank
}

func trimX(name string) string {
	if len(name) > 2 && strings.EqualFold(name[:2], "x-") {
		return name[2:]
	}
	return name
}

// types returns the values of TYPE, and those without a name in version 2.1.
// Several may be in one pair of quotes.
func types(p *ical.Prop) (out []string) {
	for _, name := range []string{"TYPE", ""} {
		for _, value := range p.Params[name] {
			for part := range strings.SplitSeq(value, ",") {
				if out = append(out, strings.TrimSpace(part)); len(out) == maxList {
					return out
				}
			}
		}
	}
	return out
}

// hasEncoding also finds the name of an encoding on its own, as in version 2.1.
func hasEncoding(p *ical.Prop, name string) bool {
	return strings.EqualFold(p.Params.Get("ENCODING"), name) ||
		slices.ContainsFunc(p.Params[""], func(v string) bool { return strings.EqualFold(v, name) })
}

// --- birthday --------------------------------------------------------------------

// birthday reads a date, with or without a year. A time behind it and its zone
// do not matter: nobody's birthday depends on where the reader is.
func birthday(p *ical.Prop) string {
	value := strings.TrimSpace(p.Value)
	value, _, _ = strings.Cut(strings.ToUpper(value), "T")
	value, _, _ = strings.Cut(value, " ")
	if day, ok := strings.CutPrefix(value, "--"); ok {
		// 2000 is a leap year.
		for _, format := range []string{"0102", "01-02"} {
			if t, err := time.Parse("2006"+format, "2000"+day); err == nil {
				return t.Format("--01-02")
			}
		}
		return ""
	}
	for _, format := range []string{"20060102", time.DateOnly} {
		t, err := time.Parse(format, value)
		if err != nil {
			continue
		}
		if omit := strings.TrimSpace(p.Params.Get("X-APPLE-OMIT-YEAR")); omit != "" && omit == t.Format("2006") {
			return t.Format("--01-02")
		}
		return t.Format(time.DateOnly)
	}
	return ""
}

// --- photo -----------------------------------------------------------------------

// embedded returns a photo that is part of the contact, in base64. One that is
// only a link is never loaded: its server would learn who looks at whom.
func embedded(p *ical.Prop) string {
	value := strings.TrimSpace(p.Value)
	if len(value) >= 5 && strings.EqualFold(value[:5], "data:") {
		head, data, _ := strings.Cut(value, ",")
		// Radicale writes "\;" and "\,", as if it were a text.
		if head = strings.ReplaceAll(head, `\`, ""); !strings.HasSuffix(strings.ToLower(head), ";base64") {
			return ""
		}
		return data
	}
	if hasEncoding(p, "b") || hasEncoding(p, "BASE64") {
		return value
	}
	return ""
}

var photoTypes = []string{"image/jpeg", "image/png", "image/gif", "image/webp"}

// HasPhoto reports whether Photo returns one.
func (c *Card) HasPhoto() bool {
	head := c.photo[:min(len(c.photo), 1024)] // whole groups of 4, if there are no spaces
	contentType, _ := decodePhoto(head)
	return contentType != ""
}

// Photo returns the photo and its type, which depends only on the content. Both
// are empty if there is none that browsers show.
func (c *Card) Photo() (contentType string, data []byte) { return decodePhoto(c.photo) }

func decodePhoto(text string) (contentType string, data []byte) {
	text = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '=' {
			return -1
		}
		return r
	}, text)
	data, err := base64.RawStdEncoding.DecodeString(text)
	if contentType = http.DetectContentType(data); (err != nil && len(data) < 512) || !slices.Contains(photoTypes, contentType) {
		return "", nil
	}
	return contentType, data
}
