package vcard

import (
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Groups are written in two ways: as a vCard of their own that names its members, as Apple and
// version 4.0 do, or as a name in the CATEGORIES of each member, as Nextcloud does.

const (
	urn         = "urn:uuid:"
	appleKind   = "X-ADDRESSBOOKSERVER-KIND"
	appleMember = "X-ADDRESSBOOKSERVER-MEMBER"
)

// Ref returns a UID in the way in which groups name it, to compare them.
func Ref(uid string) string {
	uid = strings.TrimSpace(uid)
	if len(uid) >= len(urn) && strings.EqualFold(uid[:len(urn)], urn) {
		uid = uid[len(urn):]
	}
	return strings.ToLower(uid)
}

func member(text string) string {
	text = cut(contentline.Line(text), maxEntry)
	if len(text) > len(mailScheme) && strings.EqualFold(text[:len(mailScheme)], mailScheme) {
		return mailScheme + text[len(mailScheme):]
	}
	return Ref(text)
}

// MailMember returns the address of a member that is no contact.
func MailMember(member string) (addr string, ok bool) { return strings.CutPrefix(member, mailScheme) }

// GroupChange is what should be different in a group.
type GroupChange struct {
	Name *string
	// Add and Remove have the UIDs of contacts, as they are in their vCards.
	Add, Remove []string
}

// CreateGroup writes a new group as Apple does, which others understand, too.
func CreateGroup(uid string, c GroupChange, now time.Time) (string, error) {
	card := &contentline.Component{Name: contentline.Card}
	for _, p := range [][2]string{{"VERSION", "3.0"}, {"PRODID", "-//Scrinium//Scrinium//EN"}, {"UID", uid}, {appleKind, "group"}} {
		card.Add(contentline.NewProp(p[0], p[1]))
	}
	if c.Name == nil {
		return "", invalid.New(phrase.GroupNeedsName.Say())
	}
	return (&editor{card: card, before: &Card{}}).group(c, now)
}

// EditGroup changes a group, and leaves everything else in it as it is.
func EditGroup(data string, c GroupChange, now time.Time) (string, error) {
	if len(data) > maxSize {
		return "", ErrTooLarge
	}
	card, err := contentline.Read(data, contentline.Card)
	if err != nil {
		return "", ErrNotEditable
	}
	e := &editor{card: card, before: readCard(card)}
	if !e.before.Group || isOld(card) {
		return "", ErrNotEditable
	}
	e.isNew = strings.TrimSpace(card.Value("VERSION")) == "4.0"
	return e.group(c, now)
}

func (e *editor) group(c GroupChange, now time.Time) (string, error) {
	if c.Name != nil {
		name, err := line(*c.Name, maxText)
		if err != nil {
			return "", err
		}
		if name == "" {
			return "", invalid.New(phrase.GroupNeedsName.Say())
		}
		e.put(e.shown("FN"), "FN", contentline.Escape(name))
		if at := e.shown("N"); at >= 0 || !e.isNew {
			e.put(at, "N", contentline.Escape(name)+";;;;")
		}
	}
	isMember := func(p contentline.Part) bool { return p.Prop.Name == "MEMBER" || p.Prop.Name == appleMember }
	if len(c.Remove) > 0 {
		gone := map[string]bool{}
		for _, uid := range c.Remove {
			gone[Ref(uid)] = true
		}
		e.removeWhere(func(p contentline.Part) bool { return isMember(p) && gone[member(e.reader.text(p.Prop))] })
	}
	there := map[string]bool{}
	name := "MEMBER"
	if e.card.Get(appleKind) != nil || !e.isNew && e.card.Get("KIND") == nil {
		name = appleMember
	}
	last := len(e.card.Parts)
	for i, p := range e.card.Parts {
		if p.Prop != nil && isMember(p) {
			there[member(e.reader.text(p.Prop))] = true
			name, last = p.Prop.Name, i+1
		}
	}
	var added []contentline.Part
	for _, uid := range c.Add {
		if ref := Ref(uid); ref != "" && !there[ref] {
			there[ref] = true
			value := strings.TrimSpace(uid)
			if len(ref) == len(value) { // without the scheme
				value = urn + value
			}
			added = append(added, contentline.NewPart(contentline.NewProp(name, value)))
		}
	}
	if len(there) > maxMembers {
		return "", invalid.New(phrase.TooLong.Say())
	}
	e.card.Parts = slices.Insert(slices.Clone(e.card.Parts), last, added...)
	e.stamp(now)
	return e.card.String(), nil
}

// CategoryChange is about one name in the CATEGORIES of a contact.
type CategoryChange struct {
	Name   string
	Remove bool
}

func (e *editor) categories(c Change) error {
	if c.Category == nil {
		return nil
	}
	name, err := line(c.Category.Name, maxText)
	if err != nil {
		return err
	}
	if name == "" {
		return invalid.New(phrase.GroupNeedsName.Say())
	}
	there := slices.Contains(readCard(e.card).Categories, name)
	switch {
	case !there && !c.Category.Remove:
		if at := slices.IndexFunc(e.card.Parts, func(p contentline.Part) bool {
			return p.Prop != nil && p.Prop.Name == "CATEGORIES" && strings.TrimSpace(p.Prop.Value) != "" && !hasEncoding(p.Prop, "QUOTED-PRINTABLE")
		}); at >= 0 {
			e.put(at, "CATEGORIES", e.card.Parts[at].Prop.Value+","+contentline.Escape(name))
			return nil
		}
		e.card.Insert(e.behind("CATEGORIES"), contentline.NewPart(contentline.NewProp("CATEGORIES", contentline.Escape(name))))
	case there && c.Category.Remove:
		empty := map[*ical.Prop]bool{}
		for i, p := range e.card.Parts {
			if p.Prop == nil || p.Prop.Name != "CATEGORIES" {
				continue
			}
			names := split(e.reader.raw(p.Prop), ',')
			left := slices.DeleteFunc(slices.Clone(names), func(s string) bool { return contentline.Line(e.reader.unescape(s)) == name })
			if len(left) == 0 {
				empty[p.Prop] = true
			} else if len(left) < len(names) {
				e.put(i, "CATEGORIES", strings.Join(left, ","))
			}
		}
		e.removeWhere(func(p contentline.Part) bool { return empty[p.Prop] })
	}
	return nil
}
