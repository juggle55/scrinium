package contacts

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Conflict means that the contact is no longer as the user saw it.
type Conflict struct {
	// Current is what it looks like now, or nil if it was deleted.
	Current *Details
}

func (*Conflict) Error() string { return "the contact was changed elsewhere" }

// NewContact is a contact to create.
type NewContact struct {
	AddressBookID int64 `json:"addressBookId"`
	vcard.Change
}

// ContactChange is what the user changed in the form.
type ContactChange struct {
	// ETag is the one of the contact when the form was opened.
	ETag string `json:"etag"`
	// AddressBookID moves the contact to another address book, 0 leaves it.
	AddressBookID int64 `json:"addressBookId"`
	vcard.Change
}

// Saved is a contact after a change.
type Saved struct {
	Contact Details `json:"contact"`
	// Warning is missing if everything worked.
	Warning phrase.Text `json:"warning,omitempty"`
}

// Editor changes contacts and address books: first on the server, then in the
// copy.
type Editor struct {
	store  *Store
	dav    *davstore.Editor
	groups *davstore.Editor
	merges *merges
}

// NewEditor returns an Editor. It starts a sync after each change.
func NewEditor(store *Store, sync *davstore.Syncer) *Editor {
	return &Editor{store, davstore.NewEditor(store.dav, sync, Kind), davstore.NewEditor(store.dav, sync, groupKind), &merges{list: map[string]undoneMerge{}}}
}

// By returns an Editor for someone who changes what others share with them, see davstore.
func (d *Editor) By(userID int64) *Editor {
	other := *d
	other.dav, other.groups = d.dav.By(userID), d.groups.By(userID)
	return &other
}

// Deleted is that of davstore.
func (d *Editor) Deleted(userID int64, undo string) (owner, collectionID int64, ok bool) {
	return d.dav.Deleted(userID, undo)
}

// Forget drops what is kept for Undo of a user who was deleted.
func (d *Editor) Forget(userID int64) {
	d.dav.Forget(userID)
	d.groups.Forget(userID)
	d.merges.forget(userID)
}

// Create stores a new contact.
func (d *Editor) Create(ctx context.Context, userID int64, c NewContact) (Saved, error) {
	to, err := d.dav.Target(ctx, userID, c.AddressBookID)
	if err != nil {
		return Saved{}, err
	}
	s, err := d.dav.Session(ctx, to.AccountID)
	if err != nil {
		return Saved{}, err
	}
	text, err := vcard.Create(davstore.NewUID(), c.Change, time.Now())
	if err != nil {
		return Saved{}, err
	}
	id, err := s.Create(to, text)
	if err != nil {
		return Saved{}, err
	}
	return d.saved(s.Ctx, userID, id)
}

// Change changes a contact, or its address book.
func (d *Editor) Change(ctx context.Context, userID, id int64, c ContactChange) (Saved, error) {
	s, o, err := d.dav.Open(ctx, userID, id, c.ETag)
	if err != nil {
		return Saved{}, d.explain(ctx, err, userID, id)
	}
	text, err := vcard.Edit(o.Data, davstore.NewUID(), c.Change, time.Now())
	if err != nil {
		return Saved{}, err
	}
	if c.AddressBookID != 0 && c.AddressBookID != o.CollectionID {
		to, err := d.dav.Target(ctx, userID, c.AddressBookID)
		if err != nil {
			return Saved{}, err
		}
		moved, twice, err := s.Move(o, to, text)
		if err != nil {
			return Saved{}, d.explain(s.Ctx, err, userID, id)
		}
		out, err := d.saved(s.Ctx, userID, moved)
		if twice {
			out.Warning = phrase.ContactTwice.Say()
		}
		return out, err
	}
	if err := s.Replace(o, text); err != nil {
		return Saved{}, d.explain(s.Ctx, err, userID, id)
	}
	return d.saved(s.Ctx, userID, id)
}

// explain turns ErrStale into a conflict with the version that the server has
// now.
func (d *Editor) explain(ctx context.Context, err error, userID, id int64) error {
	if !errors.Is(err, davstore.ErrStale) {
		return err
	}
	current, err := d.store.Contact(ctx, userID, id)
	if errors.Is(err, davstore.ErrNotFound) {
		return &Conflict{}
	}
	if err != nil {
		return err
	}
	return &Conflict{&current}
}

// Delete removes a contact. The result is for Undo. One that is gone already, on the server or by a sync that has
// noticed it, counts as deleted, but then there may be nothing to undo.
func (d *Editor) Delete(ctx context.Context, userID, id int64, etag string) (undo string, err error) {
	s, o, err := d.dav.Open(ctx, userID, id, etag)
	if err == nil {
		ctx, err = s.Ctx, s.Remove(o)
	}
	if err != nil {
		var conflict *Conflict
		if err = d.explain(ctx, err, userID, id); errors.As(err, &conflict) && conflict.Current == nil {
			return "", nil
		}
		return "", err
	}
	return d.dav.Keep(userID, o, ""), nil
}

// Undo stores a deleted contact again.
func (d *Editor) Undo(ctx context.Context, userID int64, undo string) (Saved, error) {
	id, err := d.dav.Undo(ctx, userID, undo)
	if err != nil {
		return Saved{}, err
	}
	return d.saved(context.WithoutCancel(ctx), userID, id)
}

func (d *Editor) saved(ctx context.Context, userID, id int64) (Saved, error) {
	contact, err := d.store.Contact(ctx, userID, id)
	return Saved{Contact: contact}, err
}

// --- address books -----------------------------------------------------------------

func cleanName(name string) (string, error) {
	clean, ok := davstore.CleanName(name)
	if !ok {
		return "", invalid.New(phrase.AddressBookName.Say(strconv.Itoa(davstore.MaxCollectionName)))
	}
	return clean, nil
}

// CreateAddressBook adds an address book where an account has its own.
func (d *Editor) CreateAddressBook(ctx context.Context, accountID int64, name string) (id int64, err error) {
	name, err = cleanName(name)
	if err != nil {
		return 0, err
	}
	return d.dav.CreateCollection(ctx, accountID, func(ctx context.Context, client *dav.Client, path string) error {
		return client.MakeAddressBook(ctx, path, name)
	})
}

// RenameAddressBook changes the name.
func (d *Editor) RenameAddressBook(ctx context.Context, userID, id int64, name string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	return d.dav.ChangeCollection(ctx, userID, id, &name, nil)
}

// DeleteAddressBook removes an address book with all its contacts. The name has
// to be right, because this cannot be undone.
func (d *Editor) DeleteAddressBook(ctx context.Context, userID, id int64, name string) error {
	err := d.dav.DeleteCollection(ctx, userID, id, name)
	if errors.Is(err, davstore.ErrWrongName) {
		err = invalid.New(phrase.AddressBookWrong.Say())
	}
	return err
}
