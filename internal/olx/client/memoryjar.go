package client

import (
	"net/http"
	"net/http/cookiejar"
)

// newMemoryJar returns a fresh in-memory cookie jar for one-shot flows
// (the auth probe) whose cookies must never reach a persistent store.
func newMemoryJar() http.CookieJar {
	jar, _ := cookiejar.New(nil)
	return jar
}
