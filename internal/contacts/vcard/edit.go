package vcard

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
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

// --- single fields ---------------------------------------------------------------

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

// --- entries ---------------------------------------------------------------------

func (e *editor) entries(c Change) error {
	for _, list := range []struct {
		name, scheme string
		before       []Entry
		changes      []EntryChange
	}{{"EMAIL", mailScheme, e.before.Emails, c.Emails}, {"TEL", phoneScheme, e.before.Phones, c.Phones}, {"URL", "", e.before.Websites, c.Websites}} {
		left := len(list.before)
		for _, change := range list.changes {
			i := slices.IndexFunc(list.before, func(old Entry) bool { return change.ID != "" && old.ID == change.ID })
			var old *Entry
			if i >= 0 {
				old = &list.before[i]
			}
			if err := e.entry(list.name, list.scheme, old, change, &left); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *editor) entry(name, scheme string, old *Entry, c EntryChange, left *int) error {
	text, err := line(c.Value, maxEntry)
	if err != nil {
		return err
	}
	for { // as it will be read again
		next := value(text, scheme)
		if next == text {
			break
		}
		text = next
	}
	escaped := contentline.Escape(text)
	if name == "URL" { // no text: commas belong to the address
		escaped = strings.ReplaceAll(text, `\`, `\\`)
	}
	at := -1
	if old != nil {
		// The reader shows an entry once that is there several times.
		e.removeWhere(func(p contentline.Part) bool {
			return p.Prop.Name == name && e.ids[p.Prop] != old.ID && strings.EqualFold(value(e.reader.text(p.Prop), scheme), old.Value)
		})
		at = e.find(old.ID)
	}
	if c.Remove || text == "" {
		if at >= 0 {
			e.removeLine(at)
			*left--
		}
		return nil
	}
	if at < 0 {
		return e.add(contentline.NewProp(name, escaped), c.LabelChange, left)
	}
	if text != old.Value {
		e.replace(at, withValue(e.card.Parts[at].Prop, escaped))
	}
	return e.relabel(at, old.Label, c.LabelChange)
}

func (e *editor) find(id string) int {
	return slices.IndexFunc(e.card.Parts, func(p contentline.Part) bool { return p.Prop != nil && e.ids[p.Prop] == id })
}

// replace changes a line that keeps its ID.
func (e *editor) replace(at int, p *ical.Prop) {
	old := e.card.Parts[at]
	e.ids[p] = e.ids[old.Prop]
	e.card.Parts[at] = contentline.GroupPart(old.Group, p)
}

func (e *editor) removeLine(at int) {
	line := e.card.Parts[at].Prop
	e.removeWhere(func(p contentline.Part) bool { return p.Prop == line })
}

func (e *editor) add(p *ical.Prop, label LabelChange, left *int) error {
	if *left++; *left > maxList {
		return invalid.New(phrase.ContactTooMany.Say(strconv.Itoa(maxList)))
	}
	at := e.behind(p.Name)
	if label.Kind != "" {
		if err := e.setKind(p, label.Kind); err != nil {
			return err
		}
	} else if text, err := line(label.Text, maxText); err != nil {
		return err
	} else if text != "" {
		group := e.newGroup()
		e.card.Insert(at, contentline.GroupPart(group, contentline.TextProp("X-ABLabel", text)))
		e.card.Insert(at, contentline.GroupPart(group, p))
		return nil
	}
	e.card.Insert(at, contentline.NewPart(p))
	return nil
}

func (e *editor) newGroup() string {
	used := map[string]bool{}
	for _, p := range e.card.Parts {
		used[strings.ToLower(p.Group)] = true
	}
	for n := 1; ; n++ {
		if group := fmt.Sprintf("item%d", n); !used[group] {
			return group
		}
	}
}

// relabel gives an entry another kind. A name of its own can only stay or go.
func (e *editor) relabel(at int, old Label, c LabelChange) error {
	if c.Text == old.Text && (c.Kind == old.Kind || old.Text != "") {
		return nil
	}
	part := e.card.Parts[at]
	p := part.Prop
	if hasEncoding(p, "QUOTED-PRINTABLE") {
		p = withValue(p, contentline.Escape(e.reader.text(p)))
	}
	p = &ical.Prop{Name: p.Name, Params: maps.Clone(p.Params), Value: p.Value}
	var keep []string
	for _, name := range types(p) {
		if kind, known := kinds[strings.ToLower(name)]; known && kind == "" && name != "" && !isEncoding(name) {
			keep = append(keep, name) // such as VOICE
		}
	}
	delete(p.Params, "TYPE")
	delete(p.Params, "")
	if len(keep) > 0 {
		p.Params["TYPE"] = keep
	}
	if err := e.setKind(p, c.Kind); err != nil {
		return err
	}
	e.replace(at, p)
	if part.Group == "" {
		return nil
	}
	others := slices.ContainsFunc(e.card.Parts, func(other contentline.Part) bool {
		return sameGroup(other, part.Group) && other.Prop != p && !strings.HasPrefix(other.Prop.Name, "X-")
	})
	if others { // the name is still right for them
		e.card.Parts[at] = contentline.NewPart(p)
		return nil
	}
	e.card.Keep(func(other contentline.Part) bool {
		return !sameGroup(other, part.Group) || other.Prop == nil || other.Prop.Name != "X-ABLABEL"
	})
	return nil
}

var typeNames = map[Kind]string{Home: "HOME", Work: "WORK", Mobile: "CELL", Fax: "FAX", Pager: "PAGER", Main: "MAIN", Other: "OTHER"}

func (e *editor) setKind(p *ical.Prop, kind Kind) error {
	if kind == "" {
		return nil
	}
	name, ok := typeNames[kind]
	if !ok {
		return invalid.New(phrase.BadRequest.Say())
	}
	if e.isNew {
		name = strings.ToLower(name)
	}
	p.Params["TYPE"] = append([]string{name}, p.Params["TYPE"]...)
	return nil
}

// --- postal addresses --------------------------------------------------------------

func (e *editor) addresses(c Change) error {
	left := len(e.before.Addresses)
	for _, change := range c.Addresses {
		var lines []string
		for l := range strings.SplitSeq(strings.ReplaceAll(change.Street, "\r", "\n"), "\n") {
			lines = append(lines, contentline.Line(l))
		}
		next := Address{Street: join("\n", lines...)}
		if utf8.RuneCountInString(next.Street) > maxText {
			return invalid.New(phrase.TooLong.Say())
		}
		for _, f := range []struct {
			to   *string
			from string
		}{{&next.City, change.City}, {&next.Region, change.Region}, {&next.Code, change.Code}, {&next.Country, change.Country}} {
			var err error
			if *f.to, err = line(f.from, maxText); err != nil {
				return err
			}
		}
		i := slices.IndexFunc(e.before.Addresses, func(old Address) bool { return change.ID != "" && old.ID == change.ID })
		at := -1
		var old Address
		if i >= 0 {
			old = e.before.Addresses[i]
			at = e.find(old.ID)
		}
		if change.Remove || next == (Address{}) {
			if at >= 0 {
				e.removeLine(at)
				left--
			}
			continue
		}
		var fields []string
		if at >= 0 {
			fields = split(e.reader.raw(e.card.Parts[at].Prop), ';')
		}
		for len(fields) < 7 {
			fields = append(fields, "")
		}
		changed := false
		for i, f := range [][2]string{2: {old.Street, next.Street}, 3: {old.City, next.City}, 4: {old.Region, next.Region}, 5: {old.Code, next.Code}, 6: {old.Country, next.Country}} {
			if f[0] != f[1] {
				changed = true
				fields[i] = contentline.Escape(f[1])
				if i == 2 { // the user has seen them all as the street
					fields[0], fields[1] = "", ""
				}
			}
		}
		value := strings.Join(fields, ";")
		if at < 0 {
			if err := e.add(contentline.NewProp("ADR", value), change.LabelChange, &left); err != nil {
				return err
			}
			continue
		}
		if changed {
			e.replace(at, withValue(e.card.Parts[at].Prop, value))
			e.forgetCopies(at, old, next)
		}
		if err := e.relabel(e.find(old.ID), old.Label, change.LabelChange); err != nil {
			return err
		}
	}
	return nil
}

// forgetCopies removes what repeats an address in another form and is wrong
// now: the address as printed on letters, and Apple's code of the country.
func (e *editor) forgetCopies(at int, old, next Address) {
	group := e.card.Parts[at].Group
	e.card.Keep(func(p contentline.Part) bool {
		switch {
		case p.Prop == nil:
			return true
		case p.Prop.Name == "LABEL":
			label, _ := e.reader.label("", p.Prop)
			return label.Kind != old.Kind
		case p.Prop.Name == "X-ABADR":
			return !sameGroup(p, group) || old.Country == next.Country
		}
		return true
	})
}

// --- what every contact needs --------------------------------------------------------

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

// --- versions ----------------------------------------------------------------------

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
