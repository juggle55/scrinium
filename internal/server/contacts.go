package server

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/shares"
)

// contactError is for contacts and address books. Both share their errors with the
// calendar, but not the words for them.
func contactError(err error) error {
	var conflict *contacts.Conflict
	switch {
	case errors.As(err, &conflict) && conflict.Current != nil:
		return &refusal{http.StatusConflict, contactRefusal{Error: phrase.ContactConflict.Say(), Reason: refusedChanged, Current: conflict.Current}}
	case errors.As(err, &conflict):
		return &refusal{http.StatusConflict, contactRefusal{Error: phrase.ContactGone.Say(), Reason: refusedDeleted}}
	case errors.Is(err, davstore.ErrNotFound):
		return refuse(http.StatusNotFound, phrase.NoContact.Say())
	case errors.Is(err, davstore.ErrNoCollection):
		return refuse(http.StatusNotFound, phrase.NoAddressBook.Say())
	case errors.Is(err, davstore.ErrReadOnly):
		return refuse(http.StatusForbidden, phrase.AddressBookReadOnly.Say())
	case errors.Is(err, davstore.ErrNoVersions):
		return refuse(http.StatusConflict, phrase.ContactNoVersions.Say())
	case errors.Is(err, davstore.ErrUnclear):
		return refuse(http.StatusBadGateway, phrase.ContactUnclear.Say())
	case errors.Is(err, davstore.ErrCollectionUnclear):
		return refuse(http.StatusBadGateway, phrase.AddressBookUnclear.Say())
	case errors.Is(err, vcard.ErrNotEditable), errors.Is(err, vcard.ErrTooLarge):
		return refuse(http.StatusConflict, phrase.ContactNotEditable.Say())
	case errors.Is(err, dav.ErrRefused):
		return refuse(http.StatusConflict, phrase.AddressBookKeeps.Say())
	}
	return err
}

// --- address books -----------------------------------------------------------------

// addressBooksResponse has the address books as they were loaded last.
type addressBooksResponse struct {
	AddressBooks []contacts.AddressBook `json:"addressBooks"`
	Status       *davstore.Status       `json:"status"` // null without a login
}

// listAddressBooks returns the address books as they were loaded last, with those that others share.
func (s *server) listAddressBooks(ctx context.Context, _ none) (addressBooksResponse, error) {
	list, err := s.opts.Contacts.AddressBooks(ctx, userID(ctx))
	for _, b := range list {
		s.ownerState(b.Owner, contacts.Kind)
	}
	return addressBooksResponse{list, s.opts.DAVSync.Status(userID(ctx), contacts.Kind)}, err
}

// refreshAddressBooks starts a sync and does not wait for it.
func (s *server) refreshAddressBooks(ctx context.Context, _ none) error {
	s.opts.DAVSync.Now(userID(ctx), contacts.Kind)
	return nil
}

// newAddressBook is an address book to create.
type newAddressBook struct {
	Name string `json:"name"`
}

func (s *server) createAddressBook(ctx context.Context, in with[newAddressBook]) error {
	_, err := s.opts.ContactsEditor.CreateAddressBook(ctx, userID(ctx), in.Body.Name)
	return contactError(err)
}

// addressBookChange leaves out what stays.
type addressBookChange struct {
	Hidden   *bool   `json:"hidden"`
	ReadOnly *bool   `json:"readOnly"`
	Name     *string `json:"name"`
}

