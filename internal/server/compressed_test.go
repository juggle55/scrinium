package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

func TestUnderstands(t *testing.T) {
	t.Parallel()
	for header, want := range map[string]string{
		"":                               "",
		"gzip, deflate, br, zstd":        "br gzip",
		"gzip":                           "gzip",
		"GZIP;q=0.5":                     "gzip",
		"br;q=0, gzip":                   "gzip",
		"br; q=0.000, gzip;q=1.0":        "gzip",
		"*":                              "br gzip",
		"*;q=0":                          "",
		"br;q=0, *":                      "gzip",
		"identity":                       "",
		"xbr, gzipped":                   "",
		"gzip;q=nonsense, br ; q = 0.1 ": "br",
	} {
		r := httptest.NewRequest("GET", "/", nil)
		if header != "" {
			r.Header.Set("Accept-Encoding", header)
		}
		var got []string
		for _, e := range encodings {
			if understands(r, e.name) {
				got = append(got, e.name)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q: %q, want %q", header, got, want)
		}
	}
}

func TestSmallestCopy(t *testing.T) {
	t.Parallel()
	h := spa(fstest.MapFS{
		"index.html":           {Data: []byte("page")},
		"assets/app-1.js":      {Data: []byte("plain")},
		"assets/app-1.js.br":   {Data: []byte("brotli")},
		"assets/app-1.js.gz":   {Data: []byte("gzipped")},
		"manifest.json":        {Data: []byte("{}")},
		"manifest.json.gz":     {Data: []byte("gzipped")},
		"assets/font-1.woff2":  {Data: []byte("font")},
		"assets/only-1.css.br": {Data: []byte("brotli")},
	})
	for _, tt := range []struct {
		path, accept, body, encoding, kind, vary string
	}{
		{"/assets/app-1.js", "gzip, br", "brotli", "br", "text/javascript; charset=utf-8", "Accept-Encoding"},
		{"/assets/app-1.js", "gzip", "gzipped", "gzip", "text/javascript; charset=utf-8", "Accept-Encoding"},
		{"/assets/app-1.js", "", "plain", "", "text/javascript; charset=utf-8", "Accept-Encoding"},
		{"/manifest.json", "gzip, br", "gzipped", "gzip", "application/manifest+json", "Accept-Encoding"},
		{"/manifest.json", "br", "{}", "", "application/manifest+json", "Accept-Encoding"},
		{"/assets/font-1.woff2", "gzip, br", "font", "", "font/woff2", ""},
		{"/inbox/1", "gzip, br", "page", "", "text/html; charset=utf-8", ""},
	} {
		for _, method := range []string{"GET", "HEAD"} {
			r := httptest.NewRequest(method, tt.path, nil)
			r.Header.Set("Accept-Encoding", tt.accept)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			got := w.Header()
			if w.Code != 200 || got.Get("Content-Encoding") != tt.encoding || got.Get("Content-Type") != tt.kind || got.Get("Vary") != tt.vary {
				t.Errorf("%s %s for %q: %d %v", method, tt.path, tt.accept, w.Code, got)
			}
			if tt.encoding != "" && got.Get("Content-Length") != strconv.Itoa(len(tt.body)) {
				t.Errorf("%s: length %s", tt.path, got.Get("Content-Length"))
			}
			if method == "GET" && w.Body.String() != tt.body {
				t.Errorf("%s for %q: %q", tt.path, tt.accept, w.Body)
			}
		}
	}
	// Nobody asks for a copy by its name, and one without its file is a mistake of the build.
	for _, path := range []string{"/assets/app-1.js.br", "/assets/app-1.js.gz", "/assets/only-1.css", "/manifest.json.gz"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusNotFound {
			t.Error(path, w.Code)
		}
	}
}

// TestOnlyWhatIsPublicIsCompressed finds other places that begin to compress something.
func TestOnlyWhatIsPublicIsCompressed(t *testing.T) {
	t.Parallel()
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		code, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(code), "setEncoding(") || strings.Contains(string(code), `"Content-Encoding"`) || strings.Contains(string(code), `"compress/`) {
			found = append(found, f.Name())
		}
	}
	if got := strings.Join(found, " "); got != "compressed.go locales.go" {
		t.Errorf("compressed in %s: never do that with answers of the API, see compressed.go", got)
	}
}
