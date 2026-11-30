package app

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"olxnative/internal/olx/client"
	"olxnative/internal/session"
	"olxnative/internal/ui"
)

// TestFavoriteAddRemoveAndState pins the mutation requests offline: the
// verb, path, body and headers the web app uses, "already so" answers as
// success, failures reported, and the heart state following the changes.
func TestFavoriteAddRemoveAndState(t *testing.T) {
	enc := base64.RawURLEncoding.EncodeToString
	token := enc([]byte(`{}`)) + "." + enc([]byte(fmt.Sprintf(`{"exp":%d}`, time.Now().Add(time.Hour).Unix()))) + ".c2ln"

	var mu sync.Mutex
	var calls []string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/graphql" {
			fmt.Fprint(w, `{"data":{"clientCompatibleObservedAds":{"data":[{"id":7,"title":"T","url":"https://www.olx.ro/d/oferta/t-IDa.html"}],"metadata":{"total_elements":1}}}}`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+r.Header.Get("Version")+" "+string(body)))
		w.WriteHeader(status)
	}))
	defer srv.Close()

	runner := &uiRunner{}
	svc := newAccountService(client.New(client.Options{BaseURL: srv.URL, RequestGap: time.Millisecond}), session.New(t.TempDir()), runner)
	defer svc.stop()
	svc.setToken(session.Bearer{Token: token, Expires: time.Now().Add(time.Hour)})

	state := func(id string) (fav, known bool) {
		done := false
		svc.FavoriteState(id, func(f, k bool) { fav, known, done = f, k, true })
		waitQueued(runner, 1, 5*time.Second)
		if !done {
			t.Fatal("no state delivery")
		}
		return fav, known
	}
	toggle := func(id string, on bool) ui.ToggleDelivery {
		var got []ui.ToggleDelivery
		svc.ToggleFavorite(id, on, func(d ui.ToggleDelivery) { got = append(got, d) })
		waitQueued(runner, 1, 5*time.Second)
		if len(got) != 1 {
			t.Fatalf("deliveries = %d", len(got))
		}
		return got[0]
	}

	if fav, known := state("7"); !fav || !known {
		t.Fatalf("saved ad: fav=%v known=%v", fav, known)
	}
	if d := toggle("9", true); d.Err != nil || !d.Favorited {
		t.Fatalf("add = %+v", d)
	}
	if fav, _ := state("9"); !fav {
		t.Fatal("an accepted add must be known")
	}
	if d := toggle("7", false); d.Err != nil || d.Favorited {
		t.Fatalf("remove = %+v", d)
	}
	if fav, _ := state("7"); fav {
		t.Fatal("an accepted removal must be known")
	}
	status = http.StatusConflict
	if d := toggle("9", true); d.Err != nil {
		t.Fatalf("already saved must succeed: %v", d.Err)
	}
	status = http.StatusNotFound
	if d := toggle("9", false); d.Err != nil {
		t.Fatalf("already gone must succeed: %v", d.Err)
	}
	status = http.StatusInternalServerError
	if d := toggle("11", true); d.Err == nil || d.Favorited || strings.Contains(d.Err.Error(), token) {
		t.Fatalf("server failure = %+v", d)
	}
	if fav, _ := state("11"); fav {
		t.Fatal("a failed add must not be remembered")
	}
	want := []string{
		`POST /api/v1/users/me/observed-ads v1.19 {"ad_id":9}`,
		`DELETE /api/v1/users/me/observed-ads/7 v1.19`,
	}
	if len(calls) < 2 || calls[0] != want[0] || calls[1] != want[1] {
		t.Fatalf("calls = %q", calls)
	}
}
