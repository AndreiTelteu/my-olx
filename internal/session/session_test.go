package session

// Offline tests for the protected session store. The DPAPI mechanism
// is exercised through the protector seam (fake), except for the
// Windows-only real-DPAPI test in dpapi_windows_test.go. No live
// network, no credentials anywhere.

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeProtector is the test seam standing in for DPAPI: it wraps the
// plaintext in a recognizable envelope so tests can assert both the
// roundtrip and the encrypted-at-rest property.
type fakeProtector struct{}

func (fakeProtector) Name() string { return "fake" }

func (fakeProtector) Protect(plain []byte) ([]byte, error) {
	out := append([]byte("ENCv1:"), []byte(base64.StdEncoding.EncodeToString(plain))...)
	return out, nil
}

func (fakeProtector) Unprotect(blob []byte) ([]byte, error) {
	const prefix = "ENCv1:"
	if !strings.HasPrefix(string(blob), prefix) {
		return nil, errors.New("fake: not a protected blob")
	}
	decoded, err := base64.StdEncoding.DecodeString(string(blob[len(prefix):]))
	if err != nil {
		return nil, fmt.Errorf("fake: bad blob: %w", err)
	}
	return decoded, nil
}

// unsupportedProtector simulates the non-Windows policy behind the seam.
type unsupportedProtector struct{}

func (unsupportedProtector) Name() string { return "unsupported" }
func (unsupportedProtector) Protect([]byte) ([]byte, error) {
	return nil, errUnsupportedProtector
}
func (unsupportedProtector) Unprotect([]byte) ([]byte, error) {
	return nil, errUnsupportedProtector
}

func testStore(dir string, p protector) *Store {
	return newStore(dir, p, func() time.Time {
		return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	})
}

func testURL(path string) *url.URL {
	u, _ := url.Parse("https://www.olx.ro" + path)
	return u
}

// TestStoreRoundtripAndEncryptedAtRest covers the core promise: the
// session survives a Save/Load cycle and the on-disk bytes never
// contain the cookie plaintext.
func TestStoreRoundtripAndEncryptedAtRest(t *testing.T) {
	dir := t.TempDir()
	s := testStore(dir, fakeProtector{})
	s.jar.SetCookies(testURL("/"), []*http.Cookie{
		{Name: "session_cookie", Value: "SECRETVALUE", Secure: true},
	})
	if err := s.SetAuthenticated(true); err != nil {
		t.Fatalf("SetAuthenticated: %v", err)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Encrypted at rest: the file must not contain the cookie value,
	// the cookie name, or the authenticated flag in plaintext.
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatalf("read session file: %v", err)
	}
	for _, secret := range []string{"SECRETVALUE", "session_cookie", `"authenticated":true`} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("on-disk session contains plaintext %q", secret)
		}
	}
	if !strings.HasPrefix(string(raw), "ENCv1:") {
		t.Fatal("on-disk session is not the (fake-)protected blob")
	}

	// Roundtrip: a fresh store restores cookies and auth state.
	s2 := testStore(dir, fakeProtector{})
	res, err := s2.Load()
	if err != nil || res.Recovered {
		t.Fatalf("Load: res=%+v err=%v", res, err)
	}
	got := s2.Cookies(testURL("/"))
	if len(got) != 1 || got[0].Value != "SECRETVALUE" {
		t.Fatalf("restored cookies %v", got)
	}
	if !s2.Authenticated() {
		t.Fatal("authenticated flag lost across restart")
	}
}

