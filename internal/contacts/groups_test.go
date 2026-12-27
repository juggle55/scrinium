package contacts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
)

// groups describes all groups that a user sees: "Name: members +addresses ?unknown", with "#" for those that are only names.
func (b *bench) groups(userID int64) string {
	b.T.Helper()
	ctx := context.Background()
	list, err := b.store.Groups(ctx, userID)
	if err != nil {
		b.T.Fatal(err)
	}
	contacts, err := b.store.Contacts(ctx, userID)
	if err != nil {
		b.T.Fatal(err)
	}
	var out []string
	for _, g := range list {
		var names []string
		for _, id := range g.Members {
			i := slices.IndexFunc(contacts, func(c Contact) bool { return c.ID == id })
			if i < 0 {
				b.T.Fatalf("%s has a contact that is not in the list", g.Name)
			}
			names = append(names, contacts[i].Name)
		}
		text := g.Name + ": " + strings.Join(names, ",")
		if g.ID == 0 {
			text = "#" + text
		}
		for _, a := range g.Addresses {
			text += " +" + a
		}
		if g.Unknown > 0 {
			text += fmt.Sprint(" ?", g.Unknown)
		}
		out = append(out, text)
	}
	slices.Sort(out)
	return strings.Join(out, "|")
}

func (b *bench) group(name string) int64 {
	b.T.Helper()
	list, err := b.store.Groups(context.Background(), 1)
	if err != nil {
		b.T.Fatal(err)
	}
	for _, g := range list {
		if g.Name == name && g.ID != 0 {
			return g.ID
		}
	}
	b.T.Fatalf("no group %s", name)
	return 0
}

func TestGroups(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		ctx := context.Background()
		must := func(err error) {
			b.T.Helper()
			if err != nil {
				b.T.Fatal(err)
			}
		}
		same := func(want string) {
			b.T.Helper()
			for _, when := range []string{"at once", "after the next sync"} {
				if got := b.groups(1); got != want {
					b.T.Errorf("%s: %q, want %q", when, got, want)
				}
				b.Compare(when, b.server.Server)
				b.Now(1)
				b.Settle()
			}
		}
		stamp := fmt.Sprint(time.Now().UnixNano())
		ada, bo := b.create(first("Ada")), b.create(first("Bo"))
		id, err := b.editor.CreateGroup(ctx, 1, NewGroup{b.book, "Chor", []int64{ada.ID}})
		must(err)
		same("Chor: Ada")
		must(b.editor.ChangeGroup(ctx, 1, id, GroupChange{Name: "Chor 2", Add: []int64{bo.ID, ada.ID}}))
		same("Chor 2: Ada,Bo")
		must(b.editor.ChangeGroup(ctx, 1, id, GroupChange{Remove: []int64{ada.ID}}))
		same("Chor 2: Bo")

		// Other programs, in other ways. One of them names a contact before it is there, and itself.
		uid := "X-" + stamp
		b.put("apple.vcf", "BEGIN:VCARD\r\nVERSION:3.0\r\nUID:apple-"+stamp+"\r\nN:Apple;;;;\r\nFN:Apple\r\nX-ADDRESSBOOKSERVER-KIND:group\r\nX-ADDRESSBOOKSERVER-MEMBER:urn:uuid:"+uid+
			"\r\nX-ADDRESSBOOKSERVER-MEMBER:urn:uuid:apple-"+stamp+"\r\nEND:VCARD\r\n")
		b.put("four.vcf", "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:four-"+stamp+"\r\nFN:Four\r\nKIND:group\r\nMEMBER:mailto:x@example.org\r\nEND:VCARD\r\n")
		b.Now(1)
		b.Settle()
		same("Apple:  ?2|Chor 2: Bo|Four:  +x@example.org")
		b.put("x.vcf", davtest.Contact(uid, "Xaver", "CATEGORIES:Nachbarn,Verein"))
		b.Now(1)
		b.Settle()
		same("#Nachbarn: Xaver|#Verein: Xaver|Apple: Xaver ?1|Chor 2: Bo|Four:  +x@example.org")
		x := b.contact("Xaver")

		must(b.editor.SetCategory(ctx, 1, ada.ID, "Verein", true))
		must(b.editor.SetCategory(ctx, 1, x.ID, "Nachbarn", false))
		must(b.editor.ChangeGroup(ctx, 1, b.group("Apple"), GroupChange{ForgetUnknown: true, Add: []int64{bo.ID}}))
		must(b.editor.ChangeGroup(ctx, 1, b.group("Four"), GroupChange{ForgetUnknown: true}))
		same("#Verein: Ada,Xaver|Apple: Xaver,Bo|Chor 2: Bo|Four:  +x@example.org")

		// A contact in another address book stays a member. One that is deleted comes back with Undo.
		b.server.MakeAddressBook(b.T, "Book 2")
		b.Now(1)
		second := b.CollectionID("Book 2")
		b.Settle()
		moved, err := b.change(b.contact("Bo"), ContactChange{AddressBookID: second})
		must(err)
		same("#Verein: Ada,Xaver|Apple: Xaver,Bo|Chor 2: Bo|Four:  +x@example.org")
		undo, err := b.remove(moved.Contact)
		must(err)
		same("#Verein: Ada,Xaver|Apple: Xaver ?1|Chor 2:  ?1|Four:  +x@example.org")
		_, err = b.editor.Undo(ctx, 1, undo)
		must(err)

		// Deleting a group deletes no contact.
		before := b.names(1)
		undo, err = b.editor.DeleteGroup(ctx, 1, b.group("Apple"))
		must(err)
		same("#Verein: Ada,Xaver|Chor 2: Bo|Four:  +x@example.org")
		if after := b.names(1); after != before {
			t.Errorf("%s, before %s", after, before)
		}
		if err := b.editor.UndoGroup(ctx, 2, undo); !errors.Is(err, davstore.ErrUndoTooLate) {
			t.Errorf("someone else: %v", err)
		}
		must(b.editor.UndoGroup(ctx, 1, undo))
		same("#Verein: Ada,Xaver|Apple: Xaver,Bo|Chor 2: Bo|Four:  +x@example.org")

		// Many at the same time, while another program changes the group: nobody loses anything.
		var all []int64
		for i := range 6 {
			all = append(all, b.create(first(fmt.Sprint("N", i))).ID)
		}
		var wg sync.WaitGroup
		for _, id := range all[:3] {
			wg.Go(func() {
				for {
					err := b.editor.ChangeGroup(ctx, 1, b.group("Chor 2"), GroupChange{Add: []int64{id}})
					if !errors.Is(err, davstore.ErrStale) {
						if err != nil {
							t.Error(err)
						}
						return
					}
				}
			})
		}
		wg.Wait()
		// The copy may be that of a change before the last one, until the next sync.
		b.Now(1)
		b.Settle()
		if got := b.groups(1); !strings.Contains(got, "N0") || !strings.Contains(got, "N1") || !strings.Contains(got, "N2") {
			b.T.Errorf("lost: %s", got)
		}
		for what, err := range map[string]error{
			"no such group": b.editor.ChangeGroup(ctx, 1, ada.ID, GroupChange{Name: "x"}), "of others": b.editor.ChangeGroup(ctx, 2, id, GroupChange{Name: "x"}),
			"no such contact": b.editor.ChangeGroup(ctx, 1, id, GroupChange{Add: []int64{id}}),
		} {
			if !errors.Is(err, davstore.ErrNotFound) {
				t.Errorf("%s: %v", what, err)
			}
		}
		if b.groups(2) != "" {
			t.Error("others see them")
		}
	})
}

