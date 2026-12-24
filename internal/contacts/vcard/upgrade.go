package vcard

import (
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
)

// upgrade turns version 2.1 into 3.0, because servers and other programs hardly
// understand the old one any more. If something were lost, it refuses.
func (e *editor) upgrade() error {
	old := reader{old: true}
	for i, part := range e.card.Parts {
		if part.Prop == nil { // no line of a contact, or another contact inside
			return ErrNotEditable
		}
		p := old.upgrade(part.Prop)
		e.ids[p] = e.ids[part.Prop]
		e.card.Parts[i] = contentline.GroupPart(part.Group, p)
	}
	if before, after := plain(*e.before), plain(*readCard(e.card)); !reflect.DeepEqual(before, after) {
		return ErrNotEditable
	}
	return nil
}

// plain removes the IDs, which depend on the version.
func plain(c Card) Card {
	for _, list := range []*[]Entry{&c.Emails, &c.Phones, &c.Websites} {
		*list = slices.Clone(*list)
		for i := range *list {
			(*list)[i].ID = ""
		}
	}
	c.Addresses = slices.Clone(c.Addresses)
	for i := range c.Addresses {
		c.Addresses[i].ID = ""
	}
	return c
}

// upgrade returns a property as version 3.0 writes it.
func (r *reader) upgrade(p *ical.Prop) *ical.Prop {
	out := &ical.Prop{Name: p.Name, Params: maps.Clone(p.Params), Value: r.raw(p)}
	binary := hasEncoding(p, "BASE64") || hasEncoding(p, "B")
	delete(out.Params, "ENCODING")
	delete(out.Params, "CHARSET")
	// What had no name was a type.
	bare := slices.DeleteFunc(slices.Clone(out.Params[""]), isEncoding)
	delete(out.Params, "")
	if len(bare) > 0 {
		out.Params["TYPE"] = append(slices.Clone(out.Params["TYPE"]), bare...)
	}
	if binary {
		out.Params.Set("ENCODING", "b")
		out.Value = strings.Join(strings.Fields(p.Value), "")
		return out
	}
	each := func(separator byte) {
		fields := split(out.Value, separator)
		for i, field := range fields {
			fields[i] = contentline.Escape(r.unescape(field))
		}
		out.Value = strings.Join(fields, string(separator))
	}
	switch p.Name {
	case "VERSION":
		out.Value = "3.0"
	case "N", "ADR", "ORG":
		each(';')
	case "FN", "NICKNAME", "TITLE", "ROLE", "NOTE", "LABEL", "MAILER", "EMAIL", "TEL", "UID", "X-ABLABEL":
		out.Value = contentline.Escape(r.unescape(out.Value))
	case "URL":
		out.Value = strings.ReplaceAll(contentline.Line(r.unescape(out.Value)), `\`, `\\`)
	default: // nobody knows what a ";" means there
		out.Value = strings.ReplaceAll(contentline.Clean(out.Value), "\n", `\n`)
	}
	return out
}
