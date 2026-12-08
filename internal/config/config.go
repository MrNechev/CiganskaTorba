// Package config parses and validates the CT_* environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// CookieSecure controls the Secure attribute of the session cookie.
type CookieSecure string

// Possible CookieSecure values.
const (
	CookieSecureAuto  CookieSecure = "auto"
	CookieSecureTrue  CookieSecure = "true"
	CookieSecureFalse CookieSecure = "false"
)

// Config is the fully parsed runtime configuration.
type Config struct {
	Username     string
	Password     string // plain text; empty if PasswordHash is set
	PasswordHash string // argon2id or bcrypt hash

	Port              int
	ListenHost        string
	LogLevel          slog.Level
	MaxConcurrentJobs int
	ScanInterval      time.Duration
	SessionTTL        time.Duration
	SecretKey         string
	CookieSecure      CookieSecure
	TrustedOrigins    []string

	ConfigDir       string // /config
	DataDir         string // /data: every subdirectory is a root
	BuiltinToolsDir string // /app/tools/builtin
	WorkDir         string // per-job temp dirs live below this
	DevProxy        string // when set, unknown non-API paths are proxied here (make dev)
}

// Getenv abstracts os.Getenv for tests.
type Getenv func(string) string

// Load reads the configuration from the process environment.
func Load() (*Config, error) { return Parse(os.Getenv) }

// Parse reads the configuration using getenv.
func Parse(getenv Getenv) (*Config, error) {
	var errs []error
	errs = append(errs, commentValues(getenv)...)
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}

	c := &Config{
		Username:        get("CT_USERNAME", "admin"),
		Password:        getenv("CT_PASSWORD"),
		PasswordHash:    strings.TrimSpace(getenv("CT_PASSWORD_HASH")),
		ListenHost:      get("CT_LISTEN_HOST", ""),
		SecretKey:       getenv("CT_SECRET_KEY"),
		ConfigDir:       get("CT_CONFIG_DIR", "/config"),
		DataDir:         get("CT_DATA_DIR", "/data"),
		BuiltinToolsDir: get("CT_BUILTIN_TOOLS_DIR", "/app/tools/builtin"),
		WorkDir:         get("CT_WORK_DIR", filepath.Join(os.TempDir(), "ciganskatorba")),
		DevProxy:        get("CT_DEV_PROXY", ""),
	}

	if c.Password == "" && c.PasswordHash == "" {
		errs = append(errs, errors.New("CT_PASSWORD or CT_PASSWORD_HASH must be set (there are no default credentials)"))
	}
	if c.PasswordHash != "" && !IsSupportedHash(c.PasswordHash) {
		errs = append(errs, errors.New("CT_PASSWORD_HASH must be an argon2id ($argon2id$...) or bcrypt ($2a$/$2b$/$2y$...) hash"))
	}

	intVar := func(key string, def, minV int) int {
		s := get(key, "")
		if s == "" {
			return def
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < minV {
			errs = append(errs, fmt.Errorf("%s: must be an integer >= %d, got %q", key, minV, s))
			return def
		}
		return n
	}
	durVar := func(key string, def time.Duration, allowZero bool) time.Duration {
		s := get(key, "")
		if s == "" {
			return def
		}
		if s == "0" && allowZero {
			return 0
		}
		d, err := ParseDuration(s)
		if err != nil || d < 0 || (d == 0 && !allowZero) {
			errs = append(errs, fmt.Errorf("%s: invalid duration %q", key, s))
			return def
		}
		return d
	}

	c.Port = intVar("CT_PORT", 8080, 1)
	if c.Port > 65535 {
		errs = append(errs, fmt.Errorf("CT_PORT: out of range: %d", c.Port))
	}
	c.MaxConcurrentJobs = intVar("CT_MAX_CONCURRENT_JOBS", 3, 1)
	c.ScanInterval = durVar("CT_SCAN_INTERVAL", 6*time.Hour, true)
	c.SessionTTL = durVar("CT_SESSION_TTL", 720*time.Hour, false)

	switch lvl := strings.ToLower(get("CT_LOG_LEVEL", "info")); lvl {
	case "debug":
		c.LogLevel = slog.LevelDebug
	case "info":
		c.LogLevel = slog.LevelInfo
	case "warn", "warning":
		c.LogLevel = slog.LevelWarn
	case "error":
		c.LogLevel = slog.LevelError
	default:
		errs = append(errs, fmt.Errorf("CT_LOG_LEVEL: must be debug|info|warn|error, got %q", lvl))
	}

	switch cs := CookieSecure(strings.ToLower(get("CT_COOKIE_SECURE", "auto"))); cs {
	case CookieSecureAuto, CookieSecureTrue, CookieSecureFalse:
		c.CookieSecure = cs
	default:
		errs = append(errs, fmt.Errorf("CT_COOKIE_SECURE: must be auto|true|false, got %q", cs))
	}

	for o := range strings.SplitSeq(get("CT_TRUSTED_ORIGINS", ""), ",") {
		if o = strings.TrimSpace(o); o != "" {
			if !strings.HasPrefix(o, "http://") && !strings.HasPrefix(o, "https://") {
				errs = append(errs, fmt.Errorf("CT_TRUSTED_ORIGINS: %q must start with http:// or https://", o))
				continue
			}
			c.TrustedOrigins = append(c.TrustedOrigins, strings.TrimRight(o, "/"))
		}
	}

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return c, nil
}

