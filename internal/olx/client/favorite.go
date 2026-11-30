package client

// Saving and removing a favorite ad: the two REST calls the site's web
// app makes (read from its public JavaScript, docs/research/
// stage7-favorites-api.md). NOT yet exercised against the live service.
// Same rules as every credentialed request: fixed OLX host, no cookie
// jar, no redirects, honest User-Agent, no token in errors.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
)

// observedAdsPath is the favorites collection under the site's API root.
const observedAdsPath = "/api/v1/users/me/observed-ads"

// apiVersion is the Version header the web app sends.
const apiVersion = "v1.19"

// SetFavorite saves (favorite true) or removes one ad for the token's
// account. Asking for the state the account already has is a success.
func (c *Client) SetFavorite(ctx context.Context, token string, adID int64, favorite bool) error {
	if adID <= 0 {
		return &InvalidURL{URL: observedAdsPath, Err: fmt.Errorf("invalid ad id %d", adID)}
	}
	target := c.base + observedAdsPath
	method := http.MethodPost
	var body io.Reader
	if favorite {
		data, err := json.Marshal(map[string]int64{"ad_id": adID})
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	} else {
		method = http.MethodDelete
		target += "/" + strconv.FormatInt(adID, 10)
	}
	if err := c.pace(ctx); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return &InvalidURL{URL: target, Err: err}
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "ro")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Version", apiVersion)
	req.Header.Set("X-Client", "DESKTOP")

	resp, err := c.credentialClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return &Canceled{URL: target, Err: ctx.Err()}
		}
		return &NetworkError{URL: target, Err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return &NetworkError{URL: target, Err: err}
	}
	switch status := resp.StatusCode; {
	case status >= 200 && status < 300:
		// a block page can arrive with a success status
		return ClassifyBody(target, data)
	case status == http.StatusConflict && favorite, status == http.StatusNotFound && !favorite:
		return nil // already saved, or already gone
	case status == http.StatusTooManyRequests:
		return &RateLimited{URL: target, Status: status}
	case status == http.StatusUnauthorized:
		return &Unauthorized{Status: status}
	default:
		return classifyStatus(target, status, data)
	}
}
