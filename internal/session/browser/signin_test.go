package browser

// The real-browser test is opt-in and offline: it drives an installed
// Edge (headless) against a local page that behaves like a signed-in
// site.
//
//	OLXNATIVE_BROWSER_TEST=1 go test ./internal/session/browser

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testToken(exp time.Time, client string) string {
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{}`)) + "." + enc([]byte(fmt.Sprintf(`{"exp":%d,"client_id":%q}`, exp.Unix(), client))) + ".c2ln"
}

func TestOfferTakesOnlyLiveAccessTokens(t *testing.T) {
	w := &watcher{}
	w.offer("Bearer " + testToken(time.Now().Add(-time.Minute), "app"))
	w.offer("Bearer " + testToken(time.Now().Add(time.Minute), ""))
	w.offer("ANONYMOUS")
	if w.res.Access.Token != "" {
		t.Fatal("expired, client-less and anonymous values must be ignored")
	}
	w.offer("Bearer " + testToken(time.Now().Add(time.Minute), "app"))
	if w.res.Access.Token == "" || w.res.ClientID != "app" {
		t.Fatalf("result = %q %q", w.res.Access.Token, w.res.ClientID)
	}
}

func TestRealBrowserSignIn(t *testing.T) {
	if os.Getenv("OLXNATIVE_BROWSER_TEST") == "" {
		t.Skip("set OLXNATIVE_BROWSER_TEST=1 to drive the installed browser")
	}
	token := testToken(time.Now().Add(10*time.Minute), "app")
	const renewal = "renewal-token-0123456789abcdef"
	for name, page := range map[string]string{
		"token answer": `<script>fetch('/oauth2/token',{method:'POST'}).then(r=>r.json()).then(j=>fetch('/api',{headers:{Authorization:'Bearer '+j.access_token}}))</script>`,
		"local storage": `<script>localStorage.setItem('s', JSON.stringify({body:{refresh_token:'` + renewal +
			`'}}));setTimeout(()=>fetch('/api',{headers:{Authorization:'Bearer ` + token + `'}}),500)</script>`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/oauth2/token":
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprintf(w, `{"access_token":%q,"refresh_token":%q}`, token, renewal)
				case "/":
					w.Header().Set("Content-Type", "text/html")
					fmt.Fprint(w, page)
				}
			}))
			defer srv.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			local := func(h string) bool { return h == "127.0.0.1" }
			res, err := SignIn(ctx, Options{
				ProfileDir: t.TempDir(), StartURL: srv.URL + "/", APIHost: local, OLXHost: local,
				ExtraArgs: []string{"--headless=new"},
			})
			if err != nil {
				t.Fatal(err)
			}
			if res.Access.Token != token || res.RefreshToken != renewal || res.ClientID != "app" {
				t.Fatalf("token ok=%v refresh=%q client=%q", res.Access.Token == token, res.RefreshToken, res.ClientID)
			}
		})
	}
}

func TestRealBrowserClosedWindow(t *testing.T) {
	if os.Getenv("OLXNATIVE_BROWSER_TEST") == "" {
		t.Skip("set OLXNATIVE_BROWSER_TEST=1 to drive the installed browser")
	}
	loaded := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		select {
		case loaded <- struct{}{}:
		default:
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "sign in here")
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dir := t.TempDir()
	go func() { // the user closing the window, over a second connection
		select {
		case <-loaded:
		case <-ctx.Done():
			return
		}
		addr, path, err := waitForPort(ctx, filepath.Join(dir, "DevToolsActivePort"))
		if err != nil {
			return
		}
		s, err := dial(ctx, addr, path)
		if err != nil {
			return
		}
		defer s.close()
		c := newConn(s)
		var targets struct {
			TargetInfos []struct {
				TargetID string `json:"targetId"`
				Type     string `json:"type"`
			} `json:"targetInfos"`
		}
		if c.call(ctx, "", "Target.getTargets", struct{}{}, &targets) != nil {
			return
		}
		for _, info := range targets.TargetInfos {
			if info.Type == "page" {
				_ = c.call(ctx, "", "Target.closeTarget", map[string]any{"targetId": info.TargetID}, nil)
			}
		}
	}()
	_, err := SignIn(ctx, Options{ProfileDir: dir, StartURL: srv.URL, ExtraArgs: []string{"--headless=new"}})
	if !errors.Is(err, ErrClosed) {
		t.Fatalf("err = %v, want ErrClosed", err)
	}
}
