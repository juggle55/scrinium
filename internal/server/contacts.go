package server

import (
	"net/http"

	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/davstore"
)

// addressBooksResponse has the address books as they were loaded last.
type addressBooksResponse struct {
	AddressBooks []contacts.AddressBook `json:"addressBooks"`
	Status       *davstore.Status       `json:"status"` // null without a login
}

func (s *server) listAddressBooks(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Contacts.AddressBooks(r.Context(), userID(r))
	respond(w, http.StatusOK, addressBooksResponse{list, s.opts.DAVSync.Status(userID(r), contacts.Kind)}, err)
}

// refreshAddressBooks starts a sync and does not wait for it.
func (s *server) refreshAddressBooks(w http.ResponseWriter, r *http.Request) {
	s.opts.DAVSync.Now(userID(r), contacts.Kind)
	w.WriteHeader(http.StatusNoContent)
}
