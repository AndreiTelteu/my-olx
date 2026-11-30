package client

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// Typed errors. Callers switch on %T or use errors.As; every error
// carries the URL involved. None of them is ever retried automatically
// by this package.

// InvalidURL means the given string could not be parsed as a URL.
type InvalidURL struct {
	URL string
	Err error
}

func (e *InvalidURL) Error() string { return fmt.Sprintf("invalid url %q: %v", e.URL, e.Err) }
func (e *InvalidURL) Unwrap() error { return e.Err }

// HostBlocked means the target host is outside the fixed allowed domain
// policy (only www.olx.ro / olx.ro, https only).
type HostBlocked struct {
	URL string
	Err error
}

func (e *HostBlocked) Error() string { return fmt.Sprintf("blocked host for %q: %v", e.URL, e.Err) }
func (e *HostBlocked) Unwrap() error { return e.Err }

// RedirectBlocked means a redirect led outside the allowed domains or
// past the redirect limit.
type RedirectBlocked struct {
	URL string
	Err error
}

func (e *RedirectBlocked) Error() string {
	return fmt.Sprintf("redirect blocked for %q: %v", e.URL, e.Err)
}
func (e *RedirectBlocked) Unwrap() error { return e.Err }

// NetworkError covers transport-level failures (DNS, dial, timeouts).
type NetworkError struct {
	URL string
	Err error
}

func (e *NetworkError) Error() string { return fmt.Sprintf("network error for %q: %v", e.URL, e.Err) }
func (e *NetworkError) Unwrap() error { return e.Err }

// Canceled means the context canceled while waiting or reading.
type Canceled struct {
	URL string
	Err error
}

func (e *Canceled) Error() string { return fmt.Sprintf("canceled for %q: %v", e.URL, e.Err) }
func (e *Canceled) Unwrap() error { return e.Err }

// RateLimited means OLX answered HTTP 429. The client stops and
// surfaces this to the user; it never retries or rotates anything.
type RateLimited struct {
	URL    string
	Status int
}

func (e *RateLimited) Error() string {
	return fmt.Sprintf("olx.ro rate-limited the request (%d) for %q", e.Status, e.URL)
}

// BodyTooLarge means the response exceeded the configured size cap.
type BodyTooLarge struct {
	URL   string
	Limit int64
}

func (e *BodyTooLarge) Error() string {
	return fmt.Sprintf("response for %q exceeds the %d byte limit", e.URL, e.Limit)
}

// UnsupportedContent means the response is not an HTML page.
type UnsupportedContent struct {
	URL         string
	ContentType string
}

func (e *UnsupportedContent) Error() string {
	return fmt.Sprintf("unsupported content type %q for %q", e.ContentType, e.URL)
}

// NotFound means the page does not exist (e.g. a deleted ad).
type NotFound struct {
	URL    string
	Status int
}

func (e *NotFound) Error() string { return fmt.Sprintf("page not found (%d) for %q", e.Status, e.URL) }

// HTTPError is any other >=400 response not classified above.
type HTTPError struct {
	URL    string
	Status int
	// Snippet is a bounded prefix of the response body for diagnosis;
	// it may contain the block page itself.
	Snippet string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("http %d for %q", e.Status, e.URL)
}

// CaptchaDetected means the response looks like a CAPTCHA challenge.
// The client stops honestly: no solving, no retry, no evasion.
type CaptchaDetected struct {
	URL     string
	Markers []string
}

func (e *CaptchaDetected) Error() string {
	return fmt.Sprintf("olx.ro presented a CAPTCHA/verification page for %q; stopped honestly (markers: %s)",
		e.URL, strings.Join(e.Markers, ", "))
}

// AntiBotDetected means the response looks like an anti-bot wall.
// Same policy: stop and report, never evade.
type AntiBotDetected struct {
	URL     string
	Status  int
	Markers []string
}

func (e *AntiBotDetected) Error() string {
	return fmt.Sprintf("olx.ro presented an anti-bot page (%d) for %q; stopped honestly (markers: %s)",
		e.Status, e.URL, strings.Join(e.Markers, ", "))
}

