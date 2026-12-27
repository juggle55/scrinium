package vcard

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Change is what the user wants to be different. Nil fields stay as they are,
// and so do entries that are not in the lists.
type Change struct {
	FirstName    *string         `json:"firstName"`
	LastName     *string         `json:"lastName"`
	MiddleName   *string         `json:"middleName"`
	Prefix       *string         `json:"prefix"`
	Suffix       *string         `json:"suffix"`
	Nickname     *string         `json:"nickname"`
	Organization *string         `json:"organization"`
	Department   *string         `json:"department"`
	Title        *string         `json:"title"`
	Birthday     *string         `json:"birthday"` // 1990-12-10, --12-10 without a year, or empty
	Note         *string         `json:"note"`
	Emails       []EntryChange   `json:"emails"`
	Phones       []EntryChange   `json:"phones"`
	Websites     []EntryChange   `json:"websites"`
	Addresses    []AddressChange `json:"addresses"`
	// Photo is a JPEG, PNG or GIF in base64, or empty to remove the photo. Whoever calls this has
	// looked at it.
	Photo *string `json:"photo"`
	// Category puts the contact into a group that is only a name in its contacts, or takes it out.
	Category *CategoryChange `json:"-"`
}

// EntryChange changes, adds or removes one entry.
type EntryChange struct {
	// ID is the one of the entry, empty for a new one. If it does not exist any
	// more, a changed entry is added.
	ID     string `json:"id"`
	Remove bool   `json:"remove"`
	Value  string `json:"value"`
	LabelChange
}

// AddressChange is an EntryChange for a postal address.
type AddressChange struct {
	ID      string `json:"id"`
	Remove  bool   `json:"remove"`
	Street  string `json:"street"`
	City    string `json:"city"`
	Region  string `json:"region"`
	Code    string `json:"code"`
	Country string `json:"country"`
	LabelChange
}

// LabelChange is what an entry is for from now on: one of the usual kinds, or
// if that is empty, a name of its own.
type LabelChange struct {
	Kind Kind   `json:"kind"`
	Text string `json:"label"`
}

// ErrNotEditable means that Scrinium cannot change the contact without losing
// something.
var ErrNotEditable = errors.New("not a contact that can be changed")

// Create writes a new contact. The version is the only one that Radicale
// announces.
func Create(uid string, c Change, now time.Time) (string, error) {
	card := &contentline.Component{Name: contentline.Card}
	card.Add(contentline.NewProp("VERSION", "3.0"))
	card.Add(contentline.NewProp("PRODID", "-//Scrinium//Scrinium//EN"))
	e := &editor{card: card, before: &Card{}}
	return e.edit(uid, c, now)
}

// Edit changes a contact. Everything else stays as it was written. uid is for
// contacts without one.
func Edit(data, uid string, c Change, now time.Time) (string, error) {
	e, err := open(data)
	if err != nil {
		return "", err
	}
	return e.edit(uid, c, now)
}

func open(data string) (*editor, error) {
	if len(data) > maxSize {
		return nil, ErrTooLarge
	}
	card, err := contentline.Read(data, contentline.Card)
	if err != nil {
		return nil, ErrNotEditable
	}
	e := &editor{card: card, before: readCard(card), ids: map[*ical.Prop]string{}}
	if e.before.Group {
		return nil, ErrNotEditable
	}
	for _, p := range card.Parts {
		if p.Prop != nil {
			e.ids[p.Prop] = idOf(p)
		}
	}
	if isOld(card) {
		if err := e.upgrade(); err != nil {
			return nil, err
		}
	}
	e.isNew = strings.TrimSpace(card.Value("VERSION")) == "4.0"
	return e, nil
}

// editor changes a card of version 3.0 or 4.0.
type editor struct {
	card   *contentline.Component
	before *Card
	isNew  bool // version 4.0
	ids    map[*ical.Prop]string
	reader reader // for single values
}

