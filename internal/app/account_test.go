package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"olxnative/internal/olx/client"
	"olxnative/internal/session"
	"olxnative/internal/ui"
)

// newTestAccount wires an accountService against an httptest server
// and a real session store (fake DPAPI is behind the platform seam; on
// Windows the real DPAPI is used, which is fine offline).
func newTestAccount(t *testing.T, handler http.Handler) (*accountService, *uiRunner, *session.Store) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	store := session.New(dir)
	if _, err := store.Load(); err != nil {
		t.Fatalf("session load: %v", err)
	}
	hc := client.New(client.Options{
		BaseURL:     srv.URL,
		AuthBaseURL: srv.URL,
		RequestGap:  time.Millisecond,
	})
	runner := &uiRunner{}
	svc := newAccountService(hc, store, runner)
	t.Cleanup(svc.stop)
	return svc, runner, store
}

// datadome403 mirrors the observed DataDome challenge response
// (sanitized: markers only).
func datadome403(w http.ResponseWriter) {
	w.Header().Set("x-datadome", "protected")
	w.WriteHeader(http.StatusForbidden)
	io.WriteString(w, `<html><body><p id="cmsg">Please enable JS and disable any ad blocker</p>`+
		`<script>var dd={'host':'geo.captcha-delivery.com'};</script></body></html>`)
}

// TestAttemptLoginReportsCaptchaWallHonestly pins the honest login
// outcome: OLX's own wall → LoginUnavailable, never success.
func TestAttemptLoginReportsCaptchaWallHonestly(t *testing.T) {
	svc, runner, _ := newTestAccount(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/authorize"):
			http.Redirect(w, r, "/u/login/identifier?state=s", http.StatusFound)
		default:
			datadome403(w)
		}
	}))

	var got ui.LoginDelivery
	svc.AttemptLogin("user@example.com", "never-sent-anywhere", func(d ui.LoginDelivery) { got = d })
	if waitQueued(runner, 1, 2*time.Second) == 0 {
		t.Fatal("no delivery")
	}
	if got.State != ui.LoginUnavailable {
		t.Fatalf("state = %v, want LoginUnavailable", got.State)
	}
	if !strings.Contains(got.Msg, "CAPTCHA") {
		t.Fatalf("message does not explain the wall honestly: %q", got.Msg)
	}
}

// TestAttemptLoginNeverTransmitsCredentials proves the attempt only
// issues plain GETs of the ordinary flow (credentials stay in the UI).
func TestAttemptLoginNeverTransmitsCredentials(t *testing.T) {
	sawBody := false
	svc, runner, _ := newTestAccount(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.ContentLength > 0 {
			sawBody = true
		}
		switch {
		case strings.HasPrefix(r.URL.Path, "/authorize"):
			http.Redirect(w, r, "/u/login/identifier?state=s", http.StatusFound)
		default:
			datadome403(w)
		}
	}))
	svc.AttemptLogin("user@example.com", "sekrit", func(d ui.LoginDelivery) { _ = d })
	if waitQueued(runner, 1, 2*time.Second) == 0 {
		t.Fatal("no delivery")
	}
	if sawBody {
		t.Fatal("credential material was transmitted")
	}
}

// favoritesLoggedOutPage mirrors the observed logged-out favorites DOM.
const favoritesLoggedOutPage = `<!doctype html><html><body>
<div data-testid="observed-page"><div data-testid="observed-log-in">
<span data-testid="observed-log-in-title">Păstrează-ți favoritele la îndemână</span>
</div></div></body></html>`

// TestFetchFavoritesLoginRequired pins the honest unauthenticated path.
func TestFetchFavoritesLoginRequired(t *testing.T) {
	svc, runner, store := newTestAccount(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, favoritesLoggedOutPage)
	}))

	var got ui.FavoritesDelivery
	svc.FetchFavorites(func(d ui.FavoritesDelivery) { got = d })
	if waitQueued(runner, 1, 2*time.Second) == 0 {
		t.Fatal("no delivery")
	}
	if got.Err != nil {
		t.Fatalf("unexpected error: %v", got.Err)
	}
	if got.Result == nil || !got.Result.LoginRequired {
		t.Fatalf("want Result.LoginRequired, got %+v", got.Result)
	}
	if got.Expired {
		t.Fatal("a never-authenticated session must not be marked expired")
	}
	if store.Authenticated() {
		t.Fatal("store must not become authenticated from a logged-out page")
	}
}

// TestFetchFavoritesExpiredSession pins the honest expiry: OLX shows
// the login panel while the store believed it was authenticated →
// Expired delivery and the flag is cleared.
func TestFetchFavoritesExpiredSession(t *testing.T) {
	svc, runner, store := newTestAccount(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, favoritesLoggedOutPage)
	}))
	if err := store.SetAuthenticated(true); err != nil {
		t.Fatalf("SetAuthenticated: %v", err)
	}

	var got ui.FavoritesDelivery
	svc.FetchFavorites(func(d ui.FavoritesDelivery) { got = d })
	if waitQueued(runner, 1, 2*time.Second) == 0 {
		t.Fatal("no delivery")
	}
	if !got.Expired {
		t.Fatal("want Expired=true")
	}
	if store.Authenticated() {
		t.Fatal("expired session must clear the authenticated flag")
	}
}

// TestFetchFavoritesParsingError pins the honest unsupported-markup
// outcome (a non-favorites page must not become an empty list).
func TestFetchFavoritesParsingError(t *testing.T) {
	svc, runner, _ := newTestAccount(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, "<html><body>totul e pierdut</body></html>")
	}))

	var got ui.FavoritesDelivery
	svc.FetchFavorites(func(d ui.FavoritesDelivery) { got = d })
	if waitQueued(runner, 1, 2*time.Second) == 0 {
		t.Fatal("no delivery")
	}
	if got.Err == nil {
		t.Fatal("want a parsing error")
	}
	if !strings.Contains(got.Err.Error(), "nu îl recunoaște") {
		t.Fatalf("honest parse message missing: %v", got.Err)
	}
}

// TestToggleFavoriteLoginRequired pins: without a verified session the
// toggle reports login-required and never mutates anything.
func TestToggleFavoriteLoginRequired(t *testing.T) {
	svc, runner, _ := newTestAccount(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("no HTTP request may happen for an unauthenticated toggle")
	}))

	var got ui.ToggleDelivery
	svc.ToggleFavorite("311967655", true, func(d ui.ToggleDelivery) { got = d })
	if waitQueued(runner, 1, 2*time.Second) == 0 {
		t.Fatal("no delivery")
	}
	de, ok := got.Err.(*ui.DeliveryError)
	if !ok || de.Kind != ui.ErrKindLoginRequired {
		t.Fatalf("want ErrKindLoginRequired, got %v", got.Err)
	}
}

// TestLogoutClearsStore pins the logout path end-to-end.
func TestLogoutClearsStore(t *testing.T) {
	svc, runner, store := newTestAccount(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	if err := store.SetAuthenticated(true); err != nil {
		t.Fatalf("SetAuthenticated: %v", err)
	}

	var got ui.LoginDelivery
	svc.Logout(func(d ui.LoginDelivery) { got = d })
	if waitQueued(runner, 1, 2*time.Second) == 0 {
		t.Fatal("no delivery")
	}
	if got.State != ui.LoginLoggedOut {
		t.Fatalf("state = %v", got.State)
	}
	if store.Authenticated() || store.CookieCount() != 0 {
		t.Fatal("logout left protected state behind")
	}
}
