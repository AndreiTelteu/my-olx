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

// The favorites history cycle: while the app is open, the favorited
// ads are re-fetched (one initial pass shortly after start, then this
// interval) and every observed change is recorded as a snapshot.
const (
	historyFirstDelay      = 20 * time.Second
	historyRefreshInterval = 30 * time.Minute
	// Gap between two ads' fetches inside one cycle: sequential and
	// polite, never a burst.
	historyFetchGap = 3 * time.Second
)

// renewMargin renews a token shortly before it expires.
const renewMargin = 30 * time.Second

// AccountService wraps the session store + HTTP client + data dir.
type AccountService struct {
	client  *client.Client
	store   *session.Store
	crash   *crash.Reporter
	dataDir string
	// locals is the app-local favorites store (works without a session).
	locals *LocalFavorites
	// history is the per-ad snapshot store behind the favorites price
	// chart.
	history *ListingHistory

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
// against dataDir (profile lives under it); locals must be non-nil —
// favorites must work without an account.
func NewAccountService(c *client.Client, s *session.Store, locals *LocalFavorites, dataDir string) *AccountService {
	if locals == nil {
		locals = NewLocalFavorites(dataDir)
	}
	ctx, cancel := context.WithCancel(context.Background())
	svc := &AccountService{client: c, store: s, locals: locals, history: NewListingHistory(dataDir),
		dataDir: dataDir, ctx: ctx, cancel: cancel}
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

// FetchFavorites returns the merged favorites list: the account's saved
// ads first (when a session exists and olx.ro answers), then the
// app-local ones. Local favorites are never an error — they are the
// honest way to keep favorites without a working OLX session.
func (s *AccountService) FetchFavorites() FavoritesDelivery {
	del := FavoritesDelivery{Rows: []FavoriteRow{}}

	// Signed in → ask the account first; without a session there is
	// nothing to ask (the local list below is the whole answer).
	if ok, _ := s.signedIn(); ok {
		ctx, cancel := context.WithCancel(s.ctx)
		defer cancel()
		token, why := s.currentToken(ctx)
		if s.ctx.Err() != nil {
			return FavoritesDelivery{}
		}
		if why != "" || token.Token == "" {
			msg := why
			if msg == "" {
				msg = "Pentru favorite e nevoie de autentificare. " + signInAgain
			}
			del.AccountErr = &DeliveryError{Kind: ErrKindFeatureUnavailable, Msg: msg}
		} else {
			page, err := s.observedAds(ctx, token)
			switch {
			case s.ctx.Err() != nil:
				return FavoritesDelivery{}
			case refused(err):
				s.setToken(session.Bearer{})
				del.AccountErr = &DeliveryError{Kind: ErrKindFeatureUnavailable,
					Msg: "olx.ro a refuzat accesul. " + signInAgain}
			case err != nil:
				del.AccountErr = asDeliveryError(mapClientError(err))
			default:
				del.FetchedAt = time.Now()
				for _, l := range page.Listings {
					del.Rows = append(del.Rows, FavoriteRow{Listing: l, Source: FavSourceAccount})
				}
			}
		}
	}

	for _, e := range s.locals.List() {
		del.Rows = append(del.Rows, FavoriteRow{Listing: e.Listing, Source: FavSourceLocal, AddedAt: e.AddedAt})
	}
	for i := range del.Rows {
		del.Rows[i].PriceHistory = s.history.Points(del.Rows[i].Listing.ID, del.Rows[i].Listing.NumericID)
	}
	return del
}

// StartHistoryLoop runs the periodic favorites snapshot cycle while
// the app is open: one initial pass shortly after start, then a fixed
// interval. Every pass re-fetches the favorited ads' detail pages and
// records a snapshot whenever anything observed changed (price, title,
// description, specifications, location, seller...).
func (s *AccountService) StartHistoryLoop() {
	go func() {
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(historyFirstDelay):
		}
		s.refreshHistoryOnce()
		ticker := time.NewTicker(historyRefreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-ticker.C:
				s.refreshHistoryOnce()
			}
		}
	}()
}

