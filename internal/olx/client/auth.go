// Authenticated flows research probe (stage 3).
//
// Verified on 2026-11-29 against the live site (see
// docs/research/stage3-auth-favorites.md for the full, sanitized
// evidence):
//
//   - https://www.olx.ro/myaccount/ serves the public account shell;
//     the sign-in state is decided client-side.
//   - The SPA starts an OIDC Authorization Code + PKCE flow against
//     https://auth.olx.ro/authorize (client_id dw3D30a6jvixBTU9DbLG5zMEaXvsLBoO,
//     redirect_uri https://www.olx.ro/d/callback/), which 302s to the
//     Auth0 Universal Login page /u/login/identifier.
//   - auth.olx.ro is protected by DataDome: a plain client receives
//     HTTP 403 with a JS-only interactive challenge
//     (x-datadome: protected, geo.captcha-delivery.com). A real
//     browser was also challenged in our environment.
//
// Policy (ADR-002/ADR-003): no CAPTCHA bypass, no evasion. ProbeLogin
// walks exactly the ordinary web flow up to the wall and reports what
// it observes, honestly. It never sends credentials and never posts
// anything; its cookies are discarded (a throwaway in-memory jar is
// used) so anti-bot challenge cookies never reach the persisted
// session.
package client

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// AuthAuthorizePath is the observed OIDC authorization endpoint of the
// ordinary web login flow.
const AuthAuthorizePath = "/authorize"

// authObservedClientID is OLX's public web client_id (it ships in the
// site's own JavaScript). It is only used to reach the login page —
// no token exchange is ever attempted by this client.
const authObservedClientID = "dw3D30a6jvixBTU9DbLG5zMEaXvsLBoO"

// authObservedRedirectURI is OLX's own callback route for the web app.
const authObservedRedirectURI = "https://www.olx.ro/d/callback/"

// ProbeLogin follows the ordinary OLX web login flow with plain HTTP
// until OLX's own protections stop it, and reports the outcome:
//
//   - CaptchaDetected / AntiBotDetected — the observed DataDome wall
//     (the expected honest result today);
//   - LoginUnavailable — the login pages were reachable, but no
//     credential flow is implemented in this build (never a fake
//     success);
//   - RedirectBlocked / NetworkError / Canceled — environmental.
//
// No credentials are taken or sent; no account state is changed.
func (c *Client) ProbeLogin(ctx context.Context) error {
	if err := c.pace(ctx); err != nil {
		return err
	}

	authorize := c.authBase + AuthAuthorizePath +
		"?client_id=" + url.QueryEscape(authObservedClientID) +
		"&scope=" + url.QueryEscape("openid profile email offline_access") +
		"&redirect_uri=" + url.QueryEscape(authObservedRedirectURI) +
		"&response_type=code" +
		"&code_challenge=" + url.QueryEscape(pkceChallenge()) +
		"&code_challenge_method=S256"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, authorize, nil)
	if err != nil {
		return &InvalidURL{URL: authorize, Err: err}
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "ro-RO,ro;q=0.9,en;q=0.8")

	resp, err := c.probeClient().Do(req)
	if err != nil {
		var rb *RedirectBlocked
		if asErr(err, &rb) {
			return rb
		}
		return &NetworkError{URL: authorize, Err: err}
	}
	defer func() {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
	}()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, c.maxBody))
		return classifyStatus(resp.Request.URL.String(), resp.StatusCode, body)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBody+1))
	if err != nil {
		if ctx.Err() != nil {
			return &Canceled{URL: authorize, Err: ctx.Err()}
		}
		return &NetworkError{URL: authorize, Err: err}
	}
	if int64(len(body)) > c.maxBody {
		return &BodyTooLarge{URL: authorize, Limit: c.maxBody}
	}
	if berr := ClassifyBody(resp.Request.URL.String(), body); berr != nil {
		return berr
	}
	return &LoginUnavailable{
		URL: resp.Request.URL.String(),
		Reason: "pagina de autentificare a răspuns fără CAPTCHA, dar " +
			"fluxul de credențiale nu este implementat în această etapă " +
			"(decizie manager necesară); aplicația nu simulează succes",
	}
}

// probeClient builds a one-shot client for the auth probe: same
// transport and timeouts, a throwaway in-memory cookie jar (challenge
// cookies from auth.olx.ro never enter the persisted session) and a
// redirect policy extended only with the observed auth host — the
// general Get policy (fixed olx.ro domains) stays untouched.
func (c *Client) probeClient() *http.Client {
	return &http.Client{
		Transport: c.http.Transport,
		Timeout:   c.http.Timeout,
		Jar:       newMemoryJar(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > DefaultMaxRedirects {
				return fmt.Errorf("stopped after %d redirects", DefaultMaxRedirects)
			}
			h := strings.ToLower(req.URL.Host)
			switch h {
			case "www.olx.ro", "olx.ro", "auth.olx.ro":
				return nil
			}
			if c.extraHost[h] {
				return nil // test-only wiring (httptest)
			}
			return &RedirectBlocked{URL: req.URL.String(),
				Err: fmt.Errorf("host %q is outside the allowed auth flow domains", req.URL.Host)}
		},
	}
}

// pkceChallenge derives an S256 code challenge from fresh randomness.
// The verifier is intentionally discarded: the probe performs no token
// exchange, it only reaches the login page like a browser would.
func pkceChallenge() string {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		// Unrecoverable in practice; fail closed rather than reuse.
		return "probe-unavailable"
	}
	verifier := base64.RawURLEncoding.EncodeToString(raw[:])
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
