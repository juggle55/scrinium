package davtest

import (
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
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
}

// NewProxy starts a proxy that passes everything on to s.
func NewProxy(t *testing.T, s Server) *Proxy {
	t.Helper()
	p := &Proxy{Server: s}
	pass := httputil.NewSingleHostReverseProxy(s.URL)
	// A server may close an idle connection at the moment the next request goes
	// out on it, and Go does not repeat a PROPFIND.
	pass.Transport = &http.Transport{DisableKeepAlives: true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		before, after := p.before == r.Method || p.before == "*", p.after == r.Method
		p.mu.Unlock()
		if before {
			panic(http.ErrAbortHandler)
		}
		if after {
			pass.ServeHTTP(httptest.NewRecorder(), r)
			panic(http.ErrAbortHandler)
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
