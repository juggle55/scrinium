package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/phrase"
)

func TestLocales(t *testing.T) {
	t.Parallel()
	handler := New(Options{Frontend: fstest.MapFS{"index.html": {Data: []byte("page")}}})
	get := func(path, etag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("If-None-Match", etag)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	// Nobody is logged in.
	if w := get("/locales/", ""); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `[{"code":"de","name":"Deutsch"},{"code":"en","name":"English"}]` {
		t.Error(w.Code, w.Body)
	}
	w := get("/locales/de.json", "")
	var german struct{ Save string }
	if err := json.Unmarshal(w.Body.Bytes(), &german); err != nil || german.Save != "Speichern" || w.Header().Get("Content-Type") != "application/json" {
		t.Error(w.Code, w.Header(), err)
	}
	if again := get("/locales/de.json", w.Header().Get("ETag")); again.Code != http.StatusNotModified || again.Body.Len() > 0 {
		t.Error("loaded again", again.Code)
	}
	for _, path := range []string{"/locales/fr.json", "/locales/sv.json", "/locales/de", "/locales/testdata.json", "/locales/.json"} {
		if w := get(path, ""); w.Code != http.StatusNotFound {
			t.Error(path, w.Code)
		}
	}
}

func TestLocalesAreCompressed(t *testing.T) {
	t.Parallel()
	handler := New(Options{Frontend: fstest.MapFS{}})
	get := func(encoding, etag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/locales/de.json", nil)
		r.Header.Set("Accept-Encoding", encoding)
		r.Header.Set("If-None-Match", etag)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Header().Get("Vary") != "Accept-Encoding" {
			t.Error("a cache would give everyone the same", w.Header())
		}
		return w
	}
	plain, small := get("", ""), get("br, gzip", "")
	if plain.Header().Get("Content-Encoding") != "" || small.Header().Get("Content-Encoding") != "gzip" || small.Header().Get("Content-Type") != "application/json" {
		t.Error(plain.Header(), small.Header())
	}
	if small.Header().Get("Content-Length") != strconv.Itoa(small.Body.Len()) || small.Body.Len() > plain.Body.Len()/2 {
		t.Error(small.Header(), small.Body.Len())
	}
	etag := small.Header().Get("ETag")
	if etag == plain.Header().Get("ETag") {
		t.Error("two answers have one etag", etag)
	}
	if again := get("gzip", etag); again.Code != http.StatusNotModified || again.Body.Len() > 0 || again.Header().Get("Content-Encoding") != "" {
		t.Error("loaded again", again.Code, again.Header())
	}
	unzip, err := gzip.NewReader(small.Body)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := io.ReadAll(unzip); err != nil || !bytes.Equal(data, plain.Body.Bytes()) {
		t.Error("something else is in it", err)
	}
}

// TestPseudoLanguage reads what the server writes by itself in a language in
// which every text is in brackets. What is outside of them is in the code.
func TestPseudoLanguage(t *testing.T) {
	// Not at the same time as others: the languages are those of the whole program.
	data, _ := locale.In("en").JSON()
	var content map[string]any
	if err := json.Unmarshal(data, &content); err != nil {
		t.Fatal(err)
	}
	delete(content, "recognize")
	content = brackets(content).(map[string]any)
	content["meta"] = map[string]any{"name": "Pseudo"}
	data, _ = json.Marshal(content)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "qps.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := locale.Load(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { locale.Load("") }) //nolint:errcheck
	l := locale.In("qps")
	if l.Code != "qps" {
		t.Fatal("not loaded")
	}

	var texts []string
	add := func(list ...string) { texts = append(texts, list...) }
	n, start := phrase.NotificationIn("qps"), time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	for _, allDay := range []bool{true, false} {
		for _, day := range []int{0, 1, 5} {
			add(n.When(start.AddDate(0, 0, day), start, allDay))
		}
		for _, status := range []string{"accepted", "tentative", "declined"} {
			add2(add)(phrase.AnswerMail(l, status, "1", "", start, allDay, ""))
		}
		for _, kind := range []string{"invite", "update", "cancel", "removed"} {
			add2(add)(phrase.InviteMail(l, kind, "1", phrase.InviteEvent{Start: start, End: start.AddDate(0, 0, 1), AllDay: allDay, Repeats: true, Place: "2"}))
		}
	}
	add2(add)(n.Many(5, []string{"1", "2", "3", "4"}))
	add(n.Reminder(), n.Title(""), n.Invited("", ""), n.Changed("", ""), n.Cancelled("", ""), n.Answered("accepted", "", ""))
	for _, title := range []func() (string, string){n.Test, func() (string, string) { return n.One("", "", true) }, func() (string, string) { return n.One("1", "", true) }} {
		_, text := title()
		add(text)
	}
	m := &mime.Message{Subject: "1", Text: "2", From: []mime.Address{{Addr: "3"}}, To: []mime.Address{{Addr: "4"}}, Cc: []mime.Address{{Addr: "5"}}, Date: start}
	for _, o := range []mime.Outgoing{mime.Reply(m, true, nil, l), mime.Reply(&mime.Message{}, false, nil, l), mime.Forward(m, l)} {
		add(o.Subject, o.Text)
	}
	if len(texts) < 40 {
		t.Fatal(len(texts))
	}
	for _, text := range texts {
		rest := text
		for before := ""; before != rest; {
			before, rest = rest, regexp.MustCompile(`⟦[^⟦⟧]*⟧`).ReplaceAllString(rest, "")
		}
		if letters := regexp.MustCompile(`\pL+`).FindString(strings.ReplaceAll(rest, "UTC", "")); letters != "" {
			t.Errorf("%q is not translated in %q", letters, text)
		}
	}
}

// add2 lets add take the two results of a function.
func add2(add func(...string)) func(a, b string) { return func(a, b string) { add(a, b) } }

func brackets(value any) any {
	switch v := value.(type) {
	case string:
		return "⟦" + v + "⟧"
	case map[string]any:
		for key, inner := range v {
			v[key] = brackets(inner)
		}
	}
	return value
}
