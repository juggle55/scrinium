package contacts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
)

// duplicates describes what looks the same: "Ada=Ada M.: email phone".
func (b *bench) duplicates() string {
	b.T.Helper()
	ctx := context.Background()
	list, err := b.store.Duplicates(ctx, 1)
	if err != nil {
		b.T.Fatal(err)
	}
	contacts, err := b.store.Contacts(ctx, 1)
	if err != nil {
		b.T.Fatal(err)
	}
	name := func(id int64) string {
		return contacts[slices.IndexFunc(contacts, func(c Contact) bool { return c.ID == id })].Name
	}
	var out []string
	for _, d := range list {
		names := []string{name(d.Contact), name(d.Other)}
		slices.Sort(names)
		same := fmt.Sprint(d.Same)
		out = append(out, strings.Join(names, "=")+": "+same[1:len(same)-1])
	}
	slices.Sort(out)
	return strings.Join(out, "|")
}

func TestFindDuplicates(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.SetBook("alice", "a", "A")
	sim.SetBook("alice", "b", "B")
	sim.SetBook("alice", "r", "Only to read")
	sim.SetReadOnly("alice", "r")
	put := func(book, uid, name string, lines ...string) {
		sim.Put("alice", book, uid, davtest.Contact(uid, name, lines...))
	}
	put("a", "1", "Ada Muster", "EMAIL:ada@x.example", "TEL:0170 1234567")
	put("b", "2", "muster, ada", "EMAIL:ADA@x.example", "TEL:+49 170 1234567", "TEL:+49 170 1234567")
	put("a", "3", "Bo", "TEL:0431 99887")
	put("a", "4", "Bö")
	put("a", "5", "Cy", "TEL:0431 99887")
	put("a", "6", "Dora", "TEL:110")
	put("a", "7", "Emil", "TEL:0431 110")
	put("r", "8", "Ada Muster", "EMAIL:ada@x.example")
	for i := range 6 { // a company
		put("a", fmt.Sprint("f", i), fmt.Sprint("F", i), "TEL:030 5550", "EMAIL:info@f.example")
	}
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.Wait("all", func() bool { return b.Count(`SELECT COUNT(*) FROM contacts`) == 14 })
	b.Settle()
	const want = "Ada Muster=muster, ada: email phone name|Bo=Bö: name|Bo=Cy: phone"
	if got := b.duplicates(); got != want {
		t.Errorf("%q, want %q", got, want)
	}
	list, err := b.store.Duplicates(context.Background(), 1)
	if err != nil || len(list[0].Same) != 3 {
		t.Errorf("the most alike is not the first: %+v %v", list, err)
	}
	editor := NewEditor(b.store, b.Sync)
	if err := editor.NotTheSame(context.Background(), 1, list[0].Other, list[0].Contact); err != nil {
		t.Fatal(err)
	}
	if got := b.duplicates(); got != "Bo=Bö: name|Bo=Cy: phone" {
		t.Errorf("after one is not the same: %q", got)
	}
	if list, err := b.store.Duplicates(context.Background(), 2); err != nil || len(list) != 0 {
		t.Errorf("others: %+v %v", list, err)
	}
}

