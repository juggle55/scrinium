package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/mail/cache"
)

func (s *accountServer) find(who *http.Cookie, body map[string]any) (out []string) {
	s.t.Helper()
	for {
		b, _ := json.Marshal(body)
		p := decode[cache.Page](s.t, s.call(who, "POST", "/api/v1/search", string(b), 200))
		for _, m := range p.Messages {
			out = append(out, m.Subject)
		}
		if p.NextCursor == "" || len(out) > 100 {
			return out
		}
		body["before"] = p.NextCursor
	}
}

func TestSearchAPI(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)

	s := newAccountServer(t, testBox(t))
	_, inbox := s.addMail(s.alice, "apple", 5)
	s.addMail(s.alice, "pear", 2)
	_, bobs := s.addMail(s.bob, "apple-bob", 2)

	for _, test := range []struct {
		body map[string]any
		want string
	}{
		{map[string]any{"query": "apple", "limit": 2}, "apple4 apple3 apple2 apple1 apple0"},
		{map[string]any{"query": "apple is:read"}, "apple3 apple0"},
		{map[string]any{"query": "pear", "mailboxId": inbox}, ""},
		{map[string]any{"query": "  "}, ""},
		// The messages are from the first minutes of 1970 in UTC.
		{map[string]any{"query": "pear before:1970-01-01", "timeZone": "Europe/Berlin"}, ""},
		{map[string]any{"query": "pear before:1970-01-01", "timeZone": "America/New_York"}, "pear1 pear0"},
	} {
		if got := strings.Join(s.find(s.alice, test.body), " "); got != test.want {
			t.Errorf("%v: got %q, want %q", test.body, got, test.want)
		}
	}
	if got := s.find(s.bob, map[string]any{"query": "apple"}); len(got) != 2 {
		t.Errorf("bob found %v", got)
	}

	s.call(s.alice, "POST", "/api/v1/search", fmt.Sprintf(`{"query":"x","mailboxId":%d}`, bobs), 404)
	for _, bad := range []string{`{`, `{"query":"x","limit":-1}`, `{"query":"x","before":"x"}`, `{"query":"x","timeZone":"Mars/Base"}`,
		`{"query":"after:secretterm"}`, `{"query":"in:secretterm"}`} {
		s.call(s.alice, "POST", "/api/v1/search", bad, 400)
	}
	if text := log.String(); strings.Contains(text, "apple") || strings.Contains(text, "secretterm") {
		t.Errorf("search terms were logged: %s", text)
	}
}

func TestSearchTextsAPI(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)

	// Behind what the cache has as a preview, where it needs no server.
	s, ids := openServer(t, "Subject: first\n\n"+strings.Repeat("Good morning. ", 20)+"secretterm here\n", "Subject: second\n\nnothing\n")
	rec := s.call(s.alice, "POST", "/api/v1/search/texts", `{"query":"secretterm"}`, 200)
	if ct := rec.Header().Get("Content-Type"); ct != "application/x-ndjson" {
		t.Errorf("content type %s", ct)
	}
	want := fmt.Sprintf(`{"accounts":[1]}|{"accountId":1,"ids":[%d]}|{"accountId":1,"done":true}|`, ids[0])
	if got := strings.ReplaceAll(rec.Body.String(), "\n", "|"); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	// The hits become part of the instant results.
	if got := s.find(s.alice, map[string]any{"query": "secretterm", "keep": ids[:1]}); strings.Join(got, " ") != "first" {
		t.Errorf("results = %v", got)
	}
	if got := s.call(s.alice, "POST", "/api/v1/search/texts", `{"query":"is:unread"}`, 200).Body.String(); got != "{}\n" {
		t.Errorf("without words: %s", got)
	}
	if got := s.call(s.bob, "POST", "/api/v1/search/texts", `{"query":"secretterm"}`, 200).Body.String(); got != "{}\n" {
		t.Errorf("bob got %s", got)
	}
	s.call(s.bob, "POST", "/api/v1/search/texts", `{"query":"secretterm","mailboxId":1}`, 404)
	s.call(s.alice, "POST", "/api/v1/search/texts", `{"query":"secretterm in:nowhere"}`, 400)
	s.call(s.alice, "POST", "/api/v1/search/texts", `{"query":"x","timeZone":"Mars/Base"}`, 400)
	s.opts.Sync.Close()
	if strings.Contains(log.String(), "secretterm") {
		t.Errorf("search terms were logged: %s", log.String())
	}
}

func TestSearchElsewhere(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)

	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	sim.Put("alice", "a", "e", davtest.Event("e", "20260102T090000Z", "Regatta Kiel"))
	sim.SetBook("alice", "b", "Friends")
	sim.Put("alice", "b", "c", davtest.Contact("c", "Regatta Verein"))
	s := newAccountServer(t, testBox(t))
	s.withCalendar(testBox(t), sim.URL)
	s.call(s.alice, "PUT", "/api/v1/dav/account", davLogin("alice", davPassword), 200)
	s.waitCalendars(s.alice, davstore.Idle, "Work")
	s.waitAddressBooks(s.alice, davstore.Idle, 1)

	const events, people = "/api/v1/search/calendar", "/api/v1/search/contacts"
	body := func(q string) string { return fmt.Sprintf(`{"query":%q,"timeZone":"Europe/Berlin"}`, q) }
	for _, tt := range []struct {
		query           string
		events, people  int
		noDate, skipped bool
	}{{"regatta", 1, 1, false, false}, {"kiel", 1, 0, false, false}, {"regatta before:2026-02-01", 1, 0, true, false}, {"regatta from:x", 0, 0, true, true}, {"", 0, 0, true, true}} {
		e := decode[foundEvents](t, s.call(s.alice, "POST", events, body(tt.query), 200))
		c := decode[foundContacts](t, s.call(s.alice, "POST", people, body(tt.query), 200))
		if len(e.Events) != tt.events || len(c.Contacts) != tt.people || e.Skipped != tt.skipped || c.Skipped != tt.noDate || e.Events == nil || c.Contacts == nil {
			t.Errorf("%q: %+v %+v", tt.query, e, c)
		}
	}
	for _, path := range []string{events, people} {
		if got := s.call(s.bob, "POST", path, body("regatta"), 200).Body.String(); strings.Contains(got, "Kiel") || strings.Contains(got, "Verein") {
			t.Errorf("bob finds %s", got)
		}
		s.call(nil, "POST", path, body("regatta"), 401)
		s.call(s.alice, "POST", path, body("before:x"), 400)
		s.call(s.alice, "POST", path, `{"query":"x"}`, 400)
		s.call(s.alice, "POST", path, body(strings.Repeat("x", 501)), 400)
		s.call(s.alice, "GET", path+"?query=x", "", 404)
	}
	if strings.Contains(strings.ToLower(log.String()), "regatta") {
		t.Errorf("the log has search terms: %s", log.String())
	}
}