// Groups and names from before the index are read once at the start.
func TestIndexingGroups(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.SetBook("alice", "a", "A")
	sim.Put("alice", "a", "a", davtest.Contact("AB", "Ada", "CATEGORIES:Verein"))
	sim.Put("alice", "a", "g", davtest.Contact("g", "Chor", "KIND:group", "MEMBER:urn:uuid:ab"))
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.waitFor("Ada")
	b.Settle()
	b.Exec(`DELETE FROM contact_groups`)
	b.Exec(`DELETE FROM contact_categories`)
	b.Exec(`UPDATE contacts SET uid = NULL`)
	b.Restart()
	b.Wait("the index", func() bool { return b.groups(1) == "#Verein: Ada|Chor: Ada" })
}

// TestManyGroups is about speed: a list loads them each time something changes.
func TestManyGroups(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.SetBook("alice", "a", "A")
	for i := range 2000 {
		sim.Put("alice", "a", fmt.Sprint(i), davtest.Contact(fmt.Sprint("u", i), fmt.Sprint("N", i), fmt.Sprintf("CATEGORIES:C%d,All", i%20)))
	}
	for g := range 20 {
		lines := []string{"KIND:group"}
		for i := range 500 {
			lines = append(lines, fmt.Sprint("MEMBER:urn:uuid:u", (g*100+i)%2000))
		}
		sim.Put("alice", "a", fmt.Sprint("g", g), davtest.Contact(fmt.Sprint("g", g), fmt.Sprint("G", g), lines...))
	}
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.Wait("everything", func() bool {
		return b.Count(`SELECT COUNT(*) FROM contacts`)+b.Count(`SELECT COUNT(*) FROM contact_groups`) == 2020
	})
	start := time.Now()
	list, err := b.store.Groups(context.Background(), 1)
	took := time.Since(start)
	t.Logf("%d groups in %s", len(list), took)
	if err != nil || len(list) != 41 || len(list[0].Members) != 500 || took > time.Second {
		t.Errorf("%d groups in %s, %v", len(list), took, err)
	}
}
