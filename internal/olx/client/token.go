package client

// Renewing the short-lived access token with the session's renewal token
// (ADR-011): the standard OAuth refresh_token grant the site's own web
// app performs against its sign-in host. NOT yet exercised against the
// live service. A refusal or a block page is reported, never worked
// around.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// TokenURL is the sign-in host's token endpoint.
const TokenURL = "https://login.olx.ro/oauth2/token"

// Renewed is a successful renewal. RefreshToken is set only when the
// service rotated it.
type Renewed struct {
	AccessToken  string
	RefreshToken string
}

// tokenEndpoint accepts an observed endpoint only on OLX's sign-in
// hosts; anything else falls back to the known one. A renewal token is
// never sent elsewhere.
func (c *Client) tokenEndpoint(observed string) string {
	if c.tokenURL != TokenURL {
		return c.tokenURL // test wiring
	}
	u, err := url.Parse(observed)
	if err == nil && u.Scheme == "https" && (u.Host == "login.olx.ro" || u.Host == "auth.olx.ro") {
		return observed
	}
	return TokenURL
}

// Renew exchanges a renewal token for a new access token. endpoint may
// be "". No error contains a token.
func (c *Client) Renew(ctx context.Context, endpoint, clientID, refreshToken string) (Renewed, error) {
	if err := c.pace(ctx); err != nil {
		return Renewed{}, err
	}
	target := c.tokenEndpoint(endpoint)
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {clientID},
		"refresh_token": {refreshToken},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(form.Encode()))
	if err != nil {
		return Renewed{}, &InvalidURL{URL: target, Err: err}
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.credentialClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return Renewed{}, &Canceled{URL: target, Err: ctx.Err()}
		}
		return Renewed{}, &NetworkError{URL: target, Err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Renewed{}, &NetworkError{URL: target, Err: err}
	}
	var answer struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		Error        string `json:"error"`
	}
	jsonErr := json.Unmarshal(data, &answer)
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return Renewed{}, &RateLimited{URL: target, Status: resp.StatusCode}
	case jsonErr == nil && (answer.Error == "invalid_grant" || resp.StatusCode == http.StatusUnauthorized):
		// the session itself is over: only a new sign-in helps
		return Renewed{}, &Unauthorized{Status: resp.StatusCode}
	case resp.StatusCode >= 400:
		return Renewed{}, classifyStatus(target, resp.StatusCode, data)
	case jsonErr != nil || answer.AccessToken == "":
		if berr := ClassifyBody(target, data); berr != nil {
			return Renewed{}, berr
		}
		return Renewed{}, &NetworkError{URL: target, Err: fmt.Errorf("the renewal answer carries no access token")}
	}
	return Renewed{AccessToken: answer.AccessToken, RefreshToken: answer.RefreshToken}, nil
}

// credentialClient serves requests that carry a credential: no cookie
// jar and no redirects.
func (c *Client) credentialClient() *http.Client {
	return &http.Client{
		Transport: c.http.Transport,
		Timeout:   c.http.Timeout,
		CheckRedirect: func(next *http.Request, _ []*http.Request) error {
			return &RedirectBlocked{URL: next.URL.String(),
				Err: fmt.Errorf("a request carrying a credential follows no redirect")}
		},
	}
}
