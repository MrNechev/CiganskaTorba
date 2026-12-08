package secrets

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Cookie is one line of a Netscape cookies.txt file.
type Cookie struct {
	Domain  string
	Path    string
	Secure  bool
	Expires int64 // unix seconds; 0 = session cookie
	Name    string
	Value   string
}

// ParseCookies parses a Netscape/Mozilla cookies.txt. Comment lines are
// skipped, except the "#HttpOnly_" domain prefix written by curl and
// browsers. Lines that don't have 7 fields are ignored.
func ParseCookies(content string) []Cookie {
	var out []Cookie
	for line := range strings.Lines(content) {
		line = strings.TrimRight(line, "\r\n")
		if after, ok := strings.CutPrefix(line, "#HttpOnly_"); ok {
			line = after
		} else if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 7 {
			f = strings.Fields(line)
			if len(f) != 7 {
				continue
			}
		}
		exp, err := strconv.ParseInt(f[4], 10, 64)
		if err != nil {
			continue
		}
		out = append(out, Cookie{
			Domain:  strings.ToLower(f[0]),
			Path:    f[2],
			Secure:  strings.EqualFold(f[3], "TRUE"),
			Expires: exp,
			Name:    f[5],
			Value:   f[6],
		})
	}
	return out
}

// loginCookies maps a site's base domain to the cookie(s) that hold the login,
// in order of preference.
var loginCookies = map[string][]string{
	"instagram.com":  {"sessionid"},
	"youtube.com":    {"__Secure-3PSID", "SAPISID", "SID"},
	"google.com":     {"__Secure-3PSID", "SAPISID", "SID"},
	"reddit.com":     {"reddit_session", "token_v2"},
	"tiktok.com":     {"sessionid"},
	"x.com":          {"auth_token"},
	"twitter.com":    {"auth_token"},
	"facebook.com":   {"xs", "c_user"},
	"deviantart.com": {"auth"},
	"pixiv.net":      {"PHPSESSID"},
}

// CookieInfo summarises a cookies.txt for the Secrets page.
type CookieInfo struct {
	Count       int        // parsed cookies
	Domains     []string   // base domains, sorted
	LoginCookie string     // name of the login cookie found ("" if none)
	ExpiresAt   *time.Time // expiry of the login cookie (nil = unknown or session cookie)
	Warnings    []string
}

// ExpiryWarning is how far ahead an expiring login cookie is flagged.
const ExpiryWarning = 7 * 24 * time.Hour

// AnalyzeCookies inspects a cookies.txt: which sites it covers, which login
// cookie it holds and when that expires.
func AnalyzeCookies(content string, now time.Time) CookieInfo {
	cookies := ParseCookies(content)
	info := CookieInfo{Count: len(cookies)}
	if len(cookies) == 0 {
		info.Warnings = append(info.Warnings, "no cookies found: this doesn't look like a Netscape cookies.txt file")
		return info
	}
	seen := map[string]bool{}
	for _, c := range cookies {
		d := baseDomain(c.Domain)
		if !seen[d] {
			seen[d] = true
			info.Domains = append(info.Domains, d)
		}
	}
	slices.Sort(info.Domains)

	for _, d := range info.Domains {
		names, known := loginCookies[d]
		if !known {
			continue
		}
		var best *Cookie
		for _, name := range names {
			for i := range cookies {
				c := &cookies[i]
				if c.Name == name && baseDomain(c.Domain) == d && (best == nil || c.Expires > best.Expires) {
					best = c
				}
			}
			if best != nil {
				break
			}
		}
		if best == nil {
			info.Warnings = append(info.Warnings, fmt.Sprintf("no %s cookie for %s: you may not be logged in", names[0], d))
			continue
		}
		if info.LoginCookie != "" {
			continue // report the first site's login only
		}
		info.LoginCookie = best.Name
		if best.Expires > 0 {
			t := time.Unix(best.Expires, 0).UTC()
			info.ExpiresAt = &t
			switch {
			case !t.After(now):
				info.Warnings = append(info.Warnings, fmt.Sprintf("the %s cookie expired on %s: log in again and re-export", best.Name, t.Format("2006-01-02")))
			case t.Sub(now) < ExpiryWarning:
				info.Warnings = append(info.Warnings, fmt.Sprintf("the %s cookie expires on %s", best.Name, t.Format("2006-01-02")))
			}
		}
	}
	return info
}

// baseDomain reduces ".www.instagram.com" to "instagram.com" (last two
// labels; good enough for the sites we recognise).
func baseDomain(d string) string {
	d = strings.TrimPrefix(strings.ToLower(d), ".")
	parts := strings.Split(d, ".")
	if len(parts) > 2 {
		parts = parts[len(parts)-2:]
	}
	return strings.Join(parts, ".")
}

// masksFor returns the strings to hide in job logs for a secret.
func masksFor(typ string, content []byte) []string {
	s := string(content)
	if typ == TypeValue {
		if v := strings.TrimSpace(s); len(v) >= 4 {
			return []string{v}
		}
		return nil
	}
	var masks []string
	if cookies := ParseCookies(s); len(cookies) > 0 {
		for _, c := range cookies {
			if len(c.Value) >= 8 {
				masks = append(masks, c.Value)
			}
		}
		return masks
	}
	// Some other file (API key, JSON credentials): hide every longer line.
	for line := range strings.Lines(s) {
		if line = strings.TrimSpace(line); len(line) >= 12 {
			masks = append(masks, line)
		}
	}
	return masks
}
