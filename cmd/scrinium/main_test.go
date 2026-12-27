package main

import (
	"bytes"
	"log/slog"
	"regexp"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/config"
)

// TestHowToBegin finds the code for the first user in the log, also if that is quiet.
func TestHowToBegin(t *testing.T) {
	c := newConsole(t)
	said := func(cfg config.Config) string {
		t.Helper()
		var out bytes.Buffer
		before := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: cfg.LogLevel})))
		defer slog.SetDefault(before)
		if err := sayHowToBegin(t.Context(), c.cli.users, cfg); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	find := regexp.MustCompile(`setup_code=([2-9A-Z]{4}-[2-9A-Z]{4}-[2-9A-Z]{4})`)
	first := find.FindStringSubmatch(said(config.Config{LogLevel: slog.LevelError}))
	if first == nil {
		t.Fatal("the code is not in the log")
	}
	text := said(config.Config{PublicURL: "https://mail.example.org/"})
	second := find.FindStringSubmatch(text)
	if second == nil || second[1] == first[1] || !strings.Contains(text, `link="https://mail.example.org/setup#`+second[1]) && !strings.Contains(text, "link=https://mail.example.org/setup#"+second[1]) {
		t.Errorf("after a restart: %s", text)
	}
	if _, err := c.run("add me", ""); err != nil {
		t.Fatal(err)
	}
	if text := said(config.Config{}); text != "" {
		t.Errorf("there is a user: %s", text)
	}
}
