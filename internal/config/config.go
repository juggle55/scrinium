// Package config reads Scrinium's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/juggle55/scrinium/internal/pace"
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
	// PublicURL is the address users open, without a slash at the end
	// (SCRINIUM_PUBLIC_URL). Needed for signing in at a mail provider and for
	// inviting users. Passkeys belong to it.
	PublicURL string
	// GoogleClientID and GoogleClientSecret belong to the OAuth client for
	// Google (SCRINIUM_GOOGLE_CLIENT_ID, SCRINIUM_GOOGLE_CLIENT_SECRET_FILE).
	// Empty means no sign-in with Google.
	GoogleClientID     string
	GoogleClientSecret string
	// The same for Microsoft (SCRINIUM_MICROSOFT_CLIENT_ID,
	// SCRINIUM_MICROSOFT_CLIENT_SECRET_FILE). Without a secret, users sign in with a
	// code, which needs no public address. MicrosoftTenant says which
	// accounts may sign in (SCRINIUM_MICROSOFT_TENANT).
	MicrosoftClientID     string
	MicrosoftClientSecret string
	MicrosoftTenant       string
	// DAVURL is the calendar server as Scrinium reaches it (SCRINIUM_DAV_URL).
	// nil means no calendar.
	DAVURL *url.URL
	// BackupDir is where a backup is stored every night (SCRINIUM_BACKUP_DIR), and
	// BackupKeep how many of them stay (SCRINIUM_BACKUP_KEEP). Empty means none.
	BackupDir  string
	BackupKeep int
	// MinSyncMinutes is the shortest time between two looks at a server that users can choose
	// (SCRINIUM_MIN_SYNC_MINUTES).
	MinSyncMinutes int
}

// Load reads the environment and makes sure the data directory exists.
func Load() (Config, error) {
	cfg := Config{
		Listen:  env("SCRINIUM_LISTEN", DefaultListen),
		DataDir: env("SCRINIUM_DATA_DIR", DefaultDataDir),

		SecretKeyFile: env("SCRINIUM_SECRET_KEY_FILE", ""),
		BackupDir:     env("SCRINIUM_BACKUP_DIR", ""),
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
	if cfg.BackupKeep, err = strconv.Atoi(env("SCRINIUM_BACKUP_KEEP", "7")); err != nil || cfg.BackupKeep < 1 || cfg.BackupKeep > 366 {
		return Config{}, fmt.Errorf("SCRINIUM_BACKUP_KEEP: must be a number from 1 to 366")
	}
	if cfg.MinSyncMinutes, err = strconv.Atoi(env("SCRINIUM_MIN_SYNC_MINUTES", "1")); err != nil || !pace.Known(cfg.MinSyncMinutes) {
		return Config{}, fmt.Errorf("SCRINIUM_MIN_SYNC_MINUTES: must be 1, 2, 5, 15, 30 or 60")
	}
	if err := cfg.loadOAuth(); err != nil {
		return Config{}, err
	}
	if err := cfg.loadDAV(); err != nil {
		return Config{}, err
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return Config{}, fmt.Errorf("create data dir %q: %w", cfg.DataDir, err)
	}
	return cfg, nil
}

var validTenant = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)

