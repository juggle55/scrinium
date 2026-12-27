package vcard

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"
)

func merge(t *testing.T, keep, other string, take Take) (*Card, string, []string) {
	t.Helper()
	out, dropped, err := Merge(keep, other, "new-uid", take, editTime)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, keep, other)
	}
	return parse(t, out), out, dropped
}

func values(list []Entry) string {
	var out []string
	for _, e := range list {
		out = append(out, strings.TrimSpace(e.Value+" "+string(e.Kind)+e.Text))
	}
	return strings.Join(out, "|")
}

// Two contacts of all programs, in both orders: nothing that Scrinium shows may be missing.
func TestMergeEveryone(t *testing.T) {
	all := programs(testPhoto())
	for _, a := range all {
		for _, b := range all {
			for _, take := range []Take{{}, {true, true, true, true, true, true}} {
				got, out, _ := merge(t, a.data, b.data, take)
				first, second := parse(t, a.data), parse(t, b.data)
				from := first
				if take.Name {
					from = second
				}
				if got.Name != from.Name || got.UID != first.UID && first.UID != "" {
					t.Errorf("%s + %s: name %q, UID %q", a.name, b.name, got.Name, got.UID)
				}
				for _, c := range []*Card{first, second} {
					for _, e := range c.Emails {
						if !strings.Contains(values(got.Emails), e.Value) {
							t.Errorf("%s + %s: %s is missing", a.name, b.name, e.Value)
						}
					}
					for _, p := range c.Phones {
						if !slices.ContainsFunc(got.Phones, func(x Entry) bool { return x.Value == p.Value || SameNumber(x.Value, p.Value) }) {
							t.Errorf("%s + %s: %s is missing", a.name, b.name, p.Value)
						}
					}
					if len(got.Addresses) < len(c.Addresses) || len(got.Websites) < len(c.Websites) || !strings.Contains(got.Note, c.Note) || c.HasPhoto() && !got.HasPhoto() || c.Birthday != "" && got.Birthday == "" {
						t.Errorf("%s + %s: something is missing in\n%s", a.name, b.name, out)
					}
				}
				if strings.Count(out, "VERSION:") != 1 || strings.Count(out, "\r\nUID:") != 1 || strings.Count(out, "PHOTO") > 1 || strings.Count(out, "\r\nFN") != 1 {
					t.Errorf("%s + %s: twice\n%s", a.name, b.name, out)
				}
			}
		}
	}
}

