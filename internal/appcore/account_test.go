package appcore

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"olxnative/internal/olx/client"
	"olxnative/internal/session"
)

func TestAccountServiceCompilesAndHonest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	hc := client.New(client.Options{BaseURL: srv.URL, RequestGap: time.Millisecond, MaxBodySize: 1 << 20})
	sess := session.New(t.TempDir())
	svc := NewAccountService(hc, sess, t.TempDir())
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
	// AttemptLogin against a forbidden endpoint must not claim success.
	d := svc.AttemptLogin("user", "pass")
	if d.State == LoginLoggedIn {
		t.Fatal("AttemptLogin must never report LoginLoggedIn in this stage")
	}
}
