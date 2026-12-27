package vcard

import (
	"encoding/base64"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/invalid"
)

var editTime = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

func edit(t *testing.T, data string, c Change) string {
	t.Helper()
	out, err := Edit(data, "new-uid", c, editTime)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// differences returns the lines that only one of the texts has, without the
// time of the change. Folds do not count.
func differences(before, after string) (gone, added []string) {
	lines := func(s string) []string {
		out := strings.Split(strings.ReplaceAll(strings.TrimSpace(s), "\r\n ", ""), "\r\n")
		return slices.DeleteFunc(out, func(l string) bool { return strings.HasPrefix(l, "REV:") })
	}
	was, is := lines(before), lines(after)
	for _, l := range was {
		if i := slices.Index(is, l); i >= 0 {
			is = slices.Delete(is, i, i+1)
		} else {
			gone = append(gone, l)
		}
	}
	return gone, is
}

func sameLines(got []string, want ...string) bool { return slices.Equal(got, want) }

// Changing one field changes nothing else, whoever has written the contact.
func TestEditKeepsTheRest(t *testing.T) {
	for _, p := range programs(testPhoto()) {
		if strings.Contains(p.data, "VERSION:2.1") {
			continue // see TestUpgrade
		}
		before := parse(t, p.data)
		entry := func(e Entry) EntryChange {
			return EntryChange{ID: e.ID, Value: e.Value, LabelChange: LabelChange{e.Kind, e.Text}}
		}
		for name, tt := range map[string]struct {
			change Change
			lines  []string // what may differ
			apply  func(*Card)
		}{
			"nothing":  {Change{}, nil, func(*Card) {}},
			"nickname": {Change{Nickname: ptr("Nick, x;y")}, []string{"NICKNAME"}, func(c *Card) { c.Nickname = "Nick, x;y" }},
			"title":    {Change{Title: ptr("Dr\\n")}, []string{"TITLE"}, func(c *Card) { c.Title = "Dr\\n" }},
			"note":     {Change{Note: ptr(" a\r\nb;,\\ 🧀 ")}, []string{"NOTE"}, func(c *Card) { c.Note = "a\nb;,\\ 🧀" }},
			"no note":  {Change{Note: ptr("")}, []string{"NOTE"}, func(c *Card) { c.Note = "" }},
			"birthday": {Change{Birthday: ptr("2001-02-03")}, []string{"BDAY"}, func(c *Card) { c.Birthday = "2001-02-03" }},
			"no year":  {Change{Birthday: ptr("--02-29")}, []string{"BDAY"}, func(c *Card) { c.Birthday = "--02-29" }},
			"company":  {Change{Organization: ptr("A;B, C")}, []string{"ORG"}, func(c *Card) { c.Organization = "A;B, C" }},
			"first name": {Change{FirstName: ptr("Neu")}, []string{"N", "FN"}, func(c *Card) {
				c.Name = strings.Replace(c.Name, c.First, "Neu", 1)
				c.First = "Neu"
			}},
			"phone": {Change{Phones: []EntryChange{func() EntryChange { e := entry(before.Phones[0]); e.Value = "+1; 2"; return e }()}}, []string{"TEL"},
				func(c *Card) { c.Phones[0].Value = "+1; 2" }},
			"kind": {Change{Phones: []EntryChange{func() EntryChange { e := entry(before.Phones[0]); e.Kind, e.Text = Fax, ""; return e }()}}, []string{"TEL"},
				func(c *Card) { c.Phones[0].Kind, c.Phones[0].Text = Fax, "" }},
			"remove phone": {Change{Phones: []EntryChange{{ID: before.Phones[1].ID, Remove: true}}}, []string{"TEL", "X-ABLABEL"},
				func(c *Card) { c.Phones = slices.Delete(c.Phones, 1, 2) }},
			"add website": {Change{Websites: []EntryChange{{Value: "https://new.example/?a,b;c", LabelChange: LabelChange{Work, ""}}}}, []string{"URL"},
				func(c *Card) {
					c.Websites = append(c.Websites, Entry{Value: "https://new.example/?a,b;c", Label: Label{Kind: Work}})
				}},
			"add named": {Change{Emails: []EntryChange{{Value: "neu@example.org", LabelChange: LabelChange{"", "Hütte"}}}}, []string{"EMAIL", "X-ABLABEL"},
				func(c *Card) {
					c.Emails = append(c.Emails, Entry{Value: "neu@example.org", Label: Label{Text: "Hütte"}})
				}},
		} {
			t.Run(p.name+", "+name, func(t *testing.T) {
				out := edit(t, p.data, tt.change)
				want, got := parse(t, p.data), parse(t, out)
				if want.UID == "" {
					want.UID = "new-uid"
				}
				tt.apply(want)
				if !reflect.DeepEqual(withoutIDs(got), withoutIDs(want)) {
					got.photo, want.photo = "", ""
					t.Errorf("got  %+v\nwant %+v", got, want)
				}
				gone, added := differences(p.data, out)
				for _, l := range append(gone, added...) {
					field, _, _ := strings.Cut(l, ":")
					field, _, _ = strings.Cut(field, ";")
					field = strings.ToUpper(field[strings.LastIndex(field, ".")+1:])
					if !slices.Contains(tt.lines, field) && l != "UID:new-uid" {
						t.Errorf("line %.100q differs", l)
					}
				}
			})
		}
	}
}

func TestEditLines(t *testing.T) {
	const v3, v4 = "VERSION:3.0", "VERSION:4.0"
	id := func(data string, i int) string { return parse(t, data).Phones[i].ID }
	name := []string{v3, "UID:1", "FN:Ada B", "N:B;Ada;;;"}
	with := func(lines ...string) string { return card(append(slices.Clone(name), lines...)...) }
	phones := with("item1.TEL;TYPE=CELL,VOICE:1", "item1.X-ABLabel:Boot", "item1.X-Other:x", "item2.TEL:2", "item2.EMAIL:a@b", "item2.X-ABLabel:Haus")
	home := with("item1.ADR;LABEL=x;TYPE=HOME:Fach 1;Hof;Weg 1;Kiel;;1;DE", "item1.X-ABADR:de", "LABEL;TYPE=HOME:Weg 1\\nKiel", "LABEL;TYPE=WORK:other")
	address := parse(t, home).Addresses[0]
	move := AddressChange{ID: address.ID, Street: address.Street, City: "Bonn", Code: "1", Country: "DE", LabelChange: LabelChange{Kind: Home}}
	abroad := move
	abroad.Street, abroad.Country = " Weg 2 \n\n  Hof, links", "FR"
	for _, tt := range []struct {
		what, data  string
		c           Change
		gone, added []string
	}{
		{"a line and its group", phones, Change{Phones: []EntryChange{{ID: id(phones, 0), Remove: true}}},
			[]string{"item1.TEL;TYPE=CELL,VOICE:1", "item1.X-ABLabel:Boot", "item1.X-Other:x"}, nil},
		{"a group for two", phones, Change{Phones: []EntryChange{{ID: id(phones, 1), Remove: true}}}, []string{"item2.TEL:2"}, nil},
		{"another kind", phones, Change{Phones: []EntryChange{{ID: id(phones, 0), Value: "1", LabelChange: LabelChange{Work, ""}}}},
			[]string{"item1.TEL;TYPE=CELL,VOICE:1", "item1.X-ABLabel:Boot"}, []string{"item1.TEL;TYPE=WORK,VOICE:1"}},
		{"another kind in a group for two", phones, Change{Phones: []EntryChange{{ID: id(phones, 1), Value: "2", LabelChange: LabelChange{Work, ""}}}},
			[]string{"item2.TEL:2"}, []string{"TEL;TYPE=WORK:2"}},
		{"an entry that is gone", phones, Change{Phones: []EntryChange{{ID: "x", Value: "3"}, {ID: "y", Remove: true}}}, nil, []string{"TEL:3"}},
		{"FN stays", card(v3, "UID:1", "FN:Mama", "N:B;Ada;;;"), Change{LastName: ptr("C")}, []string{"N:B;Ada;;;"}, []string{"N:C;Ada;;;"}},
		{"FN backwards", card(v3, "UID:1", "FN:B\\, Ada", "N:B;Ada;;;"), Change{LastName: ptr("C")}, []string{"FN:B\\, Ada", "N:B;Ada;;;"}, []string{"FN:C\\, Ada", "N:C;Ada;;;"}},
		{"several middle names", card(v3, "UID:1", "FN:Ada B", "N;SORT-AS=B:B;Ada;Eva,Ina;;", "SORT-STRING:B"), Change{FirstName: ptr("Bo")},
			[]string{"FN:Ada B", "N;SORT-AS=B:B;Ada;Eva,Ina;;", "SORT-STRING:B"}, []string{"FN:Bo B", "N:B;Bo;Eva,Ina;;"}},
		{"a company gets a person", card(v3, "UID:1", "FN:Firma", "ORG:Firma;X;Y", "N:;;;;"), Change{FirstName: ptr("Bo")}, []string{"FN:Firma", "N:;;;;"}, []string{"FN:Bo", "N:;Bo;;;"}},
		{"department", card(v3, "UID:1", "FN:Ada B", "N:B;Ada;;;", "ORG:Firma;X;Y"), Change{Department: ptr("Z")}, []string{"ORG:Firma;X;Y"}, []string{"ORG:Firma;Z"}},
		{"no organisation", card(v3, "UID:1", "FN:Ada B", "N:B;Ada;;;", "item1.ORG:Firma", "item1.X-ABLabel:x"), Change{Organization: ptr(" ")}, []string{"item1.ORG:Firma", "item1.X-ABLabel:x"}, nil},
		{"birthday 3.0", with(), Change{Birthday: ptr("--02-29")}, nil, []string{"BDAY;VALUE=date;X-APPLE-OMIT-YEAR=1604:1604-02-29"}},
		{"birthday 4.0", card(v4, "UID:1", "FN:Ada"), Change{Birthday: ptr("--02-29")}, nil, []string{"BDAY:--0229"}},
		{"kind 4.0", card(v4, "UID:1", "FN:Ada"), Change{Phones: []EntryChange{{Value: "tel:mailto:1", LabelChange: LabelChange{Mobile, ""}}}}, nil, []string{"TEL;TYPE=cell:mailto:1"}},
		{"needed lines", card("FN: ", "N:B;Ada;;;"), Change{}, []string{"FN: "}, []string{"VERSION:3.0", "FN:Ada B", "UID:new-uid"}},
		{"another city", home, Change{Addresses: []AddressChange{move}}, []string{"item1.ADR;LABEL=x;TYPE=HOME:Fach 1;Hof;Weg 1;Kiel;;1;DE", "LABEL;TYPE=HOME:Weg 1\\nKiel"},
			[]string{"item1.ADR;TYPE=HOME:Fach 1;Hof;Weg 1;Bonn;;1;DE"}},
		{"another country", home, Change{Addresses: []AddressChange{abroad}}, []string{"item1.ADR;LABEL=x;TYPE=HOME:Fach 1;Hof;Weg 1;Kiel;;1;DE", "item1.X-ABADR:de", "LABEL;TYPE=HOME:Weg 1\\nKiel"},
			[]string{`item1.ADR;TYPE=HOME:;;Weg 2\nHof\, links;Bonn;;1;FR`}},
		{"a new address", with(), Change{Addresses: []AddressChange{{City: "Bonn"}, {Street: " \n "}}}, nil, []string{"ADR:;;;Bonn;;;"}},
	} {
		out := edit(t, tt.data, tt.c)
		if gone, added := differences(tt.data, out); !sameLines(gone, tt.gone...) || !sameLines(added, tt.added...) {
			t.Errorf("%s:\ngone  %q\nadded %q", tt.what, gone, added)
		}
	}

	// The reader shows an entry once that is there twice.
	twice := with("EMAIL:a@b", "EMAIL;TYPE=HOME:A@b", "EMAIL:c@d")
	out := edit(t, twice, Change{Emails: []EntryChange{{ID: parse(t, twice).Emails[0].ID, Remove: true}}})
	if got := parse(t, out).Emails; len(got) != 1 || got[0].Value != "c@d" {
		t.Errorf("twice: %+v", got)
	}
}

func TestUpgrade(t *testing.T) {
	photo := testPhoto()
	for _, p := range programs(photo) {
		if !strings.Contains(p.data, "VERSION:2.1") {
			continue
		}
		before := parse(t, p.data)
		out := edit(t, p.data, Change{Nickname: ptr("x"), Phones: []EntryChange{{ID: before.Phones[0].ID, Value: "9", LabelChange: LabelChange{before.Phones[0].Kind, before.Phones[0].Text}}}})
		want, got := parse(t, p.data), parse(t, out)
		want.UID, want.Nickname, want.Phones[0].Value = "new-uid", "x", "9"
		if !reflect.DeepEqual(withoutIDs(got), withoutIDs(want)) {
			t.Errorf("%s:\n%s", p.name, out)
		}
		if strings.Contains(out, "QUOTED") || strings.Contains(out, "CHARSET") || strings.Contains(out, "BASE64") || !strings.Contains(out, "VERSION:3.0") {
			t.Errorf("%s is still old:\n%s", p.name, out)
		}
	}
	got := edit(t, card("VERSION:2.1", "N:B;A", "FN:A B", "UID:1", `X-ANDROID-CUSTOM;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:item/x;=C3=A4;1;=0A`, `NOTE:a,b\;c`, "LOGO;GIF;BASE64:AAAA", " AAAA", "TEL;PREF;WORK;FAX:1"), Change{})
	if gone, added := differences(got, card("VERSION:3.0", `N:B;A;;;`, "FN:A B", "UID:1", `X-ANDROID-CUSTOM:item/x;ä;1;\n`, `NOTE:a\,b\;c`, "LOGO;ENCODING=b;TYPE=GIF:AAAAAAAA", "TEL;TYPE=PREF,WORK,FAX:1")); len(gone) != 1 || gone[0] != "N:B;A" || len(added) != 1 {
		t.Errorf("%q %q", gone, added)
	}
	for _, line := range []string{"AGENT:\r\nBEGIN:VCARD\r\nFN:x\r\nEND:VCARD", "no line"} {
		if _, err := Edit(card("VERSION:2.1", "FN:x", line), "", Change{}, editTime); !errors.Is(err, ErrNotEditable) {
			t.Errorf("%q: %v", line, err)
		}
	}
}

func TestCreate(t *testing.T) {
	out, err := Create("1", Change{FirstName: ptr(" Zoë "), LastName: ptr("Ü;1"), Organization: ptr("F"), Emails: []EntryChange{{Value: "mailto:a@b", LabelChange: LabelChange{Work, ""}}, {}},
		Birthday: ptr("1990-12-10")}, editTime)
	if err != nil {
		t.Fatal(err)
	}
	want := card("VERSION:3.0", "PRODID:-//Scrinium//Scrinium//EN", `N:Ü\;1;Zoë;;;`, "ORG:F", "BDAY;VALUE=date:1990-12-10", "EMAIL;TYPE=WORK:a@b", `FN:Zoë Ü\;1`, "UID:1", "REV:2026-12-24T10:00:00Z")
	if out != want {
		t.Errorf("got %s\nwant %s", out, want)
	}
	for what, c := range map[string]Change{
		"empty": {}, "only a phone": {Phones: []EntryChange{{Value: "1"}}}, "long": {FirstName: ptr(strings.Repeat("x", 301))},
		"birthday": {FirstName: ptr("x"), Birthday: ptr("1990-02-30")}, "kind": {Emails: []EntryChange{{Value: "a@b", LabelChange: LabelChange{Kind: "x"}}}},
		"too many": {Emails: slices.Repeat([]EntryChange{{Value: "a@b"}}, maxList+1)}, "long note": {FirstName: ptr("x"), Note: ptr(strings.Repeat("ü", maxNote+1))},
	} {
		var wrong *invalid.Error
		if _, err := Create("1", c, editTime); !errors.As(err, &wrong) {
			t.Errorf("%s: %v", what, err)
		}
	}
	for what, c := range map[string]Change{"organisation": {Organization: ptr("x")}, "email": {Emails: []EntryChange{{Value: "x"}}}, "prefix": {Prefix: ptr("Dr.")}} {
		if out, err := Create("1", c, editTime); err != nil || parse(t, out).Name == "" {
			t.Errorf("%s: %v", what, err)
		}
	}
	// What was the only name cannot go. Other contacts may never have had one.
	data := card("FN:x", "EMAIL:a@b")
	var wrong *invalid.Error
	if _, err := Edit(data, "1", Change{Emails: []EntryChange{{ID: parse(t, data).Emails[0].ID}}}, editTime); !errors.As(err, &wrong) {
		t.Errorf("no name any more: %v", err)
	}
	edit(t, card("FN:x"), Change{Note: ptr("y")})
	for _, data := range []string{"", "x", card("FN:x", "KIND:group")} {
		if _, err := Edit(data, "1", Change{}, editTime); !errors.Is(err, ErrNotEditable) {
			t.Errorf("%q: %v", data, err)
		}
	}
}

func TestEditPhoto(t *testing.T) {
	photo := testPhoto()
	for _, p := range programs(base64.StdEncoding.EncodeToString([]byte("\xff\xd8\xff\xe0old photo"))) {
		out := edit(t, p.data, Change{Photo: &photo})
		got := parse(t, out)
		if contentType, data := got.Photo(); contentType != "image/png" || base64.StdEncoding.EncodeToString(data) != photo || strings.Count(out, "PHOTO") != 1 {
			t.Errorf("%s: %s, %d bytes", p.name, contentType, len(data))
		}
		if old := parse(t, p.data); len(got.Emails) != len(old.Emails) || len(got.Phones) != len(old.Phones) || got.Name != old.Name {
			t.Errorf("%s: something else has changed:\n%s", p.name, out)
		}
		if out = edit(t, out, Change{Photo: ptr("")}); strings.Contains(out, "PHOTO") || parse(t, out).HasPhoto() {
			t.Errorf("%s: still a photo:\n%s", p.name, out)
		}
	}
	// What belongs to the old one goes with it, and the line stays where it was.
	data := card("VERSION:3.0", "N:B;A;;;", "FN:A B", "UID:1", "PHOTO;X-ABCROP-RECTANGLE=ABClipRect_1&0&0&9&9&x==;ENCODING=b;TYPE=JPEG:/9j/", "X-IMAGEHASH:abc", "X-IMAGETYPE:PHOTO", "X-OWN:1", "TEL:1")
	added, gone := differences(edit(t, data, Change{Photo: &photo}), data)
	if len(gone) != 3 || len(added) != 1 || !strings.HasPrefix(added[0], "PHOTO;ENCODING=b;TYPE=PNG:") {
		t.Errorf("%q %q", gone, added)
	}
	if out := edit(t, card("VERSION:4.0", "FN:x"), Change{Photo: &photo}); !strings.Contains(strings.ReplaceAll(out, "\r\n ", ""), "PHOTO:data:image/png;base64,"+photo) {
		t.Errorf("version 4.0:\n%s", out)
	}
	for _, bad := range []string{"!", "AAAA", base64.StdEncoding.EncodeToString([]byte("<svg/>"))} {
		var wrong *invalid.Error
		if _, err := Edit(card("FN:x"), "1", Change{Photo: &bad}, editTime); !errors.As(err, &wrong) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestEditLimits(t *testing.T) {
	var b strings.Builder
	for i := range 200_000 {
		fmt.Fprintf(&b, "item%d.EMAIL:a@b\r\nitem%d.X-ABLabel:x\r\n", i, i)
	}
	data := card("FN:x", b.String()+"NOTE:"+strings.Repeat("x;", 100_000))
	start := time.Now()
	id := parse(t, data).Emails[0].ID
	out := edit(t, data, Change{Emails: []EntryChange{{ID: id, Remove: true}, {Value: "c@d", LabelChange: LabelChange{Text: "y"}}}, Note: ptr("")})
	if got := parse(t, out); len(got.Emails) != 1 || strings.Count(out, "X-ABLabel") != 1 {
		t.Errorf("%d addresses", len(got.Emails))
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %s", took)
	}
}

func TestStamp(t *testing.T) {
	first := edit(t, card("VERSION:4.0", "FN:x", "UID:1"), Change{})
	second := edit(t, first, Change{})
	if Stamp(first) == Stamp(second) || Stamp(first) != Stamp(strings.ReplaceAll(first, "\r\n", "\n")) {
		t.Errorf("%q %q", Stamp(first), Stamp(second))
	}
}

func FuzzEdit(f *testing.F) {
	for _, p := range programs(testPhoto()) {
		f.Add(p.data, "First", "a@b", "note\n;", 0, true)
	}
	f.Add(card("item1.TEL;TYPE=x:1", "item1.TEL:1", "ITEM1.X-ABLABEL:y", "ADR:a,b;;c\\nd;;;;", "FN:\\n"), "", "\\:", "", 1, false)
	f.Fuzz(func(t *testing.T, data, name, entry, note string, n int, remove bool) {
		before, err := Parse(data)
		if err != nil {
			return
		}
		c := Change{FirstName: &name, Note: &note, Emails: []EntryChange{{Value: entry, LabelChange: LabelChange{Kind: Home}}}}
		for _, list := range []struct {
			from []Entry
			to   *[]EntryChange
		}{{before.Emails, &c.Emails}, {before.Phones, &c.Phones}, {before.Websites, &c.Websites}} {
			if n >= 0 && n < len(list.from) {
				*list.to = append(*list.to, EntryChange{ID: list.from[n].ID, Remove: remove, Value: entry})
			}
		}
		if n >= 0 && n < len(before.Addresses) {
			c.Addresses = []AddressChange{{ID: before.Addresses[n].ID, Street: note, City: name}}
		}
		out, err := Edit(data, "uid", c, editTime)
		if err != nil {
			var wrong *invalid.Error
			if !errors.As(err, &wrong) && !errors.Is(err, ErrNotEditable) {
				t.Fatal(err)
			}
			return
		}
		after, err := Parse(out)
		if err != nil {
			t.Fatalf("cannot be read again: %v\n%q", err, out)
		}
		if after.First != contentline.Line(name) {
			t.Errorf("first name %q, want %q", after.First, name)
		}
		if want := strings.TrimSpace(contentline.Clean(strings.ReplaceAll(strings.ReplaceAll(note, "\r\n", "\n"), "\r", "\n"))); after.Note != want {
			t.Errorf("note %q, want %q", after.Note, want)
		}
		if after.Last != before.Last || after.Organization != before.Organization || after.Birthday != before.Birthday || after.photo != before.photo && !isOldText(data) {
			t.Errorf("something else has changed: %+v\n%+v", before, after)
		}
		if after.Name == "" || after.UID == "" {
			t.Errorf("name %q, UID %q", after.Name, after.UID)
		}
		if again, err := Edit(out, "uid", Change{}, editTime); err != nil {
			t.Errorf("cannot be changed again: %v", err)
		} else if gone, added := differences(out, again); len(gone)+len(added) > 0 {
			t.Errorf("nothing changes %q into %q", gone, added)
		}
	})
}

func isOldText(data string) bool {
	c, err := contentline.Read(data, contentline.Card)
	return err == nil && isOld(c)
}
