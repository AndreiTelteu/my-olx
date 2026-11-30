package session

// A compact RFC 6265 cookie jar, implementing http.CookieJar, whose
// full state is enumerable for persistence (net/http/cookiejar has no
// export API). Only the subset the OLX web flow needs is modeled:
//
//   - domain cookies (leading dot) and host-only cookies, with
//     domain-match per RFC 6265 §5.1.3;
//   - default path per §5.1.4 and path-match per §5.1.4/§5.2.4;
//   - Expires and Max-Age, session cookies, expiry pruning;
//   - Secure cookies sent only over https;
//   - cookie ordering per §5.4 (longest path first, then oldest).
//
// Cookies outside the allowed domains are rejected: the persisted
// session stays scoped to the OLX domains the app itself talks to.

import (
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// jarCookie is one stored cookie (RFC 6265 §5.3 storage record).
type jarCookie struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain"` // host-only when HostOnly
	Path     string    `json:"path"`
	Secure   bool      `json:"secure,omitempty"`
	HTTPOnly bool      `json:"http_only,omitempty"`
	Expires  time.Time `json:"expires,omitempty"` // zero = session cookie
	Creation time.Time `json:"creation"`
	HostOnly bool      `json:"host_only,omitempty"`
}

// key identifies a stored cookie per RFC 6265 §5.3 (domain+path+name).
func (c jarCookie) key() string { return c.Domain + "\x00" + c.Path + "\x00" + c.Name }

func (c jarCookie) expired(now time.Time) bool {
	return !c.Expires.IsZero() && !now.Before(c.Expires)
}

// cookieJar implements http.CookieJar with enumerable state.
type cookieJar struct {
	mu      sync.Mutex
	cookies map[string]jarCookie
	now     func() time.Time
	allowed func(host string) bool
}

func newCookieJar(now func() time.Time, allowed func(host string) bool) *cookieJar {
	return &cookieJar{
		cookies: map[string]jarCookie{},
		now:     now,
		allowed: allowed,
	}
}

// SetCookies implements http.CookieJar.
func (j *cookieJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	now := j.now()
	for _, c := range cookies {
		if c == nil || c.Name == "" {
			continue
		}
		jc := jarCookie{
			Name:     c.Name,
			Value:    c.Value,
			Path:     defaultPath(u.Path),
			Secure:   c.Secure,
			HTTPOnly: c.HttpOnly,
			Creation: now,
		}
		if d := strings.TrimPrefix(c.Domain, "."); d != "" {
			d = strings.ToLower(d)
			if !j.allowed(d) {
				continue // never persist cookies for unrelated domains
			}
			jc.Domain = d
			// RFC 6265 §5.3 step 6: a Domain attribute makes the cookie
			// a domain cookie unless the attribute equals the host.
			jc.HostOnly = strings.EqualFold(d, u.Hostname())
		} else {
			jc.Domain = strings.ToLower(u.Hostname())
			jc.HostOnly = true
		}
		if !j.allowed(u.Hostname()) {
			continue
		}
		if p := c.Path; p != "" && strings.HasPrefix(p, "/") {
			jc.Path = p
		}
		switch {
		case c.MaxAge < 0:
			delete(j.cookies, jc.key())
			continue
		case c.MaxAge > 0:
			jc.Expires = now.Add(time.Duration(c.MaxAge) * time.Second)
		case !c.Expires.IsZero():
			jc.Expires = c.Expires
		}
		if jc.expired(now) {
			delete(j.cookies, jc.key())
			continue
		}
		// Replacement keeps the creation time of the cookie it
		// replaces (RFC 6265 §5.3 step 11), so ordering stays stable.
		if old, ok := j.cookies[jc.key()]; ok {
			jc.Creation = old.Creation
		}
		j.cookies[jc.key()] = jc
	}
}

// Cookies implements http.CookieJar.
func (j *cookieJar) Cookies(u *url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	now := j.now()
	host := strings.ToLower(u.Hostname())
	secure := u.Scheme == "https"

	var live []jarCookie
	for k, c := range j.cookies {
		if c.expired(now) {
			delete(j.cookies, k)
			continue
		}
		if c.HostOnly {
			if c.Domain != host {
				continue
			}
		} else if !domainMatch(host, c.Domain) {
			continue
		}
		if c.Secure && !secure {
			continue
		}
		if !pathMatch(u.Path, c.Path) {
			continue
		}
		live = append(live, c)
	}
	// RFC 6265 §5.4 order: longest path first, then oldest first.
	sort.SliceStable(live, func(i, k int) bool {
		if len(live[i].Path) != len(live[k].Path) {
			return len(live[i].Path) > len(live[k].Path)
		}
		return live[i].Creation.Before(live[k].Creation)
	})
	out := make([]*http.Cookie, len(live))
	for i, c := range live {
		out[i] = &http.Cookie{Name: c.Name, Value: c.Value}
	}
	return out
}

// export returns every live (non-expired) cookie, oldest-last ordered
// by creation then name, for deterministic persistence.
func (j *cookieJar) export() []jarCookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	now := j.now()
	var out []jarCookie
	for k, c := range j.cookies {
		if c.expired(now) {
			delete(j.cookies, k)
			continue
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, k int) bool {
		if !out[i].Creation.Equal(out[k].Creation) {
			return out[i].Creation.Before(out[k].Creation)
		}
		return out[i].key() < out[k].key()
	})
	return out
}

// importAll restores persisted cookies; entries outside the allowed
// domains are dropped.
func (j *cookieJar) importAll(list []jarCookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, c := range list {
		if c.Name == "" || !j.allowed(strings.TrimPrefix(c.Domain, ".")) {
			continue
		}
		j.cookies[c.key()] = c
	}
}

// clear removes every cookie.
func (j *cookieJar) clear() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.cookies = map[string]jarCookie{}
}

// len counts live cookies (used by tests and the honest status line).
func (j *cookieJar) len() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.cookies)
}

// domainMatch implements RFC 6265 §5.1.3 for an already-lowercased
// host and a domain cookie's Domain (stored without the leading dot).
func domainMatch(host, domain string) bool {
	if host == domain {
		return true
	}
	return strings.HasSuffix(host, "."+domain)
}

// defaultPath implements RFC 6265 §5.1.4.
func defaultPath(uriPath string) string {
	if uriPath == "" || !strings.HasPrefix(uriPath, "/") {
		return "/"
	}
	if i := strings.LastIndex(uriPath[1:], "/"); i >= 0 {
		return uriPath[:1+i+1]
	}
	return "/"
}

// pathMatch implements RFC 6265 §5.1.4.
func pathMatch(requestPath, cookiePath string) bool {
	if requestPath == "" {
		requestPath = "/"
	}
	if requestPath == cookiePath {
		return true
	}
	if strings.HasPrefix(requestPath, cookiePath) {
		if strings.HasSuffix(cookiePath, "/") {
			return true
		}
		return requestPath[len(cookiePath)] == '/'
	}
	return false
}
