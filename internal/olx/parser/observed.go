package parser

// The favorites API response (client.ObservedAds).

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"olxnative/internal/olx/models"
)

// ErrObservedUnauthorized is a GraphQL answer that refuses the account.
var ErrObservedUnauthorized = errors.New("parser: olx.ro refused access to the favorites")

type observedResponse struct {
	Data struct {
		Ads *struct {
			Data     []observedAd `json:"data"`
			Metadata struct {
				Total int64 `json:"total_elements"`
			} `json:"metadata"`
		} `json:"clientCompatibleObservedAds"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

type observedAd struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	LastRefresh string `json:"last_refresh_time"`
	Location    struct {
		City     *struct{ Name string } `json:"city"`
		District *struct{ Name string } `json:"district"`
	} `json:"location"`
	Params []struct {
		Key   string `json:"key"`
		Value struct {
			Type       string  `json:"__typename"`
			Value      float64 `json:"value"`
			Negotiable bool    `json:"negotiable"`
			Label      string  `json:"label"`
			Currency   string  `json:"currency"`
		} `json:"value"`
	} `json:"params"`
	Photos []struct {
		Link string `json:"link"`
	} `json:"photos"`
	Promotion struct {
		TopAd bool `json:"top_ad"`
	} `json:"promotion"`
}

// ParseObservedAds turns the API answer into the favorites page. An
// answer without the list is an error, never an empty list.
func ParseObservedAds(body []byte) (models.FavoritesPage, error) {
	var res models.FavoritesPage
	var r observedResponse
	if err := json.Unmarshal(body, &r); err != nil {
		return res, &ErrUnsupportedMarkup{Detail: "favorites answer is not JSON: " + err.Error()}
	}
	if r.Data.Ads == nil {
		detail := "favorites answer carries no list"
		if len(r.Errors) > 0 {
			msg := r.Errors[0].Message
			low := strings.ToLower(msg)
			if strings.Contains(low, "unauthor") || strings.Contains(low, "unauthen") || strings.Contains(low, "401") {
				return res, ErrObservedUnauthorized
			}
			detail += ": " + msg
		}
		return res, &ErrUnsupportedMarkup{Detail: detail}
	}
	for _, ad := range r.Data.Ads.Data {
		u, err := url.Parse(ad.URL)
		if err != nil || u.Scheme != "https" || ad.Title == "" ||
			(u.Hostname() != "olx.ro" && u.Hostname() != "www.olx.ro") {
			continue // not a listing the app can open
		}
		l := models.ListingSummary{
			ID: adIDFromURL(ad.URL), NumericID: ad.ID, Title: ad.Title,
			URL: ad.URL, Promoted: ad.Promotion.TopAd,
		}
		if l.ID == "" {
			l.ID = strconv.FormatInt(ad.ID, 10)
		}
		var places []string
		if c := ad.Location.City; c != nil && c.Name != "" {
			places = append(places, c.Name)
		}
		if d := ad.Location.District; d != nil && d.Name != "" {
			places = append(places, d.Name)
		}
		l.Location = strings.Join(places, ", ")
		if t, err := time.Parse(time.RFC3339, ad.LastRefresh); err == nil {
			l.PublishedAt = "Reactualizat la " + t.Format("02.01.2006")
		}
		for _, p := range ad.Params {
			if p.Value.Type == "PriceParam" {
				l.Price, l.Currency = p.Value.Value, p.Value.Currency
				// the API label may embed the negotiable suffix; the UI
				// renders it from the flag below the price
				l.PriceDisplay = StripNegotiableSuffix(p.Value.Label)
				l.PriceNegotiable = p.Value.Negotiable
			}
		}
		if len(ad.Photos) > 0 {
			l.ImageURL = strings.NewReplacer("{width}", "216", "{height}", "152").Replace(ad.Photos[0].Link)
		}
		res.Listings = append(res.Listings, l)
	}
	res.TotalEstimate = r.Data.Ads.Metadata.Total
	return res, nil
}
