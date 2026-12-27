package server

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	imagepng "image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/mail/cache"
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
	t.Parallel()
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

// TestContactMessages is about whose contact and whose mail it is. Which messages are found
// is in the tests of package cache.
func TestContactMessages(t *testing.T) {
	t.Parallel()
	s, _, _ := newRouteServer(t)
	save := func(who *http.Cookie, name string, list ...cache.Envelope) int64 {
		_, inbox := s.addMail(who, name, 0)
		if _, err := cache.NewStore(s.db).Save(t.Context(), inbox, list); err != nil {
			t.Fatal(err)
		}
		return inbox
	}
	from := func(uid uint32, subject, addr string) cache.Envelope {
		return cache.Envelope{UID: uid, Subject: subject, From: cache.Address{Addr: addr}, ReceivedAt: time.Unix(int64(uid)*60, 0)}
	}
	contact := func(who *http.Cookie, emails string) string {
		book := decode[addressBooksResponse](t, s.call(who, "GET", "/api/v1/address-books", "", 200)).AddressBooks[0].ID
		c := decode[contacts.Saved](t, s.call(who, "POST", "/api/v1/contacts", fmt.Sprintf(`{"addressBookId":%d,"firstName":"Ann","emails":[%s]}`, book, emails), 201)).Contact
		return fmt.Sprintf("/api/v1/contacts/%d/messages", c.ID)
	}
	inbox := save(s.alice, "alice", from(1, "one", "ann@x.test"), from(2, "two", "ANN@work.test"), from(3, "other", "joann@x.test"))
	save(s.bob, "bob", from(1, "for bob", "ann@x.test"))

	ann := contact(s.alice, `{"value":"ann@x.test"},{"value":"ann@Work.test"}`)
	list := decode[[]cache.Exchanged](t, s.call(s.alice, "GET", ann, "", 200))
	if len(list) != 2 || list[0].Subject != "two" || list[1].Subject != "one" || list[0].MailboxID != inbox || list[0].Sent || list[0].ReceivedAt != "1970-01-01T00:02:00Z" {
		t.Errorf("%+v", list)
	}
	s.call(s.bob, "GET", ann, "", 404)
	s.call(nil, "GET", ann, "", 401)
	if list := decode[[]cache.Exchanged](t, s.call(s.bob, "GET", contact(s.bob, `{"value":"ann@x.test"}`), "", 200)); len(list) != 1 || list[0].Subject != "for bob" {
		t.Errorf("bob: %+v", list)
	}
	for _, emails := range []string{"", `{"value":"nobody@x.test"}`} {
		if body := s.call(s.alice, "GET", contact(s.alice, emails), "", 200).Body.String(); body != "[]\n" {
			t.Errorf("%q: %s", emails, body)
		}
	}
}

