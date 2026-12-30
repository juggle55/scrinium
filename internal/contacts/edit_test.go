package contacts

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/invalid"
)

// editBench has an address book "Book" on a server, behind a proxy. RustiCal
// makes a calendar with the birthdays from it, so no test of the calendar may
// use this name.
type editBench struct {
	*bench
	server *davtest.Proxy
	editor *Editor
	path   string // of the address book
	book   int64
}

// eachEditor runs a test against the simulation and the real servers.
func eachEditor(t *testing.T, test func(b *editBench)) {
	run := func(t *testing.T, s davtest.Server) {
		proxy := davtest.NewProxy(t, s)
		b := &editBench{bench: newBench(t, proxy.Through), server: proxy, path: s.MakeAddressBook(t, "Book")}
		b.Only = "Book"
		b.Login(1, s.Username, s.Password)
		b.editor = NewEditor(b.store, b.Sync)
		b.book = b.CollectionID("Book")
		b.Settle()
		test(b)
	}
	t.Run("Sim", func(t *testing.T) { run(t, davtest.NewSim(t).AsServer("alice")) })
	davtest.Each(t, "dave", run)
}

// check compares the copy with what the server has.
func (b *editBench) check(want string) {
	b.T.Helper()
	for _, when := range []string{"at once", "after the next sync"} {
		if got := b.names(1); got != want {
			b.T.Errorf("%s: %q, want %q", when, got, want)
		}
		b.Compare(when, b.server.Server)
		b.Now(1)
		b.Settle()
	}
}

func first(s string) vcard.Change { return vcard.Change{FirstName: &s} }

func ptr[T any](v T) *T { return &v }

func (b *editBench) create(c vcard.Change) Details {
	b.T.Helper()
	saved, err := b.editor.Create(context.Background(), 1, NewContact{b.book, c})
	if err != nil || len(saved.Warning) > 0 {
		b.T.Fatal(err, saved.Warning)
	}
	return saved.Contact
}

func (b *editBench) change(c Details, change ContactChange) (Saved, error) {
	change.ETag = c.ETag
	return b.editor.Change(context.Background(), 1, c.ID, change)
}

func (b *editBench) remove(c Details) (string, error) {
	return b.editor.Delete(context.Background(), 1, c.ID, c.ETag)
}

// put stores something on the server behind the back of Scrinium.
func (b *editBench) put(name, data string) {
	b.T.Helper()
	if status := b.server.Do(b.T, "PUT", b.path+name, data); status >= 300 {
		b.T.Fatalf("PUT: status %d", status)
	}
}

func (b *editBench) contact(name string) Details {
	b.T.Helper()
	list, err := b.store.Contacts(context.Background(), 1)
	if err != nil {
		b.T.Fatal(err)
	}
	for _, c := range list {
		if c.Name == name {
			d, err := b.store.Contact(context.Background(), 1, c.ID)
			if err != nil {
				b.T.Fatal(err)
			}
			return d
		}
	}
	b.T.Fatalf("%s is missing", name)
	return Details{}
}

func (b *editBench) conflict(what string, err error) *Details {
	b.T.Helper()
	var c *Conflict
	if !errors.As(err, &c) {
		b.T.Fatalf("%s: %v, want a conflict", what, err)
	}
	return c.Current
}

