package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"olxnative/internal/crash"
	"olxnative/internal/olx/client"
	"olxnative/internal/olx/models"
	"olxnative/internal/olx/parser"
	"olxnative/internal/session"
	"olxnative/internal/session/browser"
	"olxnative/internal/ui"
)

// accountService implements ui.AuthWiring and ui.FavoritesWiring: it
// owns the HTTP client calls and the protected session store, and
// delivers honest outcomes to the UI thread. The UI never sees HTTP
// or cookies.
//
// Honesty rules (stage 3):
//
//   - Login: the ordinary OLX web flow is probed as-is; OLX's own
//     DataDome CAPTCHA wall (verified live 2026-11-29,
//     docs/research/stage3-auth-favorites.md) stops it and is reported
//     as such. Credentials are accepted from the UI, never stored,
//     never logged and — with no feasible flow — never transmitted.
//   - Favorites: the remote list is fetched from the real page; the
//     login-required outcome is surfaced, never replaced by an empty
//     list.
//   - Heart toggle: without a verified session it reports
//     login-required; no mutation is ever faked. The remote mutation
//     endpoint could not be verified without an account, so the
//     authenticated path reports an honest feature-unavailable error
//     until the manager decision in the research doc.
type accountService struct {
	client *client.Client
	store  *session.Store
	runner *uiRunner
	// crash writes a crash report if a worker goroutine panics; nil in
	// tests (plain goroutines).
	crash *crash.Reporter

	ctx    context.Context
	cancel context.CancelFunc

	// token is the access token pasted by the user. It lives in memory
	// only and dies with the process (or its own short expiry).
	mu    sync.Mutex
	token session.Bearer
	// favorites is the account's saved ad ids; nil until a list has been
	// fetched. listMu serializes fetches made only to learn it.
	favorites map[int64]bool
	listMu    sync.Mutex

	// signIn runs the browser sign-in (nil without a data directory);
	// renewMu serializes token renewals.
	signIn     func(context.Context) (browser.Result, error)
	profileDir string
	renewMu    sync.Mutex
}

// accessToken returns the pasted token while it is still valid. The
// second result reports that a token was there and has expired.
func (s *accountService) accessToken() (session.Bearer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token.Token != "" && expired(s.token) {
		s.token = session.Bearer{}
		return session.Bearer{}, true
	}
	return s.token, false
}

func (s *accountService) setToken(b session.Bearer) {
	s.mu.Lock()
	s.token = b
	s.mu.Unlock()
}

func expired(b session.Bearer) bool { return !b.Expires.IsZero() && !time.Now().Before(b.Expires) }

// signInAgain tells the user how to get a working session.
const signInAgain = "Apasă „Conectează-te” în fila „Cont”."

// observedAds fetches the account favorites with the pasted token.
func (s *accountService) observedAds(ctx context.Context, b session.Bearer) (models.FavoritesPage, error) {
	body, err := s.client.ObservedAds(ctx, b.Token)
	if err != nil {
		return models.FavoritesPage{}, err
	}
	page, err := parser.ParseObservedAds(body)
	if err == nil {
		s.rememberFavorites(page)
	}
	return page, err
}

// refused reports that olx.ro rejected the token itself.
func refused(err error) bool {
	var unauthorized *client.Unauthorized
	return errors.As(err, &unauthorized) || errors.Is(err, parser.ErrObservedUnauthorized)
}

func newAccountService(c *client.Client, s *session.Store, runner *uiRunner) *accountService {
	ctx, cancel := context.WithCancel(context.Background())
	return &accountService{client: c, store: s, runner: runner, ctx: ctx, cancel: cancel}
}

// setCrash wires the crash reporter (nil-safe: tests use plain
// goroutines).
func (s *accountService) setCrash(r *crash.Reporter) { s.crash = r }

// goWorker starts one account worker goroutine through the crash
// reporter when one is wired.
func (s *accountService) goWorker(fn func()) {
	if s.crash != nil {
		s.crash.Go("account-worker", fn)
		return
	}
	go fn()
}

