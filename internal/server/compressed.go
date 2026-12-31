package server

import (
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// Only what is the same for everyone is compressed: the built frontend and the languages. Never compress an
// answer of the API: what a stranger can put into it, such as the text of a mail, would give away a secret next
// to it by how small the answer gets (BREACH).

// encodings are the copies that web/scripts/compress.mjs makes, the smallest first.
var encodings = []struct{ name, ending string }{{"br", ".br"}, {"gzip", ".gz"}}

// understands reports whether the browser understands an encoding.
func understands(r *http.Request, encoding string) bool {
	any := false
	for part := range strings.SplitSeq(strings.Join(r.Header.Values("Accept-Encoding"), ","), ",") {
		name, params, _ := strings.Cut(part, ";")
		wanted := true
		if key, value, ok := strings.Cut(params, "="); ok && strings.EqualFold(strings.TrimSpace(key), "q") {
			q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			wanted = err == nil && q > 0
		}
		switch name = strings.TrimSpace(name); {
		case strings.EqualFold(name, encoding):
			return wanted
		case name == "*":
			any = wanted
		}
	}
	return any
}

// isCopy reports whether a file is only there to be picked by serveSmallest.
func isCopy(name string) bool {
	for _, e := range encodings {
		if strings.HasSuffix(name, e.ending) {
			return true
		}
	}
	return false
}

// serveSmallest serves a file of the frontend, or the smallest copy of it that the browser understands. Without
// copies, as in development, it is the file itself.
func serveSmallest(w http.ResponseWriter, r *http.Request, files fs.FS, name string) {
	for _, e := range encodings {
		info, err := fs.Stat(files, name+e.ending)
		if err != nil {
			continue
		}
		varyByEncoding(w)
		if !understands(r, e.name) {
			continue
		}
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(name))) // and not that of the copy
		}
		setEncoding(w, e.name, info.Size())
		http.ServeFileFS(w, r, files, name+e.ending)
		return
	}
	http.ServeFileFS(w, r, files, name)
}

// varyByEncoding tells a cache in between that not every browser gets the same.
func varyByEncoding(w http.ResponseWriter) { w.Header().Set("Vary", "Accept-Encoding") }

// setEncoding also sets the length, which net/http leaves out for what is encoded.
func setEncoding(w http.ResponseWriter, name string, size int64) {
	w.Header().Set("Content-Encoding", name)
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
}