func (e *editor) edit(uid string, c Change, now time.Time) (string, error) {
	for _, step := range []func(Change) error{e.names, e.texts, e.entries, e.addresses, e.photo, e.categories} {
		if err := step(c); err != nil {
			return "", err
		}
	}
	if err := e.required(uid); err != nil {
		return "", err
	}
	e.stamp(now)
	text := e.card.String()
	if len(text) > maxSize {
		return "", invalid.New(phrase.TooLong.Say())
	}
	return text, nil
}

func (e *editor) names(c Change) error {
	changed, err := e.fields("N", 5, map[int]*string{0: c.LastName, 1: c.FirstName, 2: c.MiddleName, 3: c.Prefix, 4: c.Suffix})
	if err != nil {
		return err
	}
	if changed {
		e.card.Remove("SORT-STRING") // would sort by the old name
	}
	_, err = e.fields("ORG", 1, map[int]*string{0: c.Organization, 1: c.Department})
	return err
}

// fields changes some parts of a value with several ones. The last part takes
// the place of all that follow.
func (e *editor) fields(name string, least int, change map[int]*string) (changed bool, err error) {
	at := e.shown(name)
	var parts []string
	if at >= 0 {
		parts = split(e.reader.raw(e.card.Parts[at].Prop), ';')
	}
	for i, value := range change {
		if value == nil {
			continue
		}
		text, err := line(*value, maxText)
		if err != nil {
			return false, err
		}
		changed = true
		for len(parts) <= i {
			parts = append(parts, "")
		}
		parts[i] = contentline.Escape(text)
		if name == "ORG" && i == 1 {
			parts = parts[:2]
		}
	}
	if !changed {
		return false, nil
	}
	for len(parts) < least {
		parts = append(parts, "")
	}
	for len(parts) > least && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	if name == "ORG" && join("", parts...) == "" {
		e.removeAll(name)
		return true, nil
	}
	e.put(at, name, strings.Join(parts, ";"))
	return true, nil
}

func (e *editor) texts(c Change) error {
	for _, f := range []struct {
		name  string
		value *string
	}{{"NICKNAME", c.Nickname}, {"TITLE", c.Title}} {
		if f.value == nil {
			continue
		}
		text, err := line(*f.value, maxText)
		if err != nil {
			return err
		}
		e.setText(f.name, text)
	}
	if c.Note != nil {
		note := strings.TrimSpace(contentline.Clean(strings.ReplaceAll(strings.ReplaceAll(*c.Note, "\r\n", "\n"), "\r", "\n")))
		if utf8.RuneCountInString(note) > maxNote {
			return invalid.New(phrase.TooLong.Say())
		}
		e.setText("NOTE", note)
	}
	if c.Birthday != nil {
		return e.birthday(*c.Birthday)
	}
	return nil
}

// setText changes the text that is shown, or removes all of them if it is empty:
// otherwise the next one would appear in its place.
func (e *editor) setText(name, text string) {
	if text == "" {
		e.removeAll(name)
		return
	}
	e.put(e.shown(name), name, contentline.Escape(text))
}

func (e *editor) birthday(day string) error {
	if day == "" {
		e.removeAll("BDAY")
		return nil
	}
	month, noYear := strings.CutPrefix(day, "--")
	full := day
	if noYear {
		full = "2000-" + month // a leap year
	}
	t, err := time.Parse(time.DateOnly, full)
	if err != nil || t.Year() < 1000 {
		return invalid.New(phrase.ContactBirthday.Say())
	}
	p := contentline.NewProp("BDAY", "")
	switch {
	case e.isNew && noYear:
		p.Value = "--" + t.Format("0102")
	case e.isNew:
		p.Value = t.Format("20060102")
	case noYear:
		// Version 3.0 has no way to leave out the year. This is the one of
		// Apple, which others understand, too.
		p.Params.Set("VALUE", "date")
		p.Params.Set("X-APPLE-OMIT-YEAR", "1604")
		p.Value = "1604-" + t.Format("01-02")
	default:
		p.Params.Set("VALUE", "date")
		p.Value = t.Format(time.DateOnly)
	}
	e.removeAll("BDAY")
	e.card.Add(p)
	return nil
}

