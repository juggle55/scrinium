package server

import (
	"net/http"

	"github.com/juggle55/scrinium/internal/phrase"
)

// routes is every route there is, with who may call it. What a handler takes and
// gives is in its signature: `make types` writes the browser's functions from this
// table, and a parameter that does not fit its path stops the start.
//
// After adding one, run `make types`, and add it to the table in routes_test.go with
// a call for each id that it takes.
func (s *server) routes() []route {
	return []route{
		{"GET /healthz", anyone, raw(s.healthz)},
		{"GET /locales/{$}", anyone, answers(s.listLocales)}, // the login page is translated, too
		{"GET /locales/{file}", anyone, raw(s.getLocale)},
		{"GET /api/v1/status", users, answers(s.status)},
		{"GET /api/v1/events", users, raw(s.events)},
		{"POST /api/v1/visibility", users, does(s.setVisibility)},

		// Everything else is no route, or a page of the frontend.
		{"/api/", users, raw(notFound)},
		{"/", anyone, raw(s.page)},
	}
}

func notFound(w http.ResponseWriter, _ *http.Request, _ none) {
	writeError(w, http.StatusNotFound, phrase.Untranslated("not found"))
}
