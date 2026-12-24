package server

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/phrase"
)

// respondContact is respond for contacts and address books. Both share their
// errors with the calendar, but not the words for them.
func respondContact(w http.ResponseWriter, status int, v any, err error) {
	var conflict *contacts.Conflict
	switch {
	case errors.As(err, &conflict) && conflict.Current != nil:
		writeJSON(w, http.StatusConflict, contactRefusal{Error: phrase.ContactConflict.Say(), Reason: refusedChanged, Current: conflict.Current})
	case errors.As(err, &conflict):
		writeJSON(w, http.StatusConflict, contactRefusal{Error: phrase.ContactGone.Say(), Reason: refusedDeleted})
	case errors.Is(err, davstore.ErrNotFound):
		writeError(w, http.StatusNotFound, phrase.NoContact.Say())
	case errors.Is(err, davstore.ErrNoCollection):
		writeError(w, http.StatusNotFound, phrase.NoAddressBook.Say())
	case errors.Is(err, davstore.ErrReadOnly):
		writeError(w, http.StatusForbidden, phrase.AddressBookReadOnly.Say())
	case errors.Is(err, davstore.ErrNoVersions):
		writeError(w, http.StatusConflict, phrase.ContactNoVersions.Say())
	case errors.Is(err, davstore.ErrUnclear):
		writeError(w, http.StatusBadGateway, phrase.ContactUnclear.Say())
	case errors.Is(err, davstore.ErrCollectionUnclear):
		writeError(w, http.StatusBadGateway, phrase.AddressBookUnclear.Say())
	case errors.Is(err, vcard.ErrNotEditable), errors.Is(err, vcard.ErrTooLarge):
		writeError(w, http.StatusConflict, phrase.ContactNotEditable.Say())
	case errors.Is(err, dav.ErrRefused):
		writeError(w, http.StatusConflict, phrase.AddressBookKeeps.Say())
	default:
		respond(w, status, v, err)
	}
}

// --- address books -----------------------------------------------------------------

// addressBooksResponse has the address books as they were loaded last.
type addressBooksResponse struct {
	AddressBooks []contacts.AddressBook `json:"addressBooks"`
	Status       *davstore.Status       `json:"status"` // null without a login
}

func (s *server) listAddressBooks(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Contacts.AddressBooks(r.Context(), userID(r.Context()))
	respond(w, http.StatusOK, addressBooksResponse{list, s.opts.DAVSync.Status(userID(r.Context()), contacts.Kind)}, err)
}

// refreshAddressBooks starts a sync and does not wait for it.
func (s *server) refreshAddressBooks(w http.ResponseWriter, r *http.Request) {
	s.opts.DAVSync.Now(userID(r.Context()), contacts.Kind)
	w.WriteHeader(http.StatusNoContent)
}

// newAddressBook is an address book to create.
type newAddressBook struct {
	Name string `json:"name"`
}

func (s *server) createAddressBook(w http.ResponseWriter, r *http.Request) {
	var req newAddressBook
	err := readJSON(w, r, &req)
	if err == nil {
		_, err = s.opts.ContactsEditor.CreateAddressBook(r.Context(), userID(r.Context()), req.Name)
	}
	respondContact(w, http.StatusNoContent, nil, err)
}

// addressBookChange leaves out what stays.
type addressBookChange struct {
	Hidden *bool   `json:"hidden"`
	Name   *string `json:"name"`
}

// updateAddressBook hides an address book or shows it again, and changes its
// name on the server.
func (s *server) updateAddressBook(w http.ResponseWriter, r *http.Request) {
	var req addressBookChange
	if err := readJSON(w, r, &req); err != nil || req == (addressBookChange{}) {
		fail(w, errBadRequest)
		return
	}
	g, err := s.may(r.Context(), access.Write, access.AddressBook, pathID(r))
	if err != nil {
		respondContact(w, 0, nil, err)
		return
	}
	if req.Hidden != nil {
		if err := s.opts.Contacts.SetHidden(r.Context(), g.Owner, pathID(r), *req.Hidden); err != nil {
			respondContact(w, 0, nil, err)
			return
		}
		s.opts.Events.Publish(g.Owner, events.Event{Type: events.TypeContactsStatus}) // other windows
	}
	if req.Name != nil {
		err = s.opts.ContactsEditor.RenameAddressBook(r.Context(), g.Owner, pathID(r), *req.Name)
	}
	respondContact(w, http.StatusNoContent, nil, err)
}

// addressBookRemoval repeats the name, because this cannot be undone.
type addressBookRemoval struct {
	Name string `json:"name"`
}