// photo replaces the photo, or removes it.
func (e *editor) photo(c Change) error {
	if c.Photo == nil {
		return nil
	}
	contentType, _ := decodePhoto(*c.Photo)
	if *c.Photo != "" && contentType == "" {
		return invalid.New(phrase.BadPhoto.Say())
	}
	at := slices.IndexFunc(e.card.Parts, func(p contentline.Part) bool { return p.Prop != nil && p.Prop.Name == "PHOTO" })
	// What Apple writes next to it is about the old one. How it was cut is in the line itself.
	e.removeWhere(func(p contentline.Part) bool {
		return p.Prop.Name == "PHOTO" || p.Prop.Name == "X-IMAGEHASH" || p.Prop.Name == "X-IMAGETYPE"
	})
	if *c.Photo == "" {
		return nil
	}
	p := contentline.NewProp("PHOTO", *c.Photo)
	if e.isNew {
		p.Value = "data:" + contentType + ";base64," + *c.Photo
	} else {
		p.Params.Set("ENCODING", "b")
		p.Params.Set("TYPE", strings.ToUpper(strings.TrimPrefix(contentType, "image/")))
	}
	if at < 0 || at > len(e.card.Parts) {
		at = len(e.card.Parts)
	}
	e.card.Insert(at, contentline.NewPart(p))
	return nil
}

// shown returns the index of the line that the reader takes, or -1: the first
// one with a content.
func (e *editor) shown(name string) int {
	found := -1
	for i, p := range e.card.Parts {
		if p.Prop == nil || p.Prop.Name != name {
			continue
		}
		if strings.Trim(contentline.Line(e.reader.text(p.Prop)), "; ") != "" {
			return i
		}
		if found < 0 {
			found = i
		}
	}
	return found
}

// put replaces the value of a line, or adds one if at is negative. The value is
// already escaped.
func (e *editor) put(at int, name, value string) {
	if at < 0 {
		e.card.Insert(e.behind(name), contentline.NewPart(contentline.NewProp(name, value)))
		return
	}
	old := e.card.Parts[at]
	e.card.Parts[at] = contentline.GroupPart(old.Group, withValue(old.Prop, value))
}

// withValue returns a copy with another value, without what only fits the old
// one.
func withValue(p *ical.Prop, value string) *ical.Prop {
	params := maps.Clone(p.Params)
	for _, name := range []string{"ENCODING", "CHARSET", "VALUE", "SORT-AS", "LABEL", "GEO", "TZ"} {
		delete(params, name)
	}
	if bare := params[""]; bare != nil {
		delete(params, "")
		if bare = slices.DeleteFunc(slices.Clone(bare), isEncoding); len(bare) > 0 {
			params["TYPE"] = append(slices.Clone(params["TYPE"]), bare...)
		}
	}
	return &ical.Prop{Name: p.Name, Params: params, Value: value}
}

func isEncoding(name string) bool {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "QUOTED-PRINTABLE", "BASE64", "B", "8BIT", "7BIT":
		return true
	}
	return false
}

// behind returns the index behind the last line with this name, or the end.
func (e *editor) behind(name string) int {
	at := len(e.card.Parts)
	for i, p := range e.card.Parts {
		if p.Prop != nil && p.Prop.Name == name {
			at = i + 1
			// What belongs to it often comes next.
			for at < len(e.card.Parts) && p.Group != "" && sameGroup(e.card.Parts[at], p.Group) {
				at++
			}
		}
	}
	return at
}

func sameGroup(p contentline.Part, group string) bool {
	return group != "" && strings.EqualFold(p.Group, group)
}

func (e *editor) removeAll(name string) {
	e.removeWhere(func(p contentline.Part) bool { return p.Prop.Name == name })
}