func TestMergeContacts(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		t := b.T
		ctx := context.Background()
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		b.server.MakeAddressBook(t, "Book 2")
		b.Now(1)
		second := b.CollectionID("Book 2")
		b.Settle()
		stamp := fmt.Sprint(time.Now().UnixNano())
		b.put("a.vcf", davtest.Contact("a"+stamp, "Ada", "EMAIL:ada@x.example", "NOTE:Eins", "X-OWN:1"))
		b.Now(1)
		b.Settle()
		ada := b.contact("Ada")
		saved, err := b.editor.Create(ctx, 1, NewContact{second, vcard.Change{FirstName: ptr("Ada"), LastName: ptr("M."), Birthday: ptr("1990-12-10"), Note: ptr("Zwei"),
			Emails: []vcard.EntryChange{{Value: "ada@home.example"}}}})
		must(err)
		other := saved.Contact
		only, err := b.editor.CreateGroup(ctx, 1, NewGroup{b.book, "Only the other", []int64{other.ID}})
		must(err)
		_, err = b.editor.CreateGroup(ctx, 1, NewGroup{b.book, "Both", []int64{ada.ID, other.ID}})
		must(err)
		before := b.groups(1)
		merger := Merger{Keep: ada.ID, KeepETag: ada.ETag, Remove: other.ID, RemoveETag: other.ETag, Take: vcard.Take{Name: true}}

		preview, err := b.editor.PreviewMerge(ctx, 1, merger)
		must(err)
		if c := preview.Contact; c.Name != "Ada M." || c.Birthday != "1990-12-10" || c.Note != "Eins\n\nZwei" || len(c.Emails) != 2 || c.ID != ada.ID || preview.Dropped == nil {
			t.Errorf("preview %+v", preview)
		}
		if got := b.names(1); got != "Ada,Ada M." {
			t.Errorf("the preview has changed something: %s", got)
		}
		merged, err := b.editor.Merge(ctx, 1, merger)
		must(err)
		if c := merged.Contact; c.Name != "Ada M." || c.Note != "Eins\n\nZwei" || merged.Undo == "" || len(merged.Warning) > 0 {
			t.Errorf("%+v", merged)
		}
		b.check("Ada M.")
		if got := b.groups(1); got != "Both: Ada M.|Only the other: Ada M." {
			t.Errorf("groups: %s", got)
		}

		if _, err := b.editor.UndoMerge(ctx, 2, merged.Undo); !errors.Is(err, davstore.ErrUndoTooLate) {
			t.Errorf("undo by someone else: %v", err)
		}
		warning, err := b.editor.UndoMerge(ctx, 1, merged.Undo)
		must(err)
		b.check("Ada,Ada M.")
		if got := b.groups(1); got != before || len(warning) > 0 {
			t.Errorf("after undo: %s, before %s (%v)", got, before, warning)
		}
		back := b.contact("Ada")
		if back.Note != "Eins" || len(back.Emails) != 1 || b.contact("Ada M.").Birthday != "1990-12-10" {
			t.Errorf("after undo: %+v", back)
		}
		if _, err := b.editor.UndoMerge(ctx, 1, merged.Undo); !errors.Is(err, davstore.ErrUndoTooLate) {
			t.Errorf("undo twice: %v", err)
		}

		// Someone else changes one of them: nothing happens, whichever it is.
		ada, other = b.contact("Ada"), b.contact("Ada M.")
		b.put("a.vcf", davtest.Contact("a"+stamp, "Ada", "EMAIL:ada@x.example", "NOTE:Neu"))
		for _, m := range []Merger{{Keep: ada.ID, KeepETag: ada.ETag, Remove: other.ID, RemoveETag: other.ETag}, {Keep: ada.ID, KeepETag: "old", Remove: other.ID, RemoveETag: other.ETag}, {Keep: other.ID, KeepETag: other.ETag, Remove: ada.ID, RemoveETag: "old"}} {
			_, err := b.editor.Merge(ctx, 1, m)
			b.conflict("changed", err)
		}
		b.check("Ada,Ada M.")
		if b.contact("Ada").Note != "Neu" {
			t.Error("the change of the other program is lost")
		}

		// Someone changes the one that goes, after the other one was read: both stay.
		ada, other = b.contact("Ada"), b.contact("Ada M.")
		b.server.Do(t, "DELETE", b.path+"a.vcf", "")
		merged, err = b.editor.Merge(ctx, 1, Merger{Keep: other.ID, KeepETag: other.ETag, Remove: ada.ID, RemoveETag: ada.ETag})
		must(err) // it was gone already
		if c := merged.Contact; c.Name != "Ada M." || !strings.Contains(c.Note, "Neu") {
			t.Errorf("%+v", merged)
		}
		b.check("Ada M.")
		for what, m := range map[string]Merger{"itself": {Keep: other.ID, KeepETag: merged.Contact.ETag, Remove: other.ID, RemoveETag: merged.Contact.ETag}, "a group": {Keep: other.ID, KeepETag: merged.Contact.ETag, Remove: only}} {
			if _, err := b.editor.Merge(ctx, 1, m); err == nil {
				t.Errorf("merged with %s", what)
			}
		}
		b.check("Ada M.")
	})
}

// If the other one cannot be deleted, nothing is lost, and the user hears of it.
func TestMergeHalf(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.SetBook("alice", "a", "A")
	sim.Put("alice", "a", "1", davtest.Contact("1", "Ada", "TEL:1"))
	sim.Put("alice", "a", "2", davtest.Contact("2", "Ada", "TEL:2"))
	proxy := davtest.NewProxy(t, sim.AsServer("alice"))
	b := newBench(t, proxy.Through)
	b.Login(1, "alice", davtest.SimPassword)
	b.Wait("both", func() bool { return b.Count(`SELECT COUNT(*) FROM contacts`) == 2 })
	b.Settle()
	list, err := b.store.Duplicates(context.Background(), 1)
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	keep, _ := b.store.Contact(context.Background(), 1, list[0].Contact)
	other, _ := b.store.Contact(context.Background(), 1, list[0].Other)
	proxy.Break("DELETE", "")
	merged, err := NewEditor(b.store, b.Sync).Merge(context.Background(), 1, Merger{Keep: keep.ID, KeepETag: keep.ETag, Remove: other.ID, RemoveETag: other.ETag})
	if err != nil || len(merged.Contact.Phones) != 2 || len(merged.Warning) == 0 || merged.Undo != "" {
		t.Errorf("%+v %v", merged, err)
	}
	if n := b.Count(`SELECT COUNT(*) FROM contacts`); n != 2 {
		t.Errorf("%d contacts", n)
	}
}

func TestFindManyDuplicates(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.SetBook("alice", "a", "A")
	for i := range 5000 {
		sim.Put("alice", "a", fmt.Sprint(i), davtest.Contact(fmt.Sprint("u", i), fmt.Sprint("Vorname", i%4900, " Nachname"), fmt.Sprintf("EMAIL:a%d@x.example", i), fmt.Sprintf("TEL:+49 170 %07d", i), fmt.Sprintf("TEL:0431 %07d", i*7)))
	}
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.Wait("everything", func() bool { return b.Count(`SELECT COUNT(*) FROM contacts`) == 5000 })
	b.Settle()
	start := time.Now()
	list, err := b.store.Duplicates(context.Background(), 1)
	took := time.Since(start)
	t.Logf("%d of 5000 in %s", len(list), took)
	if err != nil || len(list) < 100 || took > 500*time.Millisecond {
		t.Errorf("%d in %s, %v", len(list), took, err)
	}
}