func asErr(err error, target any) bool { return errors.As(err, target) }

// classifyStatus maps a >=400 response to a typed error, checking the
// body for CAPTCHA/anti-bot markers first.
func classifyStatus(url string, status int, body []byte) error {
	if markers := captchaMarkers(body); len(markers) > 0 {
		return &CaptchaDetected{URL: url, Markers: markers}
	}
	if markers := antiBotMarkers(body); len(markers) > 0 {
		return &AntiBotDetected{URL: url, Status: status, Markers: markers}
	}
	if status == http.StatusNotFound || status == http.StatusGone {
		return &NotFound{URL: url, Status: status}
	}
	return &HTTPError{URL: url, Status: status, Snippet: snippet(body)}
}

// ClassifyBody lets callers re-check a 2xx body: some block pages are
// served with status 200. It returns nil when the body looks normal.
func ClassifyBody(url string, body []byte) error {
	if markers := captchaMarkers(body); len(markers) > 0 {
		return &CaptchaDetected{URL: url, Markers: markers}
	}
	if markers := antiBotMarkers(body); len(markers) > 0 {
		return &AntiBotDetected{URL: url, Status: http.StatusOK, Markers: markers}
	}
	return nil
}

// LoginUnavailable reports that OLX's ordinary web login flow cannot
// be carried out by plain HTTP in this build. It is always paired with
// a concrete, verified reason (observed CAPTCHA wall, unimplemented
// credential exchange); the client never pretends success.
type LoginUnavailable struct {
	URL    string
	Reason string
}

func (e *LoginUnavailable) Error() string {
	return fmt.Sprintf("login unavailable for %q: %s", e.URL, e.Reason)
}

// captchaMarkers returns the observed markers that identify a CAPTCHA
// page in the current olx.ro markup (and its known challenge vendors).
//
// Stage-4b correction (verified live 2026-11-29): the ordinary olx.ro
// search page now embeds OLX's own reCAPTCHA *asset bundles*
// (https://www.gstatic.com/recaptcha/releases/…/recaptcha__ro.js, used
// by the site's phone-verification flow). A bare "recaptcha"
// substring therefore false-positives on every legitimate page; the
// marker requires a challenge-construct instead (the API script, the
// grecaptcha client, or an explicit sitekey).
func captchaMarkers(body []byte) []string {
	var out []string
	low := strings.ToLower(string(body))
	for _, m := range []struct {
		pattern string
		name    string
	}{
		{"/captcha/", "captcha-path"},
		{"data-sitekey", "captcha-sitekey"},
		{"recaptcha/api.js", "recaptcha"},
		{"grecaptcha", "recaptcha"},
		{"hcaptcha", "hcaptcha"},
		{"cloudflare turnstile", "turnstile"},
		{"captcha-delivery.com", "datadome-captcha-delivery"},
		{"checking your browser", "checking-your-browser"},
		{"are you a human", "are-you-a-human"},
	} {
		if strings.Contains(low, m.pattern) {
			out = append(out, m.name)
		}
	}
	return out
}

// antiBotMarkers returns markers identifying an anti-bot/block wall.
func antiBotMarkers(body []byte) []string {
	var out []string
	low := strings.ToLower(string(body))
	for _, m := range []struct {
		pattern string
		name    string
	}{
		{"access denied", "access-denied"},
		{"captcha-delivery.com", "datadome-captcha-delivery"},
		{"datadome", "datadome"},
		{"please enable js", "datadome-please-enable-js"},
		{"request blocked", "request-blocked"},
		{"unusual traffic", "unusual-traffic"},
		{"exception: block", "edge-block"},
		{"pardon our interruption", "pardon-our-interruption"},
		{"reference #", "reference-id"},
	} {
		if strings.Contains(low, m.pattern) {
			out = append(out, m.name)
		}
	}
	return out
}

func snippet(body []byte) string {
	const max = 4096
	s := string(body)
	if len(s) > max {
		s = s[:max]
	}
	return s
}
