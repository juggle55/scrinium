package server

import (
	"bytes"
	"net/http"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/phrase"
)

// listLocales names the languages that users can choose.
func listLocales(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, http.StatusOK, locale.List())
}

// getLocale answers with everything of one language.
func getLocale(w http.ResponseWriter, r *http.Request) {
	code, isJSON := strings.CutSuffix(r.PathValue("file"), ".json")
	if !isJSON || !locale.Known(code) {
		writeError(w, http.StatusNotFound, phrase.Untranslated("there is no such language"))
		return
	}
	data, etag := locale.In(code).JSON()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache") // asks each time, and mostly gets a 304
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}
