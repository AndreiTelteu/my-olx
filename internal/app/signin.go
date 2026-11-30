package app

// Browser sign-in and token renewal (ADR-011).

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"olxnative/internal/session"
	"olxnative/internal/session/browser"
	"olxnative/internal/ui"
)

// browserProfileDir is the dedicated browser profile in the data dir.
const browserProfileDir = "browser-profile"

// signInTimeout bounds how long the sign-in window is waited for.
const signInTimeout = 10 * time.Minute

// renewMargin renews a token shortly before it expires.
const renewMargin = 30 * time.Second

// useBrowser wires the real browser sign-in under dataDir.
func (s *accountService) useBrowser(dataDir string) {
	s.profileDir = filepath.Join(dataDir, browserProfileDir)
	s.signIn = func(ctx context.Context) (browser.Result, error) {
		return browser.SignIn(ctx, browser.Options{ProfileDir: s.profileDir})
	}
}

// SavedSignIn implements ui.BrowserSignIn.
func (s *accountService) SavedSignIn() bool {
	_, ok := s.store.Renewal()
	return ok
}

// SignIn implements ui.BrowserSignIn: the window opens, the user signs
// in there, and the resulting session is checked against the favorites.
func (s *accountService) SignIn(deliver func(ui.LoginDelivery)) {
	report := func(state ui.LoginState, msg string) {
		s.runner.RunOnUI(func() { deliver(ui.LoginDelivery{State: state, Msg: msg}) })
	}
	if s.signIn == nil {
		report(ui.LoginUnavailable, "Autentificarea prin browser nu este disponibilă în acest build.")
		return
	}
	s.goWorker(func() {
		ctx, cancel := context.WithTimeout(s.ctx, signInTimeout)
		defer cancel()
		res, err := s.signIn(ctx)
		if s.ctx.Err() != nil {
			return
		}
		switch {
		case errors.Is(err, browser.ErrNoBrowser):
			report(ui.LoginLoggedOut, "Nu am găsit Microsoft Edge sau Google Chrome pe acest calculator.")
			return
		case errors.Is(err, browser.ErrClosed):
			report(ui.LoginLoggedOut, "Fereastra a fost închisă înainte de autentificare.")
			return
		case errors.Is(err, context.DeadlineExceeded):
			report(ui.LoginLoggedOut, "Autentificarea nu s-a terminat în 10 minute. Apasă din nou „Conectează-te”.")
			return
		case err != nil:
			slog.Warn("browser sign-in failed", "err", err)
			report(ui.LoginLoggedOut, "Autentificarea în browser a eșuat: "+err.Error())
			return
		}
		// A new sign-in replaces whatever was stored before.
		s.forgetFavorites()
		next := session.Renewal{RefreshToken: res.RefreshToken, ClientID: res.ClientID, TokenURL: res.TokenURL}
		saveErr := s.store.SetRenewal(next)
		if saveErr != nil && !errors.Is(saveErr, session.ErrPersistUnsupported) {
			slog.Warn("sign-in could not be saved", "err", saveErr)
		}
		slog.Info("browser sign-in finished", "renewable", res.RefreshToken != "")
		saved := "Autentificare reușită. "
		switch {
		case res.RefreshToken == "":
			saved += "Nu am putut prelua cheia de reînnoire, deci va trebui să te conectezi din nou după expirare. "
		case saveErr != nil:
			saved += "Sesiunea nu a putut fi salvată pe disc; rămâne până închizi aplicația. "
		default:
			saved += "Rămâi conectat și după repornire. "
		}
		s.verifyToken(res.Access, saved, report)
	})
}

// currentToken returns a usable access token: the one in memory, or a
// renewed one. The message explains why there is none; both empty means
// the app has no way to get one.
func (s *accountService) currentToken(ctx context.Context) (session.Bearer, string) {
	s.renewMu.Lock()
	defer s.renewMu.Unlock()

	token, lapsed := s.accessToken()
	renewal, renewable := s.store.Renewal()
	fresh := token.Token != "" && (token.Expires.IsZero() || time.Until(token.Expires) > renewMargin)
	if fresh || (token.Token != "" && !renewable) {
		return token, ""
	}
	if !renewable {
		if lapsed {
			return session.Bearer{}, "Accesul la favorite a expirat. " + signInAgain
		}
		return session.Bearer{}, ""
	}

	renewed, err := s.client.Renew(ctx, renewal.TokenURL, renewal.ClientID, renewal.RefreshToken)
	switch {
	case refused(err):
		s.setToken(session.Bearer{})
		if serr := s.store.SetRenewal(session.Renewal{}); serr != nil && !errors.Is(serr, session.ErrPersistUnsupported) {
			slog.Warn("ended session could not be removed", "err", serr)
		}
		return session.Bearer{}, "Sesiunea OLX s-a încheiat. " + signInAgain
	case err != nil:
		// transient or blocked: keep the session, say what happened
		slog.Warn("token renewal failed", "err", err)
		return session.Bearer{}, "Nu am putut reînnoi accesul: " + err.Error() + ". " + signInAgain
	}
	next, ok := session.ParseBearer("Bearer " + renewed.AccessToken)
	if !ok {
		return session.Bearer{}, "olx.ro a trimis un token pe care aplicația nu îl recunoaște. " + signInAgain
	}
	if renewed.RefreshToken != "" && renewed.RefreshToken != renewal.RefreshToken {
		renewal.RefreshToken = renewed.RefreshToken
		if serr := s.store.SetRenewal(renewal); serr != nil && !errors.Is(serr, session.ErrPersistUnsupported) {
			slog.Warn("rotated session could not be saved", "err", serr)
		}
	}
	s.setToken(next)
	return next, ""
}

// forgetSignIn drops every trace of the sign-in, the browser profile
// included.
func (s *accountService) forgetSignIn() error {
	s.setToken(session.Bearer{})
	s.forgetFavorites()
	if err := s.store.Logout(); err != nil {
		return err
	}
	if s.profileDir == "" {
		return nil
	}
	return os.RemoveAll(s.profileDir)
}

// compile-time proof of the optional UI contracts.
var (
	_ ui.BrowserSignIn   = (*accountService)(nil)
	_ ui.SessionImporter = (*accountService)(nil)
)
