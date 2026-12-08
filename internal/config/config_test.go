package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) Getenv { return func(k string) string { return m[k] } }

func TestParseRequiresPassword(t *testing.T) {
	_, err := Parse(env(map[string]string{}))
	if err == nil || !strings.Contains(err.Error(), "CT_PASSWORD") {
		t.Fatalf("expected password error, got %v", err)
	}
}

func TestParseDefaults(t *testing.T) {
	c, err := Parse(env(map[string]string{"CT_PASSWORD": "x"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Username != "admin" || c.Port != 8080 || c.MaxConcurrentJobs != 3 ||
		c.ScanInterval != 6*time.Hour || c.SessionTTL != 720*time.Hour ||
		c.CookieSecure != CookieSecureAuto || c.LogLevel != slog.LevelInfo {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if c.DBPath() != "/config/ciganskatorba.db" {
		t.Fatalf("db path %q", c.DBPath())
	}
}

func TestParseValues(t *testing.T) {
	c, err := Parse(env(map[string]string{
		"CT_USERNAME":            "me",
		"CT_PASSWORD_HASH":       "$2b$10$abcdefghijklmnopqrstuuJ6mOBZQ3jD2n8C6bMGk1u6w1v8Q1JxK",
		"CT_PORT":                "9000",
		"CT_LOG_LEVEL":           "DEBUG",
		"CT_MAX_CONCURRENT_JOBS": "5",
		"CT_SCAN_INTERVAL":       "0",
		"CT_SESSION_TTL":         "7d",
		"CT_COOKIE_SECURE":       "true",
		"CT_TRUSTED_ORIGINS":     "https://box.tail1234.ts.net/, http://10.0.0.2:8080",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Username != "me" || c.Port != 9000 || c.LogLevel != slog.LevelDebug || c.MaxConcurrentJobs != 5 ||
		c.ScanInterval != 0 || c.SessionTTL != 7*24*time.Hour || c.CookieSecure != CookieSecureTrue {
		t.Fatalf("unexpected: %+v", c)
	}
	if len(c.TrustedOrigins) != 2 || c.TrustedOrigins[0] != "https://box.tail1234.ts.net" {
		t.Fatalf("origins %v", c.TrustedOrigins)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]map[string]string{
		"port":    {"CT_PORT": "abc"},
		"port2":   {"CT_PORT": "70000"},
		"level":   {"CT_LOG_LEVEL": "loud"},
		"jobs":    {"CT_MAX_CONCURRENT_JOBS": "0"},
		"scan":    {"CT_SCAN_INTERVAL": "often"},
		"ttl":     {"CT_SESSION_TTL": "0"},
		"cookie":  {"CT_COOKIE_SECURE": "maybe"},
		"hash":    {"CT_PASSWORD_HASH": "md5:abc", "CT_PASSWORD": ""},
		"origins": {"CT_TRUSTED_ORIGINS": "box.local"},
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) {
			if _, ok := m["CT_PASSWORD"]; !ok {
				m["CT_PASSWORD"] = "x"
			}
			if _, err := Parse(env(m)); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestParseDuration(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"6h": 6 * time.Hour, "1d": 24 * time.Hour, "1d12h": 36 * time.Hour, "90m": 90 * time.Minute,
	} {
		got, err := ParseDuration(in)
		if err != nil || got != want {
			t.Errorf("%s: got %v %v", in, got, err)
		}
	}
	if _, err := ParseDuration("xd"); err == nil {
		t.Error("expected error")
	}
}

func TestParseRejectsCommentValues(t *testing.T) {
	_, err := Parse(env(map[string]string{
		"CT_PASSWORD":        "x",
		"CT_SECRET_KEY":      "# encrypts stored secrets; auto-generated if empty",
		"CT_TRUSTED_ORIGINS": "\t# extra origins",
	}))
	if err == nil {
		t.Fatal("expected an error for comment values")
	}
	for _, k := range []string{"CT_SECRET_KEY", "CT_TRUSTED_ORIGINS"} {
		if !strings.Contains(err.Error(), k+": the value") {
			t.Errorf("no comment error for %s in: %v", k, err)
		}
	}
	// A password may start with "# "; a key such as "#abc" is not a comment.
	if _, err := Parse(env(map[string]string{"CT_PASSWORD": "# hunter2", "CT_SECRET_KEY": "#abc"})); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
