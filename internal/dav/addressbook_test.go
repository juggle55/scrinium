package dav

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/dav/davtest"
)

// Where the address books are, for servers that keep them in different places.
func TestAddressBookHomes(t *testing.T) {
	const (
		ns       = ` xmlns="urn:ietf:params:xml:ns:carddav"`
		calendar = "/.well-known/caldav"
		contacts = "/.well-known/carddav"
	)
	principal := func(path string) string {
		return multistatus(propstat("/", "200 OK", `<current-user-principal><href>`+path+`</href></current-user-principal>`))
	}
	home := multistatus(propstat("/", "200 OK", `<addressbook-home-set`+ns+`><href xmlns="DAV:">/books/</href></addressbook-home-set>`))
	other := multistatus(propstat("/", "200 OK", toHome))
	for _, tt := range []struct {
		name, base string
		answers    map[string]string
		want       string
		kind       Kind
	}{
		{"one user for both", "/", map[string]string{calendar: principal("/p/"), "/p/": home}, "/books/", -1},
		{"well-known", "/", map[string]string{contacts: principal("/p/"), "/p/": home}, "/books/", -1},
		{"like RustiCal", "/caldav/", map[string]string{"/caldav/": principal("/c/p/"), "/c/p/": other, contacts: "-> /carddav/", "/carddav/": principal("/d/p/"), "/d/p/": home}, "/books/", -1},
		{"none", "/", map[string]string{calendar: principal("/p/"), "/p/": other}, "", -1},
		{"none, and a web page instead", "/", map[string]string{calendar: principal("/p/"), "/p/": other, contacts: "<html></html>"}, "", -1},
		{"somewhere else", "/", map[string]string{calendar: principal("/p/"), "/p/": other, contacts: "-> https://contacts.example.com/"}, "", Foreign},
		{"no such server", "/", map[string]string{}, "", NotDAV},
		{"no such user", "/", map[string]string{"/": principal("/p/")}, "", NotDAV},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := testClient(t, simulate(t, tt.answers).URL+tt.base).Homes(context.Background(), AddressBooks)
			if strings.Join(got, ",") != tt.want || kindOf(err) != tt.kind {
				t.Errorf("%q %v", got, err)
			}
			if err == nil && got == nil {
				t.Error("nil, although this is an answer")
			}
		})
	}

	// While something is in trouble, nobody knows whether there are any.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case contacts:
			http.Error(w, "no", http.StatusBadGateway)
		case "/":
			w.WriteHeader(http.StatusMultiStatus)
			w.Write([]byte(principal("/p/"))) //nolint:errcheck
		default:
			w.WriteHeader(http.StatusMultiStatus)
			w.Write([]byte(other)) //nolint:errcheck
		}
	}))
	defer srv.Close()
	if got, err := testClient(t, srv.URL).Homes(context.Background(), AddressBooks); kindOf(err) != Status {
		t.Errorf("%q %v", got, err)
	}
}