// Addr is the listen address.
func (c *Config) Addr() string { return fmt.Sprintf("%s:%d", c.ListenHost, c.Port) }

// DBPath is the SQLite database file.
func (c *Config) DBPath() string { return filepath.Join(c.ConfigDir, "ciganskatorba.db") }

// UserToolsDir holds imported and hand-written tools.
func (c *Config) UserToolsDir() string { return filepath.Join(c.ConfigDir, "tools") }

// LogsDir holds one log file per job.
func (c *Config) LogsDir() string { return filepath.Join(c.ConfigDir, "logs") }

// SecretKeyPath is where an auto-generated secret key is stored.
func (c *Config) SecretKeyPath() string { return filepath.Join(c.ConfigDir, "secret.key") }

// ToolboxOverlayDir holds pip-upgraded downloaders (see "Update downloaders").
func (c *Config) ToolboxOverlayDir() string { return filepath.Join(c.ConfigDir, "toolbox-overlay") }

// HomeDir is used as $HOME for tool processes (caches, yt-dlp/gallery-dl config).
func (c *Config) HomeDir() string { return filepath.Join(c.ConfigDir, "home") }

// IsSupportedHash reports whether h looks like an argon2id or bcrypt hash.
func IsSupportedHash(h string) bool {
	return strings.HasPrefix(h, "$argon2id$") ||
		strings.HasPrefix(h, "$2a$") || strings.HasPrefix(h, "$2b$") || strings.HasPrefix(h, "$2y$")
}

// commentKeys are the variables checked by commentValues. CT_PASSWORD is not
// among them: a real password may start with "# ".
var commentKeys = []string{
	"CT_USERNAME", "CT_SECRET_KEY", "CT_TRUSTED_ORIGINS", "CT_COOKIE_SECURE", "CT_PORT",
	"CT_LISTEN_HOST", "CT_LOG_LEVEL", "CT_MAX_CONCURRENT_JOBS", "CT_SCAN_INTERVAL",
	"CT_SESSION_TTL", "CT_CONFIG_DIR", "CT_DATA_DIR", "CT_WORK_DIR",
}

// commentValues rejects values that are really comments. Docker reads
// "CT_SECRET_KEY=   # text" in an env file as the value "# text", and a
// secret key taken from a comment in a public example file would be no
// secret at all.
func commentValues(getenv Getenv) []error {
	var errs []error
	for _, k := range commentKeys {
		v := strings.TrimSpace(getenv(k))
		if len(v) >= 2 && v[0] == '#' && (v[1] == ' ' || v[1] == '\t') {
			errs = append(errs, fmt.Errorf("%s: the value %q looks like a comment; in an env file, put comments on their own line", k, v))
		}
	}
	return errs
}

// ParseDuration is time.ParseDuration plus a "d" (day) unit, e.g. "7d" or "1d12h".
func ParseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "d"); i > 0 {
		days, err := strconv.Atoi(s[:i])
		if err != nil {
			return 0, fmt.Errorf("invalid duration %q", s)
		}
		rest := time.Duration(0)
		if s[i+1:] != "" {
			rest, err = time.ParseDuration(s[i+1:])
			if err != nil {
				return 0, err
			}
		}
		return time.Duration(days)*24*time.Hour + rest, nil
	}
	return time.ParseDuration(s)
}