// stop cancels in-flight account work at app exit.
func (s *accountService) stop() { s.cancel() }

// SessionAuthenticated implements ui.AuthWiring: it reports the honest
// persisted-session flag from the protected session store (mutex-read,
// safe on the UI thread). It is recorded only by verified outcomes —
// never speculatively — but it is still a flag, not a live verification,
// so the UI must not enable login-only actions from it alone.
func (s *accountService) SessionAuthenticated() bool { return s.store.Authenticated() }

// loginAttemptTimeout bounds one probe.
const loginAttemptTimeout = 45 * time.Second

// AttemptLogin implements ui.AuthWiring. The credential strings stay
// in the caller's memory; they are not copied, logged or sent — the
// probe below performs only the GETs of the ordinary web flow and
// reports what OLX's own protections do with it.
func (s *accountService) AttemptLogin(user, pass string, deliver func(ui.LoginDelivery)) {
	_ = user // deliberately unused: nothing is transmitted in this stage
	_ = pass // deliberately unused: nothing is transmitted in this stage

	deliverWrapped := func(d ui.LoginDelivery) {
		s.runner.RunOnUI(func() { deliver(d) })
	}
	s.goWorker(func() {
		ctx, cancel := context.WithTimeout(s.ctx, loginAttemptTimeout)
		defer cancel()

		err := s.client.ProbeLogin(ctx)
		if ctx.Err() != nil && s.ctx.Err() != nil {
			return // app exiting: no delivery
		}

		var captcha *client.CaptchaDetected
		var antibot *client.AntiBotDetected
		var lu *client.LoginUnavailable
		var rb *client.RedirectBlocked
		switch {
		case errors.As(err, &captcha), errors.As(err, &antibot):
			// The verified outcome on today's live OLX.
			slog.Info("login probe blocked by OLX protection (honest stop)")
			deliverWrapped(ui.LoginDelivery{
				State: ui.LoginUnavailable,
				Msg: "Autentificarea directă nu este disponibilă: pagina de login " +
					"OLX (auth.olx.ro) e protejată de un CAPTCHA (DataDome) care cere " +
					"JavaScript și interacțiune umană. Aplicația nu ocolește protecția. " +
					"Încearcă din nou mai târziu.",
			})
		case errors.As(err, &lu):
			slog.Info("login probe reached the login page; credential flow not implemented")
			deliverWrapped(ui.LoginDelivery{
				State: ui.LoginUnavailable,
				Msg: "Pagina de autentificare a răspuns, dar fluxul de credențiale " +
					"nu este implementat încă (decizie manager necesară). Aplicația " +
					"nu simulează un cont conectat.",
			})
		case errors.As(err, &rb):
			deliverWrapped(ui.LoginDelivery{
				State: ui.LoginUnavailable,
				Msg: "Fluxul de autentificare a fost oprit la o redirecționare în " +
					"afara domeniilor OLX. Aplicația nu îl urmărește.",
			})
		default:
			if err != nil && ctx.Err() == nil {
				deliverWrapped(ui.LoginDelivery{
					State: ui.LoginUnavailable,
					Msg:   "Verificarea autentificării a eșuat: " + err.Error(),
				})
			}
		}
	})
}

// Logout implements ui.AuthWiring: the protected session (cookies and
// the authenticated flag) is cleared on a worker goroutine.
func (s *accountService) Logout(deliver func(ui.LoginDelivery)) {
	deliverWrapped := func(d ui.LoginDelivery) {
		s.runner.RunOnUI(func() { deliver(d) })
	}
	s.goWorker(func() {
		if err := s.forgetSignIn(); err != nil {
			slog.Warn("logout cleanup failed", "err", err)
			deliverWrapped(ui.LoginDelivery{
				State: ui.LoginLoggedOut,
				Msg:   "Contul a fost deconectat, dar curățarea fișierului de sesiune a eșuat: " + err.Error(),
			})
			return
		}
		slog.Info("session cleared (logout)")
		deliverWrapped(ui.LoginDelivery{
			State: ui.LoginLoggedOut,
			Msg:   "Sesiunea protejată a fost ștearsă. Funcțiile private sunt dezactivate.",
		})
	})
}

