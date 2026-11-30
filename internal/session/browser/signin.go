// Package browser signs the user in through a real browser window
// (ADR-011). It opens Edge (or Chrome) on a profile of its own, shows
// olx.ro, and waits while the user signs in there: password, CAPTCHA and
// any second factor stay between the user and OLX. The app only reads,
// over the local DevTools connection, the access token the site itself
// sends to OLX afterwards and the renewal token of that session.
//
// Nothing is typed, clicked or solved for the user, and no flag hides
// that the window is app-controlled. Tokens are never logged.
package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"olxnative/internal/session"
)

// StartURL is the account page: signed out, the site leads to its login.
const StartURL = "https://www.olx.ro/myaccount/"

var (
	// ErrNoBrowser means neither Edge nor Chrome was found.
	ErrNoBrowser = errors.New("browser: Microsoft Edge or Google Chrome was not found")
	// ErrClosed means the window closed before the sign-in finished.
	ErrClosed = errors.New("browser: the window was closed before signing in")
)

// Result is what a finished sign-in yields.
type Result struct {
	Access session.Bearer
	// RefreshToken renews the access token; "" when the site kept it out
	// of reach, in which case the sign-in lasts until Access expires.
	RefreshToken string
	ClientID     string
	// TokenURL is the renewal endpoint seen in use, "" when none was.
	TokenURL string
}

// Options tune one sign-in. Zero values take the production defaults.
type Options struct {
	// ProfileDir holds the dedicated browser profile (required).
	ProfileDir string
	Executable string
	StartURL   string
	// APIHost reports hosts whose bearer requests carry the session.
	APIHost func(host string) bool
	// OLXHost reports hosts whose pages and token answers may be read.
	OLXHost   func(host string) bool
	ExtraArgs []string
	// Settle is how long to wait for the renewal token once the access
	// token is known.
	Settle time.Duration
}

func olxHost(h string) bool { return h == "olx.ro" || strings.HasSuffix(h, ".olx.ro") }

func apiHost(h string) bool {
	return h == "www.olx.ro" || h == "production-graphql.eu-sharedservices.olxcdn.com"
}

// FindExecutable locates an installed Chromium browser, Edge first.
func FindExecutable() (string, error) {
	roots := []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")}
	for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
		for _, root := range roots {
			if root == "" {
				continue
			}
			p := filepath.Join(root, rel)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
	}
	return "", ErrNoBrowser
}

