package vcard

import (
	"encoding/base64"
	"slices"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/contentline"
)

// Take says what of the contact that goes is better than what the one that stays has. What only one
// of them has is always kept.
type Take struct {
	Name         bool `json:"name"`
	Nickname     bool `json:"nickname"`
	Organization bool `json:"organization"` // with the department
	Title        bool `json:"title"`
	Birthday     bool `json:"birthday"`
	Photo        bool `json:"photo"`
}

// inMerge are the lines that Merge knows. All others are copied.
var inMerge = map[string]bool{
	"VERSION": true, "UID": true, "PRODID": true, "REV": true, "KIND": true, "SORT-STRING": true, // of the other contact
	"N": true, "FN": true, "NICKNAME": true, "ORG": true, "TITLE": true, "BDAY": true, "NOTE": true, "EMAIL": true, "TEL": true, "URL": true, "ADR": true, "CATEGORIES": true,
	"PHOTO": true, "X-IMAGEHASH": true, "X-IMAGETYPE": true, "X-ABLABEL": true, "X-ABADR": true, "LABEL": true, // of lines that are written anew
}

// single are lines that a contact has once.
var single = map[string]bool{"GENDER": true, "ANNIVERSARY": true, "X-ANNIVERSARY": true, "X-GENDER": true, "X-ABSHOWAS": true, "X-SPOUSE": true, "X-MANAGER": true, "X-ASSISTANT": true}

// SameNumber compares two phone numbers by their digits. 0170 1234567 is +49 170 1234567.
func SameNumber(a, b string) bool {
	x, y := digits(a), digits(b)
	if len(x) < len(y) {
		x, y = y, x
	}
	return y != "" && (x == y || len(y) >= 7 && strings.HasSuffix(x, y))
}

// EndOfNumber is the same for all numbers that SameNumber finds equal.
func EndOfNumber(number string) string {
	d := digits(number)
	return d[max(0, len(d)-7):]
}

// digits leaves out zeros at the start, which only some write.
func digits(number string) string { return strings.TrimLeft(Digits(number), "0") }

// Digits are the digits of a phone number.
func Digits(number string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, number)
}

// Merge makes one contact of two: keep with everything that only other has. dropped is what has no
// place in it, for the user to see. uid is for a contact without one.
func Merge(keep, other, uid string, take Take, now time.Time) (text string, dropped []string, err error) {
	e, err := open(keep)
	if err != nil {
		return "", nil, err
	}
	o, err := open(other)
	if err != nil {
		return "", nil, err
	}
	mine, theirs := e.before, o.before
	c := Change{}
	choose := func(to **string, mine, theirs string, take bool) {
		if theirs != "" && theirs != mine && (mine == "" || take) {
			*to = &theirs
		}
	}
	unnamed := mine.fullName() == "" && contentline.Line(e.card.Value("FN")) == ""
	if theirs.Name != "" && (unnamed || take.Name) {
		var parts []string
		for _, p := range []string{theirs.Last, theirs.First, theirs.Middle, theirs.Prefix, theirs.Suffix} {
			parts = append(parts, contentline.Escape(p))
		}
		e.put(e.shown("N"), "N", strings.Join(parts, ";"))
		e.put(e.shown("FN"), "FN", contentline.Escape(theirs.Name))
		e.card.Remove("SORT-STRING")
		e.before = readCard(e.card)
	}
	choose(&c.Nickname, mine.Nickname, theirs.Nickname, take.Nickname)
	choose(&c.Title, mine.Title, theirs.Title, take.Title)
	choose(&c.Birthday, mine.Birthday, theirs.Birthday, take.Birthday)
	if theirs.Affiliation() != "" && theirs.Affiliation() != mine.Affiliation() && (mine.Affiliation() == "" || take.Organization) {
		c.Organization, c.Department = &theirs.Organization, &theirs.Department
	}
	switch {
	case theirs.Note == "" || strings.Contains(mine.Note, theirs.Note):
	case strings.Contains(theirs.Note, mine.Note):
		c.Note = &theirs.Note
	default:
		both := mine.Note + "\n\n" + theirs.Note
		c.Note = &both
	}
	if contentType, data := theirs.Photo(); contentType != "" && (take.Photo || !mine.HasPhoto()) {
		encoded := base64.StdEncoding.EncodeToString(data)
		c.Photo = &encoded
	}

	for _, list := range []struct {
		to           *[]EntryChange
		mine, theirs []Entry
		same         func(a, b string) bool
	}{{&c.Emails, mine.Emails, theirs.Emails, strings.EqualFold}, {&c.Phones, mine.Phones, theirs.Phones, SameNumber}, {&c.Websites, mine.Websites, theirs.Websites, strings.EqualFold}} {
		for _, x := range list.theirs {
			if !slices.ContainsFunc(list.mine, func(old Entry) bool { return old.Value == x.Value || list.same(old.Value, x.Value) }) {
				*list.to = append(*list.to, EntryChange{Value: x.Value, LabelChange: LabelChange{x.Kind, x.Text}})
			}
		}
	}
	for _, x := range theirs.Addresses {
		if !slices.ContainsFunc(mine.Addresses, func(old Address) bool {
			return old.Street == x.Street && old.City == x.City && old.Region == x.Region && old.Code == x.Code && old.Country == x.Country
		}) {
			c.Addresses = append(c.Addresses, AddressChange{Street: x.Street, City: x.City, Region: x.Region, Code: x.Code, Country: x.Country, LabelChange: LabelChange{x.Kind, x.Text}})
		}
	}
	for _, name := range theirs.Categories {
		if err := e.categories(Change{Category: &CategoryChange{Name: name}}); err != nil {
			return "", nil, err
		}
	}
	dropped = e.copyRest(o)
	text, err = e.edit(uid, c, now)
	return text, dropped, err
}

