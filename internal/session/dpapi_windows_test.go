//go:build windows

// Real-DPAPI integration test (Windows only, no network, no
// credentials): the actual CryptProtectData/CryptUnprotectData
// roundtrip and the encrypted-at-rest property against the real OS.

package session

import (
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRealDPAPIRoundtripEncryptedAtRest(t *testing.T) {
	p := platformProtector()
	if p.Name() != "DPAPI" {
		t.Fatalf("platform protector = %q", p.Name())
	}
	blob, err := p.Protect([]byte(`{"plain":"marker-value-not-a-secret"}`))
	if err != nil {
		t.Fatalf("Protect: %v", err)
	}
	// The ciphertext must differ from the plaintext and from its
	// trivial encodings (base64) — it is opaque DPAPI material.
	if strings.Contains(string(blob), "marker-value") {
		t.Fatal("DPAPI blob contains plaintext")
	}
	if strings.Contains(string(blob), base64.StdEncoding.EncodeToString([]byte("marker-value"))) {
		t.Fatal("DPAPI blob contains trivially-encoded plaintext")
	}

	plain, err := p.Unprotect(blob)
	if err != nil {
		t.Fatalf("Unprotect: %v", err)
	}
	if string(plain) != `{"plain":"marker-value-not-a-secret"}` {
		t.Fatalf("roundtrip mismatch: %q", plain)
	}

	// Tampering breaks the integrity check honestly.
	if _, err := p.Unprotect(append([]byte(nil), blob[:len(blob)-4]...)); err == nil {
		t.Fatal("tampered blob unprotected successfully")
	}
}

// TestRealDPAPIStoreEndToEnd drives the real Store with the real
// protector: save → load restores the cookie; the file on disk never
// contains the cookie value.
func TestRealDPAPIStoreEndToEnd(t *testing.T) {
	dir := t.TempDir()
	s := newStore(dir, platformProtector(), time.Now)
	s.jar.SetCookies(testURL("/"), []*http.Cookie{{Name: "sid", Value: "realsid-123", Secure: true}})
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if strings.Contains(string(raw), "realsid-123") {
		t.Fatal("session file contains plaintext cookie value")
	}
	s2 := newStore(dir, platformProtector(), time.Now)
	if res, err := s2.Load(); err != nil || res.Recovered {
		t.Fatalf("Load: res=%+v err=%v", res, err)
	}
	if got := s2.Cookies(testURL("/")); len(got) != 1 || got[0].Value != "realsid-123" {
		t.Fatalf("restored %v", got)
	}
}
