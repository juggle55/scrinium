package davtest

import (
	"bytes"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"slices"
	"sync"
	"testing"
)

// Proxy stands between Scrinium and a server, and can break connections. The
// methods of Server go around it.
type Proxy struct {
	Server
	Through       string // the address of the proxy
	mu            sync.Mutex
	before, after string // methods
	late          func(r *http.Request)
	breaks        func(method string) (before, after bool)
	changes       []string
	users         map[string]bool
}

// Users returns who has logged in for requests that change something.
func (p *Proxy) Users() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Sorted(maps.Keys(p.users))
}

// Changes returns the requests so far that change something on the server, as method and
// path, and forgets them.
func (p *Proxy) Changes() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.changes
	p.changes = nil
	return out
}

// NewProxy starts a proxy that passes everything on to s.
func NewProxy(t *testing.T, s Server) *Proxy {
	t.Helper()
	p := &Proxy{Server: s, users: map[string]bool{}}
	pass := httputil.NewSingleHostReverseProxy(s.URL)
	// A server may close an idle connection at the moment the next request goes
	// out on it, and Go does not repeat a PROPFIND.
	pass.Transport = &http.Transport{DisableKeepAlives: true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Scrinium sends a request at once, and so must this. If the body comes after the head,
		// RustiCal may have refused the request already and closed the connection, and its
		// answer is lost.
		body, err := io.ReadAll(r.Body)
		if err != nil {
			panic(http.ErrAbortHandler)
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		p.mu.Lock()
		before, after, late := p.before == r.Method || p.before == "*", p.after == r.Method, p.late
		breaks := p.breaks
		switch r.Method {
		case "GET", "HEAD", "OPTIONS", "PROPFIND", "REPORT":
		default: // better one too many than one that nobody has thought of
			p.changes = append(p.changes, r.Method+" "+r.URL.Path)
			user, _, _ := r.BasicAuth()
			p.users[user] = true
		}
		p.mu.Unlock()
		if breaks != nil {
			before, after = breaks(r.Method)
		}
		if before {
			panic(http.ErrAbortHandler)
		}
		if after {
			pass.ServeHTTP(httptest.NewRecorder(), r)
			panic(http.ErrAbortHandler)
		}
		if late != nil {
			answer := httptest.NewRecorder()
			pass.ServeHTTP(answer, r)
			late(r)
			maps.Copy(w.Header(), answer.Header())
			w.WriteHeader(answer.Code)
			w.Write(answer.Body.Bytes()) //nolint:errcheck
			return
		}
		pass.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	p.Through = srv.URL
	return p
}

// Break ends connections with these methods before the server hears of them,
// or after it has done its work. "*" before stands for all, "" for none.
func (p *Proxy) Break(before, after string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.before, p.after = before, after
}

// Late runs do for each request after the server has answered, and before
// Scrinium gets the answer. What do changes is not in it. Nil ends this.
func (p *Proxy) Late(do func(r *http.Request)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.late = do
}

// BreakIf decides for each request whether its connection ends before or after
// the server has heard of it. Nil ends this.
func (p *Proxy) BreakIf(decide func(method string) (before, after bool)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.breaks = decide
}
