package contacts

import (
	"context"
	"errors"
	"testing"

	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/davstore"
)

// TestReadOnlyAddressBookGetsNoRequests has an address book that the server lets the user
// write, but the user has made read-only.
func TestReadOnlyAddressBookGetsNoRequests(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		t, ctx := b.T, context.Background()
		change := first("Ada")
		change.Emails = []vcard.EntryChange{{Value: "ada@x.test"}}
		ada, gone := b.create(change), b.create(first("Gone"))
		undo, err := b.remove(gone)
		if err != nil {
			t.Fatal(err)
		}
		b.Settle()
		if len(b.server.Changes()) == 0 {
			t.Fatal("nothing was recorded")
		}
		readOnly := func(on bool) {
			t.Helper()
			if err := b.store.SetReadOnly(ctx, 1, b.book, on); err != nil {
				t.Fatal(err)
			}
		}

		readOnly(true)
		for what, do := range map[string]func() error{
			"create": func() error { _, err := b.editor.Create(ctx, 1, NewContact{b.book, first("x")}); return err },
			"change": func() error { _, err := b.change(ada, ContactChange{Change: first("x")}); return err },
			"delete": func() error { _, err := b.remove(ada); return err },
			"undo":   func() error { _, err := b.editor.Undo(ctx, 1, undo); return err },
			"rename": func() error { return b.editor.RenameAddressBook(ctx, 1, b.book, "Book renamed") },
			"remove": func() error { return b.editor.DeleteAddressBook(ctx, 1, b.book, "Book") },
		} {
			if err := do(); !errors.Is(err, davstore.ErrReadOnly) {
				t.Errorf("%s: %v", what, err)
			}
		}
		b.Now(1)
		b.Settle()
		if got := b.server.Changes(); len(got) != 0 {
			t.Errorf("the server was asked for %q", got)
		}
		books, err := b.store.AddressBooks(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range books {
			if x.ID == b.book && (!x.ReadOnly || x.ServerReadOnly) {
				t.Errorf("after a sync: %+v", x)
			}
		}
		// Whoever writes a message still gets the address.
		if got := suggestions(t, b.store, 1, "ada"); got != "Ada <ada@x.test>" {
			t.Errorf("suggested %q", got)
		}

		readOnly(false)
		if _, err := b.change(ada, ContactChange{Change: first("Ada again")}); err != nil {
			t.Errorf("after switching back: %v", err)
		}
	})
}
