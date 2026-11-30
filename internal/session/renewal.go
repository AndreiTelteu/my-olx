package session

// The renewal token of a browser sign-in (ADR-011): the one long-lived
// credential the app stores, only inside the encrypted session file.

// Renewal is what keeps a sign-in alive across restarts.
type Renewal struct {
	RefreshToken string `json:"refresh_token"`
	ClientID     string `json:"client_id"`
	TokenURL     string `json:"token_url,omitempty"`
}

// SetRenewal replaces the stored renewal and persists the session; a
// zero value forgets it.
func (s *Store) SetRenewal(r Renewal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.RefreshToken == "" {
		s.renewal = nil
	} else {
		s.renewal = &r
	}
	return s.persistDocument()
}

// Renewal returns the stored renewal, if any.
func (s *Store) Renewal() (Renewal, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.renewal == nil {
		return Renewal{}, false
	}
	return *s.renewal, true
}