// loadOAuth reads the settings for signing in at mail providers. They only
// make sense together, so a missing one is a mistake.
func (c *Config) loadOAuth() (err error) {
	public, tenant := env("SCRINIUM_PUBLIC_URL", ""), env("SCRINIUM_MICROSOFT_TENANT", "")
	if c.GoogleClientID, c.GoogleClientSecret, err = c.oauthClient("Google", "SCRINIUM_GOOGLE_", public); err != nil {
		return err
	}
	if c.MicrosoftClientID, c.MicrosoftClientSecret, err = c.oauthClient("Microsoft", "SCRINIUM_MICROSOFT_", public); err != nil {
		return err
	}
	switch {
	case c.MicrosoftClientID != "":
		if c.MicrosoftTenant = tenant; tenant == "" {
			c.MicrosoftTenant = "common"
		}
		if !validTenant.MatchString(c.MicrosoftTenant) {
			return errors.New("SCRINIUM_MICROSOFT_TENANT: must be common, consumers, organizations or the id of a directory")
		}
	case tenant != "":
		return errors.New("SCRINIUM_MICROSOFT_CLIENT_ID is missing: SCRINIUM_MICROSOFT_TENANT is set")
	}
	if public == "" {
		return nil
	}
	u, err := url.Parse(public)
	if err != nil || u.Host == "" || u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("SCRINIUM_PUBLIC_URL: must be an address without a path, such as https://mail.example.org")
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return errors.New("SCRINIUM_PUBLIC_URL: must start with https://, only localhost and 127.0.0.1 may use http://")
	}
	c.PublicURL = u.Scheme + "://" + strings.ToLower(u.Host)
	return nil
}

// oauthClient reads the client for one provider. All is empty if it is not
// configured. Microsoft can do without a secret, see oauth.Provider.ByCode.
func (c *Config) oauthClient(provider, prefix, public string) (id, secret string, err error) {
	id, file := env(prefix+"CLIENT_ID", ""), env(prefix+"CLIENT_SECRET_FILE", "")
	if id == "" && file == "" {
		return "", "", nil
	}
	if provider == "Microsoft" && file == "" {
		if c.SecretKeyFile == "" {
			return "", "", fmt.Errorf("SCRINIUM_SECRET_KEY_FILE is missing: signing in with %s needs it", provider)
		}
		return id, "", nil
	}
	for _, v := range []struct{ name, value string }{
		{"SCRINIUM_PUBLIC_URL", public},
		{prefix + "CLIENT_ID", id},
		{prefix + "CLIENT_SECRET_FILE", file},
		{"SCRINIUM_SECRET_KEY_FILE", c.SecretKeyFile},
	} {
		if v.value == "" {
			return "", "", fmt.Errorf("%s is missing: signing in with %s needs SCRINIUM_PUBLIC_URL, %[3]sCLIENT_ID, "+
				"%[3]sCLIENT_SECRET_FILE and SCRINIUM_SECRET_KEY_FILE", v.name, provider, prefix)
		}
	}
	content, err := os.ReadFile(file)
	if err != nil {
		return "", "", fmt.Errorf("%sCLIENT_SECRET_FILE: %w", prefix, err)
	}
	secret = strings.TrimSpace(string(content))
	if secret == "" || len(secret) > 1024 || strings.ContainsFunc(secret, unicode.IsSpace) {
		return "", "", fmt.Errorf("%sCLIENT_SECRET_FILE: the file must contain only the client secret", prefix)
	}
	return id, secret, nil
}

// loadDAV reads the address of the calendar server.
func (c *Config) loadDAV() error {
	address := env("SCRINIUM_DAV_URL", "")
	if address == "" {
		return nil
	}
	// The error does not quote the address, which may contain a password.
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("SCRINIUM_DAV_URL: must be an address such as http://localhost:5232, without a user name or password")
	}
	if c.SecretKeyFile == "" {
		return errors.New("SCRINIUM_SECRET_KEY_FILE is missing: SCRINIUM_DAV_URL is set, and passwords for the calendar server are stored encrypted")
	}
	c.DAVURL = u.JoinPath("/")
	return nil
}

// DAVUnencrypted reports whether passwords for the calendar server cross a
// network without encryption. A name without a dot, such as "radicale", is that of
// a container next to Scrinium, and their network does not leave the computer.
func (c Config) DAVUnencrypted() bool {
	if c.DAVURL == nil || c.DAVURL.Scheme == "https" {
		return false
	}
	host := c.DAVURL.Hostname()
	ip, err := netip.ParseAddr(host)
	if err == nil {
		return !ip.IsLoopback()
	}
	return strings.Contains(strings.TrimSuffix(host, "."), ".")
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