// removeWhere drops lines, and the rest of their groups if that only describes
// them: names that begin with X-.
func (e *editor) removeWhere(unwanted func(contentline.Part) bool) {
	groups := map[string]bool{}
	e.card.Keep(func(p contentline.Part) bool {
		if p.Prop == nil || !unwanted(p) {
			return true
		}
		if p.Group != "" {
			groups[strings.ToLower(p.Group)] = true
		}
		return false
	})
	if len(groups) == 0 {
		return
	}
	for _, p := range e.card.Parts {
		if p.Group != "" && (p.Prop == nil || !strings.HasPrefix(p.Prop.Name, "X-")) {
			delete(groups, strings.ToLower(p.Group))
		}
	}
	e.card.Keep(func(p contentline.Part) bool { return p.Group == "" || !groups[strings.ToLower(p.Group)] })
}

// line returns one line of what the user entered.
func line(s string, length int) (string, error) {
	s = contentline.Line(s)
	if utf8.RuneCountInString(s) > length {
		return "", invalid.New(phrase.TooLong.Say())
	}
	return s, nil
}

func (e *editor) required(uid string) error {
	after := readCard(e.card)
	named := func(c *Card) bool { return c.fullName() != "" || c.Affiliation() != "" || len(c.Emails) > 0 }
	creating := e.ids == nil
	if !named(after) && (creating || named(e.before)) {
		return invalid.New(phrase.ContactNeedsName.Say())
	}
	at := e.shown("FN")
	shown := ""
	if at >= 0 {
		shown = e.reader.line(e.card.Parts[at].Prop)
	}
	if name := follow(shown, e.before, after); name == "" {
		return invalid.New(phrase.ContactNeedsName.Say())
	} else if name != shown {
		e.put(at, "FN", contentline.Escape(name))
	}
	if after.UID == "" {
		e.card.Set(contentline.NewProp("UID", uid))
	}
	if !e.isNew && e.card.Get("N") == nil {
		e.card.Add(contentline.NewProp("N", ";;;;"))
	}
	if e.card.Get("VERSION") == nil {
		e.card.Insert(0, contentline.NewPart(contentline.NewProp("VERSION", "3.0")))
	}
	return nil
}

// follow returns the name to show after a change. It is made of the new name in
// the same way as before, unless it was something else.
func follow(shown string, before, after *Card) string {
	if shown == "" || (before.fullName() == "" && after.fullName() != "") {
		return after.otherName()
	}
	for _, format := range []func(*Card) string{
		(*Card).fullName,
		func(c *Card) string { return join(" ", c.First, c.Last) },
		func(c *Card) string { return join(", ", c.Last, c.First) },
		func(c *Card) string { return join(" ", c.Last, c.First) },
		(*Card).Affiliation,
		func(c *Card) string { return c.Organization },
		func(c *Card) string { return firstOf(c.Emails) },
		func(c *Card) string { return c.Nickname },
		func(c *Card) string { return firstOf(c.Phones) },
	} {
		if format(before) != shown {
			continue
		}
		if name := cut(format(after), maxText); name != "" {
			return name
		}
		return after.otherName()
	}
	return shown
}

const (
	revNew = "20060102T150405Z" // in version 4.0
	revOld = "2006-01-02T15:04:05Z"
)

// stamp writes when the contact was changed. It differs from the last time, even
// within the same second, see Stamp.
func (e *editor) stamp(now time.Time) {
	now = now.UTC().Truncate(time.Second)
	if last, ok := revision(e.card.Value("REV")); ok && !now.After(last) && last.Sub(now) < time.Minute {
		now = last.Add(time.Second)
	}
	format := revOld
	if e.isNew {
		format = revNew
	}
	e.card.Set(contentline.NewProp("REV", now.Format(format)))
}

func revision(s string) (time.Time, bool) {
	for _, format := range []string{revNew, revOld} {
		if t, err := time.Parse(format, strings.TrimSpace(s)); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// Stamp differs between two versions of a contact that Scrinium has written.
func Stamp(data string) string {
	c, err := contentline.Read(data, contentline.Card)
	if err != nil {
		return ""
	}
	at, _ := revision(c.Value("REV"))
	return c.Value("UID") + " " + at.Format(revNew)
}