// SignIn opens the window and blocks until the user has signed in, the
// window closes or ctx ends. The window is closed on return.
func SignIn(ctx context.Context, o Options) (Result, error) {
	if o.ProfileDir == "" {
		return Result{}, errors.New("browser: no profile directory")
	}
	if o.Executable == "" {
		exe, err := FindExecutable()
		if err != nil {
			return Result{}, err
		}
		o.Executable = exe
	}
	if o.StartURL == "" {
		o.StartURL = StartURL
	}
	if o.APIHost == nil {
		o.APIHost = apiHost
	}
	if o.OLXHost == nil {
		o.OLXHost = olxHost
	}
	if o.Settle <= 0 {
		o.Settle = 10 * time.Second
	}
	if err := os.MkdirAll(o.ProfileDir, 0o700); err != nil {
		return Result{}, err
	}
	portFile := filepath.Join(o.ProfileDir, "DevToolsActivePort")
	_ = os.Remove(portFile) // a stale port would point nowhere

	args := append([]string{
		"--user-data-dir=" + o.ProfileDir,
		// port 0: the browser picks a free loopback port and records it
		"--remote-debugging-port=0",
		"--no-first-run", "--no-default-browser-check",
	}, o.ExtraArgs...)
	cmd := exec.Command(o.Executable, append(args, "about:blank")...)
	if err := cmd.Start(); err != nil {
		return Result{}, fmt.Errorf("browser: start: %w", err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()

	var c *conn
	defer func() {
		if c != nil {
			closing, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = c.call(closing, "", "Browser.close", struct{}{}, nil)
			c.s.close()
		}
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
		}
	}()

	addr, path, err := waitForPort(ctx, portFile)
	if err != nil {
		return Result{}, err
	}
	s, err := dial(ctx, addr, path)
	if err != nil {
		return Result{}, err
	}
	c = newConn(s)
	return capture(ctx, c, o)
}

// waitForPort reads the endpoint the browser writes once it listens.
func waitForPort(ctx context.Context, file string) (string, string, error) {
	deadline := time.After(30 * time.Second)
	for {
		if data, err := os.ReadFile(file); err == nil {
			lines := strings.Fields(string(data))
			if len(lines) >= 2 {
				if _, err := strconv.Atoi(lines[0]); err == nil {
					return "127.0.0.1:" + lines[0], lines[1], nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return "", "", ctx.Err()
		case <-deadline:
			return "", "", errors.New("browser: the window did not open a DevTools port (is it already running on this profile?)")
		case <-time.After(150 * time.Millisecond):
		}
	}
}

var refreshPattern = regexp.MustCompile(`"refresh_token"\s*:\s*"([^"\\]{20,})"`)

// The page's localStorage is where the site's sign-in library keeps its
// session. The host is asked first: storage of other sites (a social
// login page) is never read.
const (
	hostProbe    = `location.hostname`
	storageProbe = `JSON.stringify(Object.keys(localStorage).map(k => localStorage.getItem(k)))`
)

// evaluate runs one expression on a page and returns its string value.
func evaluate(ctx context.Context, c *conn, sessionID, expression string) (string, error) {
	var out struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	quick, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	err := c.call(quick, sessionID, "Runtime.evaluate",
		map[string]any{"expression": expression, "returnByValue": true}, &out)
	return out.Result.Value, err
}

type watcher struct {
	o      Options
	res    Result
	pages  []string
	opened bool              // a page was watched at least once
	tokens map[string]string // request key -> token endpoint URL
}

func capture(ctx context.Context, c *conn, o Options) (Result, error) {
	w := &watcher{o: o, tokens: map[string]string{}}
	if err := c.call(ctx, "", "Target.setDiscoverTargets", map[string]any{"discover": true}, nil); err != nil {
		return Result{}, err
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var settled <-chan time.Time
	var emptySince time.Time
	for {
		events, closed := c.drain()
		for _, ev := range events {
			w.handle(ctx, c, ev)
		}
		if w.res.Access.Token != "" {
			if w.res.RefreshToken != "" {
				return w.res, nil
			}
			if settled == nil {
				settled = time.After(o.Settle)
			}
		}
		// Closing the last window may leave the browser process running,
		// so an empty window set counts as closed after a short grace.
		abandoned := false
		switch {
		case !w.opened || len(w.pages) > 0:
			emptySince = time.Time{}
		case emptySince.IsZero():
			emptySince = time.Now()
		default:
			abandoned = time.Since(emptySince) > 2*time.Second
		}
		if closed || abandoned {
			if w.res.Access.Token != "" {
				return w.res, nil
			}
			return Result{}, ErrClosed
		}
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-c.ready:
		case <-settled:
			w.readStorage(ctx, c)
			return w.res, nil
		case <-tick.C:
			w.readStorage(ctx, c)
		}
	}
}

func (w *watcher) handle(ctx context.Context, c *conn, ev message) {
	switch ev.Method {
	case "Target.targetCreated":
		var p struct {
			TargetInfo struct {
				TargetID string `json:"targetId"`
				Type     string `json:"type"`
			} `json:"targetInfo"`
		}
		if json.Unmarshal(ev.Params, &p) != nil || p.TargetInfo.Type != "page" {
			return
		}
		var attached struct {
			SessionID string `json:"sessionId"`
		}
		if c.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": p.TargetInfo.TargetID, "flatten": true}, &attached) != nil {
			return
		}
		if c.call(ctx, attached.SessionID, "Network.enable", struct{}{}, nil) != nil {
			return
		}
		w.pages = append(w.pages, attached.SessionID)
		w.opened = true
		if len(w.pages) == 1 {
			// navigate only once the network is being watched
			_ = c.call(ctx, attached.SessionID, "Page.navigate", map[string]any{"url": w.o.StartURL}, nil)
		}
	case "Target.detachedFromTarget":
		var p struct {
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(ev.Params, &p) != nil {
			return
		}
		for i, id := range w.pages {
			if id == p.SessionID {
				w.pages = append(w.pages[:i], w.pages[i+1:]...)
				break
			}
		}
	case "Network.requestWillBeSent":
		var p struct {
			Request struct {
				URL     string            `json:"url"`
				Headers map[string]string `json:"headers"`
			} `json:"request"`
		}
		if json.Unmarshal(ev.Params, &p) != nil {
			return
		}
		u, err := url.Parse(p.Request.URL)
		if err != nil || !w.o.APIHost(u.Hostname()) {
			return
		}
		for name, value := range p.Request.Headers {
			if strings.EqualFold(name, "authorization") {
				w.offer(value)
			}
		}
	case "Network.responseReceived":
		var p struct {
			RequestID string `json:"requestId"`
			Response  struct {
				URL string `json:"url"`
			} `json:"response"`
		}
		if json.Unmarshal(ev.Params, &p) != nil {
			return
		}
		u, err := url.Parse(p.Response.URL)
		if err != nil || !w.o.OLXHost(u.Hostname()) || !strings.HasSuffix(u.Path, "/token") {
			return
		}
		u.RawQuery, u.Fragment = "", ""
		w.tokens[ev.SessionID+p.RequestID] = u.String()
	case "Network.loadingFinished":
		var p struct {
			RequestID string `json:"requestId"`
		}
		if json.Unmarshal(ev.Params, &p) != nil {
			return
		}
		endpoint, ok := w.tokens[ev.SessionID+p.RequestID]
		if !ok {
			return
		}
		var body struct {
			Body    string `json:"body"`
			Encoded bool   `json:"base64Encoded"`
		}
		if c.call(ctx, ev.SessionID, "Network.getResponseBody", map[string]any{"requestId": p.RequestID}, &body) != nil {
			return
		}
		if body.Encoded {
			raw, err := base64.StdEncoding.DecodeString(body.Body)
			if err != nil {
				return
			}
			body.Body = string(raw)
		}
		if m := refreshPattern.FindStringSubmatch(body.Body); m != nil {
			w.res.RefreshToken, w.res.TokenURL = m[1], endpoint
		}
	}
}

// offer keeps a bearer value that is a live access token with a client.
func (w *watcher) offer(header string) {
	b, ok := session.ParseBearer(header)
	if !ok || (!b.Expires.IsZero() && !time.Now().Before(b.Expires)) {
		return
	}
	if id := ClientID(b.Token); id != "" {
		w.res.Access, w.res.ClientID = b, id
	}
}

// ClientID reads the client_id claim of an access token.
func ClientID(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		ClientID string `json:"client_id"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return ""
	}
	return claims.ClientID
}

// readStorage looks for the renewal token on the open OLX pages.
func (w *watcher) readStorage(ctx context.Context, c *conn) {
	if w.res.RefreshToken != "" {
		return
	}
	for _, id := range w.pages {
		host, err := evaluate(ctx, c, id, hostProbe)
		if err != nil || !w.o.OLXHost(host) {
			continue
		}
		value, err := evaluate(ctx, c, id, storageProbe)
		var items []string
		if err != nil || json.Unmarshal([]byte(value), &items) != nil {
			continue
		}
		for _, item := range items {
			if m := refreshPattern.FindStringSubmatch(item); m != nil {
				w.res.RefreshToken = m[1]
				return
			}
		}
	}
}
