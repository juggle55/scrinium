package config

import (
	"strings"
	"testing"
)

func TestLoadDAV(t *testing.T) {
	t.Setenv("SCRINIUM_DATA_DIR", t.TempDir())
	if cfg, err := Load(); err != nil || cfg.DAVURL != nil || cfg.DAVUnencrypted() {
		t.Errorf("without an address: %v %v", cfg.DAVURL, err)
	}

	t.Setenv("SCRINIUM_DAV_URL", "http://localhost:5232")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "SCRINIUM_SECRET_KEY_FILE") {
		t.Errorf("without a key: %v", err)
	}
	t.Setenv("SCRINIUM_SECRET_KEY_FILE", "/key")
	for address, want := range map[string]struct {
		url     string
		warning bool
	}{
		"http://localhost:5232":        {"http://localhost:5232/", false},
		"http://127.0.0.1:5232/":       {"http://127.0.0.1:5232/", false},
		"http://[::1]:5232":            {"http://[::1]:5232/", false},
		"http://radicale:5232":         {"http://radicale:5232/", false},
		"http://192.168.1.5:5232":      {"http://192.168.1.5:5232/", true},
		"http://dav.example.org":       {"http://dav.example.org/", true},
		"http://[fd00::5]:5232":        {"http://[fd00::5]:5232/", true},
		"https://example.org/radicale": {"https://example.org/radicale/", false},
	} {
		t.Setenv("SCRINIUM_DAV_URL", address)
		cfg, err := Load()
		if err != nil {
			t.Errorf("%s: %v", address, err)
		} else if cfg.DAVURL.String() != want.url || cfg.DAVUnencrypted() != want.warning {
			t.Errorf("%s: got %s, warning %v", address, cfg.DAVURL, cfg.DAVUnencrypted())
		}
	}
	for _, bad := range []string{"localhost:5232", "ftp://localhost", "http://", "http://me:hunter2@localhost", "http://localhost/?x=1", "http://me:hunter2@local host"} {
		t.Setenv("SCRINIUM_DAV_URL", bad)
		if _, err := Load(); err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: %v", bad, err)
		}
	}
}
