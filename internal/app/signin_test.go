package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"olxnative/internal/olx/client"
	"olxnative/internal/session"
	"olxnative/internal/session/browser"
	"olxnative/internal/ui"
)

// TestSignInRenewsAndLogsOut walks a whole session offline: browser
// result, favorites, renewal after expiry (with rotation), the end of
// the session, and logout.
func TestSignInRenewsAndLogsOut(t *testing.T) {
	jwt := func(exp time.Time, n int) string {
		enc := base64.RawURLEncoding.EncodeToString
		return enc([]byte(`{}`)) + "." + enc([]byte(fmt.Sprintf(`{"exp":%d,"n":%d}`, exp.Unix(), n))) + ".c2ln"
	}
	renewed := jwt(time.Now().Add(10*time.Minute), 2)
	valid := "first-renewal"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth2/token":
			if r.FormValue("grant_type") != "refresh_token" || r.FormValue("client_id") != "app" || r.FormValue("refresh_token") != valid {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"error":"invalid_grant"}`)
				return
			}
			valid = "second-renewal"
			fmt.Fprintf(w, `{"access_token":%q,"refresh_token":%q}`, renewed, valid)
		case "/graphql":
			fmt.Fprint(w, `{"data":{"clientCompatibleObservedAds":{"data":[],"metadata":{"total_elements":0}}}}`)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	store := session.New(dir)
	runner := &uiRunner{}
	hc := client.New(client.Options{BaseURL: srv.URL, RequestGap: time.Millisecond})
	svc := newAccountService(hc, store, runner)
	defer svc.stop()
	svc.useBrowser(dir)
	svc.signIn = func(context.Context) (browser.Result, error) {
		if err := os.MkdirAll(svc.profileDir, 0o700); err != nil {
			t.Error(err)
		}
		// the access token is already about to expire
		return browser.Result{
			Access:       session.Bearer{Token: jwt(time.Now().Add(time.Minute), 1), Expires: time.Now().Add(time.Minute)},
			RefreshToken: "first-renewal", ClientID: "app",
		}, nil
	}

	var logins []ui.LoginDelivery
	svc.SignIn(func(d ui.LoginDelivery) { logins = append(logins, d) })
	waitQueued(runner, 1, 5*time.Second)
	if len(logins) != 1 || logins[0].State != ui.LoginLoggedIn || strings.Contains(logins[0].Msg, "renewal") {
		t.Fatalf("sign-in = %+v", logins)
	}

	fetch := func() ui.FavoritesDelivery {
		var got []ui.FavoritesDelivery
		svc.FetchFavorites(func(d ui.FavoritesDelivery) { got = append(got, d) })
		waitQueued(runner, 1, 5*time.Second)
		if len(got) != 1 {
			t.Fatalf("favorites deliveries = %d", len(got))
		}
		return got[0]
	}

	// A restart keeps only the encrypted renewal: it yields a new token
	// and the rotated renewal is stored.
	reloaded := session.New(dir)
	if _, err := reloaded.Load(); err != nil {
		t.Fatal(err)
	}
	svc.store = reloaded
	svc.setToken(session.Bearer{})
	if d := fetch(); d.Err != nil {
		t.Fatalf("favorites after restart: %v", d.Err)
	}
	if r, ok := reloaded.Renewal(); !ok || r.RefreshToken != "second-renewal" {
		t.Fatalf("rotated renewal not stored: %v %v", r.ClientID, ok)
	}
	raw, err := os.ReadFile(filepath.Join(dir, session.FileName))
	if err == nil && strings.Contains(string(raw), "second-renewal") {
		t.Fatal("the renewal token is readable on disk")
	}

	// The service ends the session: it is reported and forgotten.
	valid = "revoked"
	svc.setToken(session.Bearer{})
	if d := fetch(); d.Err == nil || !strings.Contains(d.Err.Error(), "încheiat") {
		t.Fatalf("ended session = %+v", d)
	}
	if svc.SavedSignIn() {
		t.Fatal("a refused renewal must be removed")
	}

	var out []ui.LoginDelivery
	svc.Logout(func(d ui.LoginDelivery) { out = append(out, d) })
	waitQueued(runner, 1, 5*time.Second)
	if _, err := os.Stat(svc.profileDir); !os.IsNotExist(err) {
		t.Fatalf("logout must delete the browser profile: %v", err)
	}
}
