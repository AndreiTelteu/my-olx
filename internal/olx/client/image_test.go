package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestImageClientAllowlist(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/webp")
		_, _ = w.Write([]byte("fakeimage"))
	}))
	defer srv.Close()

	host := strings.TrimPrefix(srv.URL, "https://")
	c := NewImageClient(ImageOptions{
		AllowedHosts: []string{host},
		// the test TLS server needs its own transport
	})
	c.http = srv.Client()
	c.http.Timeout = 5 * time.Second

	resp, err := c.GetImage(context.Background(), srv.URL+"/thumb.webp")
	if err != nil {
		t.Fatalf("allowlisted host: %v", err)
	}
	if string(resp.Body) != "fakeimage" || resp.ContentType != "image/webp" {
		t.Errorf("response = %q %q", resp.Body, resp.ContentType)
	}

	// a foreign host is refused before any connection
	foreign := "https://ads.example.com/banner.png"
	if _, err := c.GetImage(context.Background(), foreign); err == nil {
		t.Fatal("foreign image host must be refused")
	} else {
		var hb *ImageHostBlocked
		if !errors.As(err, &hb) {
			t.Fatalf("expected ImageHostBlocked, got %T", err)
		}
	}

	// http (non-https) is refused even on an allowed host
	if _, err := c.GetImage(context.Background(), "http://"+host+"/thumb.webp"); err == nil {
		t.Fatal("http image URLs must be refused")
	}
}

func TestImageClientHonestHeaders(t *testing.T) {
	var gotUA, gotReferer, gotAccept string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotReferer = r.Header.Get("Referer")
		gotAccept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("jpegbytes"))
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "https://")
	c := NewImageClient(ImageOptions{AllowedHosts: []string{host}})
	c.http = srv.Client()

	if _, err := c.GetImage(context.Background(), srv.URL+"/a.jpg"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotUA, "OLXNative/") {
		t.Errorf("User-Agent %q does not identify the app honestly", gotUA)
	}
	if gotReferer != "" {
		t.Errorf("Referer %q: the verified policy sends none", gotReferer)
	}
	if !strings.Contains(gotAccept, "image/") {
		t.Errorf("Accept %q", gotAccept)
	}
}

func TestImageClientNonImageContentRefused(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html></html>"))
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "https://")
	c := NewImageClient(ImageOptions{AllowedHosts: []string{host}})
	c.http = srv.Client()
	if _, err := c.GetImage(context.Background(), srv.URL+"/x"); err == nil {
		t.Fatal("non-image content must be refused")
	}
}

func TestImageClientHTTPErrorStatus(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "https://")
	c := NewImageClient(ImageOptions{AllowedHosts: []string{host}})
	c.http = srv.Client()
	_, err := c.GetImage(context.Background(), srv.URL+"/gone.png")
	var st *ImageHTTPStatus
	if !errors.As(err, &st) || st.Status != http.StatusNotFound {
		t.Fatalf("expected ImageHTTPStatus 404, got %v", err)
	}
}

func TestImageClientBodyCap(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(make([]byte, 3000))
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "https://")
	c := NewImageClient(ImageOptions{AllowedHosts: []string{host}, MaxBodySize: 1024})
	c.http = srv.Client()
	if _, err := c.GetImage(context.Background(), srv.URL+"/big.png"); err == nil {
		t.Fatal("oversized image must be refused")
	} else {
		var bt *BodyTooLarge
		if !errors.As(err, &bt) {
			t.Fatalf("expected BodyTooLarge, got %T %v", err, err)
		}
	}
}

func TestImageClientPacesSeparately(t *testing.T) {
	var count atomic.Int64
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("x"))
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "https://")
	c := NewImageClient(ImageOptions{AllowedHosts: []string{host}, RequestGap: 20 * time.Millisecond})
	c.http = srv.Client()
	start := time.Now()
	for i := 0; i < 3; i++ {
		if _, err := c.GetImage(context.Background(), srv.URL+"/x.png"); err != nil {
			t.Fatal(err)
		}
	}
	elapsed := time.Since(start)
	if count.Load() != 3 {
		t.Fatalf("requests = %d", count.Load())
	}
	// two enforced gaps of at least 20ms each
	if elapsed < 35*time.Millisecond {
		t.Errorf("image limiter did not pace: %s for 3 requests", elapsed)
	}
}

func TestImageDiskKeyStable(t *testing.T) {
	a := ImageDiskKey("https://x/y")
	b := ImageDiskKey("https://x/y")
	if a != b || len(a) != 64 {
		t.Fatalf("disk key = %q/%q", a, b)
	}
	if ImageDiskKey("https://x/z") == a {
		t.Error("different URLs must map to different keys")
	}
}
