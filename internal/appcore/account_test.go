package appcore

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"olxnative/internal/olx/client"
	"olxnative/internal/olx/models"
	"olxnative/internal/session"
)

func TestAccountServiceCompilesAndHonest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	hc := client.New(client.Options{BaseURL: srv.URL, RequestGap: time.Millisecond, MaxBodySize: 1 << 20})
	sess := session.New(t.TempDir())
	svc := NewAccountService(hc, sess, NewLocalFavorites(t.TempDir()), t.TempDir())
	defer svc.Stop()

	if svc.SessionAuthenticated() {
		t.Fatal("fresh session must not be authenticated")
	}
	if svc.ImportedSession() {
		t.Fatal("fresh session must not be imported")
	}
	if svc.SavedSignIn() {
		t.Fatal("fresh session must not have saved sign-in")
	}
	fav, known := svc.FavoriteState("not-a-number")
	if fav || known {
		t.Fatalf("invalid id must be unknown, got %v %v", fav, known)
	}

	// Favorites must work with no account at all: the local store owns
	// them, and the merged fetch reports them with source "local".
	if err := svc.locals.Add(models.ListingSummary{
		ID: "IDa1b2c", URL: "https://www.olx.ro/d/oferta/test-IDa1b2c.html",
		Title: "Test", NumericID: 42,
	}); err != nil {
		t.Fatalf("local add: %v", err)
	}
	fav, known = svc.FavoriteState("IDa1b2c")
	if !fav || !known {
		t.Fatalf("local favorite must be known: got %v %v", fav, known)
	}
	fav, known = svc.FavoriteState("42")
	if !fav || !known {
		t.Fatalf("numeric id must resolve the local favorite: got %v %v", fav, known)
	}
	// Two recorded snapshots → the row carries the price history for
	// the chart; a favorite without history carries none.
	dt := models.ListingDetail{ListingSummary: models.ListingSummary{
		ID: "IDa1b2c", URL: "https://www.olx.ro/d/oferta/test-IDa1b2c.html",
		Title: "Test", NumericID: 42, Price: 1200, Currency: "RON",
	}}
	if ok, err := svc.history.Record(dt); err != nil || !ok {
		t.Fatalf("history record 1: %v", err)
	}
	dt.Price = 1100
	if ok, err := svc.history.Record(dt); err != nil || !ok {
		t.Fatalf("history record 2: %v", err)
	}
	fd := svc.FetchFavorites()
	if fd.AccountErr != nil {
		t.Fatalf("local-only fetch must carry no account error: %+v", fd.AccountErr)
	}
	if len(fd.Rows[0].PriceHistory) != 2 {
		t.Fatalf("price history must travel with the row: %+v", fd.Rows[0].PriceHistory)
	}
	// The detail-page lookup must find the history keyed by the short
	// code even when the caller only has the numeric id.
	if pts := svc.PriceHistory("42"); len(pts) != 2 {
		t.Fatalf("numeric id must resolve to the short-code history: %+v", pts)
	}
	if pts := svc.PriceHistory("IDa1b2c"); len(pts) != 2 {
		t.Fatalf("short-code lookup failed: %+v", pts)
	}
	if pts := svc.PriceHistory("IDunknown"); len(pts) != 0 {
		t.Fatalf("unknown ad must have no history: %+v", pts)
	}
	if len(fd.Rows) != 1 || fd.Rows[0].Source != FavSourceLocal || fd.Rows[0].Listing.ID != "IDa1b2c" {
		t.Fatalf("local-only fetch wrong: %+v", fd.Rows)
	}
	// Toggling on without a session saves locally.
	res := svc.ToggleFavorite(models.ListingSummary{
		ID: "IDd4e5f", URL: "https://www.olx.ro/d/oferta/alt-IDd4e5f.html", Title: "Alt",
	}, true)
	if res.Err != nil || !res.Favorited {
		t.Fatalf("no-session toggle must save locally: %+v", res)
	}
	// Removing a local favorite works through the same toggle.
	res = svc.ToggleFavorite(models.ListingSummary{ID: "IDd4e5f"}, false)
	if res.Err != nil || res.Favorited {
		t.Fatalf("local removal failed: %+v", res)
	}
	if fav, known := svc.FavoriteState("IDd4e5f"); fav || known {
		t.Fatal("removed local favorite must be gone")
	}
	// A valid id that is nowhere saved is honestly "not favorited" and
	// knowable without a session (the detail button stays visible).
	if fav, known := svc.FavoriteState("999"); fav || !known {
		t.Fatalf("unknown valid id without a session: got %v %v, want false true", fav, known)
	}

	// AttemptLogin against a forbidden endpoint must not claim success.
	d := svc.AttemptLogin("user", "pass")
	if d.State == LoginLoggedIn {
		t.Fatal("AttemptLogin must never report LoginLoggedIn in this stage")
	}
}
