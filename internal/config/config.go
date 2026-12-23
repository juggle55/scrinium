// Package config reads Scrinium's settings from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	DefaultListen  = ":8080"
	DefaultDataDir = "/data"
)

// Config holds the runtime settings. Everything comes from SCRINIUM_*
// environment variables so the container needs no config file.
type Config struct {
	// Listen is the HTTP listen address (SCRINIUM_LISTEN).
	Listen string
	// DataDir holds the SQLite database and, later, the body cache
	// (SCRINIUM_DATA_DIR). Back up this directory and you have everything.
	DataDir string
	// LogLevel is debug, info, warn or error (SCRINIUM_LOG_LEVEL).
	LogLevel slog.Level
	// InsecureCookies lets the session cookie travel over plain HTTP. Only for
	// local development (SCRINIUM_INSECURE_COOKIES).
	InsecureCookies bool
	// TrustedProxies are the reverse proxies whose X-Forwarded-For header is
	// believed (SCRINIUM_TRUSTED_PROXIES).
	TrustedProxies []netip.Prefix
	// SecretKeyFile holds the key that encrypts stored mail passwords
	// (SCRINIUM_SECRET_KEY_FILE). Empty means no passwords can be stored.
	SecretKeyFile string
	// MaxUpload limits the attachments of a message, in bytes
	// (SCRINIUM_MAX_UPLOAD_MB).
	MaxUpload int64
}

// Load reads the environment and makes sure the data directory exists.
func Load() (Config, error) {
	cfg := Config{
		Listen:  env("SCRINIUM_LISTEN", DefaultListen),
		DataDir: env("SCRINIUM_DATA_DIR", DefaultDataDir),

		SecretKeyFile: env("SCRINIUM_SECRET_KEY_FILE", ""),
	}
	if err := cfg.LogLevel.UnmarshalText([]byte(env("SCRINIUM_LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("SCRINIUM_LOG_LEVEL: %w", err)
	}
	var err error
	if cfg.InsecureCookies, err = strconv.ParseBool(env("SCRINIUM_INSECURE_COOKIES", "0")); err != nil {
		return Config{}, fmt.Errorf("SCRINIUM_INSECURE_COOKIES: must be 0 or 1")
	}
	if cfg.TrustedProxies, err = parsePrefixes(env("SCRINIUM_TRUSTED_PROXIES", "")); err != nil {
		return Config{}, fmt.Errorf("SCRINIUM_TRUSTED_PROXIES: %w", err)
	}
	megabytes, err := strconv.Atoi(env("SCRINIUM_MAX_UPLOAD_MB", "25"))
	if err != nil || megabytes < 1 || megabytes > 200 {
		return Config{}, fmt.Errorf("SCRINIUM_MAX_UPLOAD_MB: must be a number from 1 to 200")
	}
	cfg.MaxUpload = int64(megabytes) * 1_000_000
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return Config{}, fmt.Errorf("create data dir %q: %w", cfg.DataDir, err)
	}
	return cfg, nil
}

// DatabasePath is the location of the SQLite database file.
func (c Config) DatabasePath() string {
	return filepath.Join(c.DataDir, "scrinium.db")
}

// parsePrefixes reads a comma-separated list of addresses and networks, such
// as "127.0.0.1, 10.89.0.0/24".
func parsePrefixes(list string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for item := range strings.SplitSeq(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if ip, err := netip.ParseAddr(item); err == nil {
			out = append(out, netip.PrefixFrom(ip, ip.BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(item)
		if err != nil {
			return nil, fmt.Errorf("%q is not an IP address or network", item)
		}
		out = append(out, p)
	}
	return out, nil
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
