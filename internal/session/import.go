package session

// Importing a session the user copied from their own browser. The
// input is the value of a Cookie request header or of Set-Cookie
// response headers. Cookie values are secrets: they are never logged
// and never appear in errors.

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// ErrNoCookies reports input that holds no usable session cookie.
var ErrNoCookies = errors.New("session: no usable olx.ro cookie in the input")

// ImportResult counts what an import did, without naming any value.
type ImportResult struct {
	// Imported is the number of cookies stored.
	Imported int
	// Skipped is the number of anti-bot and analytics cookies left out.
	Skipped int
}

// antiBotCookies are clearance tokens an anti-bot service issued to the
// user's browser. Replaying them from this app would be passing as that
// browser, which the project forbids (ADR-002): they are never stored.
var antiBotCookies = map[string]bool{
	"datadome": true, "aws-waf-token": true, "cf_clearance": true, "__cf_bm": true,
}

// trackingPrefixes are analytics and advertising cookies: they are no
// part of a session.
var trackingPrefixes = []string{
	"_ga", "_gid", "_gcl", "_fbp", "_fbc", "_tt", "__gads", "__gpi", "__eoi",
	"__utm", "cto_", "_hj", "optanon", "eupubconsent",
}

func ignoredCookie(name string) bool {
	n := strings.ToLower(name)
	if antiBotCookies[n] {
		return true
	}
	for _, p := range trackingPrefixes {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

// setCookieAttributes distinguish a Set-Cookie value from a Cookie one.
var setCookieAttributes = []string{"; path=", "; domain=", "; expires=", "; max-age=", "; secure", "; httponly", "; samesite="}

// parseCookieInput accepts "Cookie: a=1; b=2", the bare value, one or
// more Set-Cookie lines, or a block of copied headers containing them.
func parseCookieInput(raw string) []*http.Cookie {
	var cookieValues, setValues, bare []string
	pending := "" // a header name copied on its own line
	if !strings.Contains(strings.TrimSpace(raw), "\n") {
		raw = splitHeaders(raw)
	}
	// The authorization header is handled apart (ParseBearer).
	raw = bearerPattern.ReplaceAllString(raw, "")
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "authorization"):
			pending = ""
			continue
		case strings.HasPrefix(lower, "set-cookie:"):
			setValues = append(setValues, strings.TrimSpace(line[len("set-cookie:"):]))
		case strings.HasPrefix(lower, "cookie:"):
			cookieValues = append(cookieValues, strings.TrimSpace(line[len("cookie:"):]))
		case lower == "cookie" || lower == "set-cookie":
			pending = lower
			continue
		case pending == "cookie":
			cookieValues = append(cookieValues, line)
		case pending == "set-cookie":
			setValues = append(setValues, line)
		default:
			bare = append(bare, line)
		}
		pending = ""
	}
	// With explicit headers present, other lines are other headers.
	if len(cookieValues) == 0 && len(setValues) == 0 {
		for _, line := range bare {
			lower := strings.ToLower(line)
			isSet := false
			for _, a := range setCookieAttributes {
				isSet = isSet || strings.Contains(lower, a)
			}
			if isSet {
				setValues = append(setValues, line)
			} else {
				cookieValues = append(cookieValues, line)
			}
		}
	}

	var out []*http.Cookie
	for _, v := range cookieValues {
		for _, pair := range strings.Split(v, ";") {
			name, value, ok := strings.Cut(strings.TrimSpace(pair), "=")
			if !ok {
				continue
			}
			c := &http.Cookie{
				Name: name, Value: strings.Trim(value, `"`),
				Domain: "olx.ro", Path: "/", Secure: true,
			}
			if c.Valid() == nil {
				out = append(out, c)
			}
		}
	}
	for _, v := range setValues {
		c, err := http.ParseSetCookie(v)
		if err != nil {
			continue
		}
		if c.Domain == "" {
			c.Domain = "olx.ro"
		}
		if c.Path == "" {
			c.Path = "/"
		}
		out = append(out, c)
	}
	return out
}

// Import replaces the session with the cookies found in raw and
// persists it. The account stays unverified until a check says
// otherwise. With nothing usable the existing session is left alone.
func (s *Store) Import(raw string) (ImportResult, error) {
	var res ImportResult
	next := newCookieJar(s.now, allowOLXDomains)
	home := &url.URL{Scheme: "https", Host: "www.olx.ro", Path: "/"}
	for _, c := range parseCookieInput(raw) {
		if ignoredCookie(c.Name) {
			res.Skipped++
			continue
		}
		next.SetCookies(home, []*http.Cookie{c})
	}
	cookies := next.export()
	if len(cookies) == 0 {
		return res, ErrNoCookies
	}
	res.Imported = len(cookies)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.jar.clear()
	s.jar.importAll(cookies)
	s.auth, s.imported, s.renewal = false, true, nil
	return res, s.persistDocument()
}

// Imported reports whether the session came from a browser import.
func (s *Store) Imported() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.imported
}