// copyRest adds the lines that Scrinium does not know, and returns those that have no place.
func (e *editor) copyRest(o *editor) (dropped []string) {
	drop := func(p contentline.Part) {
		if text := contentline.Line(o.reader.text(p.Prop)); text != "" {
			dropped = append(dropped, cut(p.Prop.Name+": "+text, maxText))
		}
	}
	// A contact shows the first of several titles and the like.
	for _, name := range []string{"NICKNAME", "TITLE", "ORG", "BDAY", "NOTE"} {
		shown := o.shown(name)
		for i, p := range o.card.Parts {
			if p.Prop != nil && p.Prop.Name == name && i != shown && p.Prop.Value != o.card.Parts[shown].Prop.Value {
				drop(p)
			}
		}
	}
	groups := map[string]string{} // their new names
	for _, p := range o.card.Parts {
		if p.Prop == nil {
			continue
		}
		linkOnly := p.Prop.Name == "PHOTO" && embedded(p.Prop) == ""
		if inMerge[p.Prop.Name] && !linkOnly {
			continue
		}
		there := func(same bool) bool {
			return slices.ContainsFunc(e.card.Parts, func(old contentline.Part) bool {
				return old.Prop != nil && old.Prop.Name == p.Prop.Name && (!same || old.Prop.Value == p.Prop.Value)
			})
		}
		if there(true) {
			continue
		}
		if (single[p.Prop.Name] || linkOnly) && there(false) {
			drop(p)
			continue
		}
		if p.Group != "" && strings.HasPrefix(p.Prop.Name, "X-") && o.describes(p) {
			continue // it says more about a line that is written anew
		}
		group := strings.ToLower(p.Group)
		if group != "" && groups[group] == "" {
			groups[group] = e.newGroup()
		}
		e.card.Insert(len(e.card.Parts), contentline.GroupPart(groups[group], p.Prop))
		if group == "" {
			continue
		}
		for _, label := range o.card.Parts {
			if label.Prop != nil && label.Prop.Name == "X-ABLABEL" && sameGroup(label, p.Group) && !e.labelled(groups[group]) {
				e.card.Insert(len(e.card.Parts), contentline.GroupPart(groups[group], contentline.NewProp("X-ABLabel", label.Prop.Value)))
			}
		}
	}
	return dropped
}

// describes tells whether the group of a line has one of those that Merge writes anew.
func (e *editor) describes(p contentline.Part) bool {
	return slices.ContainsFunc(e.card.Parts, func(x contentline.Part) bool {
		return x.Prop != nil && sameGroup(x, p.Group) && inMerge[x.Prop.Name] && !strings.HasPrefix(x.Prop.Name, "X-")
	})
}

func (e *editor) labelled(group string) bool {
	return slices.ContainsFunc(e.card.Parts, func(x contentline.Part) bool {
		return x.Prop != nil && strings.EqualFold(x.Prop.Name, "X-ABLABEL") && sameGroup(x, group)
	})
}
