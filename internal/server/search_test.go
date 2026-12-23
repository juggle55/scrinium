package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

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

	s, ids := openServer(t, "Subject: first\n\nsecretterm here\n", "Subject: second\n\nnothing\n")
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