func TestEditContacts(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)
	eachEditor(t, func(b *editBench) {
		ctx := context.Background()
		note := "a\nb;c,d\\e 🧀 " + strings.Repeat("ü", 90)
		c := b.create(vcard.Change{FirstName: ptr("Geheim"), LastName: ptr("Ü;1"), Note: &note, Birthday: ptr("--02-29"), Organization: ptr("A, B"), Department: ptr("C"),
			Emails:    []vcard.EntryChange{{Value: "a@geheim.example", LabelChange: vcard.LabelChange{Kind: vcard.Work}}, {Value: "b@b", LabelChange: vcard.LabelChange{Text: "Boot"}}},
			Phones:    []vcard.EntryChange{{Value: "+49 170 1", LabelChange: vcard.LabelChange{Kind: vcard.Mobile}}},
			Websites:  []vcard.EntryChange{{Value: "https://example.org/?a,b;c"}},
			Addresses: []vcard.AddressChange{{Street: "Weg 1\nHof", City: "Köln", LabelChange: vcard.LabelChange{Kind: vcard.Home}}}})
		if c.Name != "Geheim Ü;1" || c.Note != note || c.Birthday != "--02-29" || c.Organization != "A, B" || c.Department != "C" || c.ETag == "" || c.AddressBookID != b.book ||
			len(c.Emails) != 2 || c.Emails[0].Kind != vcard.Work || c.Emails[1].Text != "Boot" || c.Phones[0].Kind != vcard.Mobile || c.Websites[0].Value != "https://example.org/?a,b;c" ||
			c.Addresses[0].Street != "Weg 1\nHof" {
			t.Errorf("created %+v", c)
		}
		b.check("Geheim Ü;1")

		saved, err := b.change(c, ContactChange{Change: vcard.Change{FirstName: ptr("Bo"), Emails: []vcard.EntryChange{{ID: c.Emails[1].ID, Remove: true}}}})
		if err != nil || saved.Contact.Name != "Bo Ü;1" || saved.Contact.Note != note || len(saved.Contact.Emails) != 1 || saved.Contact.ID != c.ID || saved.Contact.ETag == c.ETag {
			t.Fatalf("changed: %+v %v", saved, err)
		}
		b.check("Bo Ü;1")

		// With a photo and what Scrinium does not know.
		b.put("p.vcf", davtest.Contact("p", "Pia", photo(3000), "CATEGORIES:x,y", "item1.TEL:1", "item1.X-ABLabel:Boot", "X-OWN;X-P=1:z"))
		b.waitFor("Bo Ü;1,Pia")
		b.Settle()
		pia := b.contact("Pia")
		if saved, err = b.change(pia, ContactChange{Change: vcard.Change{Nickname: ptr("P")}}); err != nil || !saved.Contact.HasPhoto || saved.Contact.Phones[0].Text != "Boot" {
			t.Fatalf("with photo: %+v %v", saved, err)
		}
		if n := b.Count(`SELECT COUNT(*) FROM dav_objects WHERE data LIKE '%CATEGORIES:x,y%' AND data LIKE '%X-OWN;X-P=1:z%'`); n != 1 {
			t.Error("unknown fields are gone")
		}
		if contentType, data, err := b.store.Photo(ctx, 1, pia.ID); err != nil || contentType != "image/jpeg" || len(data) != 3000 {
			t.Errorf("photo: %s, %d bytes, %v", contentType, len(data), err)
		}
		// As long as the version allows, photos come back as they were sent.
		b.put("four.vcf", "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:four\r\nFN:Vier\r\nEND:VCARD\r\n")
		b.Now(1)
		b.Settle()
		picture := "\xff\xd8\xff\xe0" + strings.Repeat("photo;,", 9000)
		encoded := base64.StdEncoding.EncodeToString([]byte(picture))
		for _, name := range []string{"Vier", "Pia"} {
			c := b.contact(name)
			with, err := b.change(c, ContactChange{Change: vcard.Change{Photo: &encoded}})
			if err != nil || !with.Contact.HasPhoto {
				t.Fatalf("%s: %+v %v", name, with, err)
			}
			if _, data, err := b.store.Photo(ctx, 1, c.ID); err != nil || string(data) != picture {
				t.Errorf("%s: %d bytes, %v", name, len(data), err)
			}
			if name == "Pia" {
				saved = with
			} else {
				if without, err := b.change(with.Contact, ContactChange{Change: vcard.Change{Photo: ptr("")}}); err != nil || without.Contact.HasPhoto {
					t.Errorf("removed: %+v %v", without, err)
				} else if _, err := b.remove(without.Contact); err != nil {
					t.Error(err)
				}
			}
		}
		pia = b.contact("Pia")
		if _, _, err := b.store.Photo(ctx, 2, pia.ID); !errors.Is(err, davstore.ErrNotFound) {
			t.Errorf("photo of others: %v", err)
		}

		// Another address book.
		b.server.MakeAddressBook(b.T, "Book 2")
		b.Now(1)
		second := b.CollectionID("Book 2")
		b.Settle()
		moved, err := b.change(saved.Contact, ContactChange{AddressBookID: second, Change: first("Moved")})
		if err != nil || moved.Contact.AddressBookID != second || !moved.Contact.HasPhoto || len(moved.Warning) > 0 {
			t.Fatalf("moved: %+v %v", moved, err)
		}
		b.check("Bo Ü;1,Moved")
		_, err = b.change(saved.Contact, ContactChange{Change: first("x")})
		if current := b.conflict("the old one", err); current != nil {
			t.Errorf("the old one: %+v", current)
		}
		// Moving it back at once is how the browser undoes that. A server may remember the name of the file.
		for _, book := range []int64{saved.Contact.AddressBookID, second} {
			moved, err = b.change(moved.Contact, ContactChange{AddressBookID: book})
			if err != nil || moved.Contact.AddressBookID != book || !moved.Contact.HasPhoto || len(moved.Warning) > 0 {
				t.Fatalf("to %d: %+v %v", book, moved, err)
			}
			b.check("Bo Ü;1,Moved")
		}

		undo, err := b.remove(moved.Contact)
		if err != nil || undo == "" {
			t.Fatal(undo, err)
		}
		b.check("Bo Ü;1")
		if _, err := b.editor.Undo(ctx, 2, undo); !errors.Is(err, davstore.ErrUndoTooLate) {
			t.Errorf("someone else: %v", err)
		}
		back, err := b.editor.Undo(ctx, 1, undo)
		if err != nil || back.Contact.Name != "Moved" || !back.Contact.HasPhoto {
			t.Errorf("undo: %+v %v", back, err)
		}
		b.check("Bo Ü;1,Moved")
	})
	for _, secret := range []string{"geheim", "Geheim", "170"} {
		if strings.Contains(logged.String(), secret) {
			t.Errorf("the log contains %q", secret)
		}
	}
}