// refreshHistoryOnce runs one snapshot cycle: collect the favorited
// ads (local + account), re-fetch each detail page fresh, record the
// changed data and refresh the local summaries. OLX's protections stop
// the cycle honestly — the next interval retries, never a hammer.
func (s *AccountService) refreshHistoryOnce() {
	if s.ctx.Err() != nil {
		return
	}
	for _, l := range s.historyCandidates() {
		if s.ctx.Err() != nil {
			return
		}
		if l.URL == "" {
			continue
		}
		dt, cont := s.fetchDetailForHistory(l.URL)
		if !cont {
			return // protection wall: stop now, the next interval retries
		}
		if dt == nil {
			continue
		}
		if _, err := s.history.Record(*dt); err != nil {
			slog.Warn("history snapshot failed", "id", l.ID, "err", err)
		}
		if s.locals.Has(dt.ID, dt.NumericID) {
			if err := s.locals.Add(dt.ListingSummary); err != nil {
				slog.Warn("local favorite refresh failed", "id", dt.ID, "err", err)
			}
		}
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(historyFetchGap):
		}
	}
}

// historyCandidates lists the ads whose history the app tracks: the
// locally saved ones always, plus the account's when a session
// answers (the account fetch doubles as the fresh source of the
// account rows' summaries). Duplicates (the same ad local and on the
// account) are fetched once.
func (s *AccountService) historyCandidates() []models.ListingSummary {
	var out []models.ListingSummary
	seen := map[string]bool{}
	add := func(l models.ListingSummary) {
		key := historyKey(l.ID, l.NumericID)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, l)
	}
	if ok, _ := s.signedIn(); ok {
		ctx, cancel := context.WithTimeout(s.ctx, loginAttemptTimeout)
		defer cancel()
		token, why := s.currentToken(ctx)
		if s.ctx.Err() != nil {
			return nil
		}
		if why == "" && token.Token != "" {
			page, err := s.observedAds(ctx, token)
			if err != nil {
				slog.Warn("history cycle: account favorites unavailable", "err", err)
			} else {
				for _, l := range page.Listings {
					add(l)
				}
			}
		}
	}
	for _, e := range s.locals.List() {
		add(e.Listing)
	}
	return out
}

// fetchDetailForHistory fetches one ad's detail page fresh — the page
// cache never answers for history, the point is what changed now. The
// second result is false when OLX's protections refused: the cycle
// must stop instead of hammering the wall.
func (s *AccountService) fetchDetailForHistory(url string) (*models.ListingDetail, bool) {
	ctx, cancel := context.WithTimeout(s.ctx, loginAttemptTimeout)
	defer cancel()
	resp, err := s.client.Get(ctx, url)
	if s.ctx.Err() != nil {
		return nil, false
	}
	if err != nil {
		slog.Warn("history cycle: fetch failed", "err", err)
		return nil, true
	}
	if berr := client.ClassifyBody(url, resp.Body); berr != nil {
		slog.Warn("history cycle stopped: olx.ro protection page", "err", berr)
		return nil, false
	}
	d, perr := parser.ParseDetail(resp.Body, resp.FinalURL)
	if perr != nil {
		slog.Warn("history cycle: detail parse failed", "err", perr)
		return nil, true
	}
	return &d, true
}

// SnapshotDetail records a snapshot for a detail page the user just
// opened, when the ad is one of the favorites. Non-blocking: the
// delivery path runs under the hub lock, so the record (file IO)
// goes to its own goroutine.
func (s *AccountService) SnapshotDetail(d models.ListingDetail) {
	if !s.tracksListing(d.ID, d.NumericID) {
		return
	}
	go func() {
		if _, err := s.history.Record(d); err != nil {
			slog.Warn("detail view snapshot failed", "id", d.ID, "err", err)
		}
	}()
}

