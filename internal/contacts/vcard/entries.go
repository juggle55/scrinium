package vcard

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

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