func TestContactEditing(t *testing.T) {
	t.Parallel()
	sim := davtest.NewSim(t)
	sim.SetBook("alice", "b", "Friends")
	sim.SetBook("alice", "r", "Company")
	sim.SetReadOnly("alice", "r")
	png := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n" + strings.Repeat("x", 600)))
	sim.Put("alice", "b", "p", davtest.Contact("p", "Pia", "PHOTO;ENCODING=b;TYPE=JPEG:"+png))
	sim.Put("alice", "b", "l", davtest.Contact("l", "Link", "PHOTO;VALUE=uri:"+sim.URL+"/photo.png"))
	sim.Put("alice", "b", "s", davtest.Contact("s", "Svg", "PHOTO;ENCODING=b;TYPE=JPEG:"+base64.StdEncoding.EncodeToString([]byte("<svg onload='x'/>"))))
	s := newAccountServer(t, testBox(t))
	s.withCalendar(testBox(t), sim.URL)
	s.call(s.alice, "PUT", "/api/v1/dav/account", davLogin("alice", davPassword), 200)
	books := s.waitAddressBooks(s.alice, davstore.Idle, 3).AddressBooks
	readOnly, book := books[0].ID, books[1].ID

	const path = "/api/v1/contacts"
	photos := map[string]int{"Pia": 200, "Link": 404, "Svg": 404}
	for _, c := range decode[[]contacts.Contact](t, s.call(s.alice, "GET", path, "", 200)) {
		if c.HasPhoto != (photos[c.Name] == 200) {
			t.Errorf("%+v", c)
		}
		photo := fmt.Sprintf("%s/%d/photo", path, c.ID)
		rec := s.call(s.alice, "GET", photo, "", photos[c.Name])
		if c.HasPhoto {
			h := rec.Header()
			if h.Get("Content-Type") != "image/png" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") || h.Get("Cache-Control") != "private, no-cache" {
				t.Errorf("headers %v", h)
			}
			req := httptest.NewRequest("GET", photo, nil)
			req.AddCookie(s.alice)
			req.Header.Set("If-None-Match", h.Get("ETag"))
			again := httptest.NewRecorder()
			s.h.ServeHTTP(again, req)
			if again.Code != 304 || again.Body.Len() != 0 {
				t.Errorf("the same photo again: %d", again.Code)
			}
		}
		s.call(s.bob, "GET", photo, "", 404)
		s.call(nil, "GET", photo, "", 401)
	}

	body := fmt.Sprintf(`{"addressBookId":%d,"firstName":"Ada","emails":[{"value":"ada@example.org","kind":"work"}]}`, book)
	created := decode[contacts.Saved](t, s.call(s.alice, "POST", path, body, 201)).Contact
	if created.Name != "Ada" || created.ETag == "" || created.Emails[0].Kind != "work" {
		t.Fatalf("%+v", created)
	}
	one := fmt.Sprintf("%s/%d", path, created.ID)
	change := func(etag, rest string) string { return fmt.Sprintf(`{"etag":%q%s}`, etag, rest) }
	changed := decode[contacts.Saved](t, s.call(s.alice, "PUT", one, change(created.ETag, `,"note":"x"`), 200)).Contact
	if changed.Note != "x" || changed.Name != "Ada" {
		t.Errorf("%+v", changed)
	}
	var small, large bytes.Buffer
	noise := image.NewRGBA(image.Rect(0, 0, 400, 400))
	rand.Read(noise.Pix) //nolint:errcheck // never fails
	if err := errors.Join(imagepng.Encode(&small, image.NewGray(image.Rect(0, 0, 40, 40))), imagepng.Encode(&large, noise)); err != nil {
		t.Fatal(err)
	}
	for what, data := range map[string][]byte{"no image": []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("x", 600)), "SVG": []byte("<svg/>"), "half": small.Bytes()[:60], "too large": large.Bytes()} {
		for method, at := range map[string]string{"PUT": one, "POST": path} {
			rec := s.call(s.alice, method, at, fmt.Sprintf(`{"etag":%q,"addressBookId":%d,"firstName":"Ada","photo":%q}`, changed.ETag, book, base64.StdEncoding.EncodeToString(data)), 400)
			if !strings.Contains(rec.Body.String(), "badPhoto") {
				t.Errorf("%s: %s", what, rec.Body)
			}
		}
	}
	changed = decode[contacts.Saved](t, s.call(s.alice, "PUT", one, change(changed.ETag, fmt.Sprintf(`,"photo":%q`, base64.StdEncoding.EncodeToString(small.Bytes()))), 200)).Contact
	if got := s.call(s.alice, "GET", one+"/photo", "", 200); !changed.HasPhoto || !bytes.Equal(got.Body.Bytes(), small.Bytes()) {
		t.Errorf("another photo: %+v", changed)
	}
	changed = decode[contacts.Saved](t, s.call(s.alice, "PUT", one, change(changed.ETag, `,"photo":""`), 200)).Contact
	s.call(s.alice, "GET", one+"/photo", "", 404)
	refused := func(what string, who *http.Cookie, method, body string, reason refusalReason, current bool) {
		t.Helper()
		got := decode[contactRefusal](t, s.call(who, method, one, body, 409))
		if got.Reason != reason || (got.Current != nil) != current || len(got.Error) == 0 {
			t.Errorf("%s: %+v", what, got)
		}
	}
	refused("old version", s.alice, "PUT", change(created.ETag, `,"note":"y"`), refusedChanged, true)
	refused("old version", s.alice, "DELETE", change(created.ETag, ""), refusedChanged, true)
	refused("of others", s.bob, "PUT", change(changed.ETag, `,"note":"y"`), refusedDeleted, false)
	refused("of others", s.bob, "DELETE", change(changed.ETag, ""), refusedDeleted, false)
	s.call(s.bob, "GET", one, "", 404)
	s.call(s.bob, "POST", path, body, 404)
	s.call(s.alice, "POST", path, fmt.Sprintf(`{"addressBookId":%d,"firstName":"x"}`, readOnly), 403)
	for _, bad := range []string{"{", fmt.Sprintf(`{"addressBookId":%d}`, book), fmt.Sprintf(`{"addressBookId":%d,"firstName":"x","birthday":"1"}`, book)} {
		s.call(s.alice, "POST", path, bad, 400)
	}

	removed := decode[removedContact](t, s.call(s.alice, "DELETE", one, change(changed.ETag, ""), 200))
	s.call(s.alice, "GET", one, "", 404)
	undo := fmt.Sprintf(`{"undo":%q}`, removed.Undo)
	s.call(s.bob, "POST", path+"/undo", undo, 409)
	if back := decode[contacts.Saved](t, s.call(s.alice, "POST", path+"/undo", undo, 200)).Contact; back.Note != "x" {
		t.Errorf("undo: %+v", back)
	}

	const all = "/api/v1/address-books"
	s.call(s.alice, "POST", all, `{"name":"New"}`, 204)
	s.call(s.alice, "POST", all, `{"name":""}`, 400)
	books = s.waitAddressBooks(s.alice, davstore.Idle, 4).AddressBooks
	added := fmt.Sprintf("%s/%d", all, books[2].ID)
	s.call(s.alice, "PATCH", added, `{"name":"Newer","hidden":true}`, 204)
	s.call(s.alice, "PATCH", added, `{}`, 400)
	s.call(s.bob, "PATCH", added, `{"hidden":false}`, 404)
	s.call(s.alice, "PATCH", fmt.Sprintf("%s/%d", all, readOnly), `{"name":"x"}`, 403)
	if b := s.waitAddressBooks(s.alice, davstore.Idle, 4).AddressBooks[2]; b.Name != "Newer" || !b.Hidden {
		t.Errorf("%+v", b)
	}
	s.call(s.alice, "DELETE", added, `{"name":"New"}`, 400)
	s.call(s.bob, "DELETE", added, `{"name":"Newer"}`, 404)
	s.call(s.alice, "DELETE", added, `{"name":"Newer"}`, 204)

	const preferences = "/api/v1/preferences"
	if p := decode[auth.Preferences](t, s.call(s.alice, "PATCH", preferences, `{"contactOrder":"first"}`, 200)); p.ContactOrder != auth.ByFirstName || !p.MarkSeenOnOpen {
		t.Errorf("%+v", p)
	}
	s.call(s.alice, "PATCH", preferences, `{"contactOrder":"x"}`, 400)
	if p := decode[auth.Preferences](t, s.call(s.bob, "GET", preferences, "", 200)); p.ContactOrder != auth.ByLastName {
		t.Errorf("of bob: %+v", p)
	}
}