// updateAddressBook hides an address book or shows it again and makes it read-only or
// not, which only concerns Scrinium, and changes its name on the server.
func (s *server) updateAddressBook(ctx context.Context, in byIDWith[partial[addressBookChange]]) error {
	req := in.Body.Given
	if req == (addressBookChange{}) {
		return errBadRequest
	}
	g, err := s.collectionToChange(ctx, access.AddressBook, in.ID, req.Name != nil, req.ReadOnly)
	if err != nil {
		return contactError(err)
	}
	// The name in between, as in updateCalendar.
	if req.ReadOnly != nil && !*req.ReadOnly {
		err = s.opts.Contacts.SetReadOnly(ctx, g.Owner, in.ID, false)
	}
	if err == nil && req.Name != nil {
		err = s.opts.ContactsEditor.RenameAddressBook(ctx, g.Owner, in.ID, *req.Name)
	}
	if err == nil && req.ReadOnly != nil && *req.ReadOnly {
		err = s.opts.Contacts.SetReadOnly(ctx, g.Owner, in.ID, true)
	}
	if err == nil && req.Hidden != nil {
		err = s.opts.Contacts.SetHidden(ctx, g.Owner, in.ID, *req.Hidden)
		s.opts.Push.RemindersChanged(g.Owner) // of birthdays
	}
	if req.Hidden != nil || req.ReadOnly != nil {
		s.opts.Events.Publish(g.Owner, events.Event{Type: events.TypeContactsStatus}) // other windows
	}
	return contactError(err)
}

// addressBookRemoval repeats the name, because this cannot be undone.
type addressBookRemoval struct {
	Name string `json:"name"`
}

func (s *server) deleteAddressBook(ctx context.Context, in byIDWith[addressBookRemoval]) error {
	g, err := s.may(ctx, access.Write, access.AddressBook, in.ID)
	if err == nil {
		err = s.opts.ContactsEditor.DeleteAddressBook(ctx, g.Owner, in.ID, in.Body.Name)
	}
	return contactError(err)
}

// --- contacts ------------------------------------------------------------------------

// listContacts returns all contacts of all address books, also of hidden ones, and those that
// others share.
func (s *server) listContacts(ctx context.Context, _ none) ([]contacts.Contact, error) {
	list, err := s.opts.Contacts.Contacts(ctx, userID(ctx))
	return list, contactError(err)
}

func (s *server) getContact(ctx context.Context, in byID) (c contacts.Details, err error) {
	g, err := s.mayShared(ctx, access.Read, access.Contact, in.ID)
	if err == nil {
		c, err = s.opts.Contacts.Contact(ctx, g.Owner, in.ID)
	}
	return c, contactError(err)
}

// latestMessages is how many messages with a contact are shown.
const latestMessages = 5

// listContactMessages returns the latest messages from a contact and to them. The contact
// may be someone else's one day, but the mail is always that of the user.
func (s *server) listContactMessages(ctx context.Context, in byID) ([]cache.Exchanged, error) {
	g, err := s.mayShared(ctx, access.Read, access.Contact, in.ID)
	if err != nil {
		return nil, contactError(err)
	}
	addresses, err := s.opts.Contacts.Addresses(ctx, g.Owner, in.ID)
	if err != nil {
		return nil, err
	}
	return s.opts.Mail.Exchanged(ctx, userID(ctx), addresses, latestMessages)
}

func (s *server) getContactPhoto(w http.ResponseWriter, r *http.Request, in byID) {
	var mediaType string
	var data []byte
	g, err := s.mayShared(r.Context(), access.Read, access.Contact, in.ID)
	if err == nil {
		mediaType, data, err = s.opts.Contacts.Photo(r.Context(), g.Owner, in.ID)
	}
	if err != nil {
		fail(w, contactError(err))
		return
	}
	// A list shows many photos again and again while it is scrolled. The browser
	// may keep them, but has to ask each time, which needs a session.
	sum := sha256.Sum256(data)
	etag := `"` + hex.EncodeToString(sum[:12]) + `"`
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.Header().Set("Cache-Control", "private, no-cache")
		w.WriteHeader(http.StatusNotModified)
		return
	}
	writeData(w, mediaType, mime.Disposition(true, "photo"), "private, no-cache", data)
}

// maxContact is the size of a request with a contact. The note is the largest
// part.
const maxContact = 1 << 20

// contactRefusal is the answer with status 409 if the user has to decide.
type contactRefusal struct {
	Error  phrase.Text   `json:"error"`
	Reason refusalReason `json:"reason"`
	// Current is what the contact looks like now, if it was changed.
	Current *contacts.Details `json:"current"`
}