func TestMerge(t *testing.T) {
	keep := card("VERSION:3.0", "N:Muster;Ada;;;", "FN:Ada Muster", "UID:1", "ORG:Firma;Einkauf", "BDAY:1990-12-10", "NOTE:Eins", "EMAIL;TYPE=WORK:ada@work.example", "TEL:0170 1234567",
		"item1.URL:https://a.example", "item1.X-ABLabel:Blog", "CATEGORIES:Chor", "X-OWN:1", "X-ABShowAs:COMPANY", "GENDER:F")
	other := card("VERSION:4.0", "FN:Dr. Ada M.", "N:M.;Ada;;Dr.;", "UID:2", "ORG:Verein", "BDAY:--1210", "NOTE:Zwei\\nZeilen", "EMAIL;TYPE=home:Ada@WORK.example", "item1.EMAIL:ada@home.example", "item1.X-ABLabel:Boot",
		"TEL;TYPE=cell:+49 170 1234567", "TEL:040 1", "NICKNAME:Adi", "TITLE:Chefin", "TITLE:Vorstand", "CATEGORIES:Chor,Verein", "X-OWN:1", "X-OWN:2", "item2.X-ABDATE:2001-01-01", "item2.X-ABLabel:Hochzeit",
		"item3.ADR:;;Weg 1;Kiel;;1;", "item3.X-ABADR:de", "GENDER:M", "IMPP:xmpp:ada@x.example", "PHOTO;VALUE=uri:https://x.example/a.png")
	got, out, dropped := merge(t, keep, other, Take{Organization: true})
	for what, pair := range map[string][2]string{
		"name": {got.Name, "Ada Muster"}, "organisation": {got.Affiliation(), "Verein"}, "birthday": {got.Birthday, "1990-12-10"}, "note": {got.Note, "Eins\n\nZwei\nZeilen"}, "nickname": {got.Nickname, "Adi"},
		"title": {got.Title, "Chefin"}, "emails": {values(got.Emails), "ada@work.example work|ada@home.example Boot"}, "phones": {values(got.Phones), "0170 1234567|040 1"},
		"websites": {values(got.Websites), "https://a.example Blog"}, "groups": {strings.Join(got.Categories, "|"), "Chor|Verein"}, "address": {got.Addresses[0].Street + got.Addresses[0].City, "Weg 1Kiel"},
		"dropped": {strings.Join(dropped, "|"), "TITLE: Vorstand|GENDER: M"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s: %q, want %q", what, pair[0], pair[1])
		}
	}
	for line, n := range map[string]int{"X-OWN:1": 1, "X-OWN:2": 1, "GENDER:F": 1, "IMPP:xmpp:ada@x.example": 1, "PHOTO;VALUE=uri:https://x.example/a.png": 1, "UID:1": 1, "UID:2": 0, "X-ABADR": 0} {
		if strings.Count(out, line) != n {
			t.Errorf("%s: %d times, want %d\n%s", line, strings.Count(out, line), n, out)
		}
	}
	// A name of its own stays with its line, in a group that nobody else has.
	for _, l := range []string{"X-ABDATE:2001-01-01", "X-ABLabel:Hochzeit"} {
		if i := strings.Index(out, l); i < 0 || !strings.HasPrefix(out[strings.LastIndex(out[:i], "\n")+1:], "item2.") {
			t.Errorf("%s: %s", l, out)
		}
	}
	got, _, _ = merge(t, keep, other, Take{Name: true, Birthday: true})
	if got.Name != "Dr. Ada M." || got.Last != "M." || got.Prefix != "Dr." || got.Birthday != "--12-10" || got.Organization != "Firma" || got.Department != "Einkauf" {
		t.Errorf("%+v", got)
	}
	// Merging again changes nothing.
	again, _, dropped := merge(t, out, other, Take{})
	if len(again.Emails) != 2 || len(again.Phones) != 2 || len(again.Addresses) != 1 || again.Note != "Eins\n\nZwei\nZeilen" {
		t.Errorf("again: %+v %q", again, dropped)
	}
	// The one with the photo gives it, unless both have one.
	red, blue := base64.StdEncoding.EncodeToString([]byte("\xff\xd8\xff\xe0red")), base64.StdEncoding.EncodeToString([]byte("\xff\xd8\xff\xe0blue"))
	a, b := card("VERSION:3.0", "FN:a", "PHOTO;ENCODING=b;TYPE=JPEG:"+red), card("VERSION:4.0", "FN:a", "PHOTO:data:image/jpeg;base64,"+blue)
	for _, tt := range []struct {
		keep, other string
		take        Take
		want        string
	}{{a, b, Take{}, "red"}, {a, b, Take{Photo: true}, "blue"}, {card("FN:a"), b, Take{}, "blue"}, {b, card("FN:a"), Take{Photo: true}, "blue"}} {
		got, _, _ := merge(t, tt.keep, tt.other, tt.take)
		if _, data := got.Photo(); !strings.HasSuffix(string(data), tt.want) {
			t.Errorf("photo %q, want %s", data, tt.want)
		}
	}
	// Someone without a name gets one.
	if got, _, _ := merge(t, card("EMAIL:a@b"), card("FN:Bo", "N:;Bo;;;"), Take{}); got.Name != "Bo" || got.UID != "new-uid" {
		t.Errorf("%+v", got)
	}
}

func TestSameNumber(t *testing.T) {
	for pair, want := range map[[2]string]bool{
		{"0170 1234567", "+49 170 1234567"}: true, {"0049 (170) 1234-567", "0170/1234567"}: true, {"110", "110"}: true, {"110", "0431 110"}: false, {"", ""}: false, {"x", "y"}: false,
		{"0170 1234567", "0170 1234568"}: false, {"+49 170 1234567", "+43 170 1234567"}: false,
	} {
		if got := SameNumber(pair[0], pair[1]); got != want {
			t.Errorf("%q: %v", pair, got)
		}
	}
}
