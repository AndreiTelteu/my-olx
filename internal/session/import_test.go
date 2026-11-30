package session

import (
	"errors"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"
)

type plainProtector struct{}

func (plainProtector) Protect(b []byte) ([]byte, error)   { return b, nil }
func (plainProtector) Unprotect(b []byte) ([]byte, error) { return b, nil }
func (plainProtector) Name() string                       { return "test" }

func sentTo(s *Store, raw string) string {
	u, _ := url.Parse(raw)
	var names []string
	for _, c := range s.Cookies(u) {
		names = append(names, c.Name+"="+c.Value)
	}
	sort.Strings(names)
	return strings.Join(names, " ")
}

func TestImportAcceptsEveryCopiedShape(t *testing.T) {
	cases := map[string]string{
		"bare value":      "access_token=abc; session=x",
		"cookie header":   "Cookie: access_token=abc; session=x",
		"name on own row": "cookie\naccess_token=abc; session=x",
		"header block":    "accept: */*\r\ncookie: access_token=abc; session=x\r\nreferer: https://www.olx.ro/",
		"set-cookie":      "Set-Cookie: access_token=abc; Domain=.olx.ro; Path=/; Secure\nset-cookie: session=x; Path=/; HttpOnly",
		"bare set-cookie": "access_token=abc; Domain=.olx.ro; Path=/\nsession=x; Path=/",
	}
	for name, input := range cases {
		s := newStore(t.TempDir(), plainProtector{}, time.Now)
		res, err := s.Import(input)
		if err != nil || res.Imported != 2 {
			t.Errorf("%s: res=%+v err=%v", name, res, err)
			continue
		}
		if got := sentTo(s, "https://www.olx.ro/"); got != "access_token=abc session=x" {
			t.Errorf("%s: sent %q", name, got)
		}
	}
}

func TestImportLeavesOutAntiBotTrackingAndForeignCookies(t *testing.T) {
	s := newStore(t.TempDir(), plainProtector{}, time.Now)
	res, err := s.Import("datadome=zzz; _ga=1; _gcl_au=2; access_token=abc")
	if err != nil || res.Imported != 1 || res.Skipped != 3 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if got := sentTo(s, "https://www.olx.ro/"); got != "access_token=abc" {
		t.Fatalf("sent %q", got)
	}
	if _, err := s.Import("Set-Cookie: a=1; Domain=example.com; Path=/"); !errors.Is(err, ErrNoCookies) {
		t.Fatalf("a foreign cookie must not be stored: %v", err)
	}
	// a failed import keeps the session that was there
	if got := sentTo(s, "https://www.olx.ro/"); got != "access_token=abc" {
		t.Fatalf("failed import changed the session: %q", got)
	}
}

func TestImportSurvivesRestartAndLogoutRemovesIt(t *testing.T) {
	dir := t.TempDir()
	s := newStore(dir, plainProtector{}, time.Now)
	if _, err := s.Import("access_token=abc"); err != nil {
		t.Fatal(err)
	}
	again := newStore(dir, plainProtector{}, time.Now)
	if _, err := again.Load(); err != nil {
		t.Fatal(err)
	}
	if !again.Imported() || again.Authenticated() {
		t.Fatalf("imported=%v authenticated=%v, want an unverified import", again.Imported(), again.Authenticated())
	}
	if err := again.Logout(); err != nil {
		t.Fatal(err)
	}
	if again.Imported() || again.CookieCount() != 0 {
		t.Fatal("logout must drop the imported session")
	}
}
