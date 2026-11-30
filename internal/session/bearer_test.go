package session

import (
	"encoding/base64"
	"testing"
	"time"
)

func fakeJWT(payload string) string {
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{"alg":"none"}`)) + "." + enc([]byte(payload)) + ".c2ln"
}

// TestHeadersCopiedFromDevTools pins the two real paste shapes: header
// names on their own lines, and the same text with the breaks lost.
func TestHeadersCopiedFromDevTools(t *testing.T) {
	token := fakeJWT(`{"exp":1795994361}`)
	for name, input := range map[string]string{
		"rows":      "authorization\nBearer " + token + "\ncookie\nuser_id=1; datadome=x",
		"flattened": "authorization Bearer " + token + " cookie user_id=1; datadome=x",
		"colons":    "Authorization: Bearer " + token + "\r\nCookie: user_id=1; datadome=x",
	} {
		b, ok := ParseBearer(input)
		if !ok || b.Token != token || !b.Expires.Equal(time.Unix(1795994361, 0)) {
			t.Errorf("%s: bearer = %v, %v", name, ok, b.Expires)
		}
		s := newStore(t.TempDir(), plainProtector{}, time.Now)
		res, err := s.Import(input)
		if err != nil || res.Imported != 1 || res.Skipped != 1 {
			t.Errorf("%s: res=%+v err=%v", name, res, err)
		}
		if got := sentTo(s, "https://www.olx.ro/"); got != "user_id=1" {
			t.Errorf("%s: sent %q", name, got)
		}
	}
	if _, ok := ParseBearer("cookie: a=1"); ok {
		t.Error("no bearer expected")
	}
}
