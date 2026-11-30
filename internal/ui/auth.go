package ui

import (
	"time"

	"olxnative/internal/olx/models"
)

// AuthWiring is the app-owned contract for login/logout. The UI never
// performs HTTP and never touches cookies; internal/app owns the
// session store and the OLX client.
//
// Honesty rules: AttemptLogin reports exactly what the ordinary web
// flow observed (including OLX's own CAPTCHA wall); it never reports
// success that was not verified, and credentials live only in the UI
// text fields and the call argument — they are never logged, stored or
// sent over the network in this stage.
type AuthWiring interface {
	// AttemptLogin starts one honest login attempt. deliver runs on
	// the UI thread.
	AttemptLogin(user, pass string, deliver func(LoginDelivery))
	// Logout clears the protected session state. deliver reports the
	// honest cleanup outcome on the UI thread.
	Logout(deliver func(LoginDelivery))
	// SessionAuthenticated reports the honest persisted-session flag:
	// true only when a verified login outcome was recorded in the
	// protected session (never a guess). It is a plain flag read, not a
	// live probe of olx.ro, so it cannot prove the session still works —
	// the UI uses it only to explain why the logout button is disabled
	// when the live LoginLoggedIn state is unknown (stage-6 decision).
	SessionAuthenticated() bool
}

// SessionImporter is optionally implemented by an AuthWiring that can
// adopt a session the user copied from their own browser.
type SessionImporter interface {
	// ImportSession takes the text of a Cookie or Set-Cookie header.
	// deliver runs on the UI thread with the verified outcome.
	ImportSession(raw string, deliver func(LoginDelivery))
	// ImportedSession reports a stored, previously imported session.
	ImportedSession() bool
}

// BrowserSignIn is optionally implemented by an AuthWiring that can
// sign the user in through a browser window.
type BrowserSignIn interface {
	// SignIn opens the window and delivers the outcome on the UI thread
	// once the user has signed in or given up.
	SignIn(deliver func(LoginDelivery))
	// SavedSignIn reports a stored sign-in that renews itself.
	SavedSignIn() bool
}

// FavoriteStates is optionally implemented by a FavoritesWiring that
// knows which ads the account has saved.
type FavoriteStates interface {
	// FavoriteState reports one ad on the UI thread; known is false
	// when the app cannot tell (signed out, list unavailable).
	FavoriteState(id string, deliver func(favorited, known bool))
}

// LoginState enumerates the honest account states the UI can render.
type LoginState int

const (
	// LoginLoggedOut: no verified session exists.
	LoginLoggedOut LoginState = iota
	// LoginPending: an attempt is running.
	LoginPending
	// LoginUnavailable: the ordinary web flow is stopped by OLX's own
	// protections (e.g. DataDome CAPTCHA) or needs a manager decision.
	LoginUnavailable
	// LoginLoggedIn: a verified session exists (not reachable in
	// stage 3; the UI must never fake it).
	LoginLoggedIn
	// LoginExpired: a session existed but OLX no longer accepts it.
	LoginExpired
	// LoginImported: browser cookies are stored but olx.ro has not
	// confirmed the account.
	LoginImported
)

// LoginDelivery is one finished (or failed) login/logout step.
type LoginDelivery struct {
	State LoginState
	// Msg is the honest, secret-free explanation for the user.
	Msg string
}

// FavoritesWiring is the app-owned contract for the remote favorites
// list and the favorite (heart) mutation of a listing.
type FavoritesWiring interface {
	// FetchFavorites loads one page of the account's favorites.
	FetchFavorites(deliver func(FavoritesDelivery))
	// ToggleFavorite saves or removes one listing, named by its numeric
	// ad id; success means olx.ro accepted it.
	ToggleFavorite(id string, favorited bool, deliver func(ToggleDelivery))
}

// FavoritesDelivery is one finished (or failed) favorites fetch.
type FavoritesDelivery struct {
	// Err carries the honest failure.
	Err error
	// Result is the parsed page; nil on error.
	Result *models.FavoritesPage
	// FetchedAt is when OLX served the page.
	FetchedAt time.Time
	// Expired is true when OLX rejected a session the app believed
	// was still valid; the UI asks for a fresh login.
	Expired bool
}

// ToggleDelivery is one finished (or failed) favorite toggle.
type ToggleDelivery struct {
	// Err carries the honest failure; on error the UI must roll back
	// the optimistic state.
	Err error
	// Favorited is the verified remote state after success.
	Favorited bool
}
