package session

// The "authorization: Bearer …" header the user copies next to the
// cookies. It is a short-lived access token: callers keep it in memory
// only (session cookies are the only credential material persisted,
// AGENTS.md) and never log it.

import (
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

var bearerPattern = regexp.MustCompile(`(?i)\bbearer[\s:]+([A-Za-z0-9_\-]+\.[A-Za-z0-9_\-]+\.[A-Za-z0-9_\-]+)`)

// Bearer is an access token found in pasted headers.
type Bearer struct {
	Token string
	// Expires is the token's own expiry claim; zero when it has none.
	Expires time.Time
}

// ParseBearer finds a JWT bearer token anywhere in raw. The expiry is
// read from the token without verifying it: olx.ro remains the judge,
// the claim only lets the app say that a token is already stale.
func ParseBearer(raw string) (Bearer, bool) {
	m := bearerPattern.FindStringSubmatch(raw)
	if m == nil {
		return Bearer{}, false
	}
	b := Bearer{Token: m[1]}
	payload, err := base64.RawURLEncoding.DecodeString(strings.Split(b.Token, ".")[1])
	if err == nil {
		var claims struct {
			Exp int64 `json:"exp"`
		}
		if json.Unmarshal(payload, &claims) == nil && claims.Exp > 0 {
			b.Expires = time.Unix(claims.Exp, 0)
		}
	}
	return b, true
}

// headerBreaks finds header names inside text whose line breaks were
// lost (a paste into a single-line field).
var headerBreaks = regexp.MustCompile(`(?i)(^|\s)(set-cookie|cookie|authorization)(:|\s)\s*`)

// splitHeaders puts every recognized header on its own line.
func splitHeaders(raw string) string {
	return headerBreaks.ReplaceAllString(raw, "\n$2: ")
}