// ImportedSession implements ui.SessionImporter.
func (s *accountService) ImportedSession() bool { return s.store.Imported() }

// ImportSession implements ui.SessionImporter: the user's own browser
// cookies become the protected session, then one request to the
// favorites page checks what olx.ro makes of them. Only a page that
// shows account data counts as verified.
func (s *accountService) ImportSession(raw string, deliver func(ui.LoginDelivery)) {
	report := func(state ui.LoginState, msg string) {
		s.runner.RunOnUI(func() { deliver(ui.LoginDelivery{State: state, Msg: msg}) })
	}
	s.goWorker(func() {
		bearer, hasBearer := session.ParseBearer(raw)
		s.forgetFavorites()
		res, err := s.store.Import(raw)
		switch {
		case errors.Is(err, session.ErrNoCookies) && !hasBearer:
			report(ui.LoginLoggedOut, "Nu am găsit nici antet „authorization”, nici cookie olx.ro utilizabil în text.")
			return
		case err != nil && !errors.Is(err, session.ErrNoCookies) && !errors.Is(err, session.ErrPersistUnsupported):
			slog.Warn("imported session could not be saved", "err", err)
		}
		slog.Info("session imported", "cookies", res.Imported, "skipped", res.Skipped)

		saved := fmt.Sprintf("Am salvat criptat %d cookie-uri", res.Imported)
		if res.Skipped > 0 {
			saved += fmt.Sprintf(" (am lăsat deoparte %d de analiză sau anti-bot)", res.Skipped)
		}
		saved += ". "
		if res.Imported == 0 {
			saved = ""
		}

		if hasBearer {
			s.verifyToken(bearer, saved, report)
			return
		}

		ctx, cancel := context.WithTimeout(s.ctx, loginAttemptTimeout)
		defer cancel()
		url := s.client.FavoritesURL()
		resp, err := s.client.Get(ctx, url)
		if s.ctx.Err() != nil {
			return
		}
		if err == nil {
			err = client.ClassifyBody(url, resp.Body)
		}
		if err != nil {
			report(ui.LoginImported, saved+"Nu am putut verifica sesiunea: "+err.Error())
			return
		}
		page, perr := parser.ParseFavorites(resp.Body, resp.FinalURL)
		switch {
		case perr != nil:
			report(ui.LoginImported, saved+"Pentru favorite lipsește antetul „authorization”: "+
				"olx.ro nu le dă doar pe baza cookie-urilor. Copiază-l dintr-o cerere din pagina Favorite "+
				"și importă-l împreună cu cookie-urile.")
		case page.LoginRequired:
			if lerr := s.store.Logout(); lerr != nil {
				slog.Warn("rejected session cleanup failed", "err", lerr)
			}
			report(ui.LoginLoggedOut, "olx.ro nu recunoaște aceste cookie-uri (expirate sau incomplete), "+
				"așa că nu le-am păstrat. Autentifică-te din nou în browser și copiază-le iar.")
		default:
			if aerr := s.store.SetAuthenticated(true); aerr != nil {
				slog.Warn("could not persist the verified session", "err", aerr)
			}
			report(ui.LoginLoggedIn, saved+"olx.ro a confirmat contul.")
		}
	})
}

