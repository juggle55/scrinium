package server

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// silent has the routes that change something and announce nothing, and why no page has to hear of it.
var silent = map[string]string{
	// Whoever writes does so every two seconds. Other windows load the drafts when someone comes back to them.
	"POST /api/v1/drafts":             "a draft",
	"PUT /api/v1/drafts/{id}":         "a draft",
	"DELETE /api/v1/drafts/{id}":      "a draft",
	"POST /api/v1/drafts/{id}/closed": "a draft",
	"POST /api/v1/uploads":            "part of a draft",
	"DELETE /api/v1/uploads/{id}":     "part of a draft",
	// Nobody announces what administrators do. Their list is loaded again every half a minute.
	"POST /api/v1/admin/users/{id}/invitation": "for administrators",
}

// TestChangesAreAnnounced calls every route with the user's own ids. Browsers keep what they have loaded until they
// hear of a change, so what changes the database has to be announced. What needs a mail server is only refused here.
func TestChangesAreAnnounced(t *testing.T) {
	t.Parallel()
	s, alice, _ := newRouteServer(t)
	s.confirm(s.alice)
	type call struct {
		pattern string
		routeCall
	}
	var calls []call
	for pattern, list := range routes {
		if !strings.HasPrefix(pattern, "GET ") {
			for _, c := range list {
				calls = append(calls, call{pattern, c})
			}
		}
	}
	// What removes something comes last, or there is nothing left to change.
	last := func(c call) int {
		switch {
		case strings.Contains(c.pattern, "/accounts/{id}") && strings.HasPrefix(c.pattern, "DELETE "), strings.Contains(c.pattern, "/auth/"):
			return 2
		case strings.HasPrefix(c.pattern, "DELETE "), strings.Contains(c.pattern, "/undo"):
			return 1
		}
		return 0
	}
	slices.SortFunc(calls, func(a, b call) int {
		if d := last(a) - last(b); d != 0 {
			return d
		}
		return strings.Compare(a.pattern+a.path+a.body, b.pattern+b.path+b.body)
	})
	announced := map[string]bool{}
	before := dump(t, s.db)
	for _, c := range calls {
		state := s.opts.Events.State(1)
		rec := s.request(s.alice, c.pattern, c.routeCall, alice.with(alice))
		after := dump(t, s.db)
		if rec.Code < 300 && after != before {
			// Some of them leave it to a worker.
			for end := time.Now().Add(2 * time.Second); s.opts.Events.State(1) == state && silent[c.pattern] == "" && time.Now().Before(end); {
				time.Sleep(5 * time.Millisecond)
			}
			if s.opts.Events.State(1) != state {
				announced[c.pattern] = true
			} else if silent[c.pattern] == "" {
				t.Errorf("%s announces nothing:\n%.500s", c.pattern, difference(before, after))
			}
		}
		before = dump(t, s.db)
	}
	if len(announced) < 35 {
		t.Errorf("only %d routes have changed something: %v", len(announced), announced)
	}
}
