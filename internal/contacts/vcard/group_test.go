package vcard

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/invalid"
)

// Groups as other programs write them.
var groups = map[string]string{
	"Apple": card("VERSION:3.0", "PRODID:-//Apple Inc.//iOS 18.0//EN", "N:Chor;;;;", "FN:Chor", "X-ADDRESSBOOKSERVER-KIND:group", "X-ADDRESSBOOKSERVER-MEMBER:urn:uuid:AB-1",
		"X-ADDRESSBOOKSERVER-MEMBER:urn:uuid:gone", "UID:G-1", "REV:2026-01-01T00:00:00Z"),
	"DAVx5":      card("VERSION:4.0", "UID:g", "FN:Chor", "KIND:group", "MEMBER:urn:uuid:ab-1", "MEMBER:urn:uuid:gone", "REV:20260101T000000Z"),
	"mixed":      card("VERSION:3.0", "UID:g", "N:Chor", "FN:Chor", "KIND:group", "MEMBER:ab-1", "MEMBER:URN:UUID:gone", "MEMBER:ab-1"),
	"a mail":     card("VERSION:4.0", "UID:g", "FN:Chor", "KIND:group", "MEMBER:urn:uuid:ab-1", "MEMBER:mailto:x@example.org", "MEMBER:urn:uuid:gone"),
	"no members": card("VERSION:3.0", "N:Chor", "FN:Chor", "X-ADDRESSBOOKSERVER-KIND:Group"),
}

func members(t *testing.T, data string) string {
	t.Helper()
	c := parse(t, data)
	if !c.Group || c.Name == "" {
		t.Fatalf("no group: %s", data)
	}
	return c.Name + ": " + strings.Join(c.Members, " ")
}

func TestEditGroups(t *testing.T) {
	for name, data := range groups {
		before := members(t, data)
		if want := map[string]string{"a mail": "Chor: ab-1 mailto:x@example.org gone", "no members": "Chor: "}[name]; before != want && (want != "" || before != "Chor: ab-1 gone") {
			t.Errorf("%s: %q", name, before)
		}
		change := func(data string, c GroupChange) string {
			t.Helper()
			out, err := EditGroup(data, c, editTime)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			return out
		}
		out := change(data, GroupChange{Name: ptr(" Chor;2 "), Add: []string{"New-1@scrinium", "AB-1", "urn:uuid:c", "new-1@SCRINIUM"}, Remove: []string{"GONE", "nobody"}})
		got := members(t, out)
		want := strings.Replace(strings.TrimSuffix(before, " gone"), "Chor:", "Chor;2:", 1)
		if name == "no members" {
			want = "Chor;2: new-1@scrinium ab-1 c"
		} else {
			want += " new-1@scrinium c"
		}
		if got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		// All members are written in the same way.
		if apple := strings.Contains(data, appleKind); strings.Contains(out, "\r\nMEMBER:") == apple || strings.Contains(out, appleMember) != apple {
			t.Errorf("%s: two ways to write:\n%s", name, out)
		}
		if !strings.Contains(out, ":urn:uuid:New-1@scrinium\r\n") || !strings.Contains(out, ":urn:uuid:c\r\n") {
			t.Errorf("%s: the UID has changed:\n%s", name, out)
		}
		// Nothing else changes.
		again := change(data, GroupChange{})
		if gone, added := differences(data, again); len(gone)+len(added) > 0 {
			t.Errorf("%s: %q %q", name, gone, added)
		}
	}
}

func TestCreateGroup(t *testing.T) {
	out, err := CreateGroup("g@scrinium", GroupChange{Name: ptr("Chor, alt"), Add: []string{"A", "b"}}, editTime)
	want := card("VERSION:3.0", "PRODID:-//Scrinium//Scrinium//EN", "UID:g@scrinium", "X-ADDRESSBOOKSERVER-KIND:group", `FN:Chor\, alt`, `N:Chor\, alt;;;;`,
		"X-ADDRESSBOOKSERVER-MEMBER:urn:uuid:A", "X-ADDRESSBOOKSERVER-MEMBER:urn:uuid:b", "REV:2026-12-24T10:00:00Z")
	if err != nil || out != want {
		t.Errorf("%v\n%s\nwant\n%s", err, out, want)
	}
	for _, name := range []*string{nil, ptr(" "), ptr(strings.Repeat("x", 301))} {
		var wrong *invalid.Error
		if _, err := CreateGroup("g", GroupChange{Name: name}, editTime); !errors.As(err, &wrong) {
			t.Errorf("%v", err)
		}
	}
	for _, data := range []string{"", card("VERSION:3.0", "FN:x"), card("VERSION:2.1", "FN:x", "KIND:group")} {
		if _, err := EditGroup(data, GroupChange{}, editTime); !errors.Is(err, ErrNotEditable) {
			t.Errorf("%q: %v", data, err)
		}
	}
	// A large one, there and back.
	var many []string
	for i := range 500 {
		many = append(many, fmt.Sprintf("%036d", i))
	}
	out, err = CreateGroup("g", GroupChange{Name: ptr("x"), Add: many}, editTime)
	if err != nil || !slices.Equal(parse(t, out).Members, many) {
		t.Errorf("500 members: %v", err)
	}
	if out, err = EditGroup(out, GroupChange{Remove: many[1:]}, editTime); err != nil || members(t, out) != "x: "+many[0] {
		t.Errorf("one member: %v", err)
	}
}

func TestCategories(t *testing.T) {
	set := func(data, name string, remove bool) string {
		t.Helper()
		return edit(t, data, Change{Category: &CategoryChange{name, remove}})
	}
	data := card("VERSION:3.0", "N:B;A;;;", "FN:A B", "UID:1", `CATEGORIES:Chor,Freunde\, alte,Chor`, "X-OWN:1", "CATEGORIES;LANGUAGE=de:Arbeit")
	if got := parse(t, data).Categories; !slices.Equal(got, []string{"Chor", "Freunde, alte", "Arbeit"}) {
		t.Errorf("%q", got)
	}
	for _, tt := range []struct {
		name        string
		remove      bool
		gone, added string
	}{
		{"Chor", true, `CATEGORIES:Chor,Freunde\, alte,Chor`, `CATEGORIES:Freunde\, alte`},
		{"Freunde, alte", true, `CATEGORIES:Chor,Freunde\, alte,Chor`, "CATEGORIES:Chor,Chor"},
		{"Arbeit", true, "CATEGORIES;LANGUAGE=de:Arbeit", ""},
		{"Neu; \\n", false, `CATEGORIES:Chor,Freunde\, alte,Chor`, `CATEGORIES:Chor,Freunde\, alte,Chor,Neu\; \\n`},
		{"Chor", false, "", ""}, {"Nichts", true, "", ""},
	} {
		out := set(data, tt.name, tt.remove)
		gone, added := differences(data, out)
		if strings.Join(gone, "|") != tt.gone || strings.Join(added, "|") != tt.added || slices.Contains(parse(t, out).Categories, tt.name) == tt.remove {
			t.Errorf("%s: %q %q", tt.name, gone, added)
		}
	}
	for _, p := range programs(testPhoto()) {
		out := set(p.data, "Ä,b", false)
		if !slices.Contains(parse(t, out).Categories, "Ä,b") {
			t.Errorf("%s:\n%s", p.name, out)
		}
		if out = set(out, "Ä,b", true); slices.Contains(parse(t, out).Categories, "Ä,b") {
			t.Errorf("%s: still there", p.name)
		}
	}
}