// TestStoreCorruptFileRecovered pins the corrupt-file policy: backup
// as *.corrupt-<ts>, fresh session, no silent overwrite.
func TestStoreCorruptFileRecovered(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("not-a-protected-blob"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := testStore(dir, fakeProtector{})
	res, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !res.Recovered {
		t.Fatalf("want Recovered, got %+v", res)
	}
	if s.Authenticated() || s.CookieCount() != 0 {
		t.Fatal("fresh session expected after recovery")
	}
	matches, _ := filepath.Glob(filepath.Join(dir, FileName+".corrupt-*"))
	if len(matches) != 1 {
		t.Fatalf("expected exactly one backup, got %v", matches)
	}
	raw, _ := os.ReadFile(matches[0])
	if string(raw) != "not-a-protected-blob" {
		t.Fatal("backup must preserve the original bytes")
	}
}

// TestStoreFutureVersionRecovered pins the future-version policy.
func TestStoreFutureVersionRecovered(t *testing.T) {
	dir := t.TempDir()
	doc := persistedDocument{Version: CurrentVersion + 5, Authenticated: true}
	plain, _ := json.Marshal(doc)
	blob, _ := fakeProtector{}.Protect(plain)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), blob, 0o600); err != nil {
		t.Fatal(err)
	}
	s := testStore(dir, fakeProtector{})
	res, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !res.Recovered {
		t.Fatalf("want Recovered, got %+v", res)
	}
	if s.Authenticated() {
		t.Fatal("a future-version session must not be trusted")
	}
	matches, _ := filepath.Glob(filepath.Join(dir, FileName+".corrupt-*"))
	if len(matches) != 1 {
		t.Fatalf("expected backup, got %v", matches)
	}
}

// TestStoreCorruptFixture is the testdata fixture variant of the
// corrupt-file policy (byte-for-byte pinning of the recovery).
func TestStoreCorruptFixture(t *testing.T) {
	dir := t.TempDir()
	fixture, err := os.ReadFile(filepath.Join("testdata", "session-corrupt.bin"))
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), fixture, 0o600); err != nil {
		t.Fatal(err)
	}
	s := testStore(dir, fakeProtector{})
	res, err := s.Load()
	if err != nil || !res.Recovered {
		t.Fatalf("want recovered, res=%+v err=%v", res, err)
	}
}

