package appcore

// Account + favorites service ported from the legacy internal/app
// accountService. Direct delivery (blocking methods for Wails
// bindings); no UI thread, no uiRunner.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"olxnative/internal/crash"
	"olxnative/internal/olx/client"
	"olxnative/internal/olx/models"
	"olxnative/internal/olx/parser"
	"olxnative/internal/session"
	"olxnative/internal/session/browser"
)

// browserProfileDir is the dedicated browser profile in the data dir.
const browserProfileDir = "browser-profile"

// signInTimeout bounds how long the sign-in window is waited for.
const signInTimeout = 10 * time.Minute

// loginAttemptTimeout bounds one probe.
const loginAttemptTimeout = 45 * time.Second

// renewMargin renews a token shortly before it expires.
const renewMargin = 30 * time.Second

// AccountService wraps the session store + HTTP client + data dir.
type AccountService struct {
	client  *client.Client
	store   *session.Store
	crash   *crash.Reporter
	dataDir string

	ctx    context.Context
	cancel context.CancelFunc

	mu    sync.Mutex
	token session.Bearer
	// favorites is the account's saved ad ids; nil until a list has been
	// fetched.
	favorites map[int64]bool
	listMu    sync.Mutex

	signIn     func(context.Context) (browser.Result, error)
	profileDir string
	renewMu    sync.Mutex
}

// NewAccountService builds the service. Browser sign-in is wired
// against dataDir (profile lives under it).
func NewAccountService(c *client.Client, s *session.Store, dataDir string) *AccountService {
	ctx, cancel := context.WithCancel(context.Background())
	svc := &AccountService{client: c, store: s, dataDir: dataDir, ctx: ctx, cancel: cancel}
	svc.useBrowser(dataDir)
	return svc
}

// SetCrash wires the crash reporter (nil-safe).
func (s *AccountService) SetCrash(r *crash.Reporter) { s.crash = r }

// Stop cancels in-flight account work at app exit.
func (s *AccountService) Stop() { s.cancel() }

// SessionAuthenticated reports the honest persisted-session flag.
func (s *AccountService) SessionAuthenticated() bool { return s.store.Authenticated() }

// ImportedSession reports a stored, previously imported session.
func (s *AccountService) ImportedSession() bool { return s.store.Imported() }

// SavedSignIn reports a stored sign-in that renews itself.
func (s *AccountService) SavedSignIn() bool {
	_, ok := s.store.Renewal()
	return ok
}

// useBrowser wires the real browser sign-in under dataDir.
func (s *AccountService) useBrowser(dataDir string) {
	s.profileDir = filepath.Join(dataDir, browserProfileDir)
	s.signIn = func(ctx context.Context) (browser.Result, error) {
		return browser.SignIn(ctx, browser.Options{ProfileDir: s.profileDir})
	}
}

// accessToken returns the pasted token while it is still valid. The
// second result reports that a token was there and has expired.
func (s *AccountService) accessToken() (session.Bearer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token.Token != "" && expired(s.token) {
		s.token = session.Bearer{}
		return session.Bearer{}, true
	}
	return s.token, false
}

func (s *AccountService) setToken(b session.Bearer) {
	s.mu.Lock()
	s.token = b
	s.mu.Unlock()
}

func expired(b session.Bearer) bool { return !b.Expires.IsZero() && !time.Now().Before(b.Expires) }

const signInAgain = "Apasă „Conectează-te” în fila „Cont”."