func (s *server) deleteAddressBook(w http.ResponseWriter, r *http.Request) {
	var req addressBookRemoval
	var g access.Grant
	err := readJSON(w, r, &req)
	if err == nil {
		g, err = s.may(r.Context(), access.Write, access.AddressBook, pathID(r))
	}
	if err == nil {
		err = s.opts.ContactsEditor.DeleteAddressBook(r.Context(), g.Owner, pathID(r), req.Name)
	}
	respondContact(w, http.StatusNoContent, nil, err)
}

// --- contacts ------------------------------------------------------------------------

// listContacts returns all contacts of all address books.
func (s *server) listContacts(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Contacts.Contacts(r.Context(), userID(r.Context()))
	respondContact(w, http.StatusOK, list, err)
}

func (s *server) getContact(w http.ResponseWriter, r *http.Request) {
	var c contacts.Details
	g, err := s.may(r.Context(), access.Read, access.Contact, pathID(r))
	if err == nil {
		c, err = s.opts.Contacts.Contact(r.Context(), g.Owner, pathID(r))
	}
	respondContact(w, http.StatusOK, c, err)
}

func (s *server) getContactPhoto(w http.ResponseWriter, r *http.Request) {
	g, err := s.may(r.Context(), access.Read, access.Contact, pathID(r))
	if err != nil {
		respondContact(w, 0, nil, err)
		return
	}
	mediaType, data, err := s.opts.Contacts.Photo(r.Context(), g.Owner, pathID(r))
	if err != nil {
		respondContact(w, 0, nil, err)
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

// changeContact reads a request and runs change.
func changeContact[Request, Answer any](w http.ResponseWriter, r *http.Request, status int, change func(Request) (Answer, error)) {
	var req Request
	var out Answer
	err := readLargeJSON(w, r, &req, maxContact)
	if err == nil {
		out, err = change(req)
	}
	respondContact(w, status, out, err)
}

// contactRefusal is the answer with status 409 if the user has to decide.
type contactRefusal struct {
	Error  phrase.Text   `json:"error"`
	Reason refusalReason `json:"reason"`
	// Current is what the contact looks like now, if it was changed.
	Current *contacts.Details `json:"current"`
}

func (s *server) createContact(w http.ResponseWriter, r *http.Request) {
	changeContact(w, r, http.StatusCreated, func(req contacts.NewContact) (contacts.Saved, error) {
		g, err := s.may(r.Context(), access.Write, access.AddressBook, req.AddressBookID)
		if err != nil {
			return contacts.Saved{}, err
		}
		return s.opts.ContactsEditor.Create(r.Context(), g.Owner, req)
	})
}

// contactToChange asks about the contact in the path. One that is not there
// counts as deleted meanwhile, so that the user can create it again.
func (s *server) contactToChange(r *http.Request) (owner int64, err error) {
	g, err := s.may(r.Context(), access.Write, access.Contact, pathID(r))
	if errors.Is(err, davstore.ErrNotFound) {
		err = &contacts.Conflict{}
	}
	return g.Owner, err
}

func (s *server) updateContact(w http.ResponseWriter, r *http.Request) {
	changeContact(w, r, http.StatusOK, func(req contacts.ContactChange) (contacts.Saved, error) {
		owner, err := s.contactToChange(r)
		if err == nil && req.AddressBookID != 0 {
			_, err = s.may(r.Context(), access.Write, access.AddressBook, req.AddressBookID)
		}
		if err != nil {
			return contacts.Saved{}, err
		}
		return s.opts.ContactsEditor.Change(r.Context(), owner, pathID(r), req)
	})
}

// contactRemoval says which version of a contact to delete.
type contactRemoval struct {
	ETag string `json:"etag"`
}

// removedContact has the key that brings a contact back for a short time.
type removedContact struct {
	Undo string `json:"undo"`
}

func (s *server) deleteContact(w http.ResponseWriter, r *http.Request) {
	changeContact(w, r, http.StatusOK, func(req contactRemoval) (removedContact, error) {
		owner, err := s.contactToChange(r)
		if err != nil {
			return removedContact{}, err
		}
		undo, err := s.opts.ContactsEditor.Delete(r.Context(), owner, pathID(r), req.ETag)
		return removedContact{undo}, err
	})
}

func (s *server) undoDeleteContact(w http.ResponseWriter, r *http.Request) {
	changeContact(w, r, http.StatusOK, func(req removedContact) (contacts.Saved, error) {
		return s.opts.ContactsEditor.Undo(r.Context(), userID(r.Context()), req.Undo)
	})
}
