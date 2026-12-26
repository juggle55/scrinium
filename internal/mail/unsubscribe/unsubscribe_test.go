package unsubscribe

import (
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/publicnet"
)

func everywhere(netip.Addr) bool { return true }

// start has a server and a client that trusts it.
func start(t *testing.T, handle http.HandlerFunc) (*Client, *url.URL) {
	t.Helper()
	srv := httptest.NewTLSServer(handle)
	t.Cleanup(srv.Close)
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	u, err := url.Parse(srv.URL + "/u?who=alice-4711")
	if err != nil {
		t.Fatal(err)
	}
	return New(everywhere, roots), u
}

func TestPost(t *testing.T) {
	var asked []string
	c, u := start(t, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1000); err != nil || len(r.MultipartForm.Value) != 1 || len(r.MultipartForm.File) != 0 {
			t.Errorf("the form: %v %+v", err, r.MultipartForm)
		}
		asked = append(asked, r.Method+" "+r.URL.String()+" "+r.PostForm.Get("List-Unsubscribe"))
		names := []string{}
		for name := range r.Header {
			names = append(names, name)
		}
		slices.Sort(names)
		if got := strings.Join(names, " "); got != "Connection Content-Length Content-Type User-Agent" || r.UserAgent() != "Scrinium" {
			t.Errorf("headers: %v", r.Header)
		}
		http.SetCookie(w, &http.Cookie{Name: "a", Value: "b"})
		w.WriteHeader(http.StatusAccepted)
	})
	for range 2 { // no cookie the second time
		if err := c.Post(t.Context(), 1, u); err != nil {
			t.Fatal(err)
		}
	}
	if len(asked) != 2 || asked[0] != "POST /u?who=alice-4711 One-Click" {
		t.Errorf("asked: %q", asked)
	}
}

func TestRefused(t *testing.T) {
	calls := 0
	c, u := start(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/u?who=alice-4711", http.StatusTemporaryRedirect)
		case "/broken":
			w.Header().Set("Location", "https://[alice-4711")
			w.WriteHeader(http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	for path, status := range map[string]int{"/redirect": 307, "/x": 404} {
		var refused *RefusedError
		if err := c.Post(t.Context(), 1, u.JoinPath("..", path)); !errors.As(err, &refused) || refused.Status != status {
			t.Errorf("%s: %v", path, err)
		}
	}
	if err := c.Post(t.Context(), 1, u.JoinPath("..", "/broken")); err == nil || strings.Contains(err.Error(), "4711") {
		t.Errorf("a broken redirect: %v", err)
	}
	if calls != 3 {
		t.Errorf("%d requests", calls)
	}
}

// TestNoAnswer checks also that no error names the address.
func TestNoAnswer(t *testing.T) {
	c, u := start(t, func(http.ResponseWriter, *http.Request) { t.Error("something was asked") })
	private := New(publicnet.Contains, nil)
	strange := New(everywhere, nil) // does not know the certificate
	plain := *u
	plain.Scheme = "http"
	for name, x := range map[string]struct {
		client  *Client
		address string
		want    string
	}{
		"a private address":   {private, u.String(), "not public"},
		"another certificate": {strange, u.String(), "certificate"},
		"without encryption":  {c, plain.String(), ""},
		"nobody there":        {c, "https://127.0.0.1:1/alice-4711", "connection"},
		"no such name":        {c, "https://nothing.invalid/alice-4711", "name"},
	} {
		address, _ := url.Parse(x.address)
		err := x.client.Post(t.Context(), 1, address)
		if !errors.Is(err, ErrNoAnswer) || !strings.Contains(err.Error(), x.want) || strings.Contains(err.Error(), "4711") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSlowAndLong(t *testing.T) {
	over := make(chan struct{})
	c, u := start(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			<-over
			return
		}
		for r.Context().Err() == nil { // until nobody listens any more
			if _, err := io.WriteString(w, strings.Repeat("x", 10_000)); err != nil {
				return
			}
		}
	})
	defer close(over)
	if err := c.Post(t.Context(), 1, u); err != nil {
		t.Errorf("an answer without an end: %v", err)
	}
	if c.http.Timeout != 10*time.Second {
		t.Errorf("it takes up to %s", c.http.Timeout)
	}
	c.http.Timeout = 50 * time.Millisecond
	if err := c.Post(t.Context(), 1, u.JoinPath("..", "slow")); !errors.Is(err, ErrNoAnswer) || !strings.Contains(err.Error(), "too long") {
		t.Errorf("a slow answer: %v", err)
	}
}

func TestLimit(t *testing.T) {
	calls := 0
	c, u := start(t, func(http.ResponseWriter, *http.Request) { calls++ })
	now := time.Now()
	c.now = func() time.Time { return now }
	for i := range limit + 3 {
		if err := c.Post(t.Context(), 1, u); errors.Is(err, ErrTooMany) != (i >= limit) {
			t.Fatalf("%d: %v", i, err)
		}
	}
	if calls != limit {
		t.Errorf("%d requests", calls)
	}
	if err := c.Post(t.Context(), 2, u); err != nil {
		t.Errorf("someone else: %v", err)
	}
	now = now.Add(period)
	if err := c.Post(t.Context(), 1, u); err != nil {
		t.Errorf("an hour later: %v", err)
	}
	c.Forget(1)
	if len(c.made) != 1 {
		t.Errorf("%d users are left", len(c.made))
	}
}
