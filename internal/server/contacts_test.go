package server

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
)

func (s *accountServer) waitAddressBooks(who *http.Cookie, state davstore.State, contacts int) addressBooksResponse {
	s.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		got := decode[addressBooksResponse](s.t, s.call(who, "GET", "/api/v1/address-books", "", 200))
		n := 0
		for _, b := range got.AddressBooks {
			n += b.Contacts
		}
		if got.Status != nil && got.Status.State == state && n == contacts {
			return got
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("got %+v, want %s and %d contacts", got, state, contacts)
		}
	}
}

func TestContacts(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.NoCalendars = true
	sim.SetBook("alice", "b", "Friends")
	sim.Put("alice", "b", "a", davtest.Contact("a", "Zoë Boot", "EMAIL:zoe@example.org"))
	sim.Put("alice", "b", "bad", "x")
	s := newAccountServer(t, testBox(t))
	s.withCalendar(testBox(t), sim.URL)
	s.call(s.alice, "PUT", "/api/v1/dav/account", davLogin("alice", davPassword), 200)
	got := s.waitAddressBooks(s.alice, davstore.Idle, 1)
	if b := got.AddressBooks[0]; len(got.AddressBooks) != 1 || b.Name != "Friends" || b.Unreadable != 1 {
		t.Errorf("%+v", got)
	}
	s.waitCalendars(s.alice, davstore.Idle, "") // none, which is no error

	list := decode[[]contacts.Suggestion](t, s.call(s.alice, "GET", "/api/v1/addresses?q=zoe", "", 200))
	if len(list) != 1 || list[0] != (contacts.Suggestion{Name: "Zoë Boot", Addr: "zoe@example.org"}) {
		t.Errorf("suggestions %+v", list)
	}
	sim.Put("alice", "b", "c", davtest.Contact("c", "Cy"))
	s.call(s.alice, "POST", "/api/v1/address-books/refresh", "", 204)
	s.waitAddressBooks(s.alice, davstore.Idle, 2)

	for _, path := range []string{"/api/v1/addresses?q=zoe", "/api/v1/address-books"} {
		if body := s.call(s.bob, "GET", path, "", 200).Body.String(); strings.Contains(body, "Zo") || strings.Contains(body, "Friends") {
			t.Errorf("bob sees %s", body)
		}
		s.call(nil, "GET", path, "", 401)
	}
	s.call(nil, "POST", "/api/v1/address-books/refresh", "", 401)

	s.call(s.alice, "DELETE", "/api/v1/dav/account", "", 204)
	if body := s.call(s.alice, "GET", "/api/v1/addresses?q=zoe", "", 200).Body.String(); body != "[]\n" {
		t.Errorf("after removing the login: %s", body)
	}
}
