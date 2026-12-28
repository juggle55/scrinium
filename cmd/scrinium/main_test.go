package main

import (
	"bytes"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/config"
	"github.com/juggle55/scrinium/internal/secrets"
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

// TestStartHints is about what a new installation gets wrong first: the messages say what to do.
func TestStartHints(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "scrinium.key")
	if err := os.WriteFile(key, []byte(secrets.GenerateKey()), 0o600); err != nil {
		t.Fatal(err)
	}
	if box, err := loadKey(config.Config{SecretKeyFile: key}); err != nil || box == nil {
		t.Errorf("a good key: %v", err)
	}
	expect := func(name string, err error, want string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", name, err, want)
		}
	}
	_, err := loadKey(config.Config{SecretKeyFile: filepath.Join(dir, "missing")})
	expect("no key", err, "scrinium keygen")
	_, err = loadKey(config.Config{SecretKeyFile: dir}) // what Docker makes of a file that is not there
	expect("a directory", err, "delete the directory")
	if os.Getuid() != 0 { // who may read everything
		if err := os.Chmod(key, 0); err != nil {
			t.Fatal(err)
		}
		_, err = loadKey(config.Config{SecretKeyFile: key})
		expect("a key that cannot be read", err, "chmod 644")
	}

	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	_, err = net.Listen("tcp", taken.Addr().String())
	expect("a port in use", listenError(taken.Addr().String(), err), "SCRINIUM_LISTEN")
}
