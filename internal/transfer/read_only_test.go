package transfer

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/invalid"
)

func (b *bench) readOnly(kind *davstore.Kind, id int64, on bool) {
	b.T.Helper()
	if err := b.Store.SetReadOnly(context.Background(), 1, kind, id, on); err != nil {
		b.T.Fatal(err)
	}
}

// TestImportIntoReadOnly turns the switch on before, during and after an import.
func TestImportIntoReadOnly(t *testing.T) {
	b, sim, into := simBench(t)
	var changes atomic.Int32
	reached, goOn := make(chan struct{}), make(chan struct{})
	sim.Hook = func(_ http.ResponseWriter, r *http.Request, _ string) bool {
		if r.Method == "PUT" || r.Method == "DELETE" {
			if changes.Add(1) == 50 {
				close(reached)
				<-goOn
			}
		}
		return false
	}
	why := func(i *Import) string {
		if i.Error == nil {
			return ""
		}
		return i.Error[0].Code
	}
	file := manyEvents(300)

	b.readOnly(calendar.Kind, into.CollectionID, true)
	if _, err := b.s.Start(context.Background(), 1, b.read(file).ID, Start{Targets: []Target{into}}); !errors.Is(err, davstore.ErrReadOnly) || changes.Load() != 0 {
		t.Errorf("into a read-only calendar: %v, %d changes", err, changes.Load())
	}
	b.readOnly(calendar.Kind, into.CollectionID, false)

	i := b.read(file)
	if _, err := b.s.Start(context.Background(), 1, i.ID, Start{Targets: []Target{into}}); err != nil {
		t.Fatal(err)
	}
	<-reached
	b.readOnly(calendar.Kind, into.CollectionID, true)
	close(goOn)
	// The one that the server had already got is still counted.
	if i = b.finish(); i.State != Stopped || why(i) != "calendarReadOnly" || i.Added != 50 || changes.Load() != 50 {
		t.Errorf("read-only during the import: %+v, %d changes", i, changes.Load())
	}
	if i = b.undo(i); why(i) != "calendarReadOnly" || changes.Load() != 50 || !i.CanUndo {
		t.Errorf("undone in a read-only calendar: %+v, %d changes", i, changes.Load())
	}
	b.readOnly(calendar.Kind, into.CollectionID, false)
	if i = b.undo(i); i.State != Undone || i.Kept != 0 || len(b.content(into.CollectionID)) != 0 {
		t.Errorf("undone after switching back: %+v", i)
	}
}

// TestReplaceInReadOnly does the same with an address book on the real servers, where an
// import also replaces a contact.
func TestReplaceInReadOnly(t *testing.T) {
	davtest.Each(t, "frank", func(t *testing.T, server davtest.Server) {
		proxy := davtest.NewProxy(t, server)
		b := newBench(t, proxy.Through)
		const name = "Book to read"
		server.MakeAddressBook(t, name)
		b.Login(1, server.Username, server.Password)
		into := Target{CollectionID: b.collection(contacts.Kind, name)}
		b.synced()
		b.start(b.read(contact("a", "Ann", "TEL:1")), false, into)
		done := b.start(b.read(contact("a", "Ann", "TEL:2")+contact("b", "Bob", "TEL:3")), true, into)
		if done.Added != 1 || done.Replaced != 1 {
			t.Fatalf("%+v", done)
		}
		b.synced()
		before := b.content(into.CollectionID)
		if len(proxy.Changes()) == 0 {
			t.Fatal("nothing was recorded")
		}
		b.readOnly(contacts.Kind, into.CollectionID, true)
		if i := b.undo(done); i.Error == nil || i.Error[0].Code != "addressBookReadOnly" {
			t.Errorf("undone: %+v", i)
		}
		again := b.read(contact("a", "Ann", "TEL:4") + contact("c", "Cid", "TEL:5"))
		if _, err := b.s.Start(context.Background(), 1, again.ID, Start{[]Target{into}, true}); !errors.Is(err, davstore.ErrReadOnly) {
			t.Errorf("imported: %v", err)
		}
		// A new object, a new version and deleting one, right before they go out.
		editor := davstore.NewEditor(b.Store, b.Sync, contacts.Kind)
		bulk, err := editor.Bulk(context.Background(), 1)
		if err != nil {
			t.Fatal(err)
		}
		defer bulk.Close()
		to := davstore.Collection{ID: into.CollectionID, Path: "/x/"}
		_, added := bulk.Add(to, "d", contact("d", "Dee"))
		for what, err := range map[string]error{"add": added, "replace": bulk.Replace(to, "/x/a.vcf", "1", contact("a", "Ann")), "remove": bulk.Remove(to, "/x/a.vcf", "1")} {
			if !errors.Is(err, davstore.ErrReadOnly) {
				t.Errorf("%s: %v", what, err)
			}
		}
		if got := proxy.Changes(); len(got) != 0 {
			t.Errorf("the server was asked for %q", got)
		}
		b.readOnly(contacts.Kind, into.CollectionID, false)
		if !same(before, b.content(into.CollectionID)) {
			t.Error("the address book has changed")
		}
	})
	var wrong *invalid.Error
	if err := named(davstore.ErrReadOnly, contacts.Kind); !errors.As(err, &wrong) || wrong.Reason[0].Code != "addressBookReadOnly" {
		t.Errorf("an address book is called %v", err)
	}
}