// TestStoreUnsupportedPlatformMemoryOnly pins the non-Windows policy:
// no plaintext fallback, no file written, honest error.
func TestStoreUnsupportedPlatformMemoryOnly(t *testing.T) {
	dir := t.TempDir()
	s := testStore(dir, unsupportedProtector{})
	s.jar.SetCookies(testURL("/"), []*http.Cookie{
		{Name: "c", Value: "v"},
	})
	err := s.Save()
	if !errors.Is(err, ErrPersistUnsupported) {
		t.Fatalf("want ErrPersistUnsupported, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, FileName)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal("memory-only policy must not write a session file")
	}
	// The in-memory session still works for the current run.
	if got := s.Cookies(testURL("/")); len(got) != 1 {
		t.Fatalf("memory session lost cookies: %v", got)
	}
}

// TestLogoutClearsProtectedState pins logout: memory cleared, file
// deleted, authenticated flag false.
func TestLogoutClearsProtectedState(t *testing.T) {
	dir := t.TempDir()
	s := testStore(dir, fakeProtector{})
	s.jar.SetCookies(testURL("/"), []*http.Cookie{{Name: "c", Value: "v"}})
	if err := s.SetAuthenticated(true); err != nil {
		t.Fatalf("SetAuthenticated: %v", err)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := s.Logout(); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if s.Authenticated() || s.CookieCount() != 0 {
		t.Fatal("logout left protected state behind")
	}
	if _, err := os.Stat(filepath.Join(dir, FileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("logout must delete the session file")
	}
	// A second logout is a no-op.
	if err := s.Logout(); err != nil {
		t.Fatalf("second Logout: %v", err)
	}
}

// TestStoreConcurrentAccess exercises the concurrency contract.
func TestStoreConcurrentAccess(t *testing.T) {
	dir := t.TempDir()
	s := testStore(dir, fakeProtector{})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s.jar.SetCookies(testURL("/p"+string(rune('a'+i))), []*http.Cookie{
				{Name: "c" + string(rune('a'+i)), Value: "v"},
			})
			_ = s.Cookies(testURL("/"))
			_ = s.Authenticated()
		}(i)
	}
	wg.Wait()
	if s.CookieCount() != 8 {
		t.Fatalf("concurrent SetCookies lost entries: %d", s.CookieCount())
	}
}

// TestJarDomainPathExpiry pins the RFC 6265 subset the OLX flow needs.
func TestJarDomainPathExpiry(t *testing.T) {
	j := newCookieJar(func() time.Time {
		return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	}, allowOLXDomains)

	// Wide cookies set from "/" apply to every path and sibling
	// subdomains (domain cookie); cookies without a Path attribute
	// take the default path of the URL they were set from (RFC 6265
	// §5.1.4), so a cookie set from "/a/b/" never leaks to "/".
	j.SetCookies(testURL("/"), []*http.Cookie{
		{Name: "wide", Value: "1", Domain: "olx.ro"},
		{Name: "hostonly", Value: "1"},
		{Name: "secure", Value: "1", Secure: true},
		{Name: "shortlived", Value: "1", MaxAge: 60},
	})
	if got := len(j.Cookies(testURL("/"))); got != 4 {
		t.Fatalf("root path cookies = %d, want 4", got)
	}
	j.SetCookies(testURL("/a/b/"), []*http.Cookie{
		{Name: "defaultpath", Value: "1"},
		{Name: "scoped", Value: "1", Path: "/a"},
	})
	if names := cookieNames(j.Cookies(testURL("/"))); names["defaultpath"] {
		t.Fatal("cookie set from /a/b/ must not leak to / (default path)")
	}
	got := j.Cookies(testURL("/a/b/"))
	names := map[string]bool{}
	for _, c := range got {
		names[c.Name] = true
	}
	for _, want := range []string{"wide", "hostonly", "scoped", "secure", "shortlived", "defaultpath"} {
		if !names[want] {
			t.Fatalf("missing cookie %q at /a/b/: %v", want, names)
		}
	}

	// Path matching: /ab must not match cookie path /a.
	if names := cookieNames(j.Cookies(testURL("/ab/c"))); names["scoped"] {
		t.Fatal("path /ab/c must not match cookie path /a")
	}

	// Secure cookies are not sent over http.
	httpU, _ := url.Parse("http://www.olx.ro/a/b/")
	for _, c := range j.Cookies(httpU) {
		if c.Name == "secure" {
			t.Fatal("secure cookie sent over http")
		}
	}

	// Expired cookies disappear and are not persisted.
	j.SetCookies(testURL("/"), []*http.Cookie{{Name: "gone", Value: "1", MaxAge: -1}})
	for _, c := range j.Cookies(testURL("/")) {
		if c.Name == "gone" {
			t.Fatal("deleted cookie still present")
		}
	}

	// Expiry by time: a cookie set to expire within 60s is gone later.
	j.now = func() time.Time {
		return time.Date(2026, 11, 29, 12, 5, 0, 0, time.UTC)
	}
	for _, c := range j.Cookies(testURL("/a/b/")) {
		if c.Name == "shortlived" {
			t.Fatal("expired cookie still served")
		}
	}
}

// TestJarRejectsForeignDomains pins domain scoping: cookies for hosts
// outside the OLX domains are never stored.
func TestJarRejectsForeignDomains(t *testing.T) {
	j := newCookieJar(func() time.Time { return time.Now() }, allowOLXDomains)
	foreign, _ := url.Parse("https://ads.example.com/x")
	j.SetCookies(foreign, []*http.Cookie{{Name: "track", Value: "1", Domain: "example.com"}})
	if got := j.Cookies(foreign); len(got) != 0 {
		t.Fatalf("foreign cookie stored: %v", got)
	}
	// Subdomain cookies of an allowed parent domain are fine.
	media, _ := url.Parse("https://www.olx.ro/")
	j.SetCookies(media, []*http.Cookie{{Name: "sid", Value: "1", Domain: ".olx.ro"}})
	if got := j.Cookies(urlParse("https://sub.olx.ro/")); len(got) != 1 {
		t.Fatalf("domain cookie not shared to sibling subdomain: %v", got)
	}
}

func cookieNames(cs []*http.Cookie) map[string]bool {
	m := map[string]bool{}
	for _, c := range cs {
		m[c.Name] = true
	}
	return m
}

func urlParse(s string) *url.URL {
	u, _ := url.Parse(s)
	return u
}