func TestEditConflicts(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		b.put("a.vcf", davtest.Contact("a", "Ada", "TEL:1", "TEL:2"))
		b.put("b.vcf", davtest.Contact("b", "Bo"))
		b.Now(1)
		b.waitFor("Ada,Bo")
		b.Settle()
		ada := b.contact("Ada")

		// Changed elsewhere, without Scrinium knowing it.
		b.put("a.vcf", davtest.Contact("a", "Elsewhere", "TEL:1", "TEL:3"))
		mine := ContactChange{Change: vcard.Change{Nickname: ptr("mine"), Phones: []vcard.EntryChange{{ID: ada.Phones[1].ID, Value: "22"}}}}
		_, err := b.change(ada, mine)
		current := b.conflict("changed", err)
		if current == nil || current.Name != "Elsewhere" || current.ETag == ada.ETag {
			t.Fatalf("changed: %+v", current)
		}
		_, err = b.remove(ada)
		b.conflict("deleting an old version", err)

		// Overwriting applies only what the user has changed.
		saved, err := b.change(*current, mine)
		if err != nil {
			t.Fatal(err)
		}
		var phones []string
		for _, p := range saved.Contact.Phones {
			phones = append(phones, p.Value)
		}
		if saved.Contact.Name != "Elsewhere" || saved.Contact.Nickname != "mine" || !slices.Equal(phones, []string{"1", "3", "22"}) {
			t.Errorf("overwritten: %+v", saved.Contact)
		}
		b.check("Bo,Elsewhere")

		bo := b.contact("Bo")
		if status := b.server.Do(b.T, "DELETE", b.path+"b.vcf", ""); status >= 300 {
			t.Fatalf("DELETE: status %d", status)
		}
		_, err = b.change(bo, ContactChange{Change: first("x")})
		if current := b.conflict("deleted", err); current != nil {
			t.Errorf("deleted: %+v", current)
		}
		b.check("Elsewhere")
		// Whoever deletes it, too, has what they wanted.
		if undo, err := b.editor.Delete(context.Background(), 1, bo.ID, bo.ETag); err != nil || undo != "" {
			t.Errorf("deleting what is gone: %q %v", undo, err)
		}
	})
}

