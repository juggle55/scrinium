package config

import (
	"net/netip"
	"slices"
	"testing"
)

func TestLoadAuthSettings(t *testing.T) {
	t.Setenv("SCRINIUM_DATA_DIR", t.TempDir())

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.InsecureCookies || cfg.TrustedProxies != nil || cfg.MaxUpload != 25_000_000 {
		t.Errorf("defaults are not the safe ones: %+v", cfg)
	}

	t.Setenv("SCRINIUM_INSECURE_COOKIES", "1")
	t.Setenv("SCRINIUM_TRUSTED_PROXIES", "127.0.0.1, 10.89.0.0/24,::1")
	if cfg, err = Load(); err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("10.89.0.0/24"), netip.MustParsePrefix("::1/128"),
	}
	if !cfg.InsecureCookies || !slices.Equal(cfg.TrustedProxies, want) {
		t.Errorf("got %+v", cfg)
	}

	t.Setenv("SCRINIUM_TRUSTED_PROXIES", "proxy.example")
	if _, err := Load(); err == nil {
		t.Error("host name accepted as trusted proxy")
	}

	t.Setenv("SCRINIUM_TRUSTED_PROXIES", "")
	for _, bad := range []string{"0", "-1", "x", "1000"} {
		t.Setenv("SCRINIUM_MAX_UPLOAD_MB", bad)
		if _, err := Load(); err == nil {
			t.Errorf("upload limit %q accepted", bad)
		}
	}
}

func TestLoadMinSync(t *testing.T) {
	t.Setenv("SCRINIUM_DATA_DIR", t.TempDir())
	if cfg, err := Load(); err != nil || cfg.MinSyncMinutes != 1 {
		t.Errorf("%d, %v", cfg.MinSyncMinutes, err)
	}
	t.Setenv("SCRINIUM_MIN_SYNC_MINUTES", "15")
	if cfg, err := Load(); err != nil || cfg.MinSyncMinutes != 15 {
		t.Errorf("%d, %v", cfg.MinSyncMinutes, err)
	}
	for _, bad := range []string{"0", "3", "120", "often"} { // only what a user can choose
		t.Setenv("SCRINIUM_MIN_SYNC_MINUTES", bad)
		if _, err := Load(); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestLoadBackups(t *testing.T) {
	t.Setenv("SCRINIUM_DATA_DIR", t.TempDir())
	if cfg, err := Load(); err != nil || cfg.BackupDir != "" || cfg.BackupKeep != 7 {
		t.Errorf("%q, %d, %v", cfg.BackupDir, cfg.BackupKeep, err)
	}
	t.Setenv("SCRINIUM_BACKUP_DIR", "/backups")
	t.Setenv("SCRINIUM_BACKUP_KEEP", "30")
	if cfg, err := Load(); err != nil || cfg.BackupDir != "/backups" || cfg.BackupKeep != 30 {
		t.Errorf("%q, %d, %v", cfg.BackupDir, cfg.BackupKeep, err)
	}
	for _, bad := range []string{"0", "-1", "367", "many"} {
		t.Setenv("SCRINIUM_BACKUP_KEEP", bad)
		if _, err := Load(); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
