package vcard

import (
	"cmp"
	"slices"
	"strings"

	"github.com/emersion/go-ical"

	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/phrase"
)

// ReadFile takes a file with any number of contacts apart. Version 2.1 becomes
// 3.0. The rest stays as it is, apart from what servers insist on.
func ReadFile(data string) (out contentline.Contents) {
	for _, b := range contentline.Take(data, "", contentline.Card)[0].Blocks {
		card, err := contentline.Read(b.Text, contentline.Card)
		problem := func(reason phrase.Phrase) {
			p := contentline.Problem{Line: b.Line, Reason: reason.Say()}
			if card != nil {
				p.Title = cut(readCard(card).Name, 100)
			}
			out.Problems = append(out.Problems, p)
		}
		switch {
		case err != nil || b.Broken:
			card, _ = contentline.Read(b.Text+"\r\nEND:"+contentline.Card, contentline.Card)
			problem(phrase.ImportDamaged)
			continue
		case len(b.Text) > maxSize:
			problem(phrase.ImportTooLarge)
			continue
		}
		if reason := complete(card); reason != nil {
			problem(*reason)
			continue
		}
		c := readCard(card)
		entry := contentline.Entry{UID: c.UID, Title: cut(c.Name, 100)}
		if entry.UID == "" {
			entry.UID, entry.Invented = print(card).UID(), true
			card.Set(contentline.NewProp("UID", entry.UID))
		}
		entry.Text = card.String()
		entry.Print, _ = Print(entry.Text) // writing it may have changed details
		out.Entries = append(out.Entries, entry)
	}
	return out
}

// complete makes a card that every server takes, or says why it cannot.
func complete(card *contentline.Component) *phrase.Phrase {
	if slices.ContainsFunc(card.Parts, func(p contentline.Part) bool { return p.Prop == nil }) {
		return &phrase.ImportDamaged
	}
	if isOld(card) {
		e := &editor{card: card, before: readCard(card), ids: map[*ical.Prop]string{}}
		if e.upgrade() != nil {
			return &phrase.ImportOldCard
		}
	}
	c := readCard(card)
	if c.Name == "" {
		return &phrase.ImportEmpty
	}
	if strings.TrimSpace(card.Value("FN")) == "" {
		card.Set(contentline.TextProp("FN", c.Name))
	}
	if card.Get("VERSION") == nil {
		card.Insert(0, contentline.NewPart(contentline.NewProp("VERSION", "3.0")))
	}
	if card.Get("N") == nil && strings.TrimSpace(card.Value("VERSION")) != "4.0" {
		card.Add(contentline.NewProp("N", ";;;;"))
	}
	return nil
}

// Print is the same for two contacts that say the same. When they were written
// does not count.
func Print(data string) (sum contentline.Print, ok bool) {
	card, err := contentline.Read(data, contentline.Card)
	if err != nil {
		return sum, false
	}
	return print(card), true
}

func print(card *contentline.Component) contentline.Print {
	return card.Fingerprint(
		func(name string) bool { return slices.Contains([]string{"PRODID", "REV", "VERSION"}, name) },
		func(string) bool { return false })
}

// WithUID gives a contact another UID.
func WithUID(data, uid string) string {
	card, err := contentline.Read(data, contentline.Card)
	if err != nil {
		return data
	}
	card.Set(contentline.NewProp("UID", uid))
	return card.String()
}

// Traits returns what tells a contact without a UID apart from others: the name
// together with each address and number. Two contacts are the same person if
// they share one.
func Traits(data string) (out []string) {
	c, err := Parse(data)
	if err != nil || c.Group {
		return nil
	}
	name := strings.ToLower(cmp.Or(c.fullName(), c.Name))
	for _, e := range c.Emails {
		out = append(out, name+"\n"+strings.ToLower(e.Value))
	}
	for _, e := range c.Phones {
		digits := strings.Map(func(r rune) rune {
			if r < '0' || r > '9' {
				return -1
			}
			return r
		}, e.Value)
		// Without the country or the zero before the city.
		if len(digits) >= 4 {
			out = append(out, name+"\n"+digits[max(0, len(digits)-8):])
		}
	}
	return out
}

// ForFile returns a contact as it stands in a file with others, or nothing if
// it is none.
func ForFile(data string) string {
	card, err := contentline.Read(data, contentline.Card)
	if err != nil {
		return ""
	}
	return card.String()
}