func TestRealAddressBooks(t *testing.T) {
	davtest.Each(t, "alice", func(t *testing.T, s davtest.Server) {
		ctx := context.Background()
		book := s.MakeAddressBook(t, "Friends &amp; Büro")
		calendar := s.MakeCalendar(t, "Not contacts", "#aa3300", "VEVENT")
		paths := []string{""}
		if s.Name == "RustiCal" {
			paths = append(paths, "/caldav", "/carddav")
		}
		for _, path := range paths {
			c := New(s.URL.JoinPath(path), s.Username, s.Password)
			for content, want := range map[*Content]string{AddressBooks: book, Calendars: calendar} {
				homes, err := c.Homes(ctx, content)
				if err != nil {
					t.Fatalf("%q: %v", path, err)
				}
				list, err := c.Collections(ctx, content, homes)
				if err != nil {
					t.Fatalf("%q: %v", path, err)
				}
				if !slices.ContainsFunc(list, func(c Collection) bool { return same(c.Path, want) }) {
					t.Errorf("%q: %s is missing in %+v", path, want, list)
				}
				for _, found := range list {
					if same(found.Path, book) && (content != AddressBooks || found.Name != "Friends & Büro" || found.ReadOnly) {
						t.Errorf("%q: %+v", path, found)
					}
				}
			}
		}

		c := New(s.URL, s.Username, s.Password)
		var objects []string
		for _, name := range []string{"Ada", "Bo & <Co>"} {
			object := NewPath(book, ".vcf")
			if _, err := c.Put(ctx, object, "text/vcard; charset=utf-8", []byte(davtest.Contact(name, name)), ""); err != nil {
				t.Fatal(err)
			}
			objects = append(objects, object)
		}
		items, token, err := c.Changes(ctx, book, "")
		if err != nil || len(items) != 2 || token == "" {
			t.Fatalf("%+v %q %v", items, token, err)
		}
		items, err = c.Multiget(ctx, AddressBooks, book, append(objects, book+"none.vcf"))
		if err != nil || len(items) != 3 {
			t.Fatalf("%+v %v", items, err)
		}
		for i, want := range []string{"FN:Ada", "FN:Bo & <Co>"} {
			if !slices.ContainsFunc(items, func(item Item) bool {
				return PathKey(item.Path) == PathKey(objects[i]) && strings.Contains(item.Data, want) && item.ETag != ""
			}) {
				t.Errorf("%s is missing in %+v", want, items)
			}
		}
	})
}

func TestChangeRealAddressBooks(t *testing.T) {
	davtest.Each(t, "alice", func(t *testing.T, s davtest.Server) {
		ctx := context.Background()
		c := New(s.URL, s.Username, s.Password)
		homes, err := c.Homes(ctx, AddressBooks)
		if err != nil || len(homes) == 0 {
			t.Fatal(homes, err)
		}
		path := NewPath(homes[0], "/")
		find := func() (name string) {
			list, err := c.Collections(ctx, AddressBooks, homes)
			if err != nil {
				t.Fatal(err)
			}
			for _, found := range list {
				if same(found.Path, path) {
					return found.Name
				}
			}
			return ""
		}
		if err := c.MakeAddressBook(ctx, path, "Friends & <ü>"); err != nil {
			t.Fatal(err)
		}
		if got := find(); got != "Friends & <ü>" {
			t.Errorf("created %q", got)
		}
		name := "Family"
		if err := c.SetLook(ctx, path, &name, nil); err != nil || find() != name {
			t.Errorf("renamed %q %v", find(), err)
		}
		if err := c.DeleteCollection(ctx, path); err != nil || find() != "" {
			t.Errorf("deleted %q %v", find(), err)
		}
	})
}

// What someone stores while Scrinium asks for changes must not be lost: a token that stands for it means
// that no later answer has it.
func TestNothingIsLostBetweenTokens(t *testing.T) {
	davtest.Each(t, "dave", func(t *testing.T, s davtest.Server) {
		ctx := context.Background()
		book := s.MakeAddressBook(t, "Busy")
		c := New(s.URL, s.Username, s.Password)
		_, token, err := c.Changes(ctx, book, "")
		if err != nil {
			t.Fatal(err)
		}
		const n = 200
		stored := make(chan struct{})
		go func() {
			defer close(stored)
			for i := range n {
				name := fmt.Sprintf("c%d", i)
				if status := s.Do(t, "PUT", book+name+".vcf", davtest.Contact(name, name)); status != 201 {
					t.Errorf("PUT: status %d", status)
				}
			}
		}()
		seen := map[string]bool{}
		for last := false; ; {
			items, next, err := c.Changes(ctx, book, token)
			if err != nil {
				<-stored
				t.Fatal(err)
			}
			for _, item := range items {
				seen[PathKey(item.Path)] = true
			}
			token = next
			if last {
				break
			}
			select {
			case <-stored:
				last = true
			default:
			}
		}
		if len(seen) != n {
			t.Errorf("%d of %d", len(seen), n)
		}
	})
}