// maxPhoto is larger than what the pages make, 512 pixels with less than 100 kB.
const maxPhoto = 300_000

// checkPhoto looks at a photo as at an image in a message: other programs show it without asking.
func checkPhoto(photo *string) error {
	if photo == nil || *photo == "" {
		return nil
	}
	data, err := base64.StdEncoding.Strict().DecodeString(*photo)
	if err == nil && len(data) > maxPhoto {
		err = mime.ErrNoImage
	}
	if err == nil {
		_, err = mime.NewInlineImage(data)
	}
	if err != nil {
		return refuse(http.StatusBadRequest, phrase.BadPhoto.Say())
	}
	return nil
}

func (s *server) createContact(ctx context.Context, in with[partial[contacts.NewContact]]) (saved contacts.Saved, err error) {
	req := in.Body.Given
	g, err := s.mayShared(ctx, access.Write, access.AddressBook, req.AddressBookID)
	if err == nil {
		err = checkPhoto(req.Photo)
	}
	if err == nil {
		saved, err = s.opts.ContactsEditor.Create(ctx, g.Owner, req)
		err = forDAVReader(g, err)
	}
	if err == nil {
		s.recordContact(ctx, g, req.AddressBookID, shares.Create)
	}
	return saved, contactError(err)
}

// contactToChange asks about a contact. One that is not there counts as deleted
// meanwhile, so that the user can create it again.
func (s *server) contactToChange(ctx context.Context, id int64) (g access.Grant, book int64, err error) {
	g, err = s.mayShared(ctx, access.Write, access.Contact, id)
	if err == nil && g.Shared {
		var o davstore.Object
		o, err = s.opts.DAV.Object(ctx, g.Owner, contacts.Kind, id)
		book = o.CollectionID
	}
	if errors.Is(err, davstore.ErrNotFound) {
		err = &contacts.Conflict{}
	}
	return g, book, err
}

// updateContact changes the fields that are given. Status 409 asks the user to decide,
// see ContactRefusal.
func (s *server) updateContact(ctx context.Context, in byIDWith[partial[contacts.ContactChange]]) (saved contacts.Saved, err error) {
	req := in.Body.Given
	g, book, err := s.contactToChange(ctx, in.ID)
	if err == nil && req.AddressBookID != 0 {
		err = s.moveTo(ctx, g, access.AddressBook, req.AddressBookID)
	}
	if err == nil {
		err = checkPhoto(req.Photo)
	}
	if err == nil {
		saved, err = s.opts.ContactsEditor.Change(ctx, g.Owner, in.ID, req)
		err = forDAVReader(g, err)
	}
	if err == nil {
		s.recordContact(ctx, g, book, shares.Change)
	}
	return saved, contactError(err)
}

// contactRemoval says which version of a contact to delete.
type contactRemoval struct {
	ETag string `json:"etag"`
}

// removedContact has the key that brings a contact back for a short time.
type removedContact struct {
	Undo string `json:"undo"`
}

func (s *server) deleteContact(ctx context.Context, in byIDWith[contactRemoval]) (removed removedContact, err error) {
	g, book, err := s.contactToChange(ctx, in.ID)
	if err == nil {
		removed.Undo, err = s.opts.ContactsEditor.By(userID(ctx)).Delete(ctx, g.Owner, in.ID, in.Body.ETag)
		err = forDAVReader(g, err)
	}
	if err == nil {
		s.recordContact(ctx, g, book, shares.Delete)
	}
	return removed, contactError(err)
}

func (s *server) undoDeleteContact(ctx context.Context, in with[removedContact]) (contacts.Saved, error) {
	editor := s.opts.ContactsEditor.By(userID(ctx))
	g, book, err := s.ownerOfDeleted(ctx, editor, access.AddressBook, in.Body.Undo)
	if err != nil {
		return contacts.Saved{}, contactError(err)
	}
	saved, err := editor.Undo(ctx, g.Owner, in.Body.Undo)
	if err == nil {
		s.recordContact(ctx, g, book, shares.Restore)
	}
	return saved, contactError(forDAVReader(g, err))
}