// PriceHistory returns the recorded price history of the ad, oldest
// first (nil when nothing was recorded yet), for the detail page
// chart. id accepts either identifier form: the store is keyed by the
// short code, so a numeric-only id is resolved through the local
// favorites' summaries.
func (s *AccountService) PriceHistory(id string) []PricePoint {
	n, _ := strconv.ParseInt(id, 10, 64)
	if pts := s.history.Points(id, n); len(pts) > 0 {
		return pts
	}
	if n <= 0 && id == "" {
		return nil
	}
	for _, e := range s.locals.List() {
		if (id != "" && e.Listing.ID == id) || (n > 0 && e.Listing.NumericID == n) {
			if pts := s.history.Points(e.Listing.ID, 0); len(pts) > 0 {
				return pts
			}
		}
	}
	return nil
}

// tracksListing reports whether the ad is a favorite the history
// tracks: locally saved, or on the account's saved list (once the
// account list has been fetched at least once).
func (s *AccountService) tracksListing(id string, numeric int64) bool {
	if s.locals.Has(id, numeric) {
		return true
	}
	if numeric <= 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.favorites == nil {
		return false
	}
	return s.favorites[numeric]
}

// ToggleFavorite adds or removes the ad. Ownership rule, honestly
// applied: a locally saved favorite is managed by the local store (even
// with a session — it stays local until the user removes it); a new
// favorite goes to the account when a session and the numeric id exist,
// and is saved locally otherwise (the no-account path).
func (s *AccountService) ToggleFavorite(l models.ListingSummary, favorited bool) ToggleDelivery {
	done := func(err error) ToggleDelivery {
		fav := favorited && err == nil
		return ToggleDelivery{Err: err, Favorited: fav}
	}
	unavailable := func(msg string) ToggleDelivery {
		return done(&DeliveryError{Kind: ErrKindFeatureUnavailable, Msg: msg})
	}

	// Locally saved ads are owned by the local store.
	if s.locals.Has(l.ID, l.NumericID) {
		var err error
		if favorited {
			err = s.locals.Add(l) // refresh the stored summary
		} else {
			err = s.locals.Remove(l.ID, l.NumericID)
		}
		return done(err)
	}

	// Not local: the account owns favorites while a session exists.
	ok, lapsed := s.signedIn()
	if ok && l.NumericID > 0 {
		if lapsed {
			return unavailable("Accesul la cont a expirat. " + signInAgain)
		}
		ctx, cancel := context.WithTimeout(s.ctx, loginAttemptTimeout)
		defer cancel()
		return s.accountToggle(ctx, l.NumericID, favorited)
	}
	if ok && l.NumericID <= 0 && !favorited {
		// Signed in, removing a favorite the account may hold, but the
		// page did not carry the identifier the account API needs.
		return unavailable("Pagina anunțului nu conține identificatorul necesar pentru favorite.")
	}

	// Without a session (or without the account's numeric id): the
	// local store is the honest place for the favorite.
	if favorited {
		if err := s.locals.Add(l); err != nil {
			return done(err)
		}
		return done(nil)
	}
	// Unfavoriting something stored nowhere is already done.
	return done(nil)
}

// accountToggle runs the account favorite change loop (bearer + retry
// after renewal). Called with the context of one toggle attempt.
func (s *AccountService) accountToggle(ctx context.Context, n int64, favorited bool) ToggleDelivery {
	done := func(err error) ToggleDelivery {
		fav := favorited && err == nil
		return ToggleDelivery{Err: err, Favorited: fav}
	}
	unavailable := func(msg string) ToggleDelivery {
		return done(&DeliveryError{Kind: ErrKindFeatureUnavailable, Msg: msg})
	}
	loginRequired := &DeliveryError{Kind: ErrKindLoginRequired}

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

// FavoriteState reports the merged favorite state of an ad: local
// entries are always known (that is the point of the local store); the
// account's answer is consulted only when a session exists.
func (s *AccountService) FavoriteState(id string) (bool, bool) {
	n, nerr := strconv.ParseInt(id, 10, 64)
	if s.locals.Has(id, n) {
		return true, true
	}
	if nerr != nil || n <= 0 {
		return false, false
	}
	if ok, _ := s.signedIn(); !ok {
		// Without a session the local answer is the whole truth the app
		// can give: not favorited locally, and knowable (the toggle will
		// save locally) — so the detail button stays visible.
		return false, true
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
