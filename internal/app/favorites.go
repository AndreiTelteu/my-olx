package app

// Saving, removing and knowing favorites for a signed-in account.

import (
	"context"
	"log/slog"
	"strconv"

	"olxnative/internal/olx/models"
	"olxnative/internal/session"
	"olxnative/internal/ui"
)

// rememberFavorites replaces the known set with a freshly fetched list
// (the list is complete: the site caps saved ads at the query's limit).
func (s *accountService) rememberFavorites(page models.FavoritesPage) {
	set := make(map[int64]bool, len(page.Listings))
	for _, l := range page.Listings {
		set[l.NumericID] = true
	}
	s.mu.Lock()
	s.favorites = set
	s.mu.Unlock()
}

// forgetFavorites drops the known set (another account may follow).
func (s *accountService) forgetFavorites() {
	s.mu.Lock()
	s.favorites = nil
	s.mu.Unlock()
}

func (s *accountService) knownFavorite(id int64) (favorited, known bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.favorites[id], s.favorites != nil
}

// signedIn reports whether the app has any way to act for the account.
// The second result says a pasted token has just expired.
func (s *accountService) signedIn() (ok, lapsed bool) {
	token, lapsed := s.accessToken()
	return token.Token != "" || s.SavedSignIn(), lapsed
}

// FavoriteState implements ui.FavoriteStates. Unknown is reported as
// unknown: the app never guesses that an ad is, or is not, saved.
func (s *accountService) FavoriteState(id string, deliver func(favorited, known bool)) {
	report := func(favorited, known bool) {
		s.runner.RunOnUI(func() { deliver(favorited, known) })
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if ok, _ := s.signedIn(); err != nil || n <= 0 || !ok {
		report(false, false)
		return
	}
	s.goWorker(func() {
		// one list fetch serves every page asking at the same time
		s.listMu.Lock()
		defer s.listMu.Unlock()
		if _, known := s.knownFavorite(n); !known {
			ctx, cancel := context.WithTimeout(s.ctx, loginAttemptTimeout)
			defer cancel()
			token, why := s.currentToken(ctx)
			if why != "" || token.Token == "" {
				report(false, false)
				return
			}
			if _, err := s.observedAds(ctx, token); err != nil {
				slog.Warn("favorite state unavailable", "err", err)
				report(false, false)
				return
			}
		}
		if s.ctx.Err() == nil {
			report(s.knownFavorite(n))
		}
	})
}

// ToggleFavorite implements ui.FavoritesWiring: success is delivered
// only after olx.ro accepted the change.
func (s *accountService) ToggleFavorite(id string, favorited bool, deliver func(ui.ToggleDelivery)) {
	done := func(err error) {
		s.runner.RunOnUI(func() { deliver(ui.ToggleDelivery{Err: err, Favorited: favorited && err == nil}) })
	}
	unavailable := func(msg string) {
		done(&ui.DeliveryError{Kind: ui.ErrKindFeatureUnavailable, Msg: msg})
	}
	loginRequired := &ui.DeliveryError{Kind: ui.ErrKindLoginRequired}

	switch ok, lapsed := s.signedIn(); {
	case !ok && lapsed:
		unavailable("Accesul la cont a expirat. " + signInAgain)
		return
	case !ok:
		done(loginRequired)
		return
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 {
		unavailable("Pagina anunțului nu conține identificatorul necesar pentru favorite.")
		return
	}
	s.goWorker(func() {
		ctx, cancel := context.WithTimeout(s.ctx, loginAttemptTimeout)
		defer cancel()
		for attempt := 0; ; attempt++ {
			token, why := s.currentToken(ctx)
			switch {
			case s.ctx.Err() != nil:
				return
			case why != "":
				unavailable(why)
				return
			case token.Token == "":
				done(loginRequired)
				return
			}
			err := s.client.SetFavorite(ctx, token.Token, n, favorited)
			if s.ctx.Err() != nil {
				return
			}
			if refused(err) {
				s.setToken(session.Bearer{})
				// a renewable session gets one new token and one retry
				if attempt == 0 && s.SavedSignIn() {
					continue
				}
				unavailable("olx.ro a refuzat accesul. " + signInAgain)
				return
			}
			if err != nil {
				slog.Warn("favorite change failed", "err", err)
				done(mapClientError(err))
				return
			}
			s.mu.Lock()
			if s.favorites != nil {
				if favorited {
					s.favorites[n] = true
				} else {
					delete(s.favorites, n)
				}
			}
			s.mu.Unlock()
			done(nil)
			return
		}
	})
}

var _ ui.FavoriteStates = (*accountService)(nil)
