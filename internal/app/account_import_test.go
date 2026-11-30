package app

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"olxnative/internal/olx/client"
	"olxnative/internal/session"
	"olxnative/internal/ui"
)

// TestImportSessionReportsOnlyWhatThePageShows pins the honest outcomes
// of a browser-cookie import: a login panel rejects the cookies, a page
// without account data leaves them unconfirmed, and no message ever
// repeats a cookie value.
func TestImportSessionReportsOnlyWhatThePageShows(t *testing.T) {
	cases := []struct {
		name, input, page string
		want              ui.LoginState
		kept              bool
	}{
		{"nothing usable", "datadome=SECRET", "", ui.LoginLoggedOut, false},
		{"rejected", "access_token=SECRET", `<div data-testid="observed-log-in"></div>`, ui.LoginLoggedOut, false},
		{"unconfirmed", "access_token=SECRET", `<html><body></body></html>`, ui.LoginImported, true},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(tc.page))
		}))
		store := session.New(t.TempDir())
		runner := &uiRunner{}
		svc := newAccountService(client.New(client.Options{BaseURL: srv.URL, RequestGap: time.Millisecond, Jar: store}), store, runner)

		var got []ui.LoginDelivery
		svc.ImportSession(tc.input, func(d ui.LoginDelivery) { got = append(got, d) })
		waitQueued(runner, 1, 5*time.Second)
		if len(got) != 1 || got[0].State != tc.want {
			t.Errorf("%s: deliveries = %+v, want state %v", tc.name, got, tc.want)
		} else if strings.Contains(got[0].Msg, "SECRET") {
			t.Errorf("%s: message leaks a cookie value", tc.name)
		}
		if store.Imported() != tc.kept || store.Authenticated() {
			t.Errorf("%s: imported=%v authenticated=%v", tc.name, store.Imported(), store.Authenticated())
		}
		svc.stop()
		srv.Close()
	}
}

// TestPastedTokenLoadsFavorites pins the token path end to end against
// a local gateway: the token goes only in the Authorization header, the
// list reaches the UI, an expired or refused token is reported, and no
// message repeats it.
func TestPastedTokenLoadsFavorites(t *testing.T) {
	jwt := func(exp time.Time) string {
		enc := base64.RawURLEncoding.EncodeToString
		return enc([]byte(`{}`)) + "." + enc([]byte(fmt.Sprintf(`{"exp":%d}`, exp.Unix()))) + ".c2ln"
	}
	good := jwt(time.Now().Add(10 * time.Minute))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" || r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer "+good {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":{"clientCompatibleObservedAds":{"data":[{"id":1,"title":"T","url":"https://www.olx.ro/d/oferta/t-IDa.html"}],"metadata":{"total_elements":1}}}}`))
	}))
	defer srv.Close()

	for _, tc := range []struct {
		name, token string
		want        ui.LoginState
	}{
		{"valid", good, ui.LoginLoggedIn},
		{"expired", jwt(time.Now().Add(-time.Minute)), ui.LoginLoggedOut},
		{"refused", jwt(time.Now().Add(time.Hour)), ui.LoginLoggedOut},
	} {
		store := session.New(t.TempDir())
		runner := &uiRunner{}
		svc := newAccountService(client.New(client.Options{BaseURL: srv.URL, RequestGap: time.Millisecond}), store, runner)

		var got []ui.LoginDelivery
		svc.ImportSession("authorization\nBearer "+tc.token, func(d ui.LoginDelivery) { got = append(got, d) })
		waitQueued(runner, 1, 5*time.Second)
		if len(got) != 1 || got[0].State != tc.want || strings.Contains(got[0].Msg, tc.token) {
			t.Errorf("%s: %+v", tc.name, got)
		}
		if tc.want == ui.LoginLoggedIn {
			var favs []ui.FavoritesDelivery
			svc.FetchFavorites(func(d ui.FavoritesDelivery) { favs = append(favs, d) })
			waitQueued(runner, 1, 5*time.Second)
			if len(favs) != 1 || favs[0].Err != nil || len(favs[0].Result.Listings) != 1 {
				t.Errorf("favorites = %+v", favs)
			}
		}
		svc.stop()
	}
}
