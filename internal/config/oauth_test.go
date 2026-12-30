package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadOAuthSettings(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("very-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(empty, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	good := map[string]string{
		"SCRINIUM_DATA_DIR": t.TempDir(), "SCRINIUM_SECRET_KEY_FILE": "key", "SCRINIUM_PUBLIC_URL": "https://Mail.example.org/",
		"SCRINIUM_GOOGLE_CLIENT_ID": "id", "SCRINIUM_GOOGLE_CLIENT_SECRET_FILE": secret,
	}
	load := func(name, value string) (Config, error) {
		for k, v := range good {
			t.Setenv(k, v)
		}
		if name != "" {
			t.Setenv(name, value)
		}
		return Load()
	}

	cfg, err := load("", "")
	if err != nil || cfg.PublicURL != "https://mail.example.org" || cfg.GoogleClientID != "id" || cfg.GoogleClientSecret != "very-secret" {
		t.Errorf("got %+v, %v", cfg, err)
	}
	for _, ok := range []string{"http://localhost:8080", "http://127.0.0.1", "https://mail.example.org:8443"} {
		if cfg, err := load("SCRINIUM_PUBLIC_URL", ok); err != nil || cfg.PublicURL != ok {
			t.Errorf("%s: %q, %v", ok, cfg.PublicURL, err)
		}
	}
	for _, bad := range []string{"", "mail.example.org", "http://mail.example.org", "http://localhost.example.org", "https://mail.example.org/path",
		"https://me@mail.example.org", "https://mail.example.org?x=1", "ftp://localhost", "https://"} {
		if _, err := load("SCRINIUM_PUBLIC_URL", bad); err == nil || !strings.Contains(err.Error(), "SCRINIUM_PUBLIC_URL") {
			t.Errorf("address %q: %v", bad, err)
		}
	}
	for _, name := range []string{"SCRINIUM_GOOGLE_CLIENT_ID", "SCRINIUM_GOOGLE_CLIENT_SECRET_FILE", "SCRINIUM_SECRET_KEY_FILE"} {
		if _, err := load(name, ""); err == nil || !strings.HasPrefix(err.Error(), name) {
			t.Errorf("without %s: %v", name, err)
		}
	}
	for _, bad := range []string{empty, empty + "-missing"} {
		if _, err := load("SCRINIUM_GOOGLE_CLIENT_SECRET_FILE", bad); err == nil {
			t.Errorf("secret file %s accepted", bad)
		}
	}
}

func TestLoadMicrosoftSettings(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("ms-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	load := func(change map[string]string) (Config, error) {
		for k, v := range map[string]string{
			"SCRINIUM_DATA_DIR": t.TempDir(), "SCRINIUM_SECRET_KEY_FILE": "key", "SCRINIUM_PUBLIC_URL": "https://mail.example.org",
			"SCRINIUM_GOOGLE_CLIENT_ID": "", "SCRINIUM_GOOGLE_CLIENT_SECRET_FILE": "",
			"SCRINIUM_MICROSOFT_CLIENT_ID": "id", "SCRINIUM_MICROSOFT_CLIENT_SECRET_FILE": secret, "SCRINIUM_MICROSOFT_TENANT": "",
		} {
			t.Setenv(k, v)
		}
		for k, v := range change {
			t.Setenv(k, v)
		}
		return Load()
	}
	cfg, err := load(nil)
	if err != nil || cfg.MicrosoftClientID != "id" || cfg.MicrosoftClientSecret != "ms-secret" || cfg.MicrosoftTenant != "common" || cfg.GoogleClientID != "" || cfg.PublicURL == "" {
		t.Errorf("only Microsoft: %+v, %v", cfg, err)
	}
	cfg, err = load(map[string]string{"SCRINIUM_MICROSOFT_TENANT": "consumers", "SCRINIUM_GOOGLE_CLIENT_ID": "g", "SCRINIUM_GOOGLE_CLIENT_SECRET_FILE": secret})
	if err != nil || cfg.MicrosoftTenant != "consumers" || cfg.GoogleClientID != "g" {
		t.Errorf("both: %+v, %v", cfg, err)
	}
	// Without a secret, users sign in with a code, which needs no address.
	byCode := map[string]string{"SCRINIUM_MICROSOFT_CLIENT_SECRET_FILE": "", "SCRINIUM_PUBLIC_URL": ""}
	if cfg, err := load(byCode); err != nil || cfg.MicrosoftClientID != "id" || cfg.MicrosoftClientSecret != "" || cfg.MicrosoftTenant != "common" {
		t.Errorf("with a code: %+v, %v", cfg, err)
	}
	byCode["SCRINIUM_SECRET_KEY_FILE"] = ""
	if _, err := load(byCode); err == nil || !strings.HasPrefix(err.Error(), "SCRINIUM_SECRET_KEY_FILE") {
		t.Errorf("with a code, but without a key: %v", err)
	}
	none := map[string]string{"SCRINIUM_MICROSOFT_CLIENT_ID": "", "SCRINIUM_MICROSOFT_CLIENT_SECRET_FILE": ""}
	if cfg, err := load(none); err != nil || cfg.PublicURL != "https://mail.example.org" { // passkeys belong to it
		t.Errorf("an address without a provider: %q, %v", cfg.PublicURL, err)
	}
	none["SCRINIUM_MICROSOFT_TENANT"] = "common"
	if _, err := load(none); err == nil || !strings.HasPrefix(err.Error(), "SCRINIUM_MICROSOFT_CLIENT_ID") {
		t.Errorf("only a tenant: %v", err)
	}
	for name, bad := range map[string]string{
		"SCRINIUM_MICROSOFT_CLIENT_ID": "", "SCRINIUM_SECRET_KEY_FILE": "",
		"SCRINIUM_PUBLIC_URL": "", "SCRINIUM_MICROSOFT_TENANT": "common/../x",
	} {
		if _, err := load(map[string]string{name: bad}); err == nil || !strings.HasPrefix(err.Error(), name) {
			t.Errorf("%s = %q: %v", name, bad, err)
		}
	}
}
