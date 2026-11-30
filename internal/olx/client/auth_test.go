package client_test

// Offline tests for the auth probe (stage 3): an httptest server
// stands in for www.olx.ro and auth.olx.ro so the ordinary login flow,
// its DataDome-style wall and the scoped redirect policy can be proven
// without any live request or credential.

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"olxnative/internal/olx/client"
)

// datadomePage mirrors the verified DataDome challenge body (403,
// "x-datadome: protected", geo.captcha-delivery.com). Sanitized: no
// cookies, tokens or IPs; only the markers the classifier reads.
const datadomePage = `<!doctype html><html><head><title>olx.ro</title></head>
<body style="margin:0"><p id="cmsg">Please enable JS and disable any ad blocker</p>
<script data-cfasync="false">var dd={'rt':'c','host':'geo.captcha-delivery.com'};</script>
</body></html>`

// loginWallServer stands in for the observed flow:
//
//	GET /authorize -> 302 /u/login/identifier?state=...
//	GET /u/login/identifier -> 403 DataDome challenge
func loginWallServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	if handler == nil {
		handler = func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasPrefix(r.URL.Path, "/authorize"):
				http.Redirect(w, r, "/u/login/identifier?state=sanitized", http.StatusFound)
			case strings.HasPrefix(r.URL.Path, "/u/login/"):
				w.Header().Set("x-datadome", "protected")
				w.WriteHeader(http.StatusForbidden)
				io.WriteString(w, datadomePage)
			default:
				w.WriteHeader(http.StatusOK)
				io.WriteString(w, "<html><body>shell</body></html>")
			}
		}
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv
}

func probeClient(t *testing.T, srvURL string, mutate func(*client.Options)) *client.Client {
	t.Helper()
	opts := client.Options{
		BaseURL:     srvURL,
		AuthBaseURL: srvURL,
		RequestGap:  time.Millisecond,
	}
	if mutate != nil {
		mutate(&opts)
	}
	return client.New(opts)
}

// TestProbeLoginReportsDataDomeWall is the expected honest outcome of
// the ordinary web login flow today: the probe reaches the login page
// and is stopped by the CAPTCHA wall, reported as a typed error.
func TestProbeLoginReportsDataDomeWall(t *testing.T) {
	srv := loginWallServer(t, nil)
	c := probeClient(t, srv.URL, nil)

	err := c.ProbeLogin(context.Background())
	var cap *client.CaptchaDetected
	if !errors.As(err, &cap) {
		t.Fatalf("want CaptchaDetected, got %v", err)
	}
	joined := strings.Join(cap.Markers, ",")
	if !strings.Contains(joined, "datadome") {
		t.Fatalf("markers %q do not identify the DataDome wall", joined)
	}
}

// TestProbeLoginNoFakeSuccessWhenLoginReachable proves the honest
// fallback: even when the login page answers 200 without any wall,
// the probe reports LoginUnavailable — never success.
func TestProbeLoginNoFakeSuccessWhenLoginReachable(t *testing.T) {
	srv := loginWallServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/authorize") {
			http.Redirect(w, r, "/u/login/identifier?state=ok", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html><body><form><input name="username"></form></body></html>`)
	})
	c := probeClient(t, srv.URL, nil)

	err := c.ProbeLogin(context.Background())
	var lu *client.LoginUnavailable
	if !errors.As(err, &lu) {
		t.Fatalf("want LoginUnavailable, got %v", err)
	}
}

// TestProbeLoginRedirectOutsidePolicyBlocked proves the probe's
// redirect policy is itself scoped: a redirect to a third-party host
// is a typed error, not a silent follow.
func TestProbeLoginRedirectOutsidePolicyBlocked(t *testing.T) {
	srv := loginWallServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example.com/u/login", http.StatusFound)
	})
	c := probeClient(t, srv.URL, nil)

	err := c.ProbeLogin(context.Background())
	var rb *client.RedirectBlocked
	if !errors.As(err, &rb) {
		t.Fatalf("want RedirectBlocked, got %v", err)
	}
}

// TestGetStillBlocksAuthHost proves the probe does not weaken the
// public Get allowlist: ordinary Gets still refuse auth.olx.ro.
func TestGetStillBlocksAuthHost(t *testing.T) {
	srv := loginWallServer(t, nil)
	c := probeClient(t, srv.URL, nil)

	_, err := c.Get(context.Background(), "https://auth.olx.ro/authorize")
	if err == nil {
		t.Fatal("Get to auth.olx.ro must be blocked")
	}
	var hb *client.HostBlocked
	if !errors.As(err, &hb) {
		t.Fatalf("want HostBlocked, got %v", err)
	}
}

// TestProbeLoginNeverSendsCredentials proves the probe performs only
// GETs: no POST, no body, no credential material is transmitted.
func TestProbeLoginNeverSendsCredentials(t *testing.T) {
	var sawBody bool
	srv := loginWallServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			sawBody = true
		}
		if r.ContentLength > 0 {
			sawBody = true
		}
		if strings.HasPrefix(r.URL.Path, "/authorize") {
			http.Redirect(w, r, "/u/login/identifier?state=s", http.StatusFound)
			return
		}
		w.Header().Set("x-datadome", "protected")
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, datadomePage)
	})
	c := probeClient(t, srv.URL, nil)

	_ = c.ProbeLogin(context.Background())
	if sawBody {
		t.Fatal("the probe must only issue plain GETs")
	}
}
