// Package config reads Scrinium's settings from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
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
}

// Load reads the environment and makes sure the data directory exists.
func Load() (Config, error) {
	cfg := Config{
		Listen:  env("SCRINIUM_LISTEN", DefaultListen),
		DataDir: env("SCRINIUM_DATA_DIR", DefaultDataDir),
	}
	if err := cfg.LogLevel.UnmarshalText([]byte(env("SCRINIUM_LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("SCRINIUM_LOG_LEVEL: %w", err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return Config{}, fmt.Errorf("create data dir %q: %w", cfg.DataDir, err)
	}
	return cfg, nil
}

// DatabasePath is the location of the SQLite database file.
func (c Config) DatabasePath() string {
	return filepath.Join(c.DataDir, "scrinium.db")
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
