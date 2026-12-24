package locale

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"golang.org/x/text/language"

	"github.com/juggle55/scrinium/web"
)

// TestMessages has the same cases as the browser.
func TestMessages(t *testing.T) {
	data, err := fs.ReadFile(web.Locales(), "testdata.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Language, Message, Result string
		Args                            map[string]any
		Error                           bool
	}
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) < 40 {
		t.Fatal(len(cases), err)
	}
	for _, c := range cases {
		args := Args{}
		for name, value := range c.Args {
			if n, ok := value.(float64); ok {
				value = int(n)
			}
			args[name] = value
		}
		got := ""
		m, err := Parse(c.Message)
		if err == nil {
			got, err = m.Format(language.MustParse(c.Language), args)
		}
		if (err != nil) != c.Error || got != c.Result {
			t.Errorf("%s: got %q, %v", c.Name, got, err)
		}
	}
}

func set(t *testing.T, files map[string]string) (*Set, string) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(before)
	s, err := read(web.Locales(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return s, log.String()
}

func TestDataDirectory(t *testing.T) {
	s, log := set(t, map[string]string{
		"fr.json":     `{"meta":{"name":"Français"},"notification":{"one":"Nouveau message"}}`,
		"de.json":     `{"notification":{"one":"Post!"}}`,
		"en.json":     `{"notification":{"test":"It works."},"server":{"noSending":"{email} is refused by {provider}."}}`,
		"nl.json":     `{"recognize":{"replyPrefixes":["Antw","Betr"]}}`,
		"es.json":     `{"meta":{"name":"Español"},"login":{"failed":"Error: {razon}"}}`,
		"it.json":     `{"meta":{"name":"Italiano"`,
		"da.json":     `{"meta":{"name":"Dansk"},"recognize":{"replyPrefix":["sv"]}}`,
		"fi.json":     `{"meta":{"name":"Suomi"},"save":["a"]}`,
		"French.json": `{"meta":{"name":"x"}}`,
	})
	for _, c := range []struct{ language, key, want string }{
		{"fr", "notification.one", "Nouveau message"},
		{"fr", "notification.reminder", "Reminder"}, // missing
		{"fr", "notification.test", "It works."},    // missing, and corrected in English
		{"de", "notification.one", "Post!"},
		{"de", "notification.reminder", "Erinnerung"},
		{"nl", "notification.one", "New message"}, // not offered
		{"xx", "notification.one", "New message"},
		{"", "notification.one", "New message"},
	} {
		if got := s.In(c.language).Text(c.key, nil); got != c.want {
			t.Errorf("%s in %q: %q", c.key, c.language, got)
		}
	}
	if order := s.BuiltIn().Message("server.noSending").Order; !slices.Equal(order, []string{"provider", "email"}) {
		t.Errorf("a correction changed the order of the values: %v", order)
	}
	for file, key := range map[string]string{"es.json": "login.failed", "it.json": "", "da.json": "recognize", "fi.json": "save", "French.json": ""} {
		if !regexp.MustCompile(regexp.QuoteMeta(file) + `.*` + regexp.QuoteMeta(key)).MatchString(log) {
			t.Errorf("no warning about %s, %s in: %s", file, key, log)
		}
		if s.languages[strings.TrimSuffix(file, ".json")] != nil {
			t.Errorf("%s was not left out", file)
		}
	}
	if words := s.Alternatives(func(r Recognize) []string { return r.ReplyPrefixes }); words != "(?:re|aw|antw|Antw|Betr|sv)" {
		t.Errorf("replies: %s", words)
	}
	var merged struct{ Notification map[string]string }
	data, etag := s.In("de").JSON()
	if err := json.Unmarshal(data, &merged); err != nil || merged.Notification["one"] != "Post!" || merged.Notification["today"] != "Heute" {
		t.Error(merged, err)
	}
	if _, other := Current().In("de").JSON(); other == etag || etag == "" {
		t.Error("the same ETag for other texts")
	}
}

func TestBuiltInMistakes(t *testing.T) {
	english := `{"meta":{"name":"English"},"a":"{x}"}`
	for file, want := range map[string]string{
		`{"meta":{"name":"D"},"a":"{y}"}`: `de.json: a: {y} is not in the English text`,
		`{"meta":{"name":"D"},"a":"{x"}`:  `de.json: a: {x is not closed`,
		`{"meta":{"name":5}}`:             `de.json: meta.name: this has to be a text`,
		`{`:                               `de.json: unexpected end`,
	} {
		_, err := read(fstest.MapFS{"en.json": {Data: []byte(english)}, "de.json": {Data: []byte(file)}}, "")
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: %v", file, err)
		}
	}
	// Only a name: everything is in English.
	s, err := read(fstest.MapFS{"en.json": {Data: []byte(english)}, "de.json": {Data: []byte(`{"meta":{"name":"D"}}`)}}, "")
	if err != nil || s.In("de").Code != "de" || s.In("de").Text("a", Args{"x": "1"}) != "1" {
		t.Error(s, err)
	}
	if words := s.Alternatives(func(r Recognize) []string { return r.ReplyPrefixes }); regexp.MustCompile("^"+words).MatchString("re") || regexp.MustCompile("^"+words).MatchString("") {
		t.Error("no words match something")
	}
}

func TestLoad(t *testing.T) {
	t.Cleanup(func() { current.Store(nil) })
	built := 0
	names := Cached(func(s *Set) int { built++; return len(s.languages) })
	before := names()
	if names(); built != 1 {
		t.Error("built twice")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fr.json"), []byte(`{"meta":{"name":"Français"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Load(dir); err != nil {
		t.Fatal(err)
	}
	if names() != before+1 || built != 2 || !Known("fr") || Known("sv") || Known("") {
		t.Error("not the new languages", names(), built)
	}
	if list := List(); !slices.Equal(list, []Info{{"de", "Deutsch"}, {"en", "English"}, {"fr", "Français"}}) {
		t.Error(list)
	}
	if err := Load(filepath.Join(dir, "missing")); err != nil || Known("fr") {
		t.Error("a missing directory", err)
	}
}