// verifyToken keeps the token only if olx.ro answers with the account's
// favorites (or could not be asked).
func (s *accountService) verifyToken(b session.Bearer, saved string, report func(ui.LoginState, string)) {
	state := ui.LoginLoggedOut
	if saved != "" {
		state = ui.LoginImported
	}
	if expired(b) {
		report(state, saved+"Token-ul „authorization” a expirat la "+b.Expires.Format("15:04:05")+". "+signInAgain)
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, loginAttemptTimeout)
	defer cancel()
	page, err := s.observedAds(ctx, b)
	switch {
	case s.ctx.Err() != nil:
		return
	case refused(err):
		report(state, saved+"olx.ro a refuzat token-ul „authorization”. "+signInAgain)
	case err != nil:
		slog.Warn("favorites check failed", "err", err)
		s.setToken(b)
		report(ui.LoginImported, saved+"Nu am putut citi favoritele: "+err.Error())
	default:
		s.setToken(b)
		msg := saved + fmt.Sprintf("Cont confirmat: %d anunțuri favorite. Deschide fila „Favorite”.", len(page.Listings))
		if _, renewable := s.store.Renewal(); !renewable && !b.Expires.IsZero() {
			msg += " Accesul expiră la " + b.Expires.Format("15:04") + "."
		}
		report(ui.LoginLoggedIn, msg)
	}
}

// FetchFavorites implements ui.FavoritesWiring: one honest fetch of
// the account favorites page. The list is remote account data; the
// login-required outcome is delivered as such, and a rejected session
// is marked expired (honest expiry handling).
func (s *accountService) FetchFavorites(deliver func(ui.FavoritesDelivery)) {
	deliverWrapped := func(d ui.FavoritesDelivery) {
		s.runner.RunOnUI(func() { deliver(d) })
	}
	s.goWorker(func() {
		ctx, cancel := context.WithCancel(s.ctx)
		defer cancel()

		unavailable := func(msg string) {
			deliverWrapped(ui.FavoritesDelivery{Err: &ui.DeliveryError{Kind: ui.ErrKindFeatureUnavailable, Msg: msg}})
		}
		token, why := s.currentToken(ctx)
		switch {
		case s.ctx.Err() != nil:
			return
		case why != "":
			unavailable(why)
			return
		case token.Token != "":
			page, err := s.observedAds(ctx, token)
			switch {
			case s.ctx.Err() != nil:
			case refused(err):
				s.setToken(session.Bearer{})
				unavailable("olx.ro a refuzat accesul. " + signInAgain)
			case err != nil:
				deliverWrapped(ui.FavoritesDelivery{Err: mapClientError(err)})
			default:
				deliverWrapped(ui.FavoritesDelivery{Result: &page, FetchedAt: time.Now()})
			}
			return
		case s.store.Imported():
			unavailable("Pentru favorite e nevoie de autentificare. " + signInAgain)
			return
		}

		url := s.client.FavoritesURL()
		resp, err := s.client.Get(ctx, url)
		if err != nil {
			if ctx.Err() != nil && s.ctx.Err() != nil {
				return
			}
			deliverWrapped(ui.FavoritesDelivery{Err: mapClientError(err)})
			return
		}
		if berr := client.ClassifyBody(url, resp.Body); berr != nil {
			slog.Warn("olx.ro block page served with 200 on favorites", "url", url, "err", berr)
			deliverWrapped(ui.FavoritesDelivery{Err: mapClientError(berr)})
			return
		}

		page, perr := parser.ParseFavorites(resp.Body, resp.FinalURL)
		if perr != nil {
			deliverWrapped(ui.FavoritesDelivery{Err: &ui.DeliveryError{
				Kind: ui.ErrKindOther,
				Msg:  "Pagina de favorite are un format pe care aplicația nu îl recunoaște: " + perr.Error(),
			}})
			return
		}

		if page.LoginRequired && s.store.Authenticated() {
			// OLX no longer accepts the session we had: honest expiry.
			if aerr := s.store.SetAuthenticated(false); aerr != nil {
				slog.Warn("could not persist session expiry", "err", aerr)
			}
			deliverWrapped(ui.FavoritesDelivery{
				Err:     &ui.DeliveryError{Kind: ui.ErrKindLoginRequired},
				Expired: true,
			})
			return
		}

		deliverWrapped(ui.FavoritesDelivery{
			Result:    &page,
			FetchedAt: time.Now(),
		})
	})
}