// No answer arrives, before or after the server has done its work.
func TestEditWithoutAnswer(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		b.server.Break("PUT", "")
		if _, err := b.editor.Create(context.Background(), 1, NewContact{b.book, first("x")}); err == nil || errors.Is(err, davstore.ErrUnclear) {
			t.Errorf("not created: %v", err)
		}
		b.server.Break("", "PUT")
		c := b.create(first("a"))
		b.server.Break("", "")
		b.check("a")

		// Twice within a second: the two versions must not look the same.
		b.server.Break("PUT", "")
		if _, err := b.change(c, ContactChange{Change: first("b")}); err == nil || errors.Is(err, davstore.ErrUnclear) {
			t.Errorf("not changed: %v", err)
		}
		b.server.Break("", "")
		b.check("a")
		b.server.Break("", "PUT")
		saved, err := b.change(c, ContactChange{Change: first("b")})
		if err != nil || saved.Contact.Name != "b" {
			t.Fatalf("changed: %+v %v", saved, err)
		}
		b.server.Break("*", "")
		if _, err := b.change(saved.Contact, ContactChange{Change: first("c")}); !errors.Is(err, davstore.ErrUnclear) {
			t.Errorf("unclear: %v", err)
		}
		b.server.Break("", "")
		b.check("b")

		// Moving gets stuck in the middle.
		b.server.MakeAddressBook(b.T, "Book 2")
		b.Now(1)
		second := b.CollectionID("Book 2")
		b.Settle()
		b.server.Break("DELETE", "")
		moved, err := b.change(saved.Contact, ContactChange{AddressBookID: second})
		if err != nil || len(moved.Warning) == 0 {
			t.Fatalf("moved: %+v %v", moved, err)
		}
		b.server.Break("", "DELETE")
		if _, err := b.remove(saved.Contact); err != nil {
			t.Errorf("deleted: %v", err)
		}
		b.server.Break("", "")
		b.check("b")
	})
}

func TestEditAddressBooks(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		ctx := context.Background()
		find := func(name string) *AddressBook {
			for _, book := range b.books(1) {
				if book.Name == name {
					return &book
				}
			}
			return nil
		}
		for i, broken := range []string{"", "MKCOL"} {
			b.server.Break("", broken)
			name := "Book <" + string(rune('a'+i)) + "> & ü"
			if _, err := b.editor.CreateAddressBook(ctx, b.AccountOf(1), " "+name); err != nil {
				t.Fatal(broken, err)
			}
			b.server.Break("", "")
			book := find(name)
			if book == nil || book.ReadOnly || book.Hidden {
				t.Fatalf("created %+v", book)
			}
			if err := b.store.SetHidden(ctx, 1, book.ID, true); err != nil {
				t.Fatal(err)
			}
			if err := b.editor.RenameAddressBook(ctx, 1, book.ID, "Book new"); err != nil {
				t.Fatal(err)
			}
			if after := find("Book new"); after == nil || after.ID != book.ID || !after.Hidden {
				t.Fatalf("renamed %+v", after)
			}
			var wrong *invalid.Error
			if err := b.editor.DeleteAddressBook(ctx, 1, book.ID, name); !errors.As(err, &wrong) {
				t.Errorf("wrong name: %v", err)
			}
			if err := b.editor.DeleteAddressBook(ctx, 2, book.ID, "Book new"); !errors.Is(err, davstore.ErrNoCollection) {
				t.Errorf("someone else: %v", err)
			}
			if err := b.store.SetHidden(ctx, 2, book.ID, false); !errors.Is(err, davstore.ErrNoCollection) {
				t.Errorf("someone else: %v", err)
			}
			if err := b.editor.DeleteAddressBook(ctx, 1, book.ID, "Book new"); err != nil || find("Book new") != nil {
				t.Fatal("deleted", err)
			}
			b.Settle()
		}
		var wrong *invalid.Error
		for _, name := range []string{"", "a\nb", strings.Repeat("x", 101)} {
			if _, err := b.editor.CreateAddressBook(ctx, b.AccountOf(1), name); !errors.As(err, &wrong) {
				t.Errorf("%.20q: %v", name, err)
			}
		}
	})
}

