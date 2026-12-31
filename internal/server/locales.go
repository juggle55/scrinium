package server

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/phrase"
)

// listLocales names the languages that users can choose.
func (s *server) listLocales(context.Context, none) ([]locale.Info, error) {
	return locale.List(), nil
}

type localeFile struct {
	File string `path:"file"` // like de.json
}

// getLocale answers with everything of one language.
func (s *server) getLocale(w http.ResponseWriter, r *http.Request, in localeFile) {
	code, isJSON := strings.CutSuffix(in.File, ".json")
	if !isJSON || !locale.Known(code) {
		writeError(w, http.StatusNotFound, phrase.Untranslated("there is no such language"))
		return
	}
	l := locale.In(code)
	data, etag := l.JSON()
	varyByEncoding(w)
	if understands(r, "gzip") {
		data, etag = l.Gzip()
		setEncoding(w, "gzip", int64(len(data)))
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache") // asks each time, and mostly gets a 304
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}