// observedAds fetches the account favorites with the pasted token.
func (s *AccountService) observedAds(ctx context.Context, b session.Bearer) (models.FavoritesPage, error) {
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

func (s *AccountService) rememberFavorites(page models.FavoritesPage) {
	set := make(map[int64]bool, len(page.Listings))
	for _, l := range page.Listings {
		set[l.NumericID] = true
	}
	s.mu.Lock()
	s.favorites = set
	s.mu.Unlock()
}

func (s *AccountService) forgetFavorites() {
	s.mu.Lock()
	s.favorites = nil
	s.mu.Unlock()
}

func (s *AccountService) knownFavorite(id int64) (favorited, known bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.favorites == nil {
		return false, false
	}
	return s.favorites[id], true
}

func refused(err error) bool {
	var unauthorized *client.Unauthorized
	return errors.As(err, &unauthorized) || errors.Is(err, parser.ErrObservedUnauthorized)
}

func (s *AccountService) signedIn() (ok, lapsed bool) {
	token, lapsed := s.accessToken()
	return token.Token != "" || s.SavedSignIn(), lapsed
}

// AttemptLogin: credentials are accepted but never transmitted; the
// probe reports OLX's own protections honestly.
func (s *AccountService) AttemptLogin(user, pass string) LoginDelivery {
	_ = user
	_ = pass

	ctx, cancel := context.WithTimeout(s.ctx, loginAttemptTimeout)
	defer cancel()

	err := s.client.ProbeLogin(ctx)
	if ctx.Err() != nil && s.ctx.Err() != nil {
		return LoginDelivery{}
	}

	var captcha *client.CaptchaDetected
	var antibot *client.AntiBotDetected
	var lu *client.LoginUnavailable
	var rb *client.RedirectBlocked
	switch {
	case errors.As(err, &captcha), errors.As(err, &antibot):
		slog.Info("login probe blocked by OLX protection (honest stop)")
		return LoginDelivery{
			State: LoginUnavailable,
			Msg: "Autentificarea directă nu este disponibilă: pagina de login " +
				"OLX (auth.olx.ro) e protejată de un CAPTCHA (DataDome) care cere " +
				"JavaScript și interacțiune umană. Aplicația nu ocolește protecția. " +
				"Încearcă din nou mai târziu.",
		}
	case errors.As(err, &lu):
		slog.Info("login probe reached the login page; credential flow not implemented")
		return LoginDelivery{
			State: LoginUnavailable,
			Msg: "Pagina de autentificare a răspuns, dar fluxul de credențiale " +
				"nu este implementat încă (decizie manager necesară). Aplicația " +
				"nu simulează un cont conectat.",
		}
	case errors.As(err, &rb):
		return LoginDelivery{
			State: LoginUnavailable,
			Msg: "Fluxul de autentificare a fost oprit la o redirecționare în " +
				"afara domeniilor OLX. Aplicația nu îl urmărește.",
		}
	default:
		if err != nil && ctx.Err() == nil {
			return LoginDelivery{
				State: LoginUnavailable,
				Msg:   "Verificarea autentificării a eșuat: " + err.Error(),
			}
		}
	}
	return LoginDelivery{}
}

// Logout clears the protected session state.
func (s *AccountService) Logout() LoginDelivery {
	if err := s.forgetSignIn(); err != nil {
		slog.Warn("logout cleanup failed", "err", err)
		return LoginDelivery{
			State: LoginLoggedOut,
			Msg:   "Contul a fost deconectat, dar curățarea fișierului de sesiune a eșuat: " + err.Error(),
		}
	}
	slog.Info("session cleared (logout)")
	return LoginDelivery{
		State: LoginLoggedOut,
		Msg:   "Sesiunea protejată a fost ștearsă. Funcțiile private sunt dezactivate.",
	}
}

// ImportSession adopts a session copied from the user's browser.
func (s *AccountService) ImportSession(raw string) LoginDelivery {
	bearer, hasBearer := session.ParseBearer(raw)
	s.forgetFavorites()
	res, err := s.store.Import(raw)
	switch {
	case errors.Is(err, session.ErrNoCookies) && !hasBearer:
		return LoginDelivery{State: LoginLoggedOut, Msg: "Nu am găsit nici antet „authorization”, nici cookie olx.ro utilizabil în text."}
	case err != nil && !errors.Is(err, session.ErrNoCookies) && !errors.Is(err, session.ErrPersistUnsupported):
		slog.Warn("imported session could not be saved", "err", err)
	}

	saved := fmt.Sprintf("Am salvat criptat %d cookie-uri", res.Imported)
	if res.Skipped > 0 {
		saved += fmt.Sprintf(" (am lăsat deoparte %d de analiză sau anti-bot)", res.Skipped)
	}
	saved += ". "
	if res.Imported == 0 {
		saved = ""
	}

	if hasBearer {
		return s.verifyToken(bearer, saved)
	}

	ctx, cancel := context.WithTimeout(s.ctx, loginAttemptTimeout)
	defer cancel()
	url := s.client.FavoritesURL()
	resp, err := s.client.Get(ctx, url)
	if s.ctx.Err() != nil {
		return LoginDelivery{}
	}
	if err == nil {
		err = client.ClassifyBody(url, resp.Body)
	}
	if err != nil {
		return LoginDelivery{State: LoginImported, Msg: saved + "Nu am putut verifica sesiunea: " + err.Error()}
	}
	page, perr := parser.ParseFavorites(resp.Body, resp.FinalURL)
	switch {
	case perr != nil:
		return LoginDelivery{State: LoginImported, Msg: saved + "Pentru favorite lipsește antetul „authorization”: " +
			"olx.ro nu le dă doar pe baza cookie-urilor. Copiază-l dintr-o cerere din pagina Favorite " +
			"și importă-l împreună cu cookie-urile."}
	case page.LoginRequired:
		if lerr := s.store.Logout(); lerr != nil {
			slog.Warn("rejected session cleanup failed", "err", lerr)
		}
		return LoginDelivery{State: LoginLoggedOut, Msg: "olx.ro nu recunoaște aceste cookie-uri (expirate sau incomplete), " +
			"așa că nu le-am păstrat. Autentifică-te din nou în browser și copiază-le iar."}
	default:
		if aerr := s.store.SetAuthenticated(true); aerr != nil {
			slog.Warn("could not persist the verified session", "err", aerr)
		}
		return LoginDelivery{State: LoginLoggedIn, Msg: saved + "olx.ro a confirmat contul."}
	}
}

func (s *AccountService) verifyToken(b session.Bearer, saved string) LoginDelivery {
	state := LoginLoggedOut
	if saved != "" {
		state = LoginImported
	}
	if expired(b) {
		return LoginDelivery{State: state, Msg: saved + "Token-ul „authorization” a expirat la " + b.Expires.Format("15:04:05") + ". " + signInAgain}
	}
	ctx, cancel := context.WithTimeout(s.ctx, loginAttemptTimeout)
	defer cancel()
	page, err := s.observedAds(ctx, b)
	switch {
	case s.ctx.Err() != nil:
		return LoginDelivery{}
	case refused(err):
		return LoginDelivery{State: state, Msg: saved + "olx.ro a refuzat token-ul „authorization”. " + signInAgain}
	case err != nil:
		slog.Warn("favorites check failed", "err", err)
		s.setToken(b)
		return LoginDelivery{State: LoginImported, Msg: saved + "Nu am putut citi favoritele: " + err.Error()}
	default:
		s.setToken(b)
		msg := saved + fmt.Sprintf("Cont confirmat: %d anunțuri favorite. Deschide fila „Favorite”.", len(page.Listings))
		if _, renewable := s.store.Renewal(); !renewable && !b.Expires.IsZero() {
			msg += " Accesul expiră la " + b.Expires.Format("15:04") + "."
		}
		return LoginDelivery{State: LoginLoggedIn, Msg: msg}
	}
}

// SignIn via browser.
func (s *AccountService) SignIn() LoginDelivery {
	if s.signIn == nil {
		return LoginDelivery{State: LoginUnavailable, Msg: "Autentificarea prin browser nu este disponibilă în acest build."}
	}
	ctx, cancel := context.WithTimeout(s.ctx, signInTimeout)
	defer cancel()
	res, err := s.signIn(ctx)
	if s.ctx.Err() != nil {
		return LoginDelivery{}
	}
	switch {
	case errors.Is(err, browser.ErrNoBrowser):
		return LoginDelivery{State: LoginLoggedOut, Msg: "Nu am găsit Microsoft Edge sau Google Chrome pe acest calculator."}
	case errors.Is(err, browser.ErrClosed):
		return LoginDelivery{State: LoginLoggedOut, Msg: "Fereastra a fost închisă înainte de autentificare."}
	case errors.Is(err, context.DeadlineExceeded):
		return LoginDelivery{State: LoginLoggedOut, Msg: "Autentificarea nu s-a terminat în 10 minute. Apasă din nou „Conectează-te”."}
	case err != nil:
		slog.Warn("browser sign-in failed", "err", err)
		return LoginDelivery{State: LoginLoggedOut, Msg: "Autentificarea în browser a eșuat: " + err.Error()}
	}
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
	return s.verifyToken(res.Access, saved)
}

// FetchFavorites.
func (s *AccountService) FetchFavorites() FavoritesDelivery {
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()

	unavailable := func(msg string) FavoritesDelivery {
		return FavoritesDelivery{Err: &DeliveryError{Kind: ErrKindFeatureUnavailable, Msg: msg}}
	}
	token, why := s.currentToken(ctx)
	switch {
	case s.ctx.Err() != nil:
		return FavoritesDelivery{}
	case why != "":
		return unavailable(why)
	case token.Token != "":
		page, err := s.observedAds(ctx, token)
		switch {
		case s.ctx.Err() != nil:
			return FavoritesDelivery{}
		case refused(err):
			s.setToken(session.Bearer{})
			return unavailable("olx.ro a refuzat accesul. " + signInAgain)
		case err != nil:
			return FavoritesDelivery{Err: mapClientError(err)}
		default:
			return FavoritesDelivery{Result: &page, FetchedAt: time.Now()}
		}
	case s.store.Imported():
		return unavailable("Pentru favorite e nevoie de autentificare. " + signInAgain)
	}

	url := s.client.FavoritesURL()
	resp, err := s.client.Get(ctx, url)
	if err != nil {
		if ctx.Err() != nil && s.ctx.Err() != nil {
			return FavoritesDelivery{}
		}
		return FavoritesDelivery{Err: mapClientError(err)}
	}
	if berr := client.ClassifyBody(url, resp.Body); berr != nil {
		slog.Warn("olx.ro block page served with 200 on favorites", "url", url, "err", berr)
		return FavoritesDelivery{Err: mapClientError(berr)}
	}

	page, perr := parser.ParseFavorites(resp.Body, resp.FinalURL)
	if perr != nil {
		return FavoritesDelivery{Err: &DeliveryError{
			Kind: ErrKindOther,
			Msg:  "Pagina de favorite are un format pe care aplicația nu îl recunoaște: " + perr.Error(),
		}}
	}

	if page.LoginRequired && s.store.Authenticated() {
		if aerr := s.store.SetAuthenticated(false); aerr != nil {
			slog.Warn("could not persist session expiry", "err", aerr)
		}
		return FavoritesDelivery{
			Err:     &DeliveryError{Kind: ErrKindLoginRequired},
			Expired: true,
		}
	}

	return FavoritesDelivery{
		Result:    &page,
		FetchedAt: time.Now(),
	}
}

// ToggleFavorite.
func (s *AccountService) ToggleFavorite(id string, favorited bool) ToggleDelivery {
	done := func(err error) ToggleDelivery {
		fav := favorited && err == nil
		return ToggleDelivery{Err: err, Favorited: fav}
	}
	unavailable := func(msg string) ToggleDelivery {
		return done(&DeliveryError{Kind: ErrKindFeatureUnavailable, Msg: msg})
	}
	loginRequired := &DeliveryError{Kind: ErrKindLoginRequired}

	switch ok, lapsed := s.signedIn(); {
	case !ok && lapsed:
		return unavailable("Accesul la cont a expirat. " + signInAgain)
	case !ok:
		return done(loginRequired)
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 {
		return unavailable("Pagina anunțului nu conține identificatorul necesar pentru favorite.")
	}

	ctx, cancel := context.WithTimeout(s.ctx, loginAttemptTimeout)
	defer cancel()
	for attempt := 0; ; attempt++ {
		token, why := s.currentToken(ctx)
		switch {
		case s.ctx.Err() != nil:
			return ToggleDelivery{}
		case why != "":
			return unavailable(why)
		case token.Token == "":
			return done(loginRequired)
		}
		err := s.client.SetFavorite(ctx, token.Token, n, favorited)
		if s.ctx.Err() != nil {
			return ToggleDelivery{}
		}
		if refused(err) {
			s.setToken(session.Bearer{})
			if attempt == 0 && s.SavedSignIn() {
				continue
			}
			return unavailable("olx.ro a refuzat accesul. " + signInAgain)
		}
		if err != nil {
			slog.Warn("favorite change failed", "err", err)
			return done(mapClientError(err))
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
		return done(nil)
	}
}

// FavoriteState.
func (s *AccountService) FavoriteState(id string) (bool, bool) {
	n, err := strconv.ParseInt(id, 10, 64)
	if ok, _ := s.signedIn(); err != nil || n <= 0 || !ok {
		return false, false
	}
	s.listMu.Lock()
	defer s.listMu.Unlock()
	if _, known := s.knownFavorite(n); !known {
		ctx, cancel := context.WithTimeout(s.ctx, loginAttemptTimeout)
		defer cancel()
		token, why := s.currentToken(ctx)
		if why != "" || token.Token == "" {
			return false, false
		}
		if _, err := s.observedAds(ctx, token); err != nil {
			slog.Warn("favorite state unavailable", "err", err)
			return false, false
		}
	}
	if s.ctx.Err() != nil {
		return false, false
	}
	return s.knownFavorite(n)
}

// currentToken.
func (s *AccountService) currentToken(ctx context.Context) (session.Bearer, string) {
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

// forgetSignIn drops every trace of the sign-in.
func (s *AccountService) forgetSignIn() error {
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