func TestEditRights(t *testing.T) {
	ctx := context.Background()
	sim := davtest.NewSim(t)
	sim.SetBook("alice", "a", "A")
	sim.SetBook("alice", "r", "R")
	sim.SetReadOnly("alice", "r")
	sim.Set("alice", "c", "Calendar")
	sim.Put("alice", "a", "a", davtest.Contact("a", "a"))
	sim.Put("alice", "a", "g", davtest.Contact("g", "g", "KIND:group"))
	sim.Put("alice", "r", "r", davtest.Contact("r", "r"))
	sim.SetBook("bob", "b", "B")
	b := &editBench{bench: newBench(t, sim.URL), server: davtest.NewProxy(t, sim.AsServer("alice"))}
	b.Login(1, "alice", davtest.SimPassword)
	b.Login(2, "bob", davtest.SimPassword)
	b.waitFor("a,r")
	b.Settle()
	b.Wait("the calendar", func() bool { return b.Sync.Resting(1, calendar.Kind) && b.Sync.Resting(2, Kind) })
	b.editor = NewEditor(b.store, b.Sync)
	ids := map[string]int64{}
	for _, name := range []string{"A", "R", "Calendar", "B"} {
		ids[name] = int64(b.Count(`SELECT id FROM dav_collections WHERE name = '` + name + `'`))
	}
	group := int64(b.Count(`SELECT id FROM dav_objects WHERE uid = 'g'`))
	own, read := b.contact("a"), b.contact("r")
	for _, tt := range []struct {
		what string
		want error
		do   func() error
	}{
		{"create, read-only", davstore.ErrReadOnly, func() error { _, err := b.editor.Create(ctx, 1, NewContact{ids["R"], first("x")}); return err }},
		{"create, of others", davstore.ErrNoCollection, func() error { _, err := b.editor.Create(ctx, 1, NewContact{ids["B"], first("x")}); return err }},
		{"create, in a calendar", davstore.ErrNoCollection, func() error { _, err := b.editor.Create(ctx, 1, NewContact{ids["Calendar"], first("x")}); return err }},
		{"change, read-only", davstore.ErrReadOnly, func() error { _, err := b.change(read, ContactChange{Change: first("x")}); return err }},
		{"move, to others", davstore.ErrNoCollection, func() error { _, err := b.change(own, ContactChange{AddressBookID: ids["B"]}); return err }},
		{"delete, read-only", davstore.ErrReadOnly, func() error { _, err := b.remove(read); return err }},
		{"rename, read-only", davstore.ErrReadOnly, func() error { return b.editor.RenameAddressBook(ctx, 1, ids["R"], "x") }},
		{"delete a calendar", davstore.ErrNoCollection, func() error { return b.editor.DeleteAddressBook(ctx, 1, ids["Calendar"], "Calendar") }},
		{"read, of others", davstore.ErrNotFound, func() error { _, err := b.store.Contact(ctx, 2, own.ID); return err }},
		{"read a group", davstore.ErrNotFound, func() error { _, err := b.store.Contact(ctx, 1, group); return err }},
	} {
		if err := tt.do(); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", tt.what, err, tt.want)
		}
	}
	if _, err := b.editor.Change(ctx, 2, own.ID, ContactChange{ETag: own.ETag, Change: first("x")}); b.conflict("of others", err) != nil {
		t.Error("someone else sees the contact")
	}
	if list, err := b.store.Contacts(ctx, 2); err != nil || len(list) != 0 {
		t.Errorf("bob sees %+v %v", list, err)
	}
	b.check("a,r")
}
