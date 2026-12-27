package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSPA(t *testing.T) {
	t.Parallel()
	dist := fstest.MapFS{
		"index.html":          {Data: []byte("<html>app</html>")},
		"assets/app-1a2b.js":  {Data: []byte("console.log(1)")},
		"icon.png":            {Data: []byte("png")},
		"manifest.json":       {Data: []byte("{}")},
		"sw.js":               {Data: []byte("worker")},
		"theme.js":            {Data: []byte("theme")},
		"assets/a-1a2b.woff2": {Data: []byte("wOF2font")},
	}
	h := spa(dist)

	tests := []struct {
		name, method, path string
		wantStatus         int
		wantBody           string
		wantCache          string
		wantType           string
	}{
		{"root serves index", "GET", "/", 200, "app", "no-cache", "text/html; charset=utf-8"},
		{"client route falls back to index", "GET", "/inbox/42", 200, "app", "no-cache", "text/html; charset=utf-8"},
		{"hashed asset is cached forever", "GET", "/assets/app-1a2b.js", 200, "console.log", "public, max-age=31536000, immutable", "text/javascript; charset=utf-8"},
		{"index by its name", "GET", "/index.html", 200, "app", "no-cache", "text/html; charset=utf-8"},
		{"icon", "GET", "/icon.png", 200, "png", "public, max-age=86400", "image/png"},
		{"manifest", "GET", "/manifest.json", 200, "{}", "no-cache", "application/manifest+json"},
		{"service worker", "GET", "/sw.js", 200, "worker", "no-cache", "text/javascript; charset=utf-8"},
		{"theme before the styles", "GET", "/theme.js", 200, "theme", "no-cache", "text/javascript; charset=utf-8"},
		{"font", "GET", "/assets/a-1a2b.woff2", 200, "wOF2", "public, max-age=31536000, immutable", "font/woff2"},
		{"missing icon", "GET", "/favicon.ico", 404, "not found", "", ""},
		{"asset of another version", "GET", "/assets/app-old.js", 404, "not found", "", ""},
		{"route with a dot further down", "GET", "/calendar/a.b", 200, "app", "no-cache", ""},
		{"post is rejected", "POST", "/", 405, "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %q, want it to contain %q", rec.Body.String(), tt.wantBody)
			}
			if tt.wantCache != "" && rec.Header().Get("Cache-Control") != tt.wantCache {
				t.Errorf("Cache-Control = %q, want %q", rec.Header().Get("Cache-Control"), tt.wantCache)
			}
			if got := rec.Header().Get("Content-Type"); tt.wantType != "" && got != tt.wantType {
				t.Errorf("Content-Type = %q, want %q", got, tt.wantType)
			}
		})
	}
}

func TestSPAWithoutBuiltFrontend(t *testing.T) {
	t.Parallel()
	h := spa(fstest.MapFS{".gitkeep": {}})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestUnknownAPIRouteIsJSON404(t *testing.T) {
	t.Parallel()
	h := newTestServer(t, Options{})
	rec := do(h, "GET", "/api/v1/nope", "", loginCookie(t, h))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("security headers missing")
	}
}
