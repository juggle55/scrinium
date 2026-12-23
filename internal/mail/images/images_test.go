package images

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

const png = "\x89PNG\r\n\x1a\n rest"

func TestIsPublic(t *testing.T) {
	for addr, want := range map[string]bool{
		"1.1.1.1": true, "2606:4700:4700::1111": true,
		"127.0.0.1": false, "10.0.0.1": false, "172.16.0.1": false, "192.168.1.1": false, "169.254.169.254": false,
		"0.0.0.0": false, "100.100.1.1": false, "224.0.0.1": false, "255.255.255.255": false,
		"::1": false, "::": false, "fe80::1": false, "fd00::1": false, "ff02::1": false,
		"::ffff:127.0.0.1": false, "::ffff:10.0.0.1": false, "64:ff9b::7f00:1": false, "2002:7f00:1::": false,
	} {
		if got := isPublic(netip.MustParseAddr(addr)); got != want {
			t.Errorf("isPublic(%s) = %v", addr, got)
		}
	}
}

func TestLoad(t *testing.T) {
	var headers http.Header
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) {
		headers = r.Header
		w.Header().Set("Content-Type", "text/html") // must not matter
		w.Write([]byte(png))
	})
	mux.HandleFunc("/svg", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
	})
	mux.HandleFunc("/html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("<html>secret</html>"))
	})
	mux.HandleFunc("/large", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(png + strings.Repeat("x", maxSize)))
	})
	mux.Handle("/redirect", http.RedirectHandler("/ok", http.StatusFound))
	mux.Handle("/loop", http.RedirectHandler("/loop", http.StatusFound))
	mux.Handle("/file", http.RedirectHandler("file:///etc/passwd", http.StatusFound))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	open := newLoader(func(netip.Addr) bool { return true })
	for _, path := range []string{"/ok", "/redirect"} {
		data, typ, err := open.Load(context.Background(), strings.Replace(srv.URL, "://", "://user:pass@", 1)+path)
		if err != nil || typ != "image/png" || string(data) != png {
			t.Errorf("%s: %q %s %v", path, data, typ, err)
		}
		for _, h := range []string{"Referer", "Cookie", "Authorization"} {
			if headers.Get(h) != "" {
				t.Errorf("%s: sent %s", path, h)
			}
		}
	}
	for _, path := range []string{"/svg", "/html", "/large", "/loop", "/file", "/missing"} {
		if data, _, err := open.Load(context.Background(), srv.URL+path); !errors.Is(err, ErrRefused) || data != nil {
			t.Errorf("%s: %d bytes, %v", path, len(data), err)
		}
	}
	for _, address := range []string{"file:///etc/passwd", "gopher://x", "://", ""} {
		if _, _, err := open.Load(context.Background(), address); err == nil {
			t.Errorf("%q was loaded", address)
		}
	}
}

func TestPrivateAddressesAreRefused(t *testing.T) {
	called := false
	inside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.Write([]byte(png))
	}))
	defer inside.Close()
	port := inside.URL[strings.LastIndex(inside.URL, ":"):]
	l := NewLoader()
	for _, host := range []string{"127.0.0.1", "localhost", "[::ffff:127.0.0.1]", "2130706433", "0"} {
		if _, _, err := l.Load(context.Background(), "http://"+host+port+"/"); err == nil {
			t.Errorf("%s was loaded", host)
		}
	}
	if called {
		t.Error("the server inside was contacted")
	}
}
