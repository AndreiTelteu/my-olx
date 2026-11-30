package client

// The account's favorite ads. olx.ro does not render them in HTML: the
// web app asks this GraphQL gateway with the signed-in user's access
// token. Endpoint, query field and headers were read from the site's
// own public JavaScript on 2026-11-30 (docs/research/
// stage7-favorites-api.md). It has NOT been exercised against the live
// service with a real token yet.
//
// This is the one place a credential header is sent. The request goes
// to that fixed host only, never follows a redirect, carries no cookie
// jar and keeps the honest User-Agent. No error contains the token.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// GraphQLURL is the gateway the site's web app uses.
const GraphQLURL = "https://production-graphql.eu-sharedservices.olxcdn.com/graphql"

// observedAdsLimit matches the site's own cap of 150 saved ads.
const observedAdsLimit = 150

const observedAdsQuery = `query OLXNativeObservedAds($limit: Int, $offset: Int) {
  clientCompatibleObservedAds(limit: $limit, offset: $offset) {
    data {
      id
      title
      url
      last_refresh_time
      location { city { name } district { name } }
      params { key value { __typename ... on PriceParam { value negotiable label currency } } }
      photos { link }
      promotion { top_ad }
    }
    metadata { total_elements }
  }
}`

// Unauthorized means olx.ro refused the access token.
type Unauthorized struct{ Status int }

func (e *Unauthorized) Error() string {
	return fmt.Sprintf("olx.ro refused the access token (HTTP %d)", e.Status)
}

// ObservedAds fetches the favorite ads of the token's account and
// returns the raw JSON response.
func (c *Client) ObservedAds(ctx context.Context, token string) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"query":     observedAdsQuery,
		"variables": map[string]int{"limit": observedAdsLimit, "offset": 0},
	})
	if err != nil {
		return nil, err
	}
	if err := c.pace(ctx); err != nil {
		return nil, err
	}
	url := c.graphqlURL
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, &InvalidURL{URL: url, Err: err}
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "ro")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Site-Code", "olxro")
	req.Header.Set("X-Client", "DESKTOP")

	resp, err := c.credentialClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, &Canceled{URL: url, Err: ctx.Err()}
		}
		return nil, &NetworkError{URL: url, Err: err}
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBody+1))
	if err != nil {
		return nil, &NetworkError{URL: url, Err: err}
	}
	if int64(len(data)) > c.maxBody {
		return nil, &BodyTooLarge{URL: url, Limit: c.maxBody}
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, &RateLimited{URL: url, Status: resp.StatusCode}
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, &Unauthorized{Status: resp.StatusCode}
	case resp.StatusCode >= 400:
		return nil, classifyStatus(url, resp.StatusCode, data)
	}
	return data, nil
}
