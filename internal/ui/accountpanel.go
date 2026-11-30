package ui

import (
	"fmt"
	"strings"

	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
)

// accountPanel renders the honest account/login slice. Everything it
// shows comes from the AuthWiring deliveries; it cannot invent state.
//
// The panel never sees a password: signing in happens in the browser
// window (ADR-011), or with headers the user copied.
type accountPanel struct {
	auth AuthWiring

	state   state.Signal[LoginState]
	status  state.Signal[string]
	loading state.Signal[bool]
	// logoutDisabled gates the logout button honestly: the button is
	// enabled only while the panel holds a verified LoginLoggedIn
	// delivery (stage-6 decision). At startup the live state is unknown
	// — the panel has no delivery yet — so the button stays disabled;
	// when a protected session exists on disk, the status line explains
	// why (no faked enabled state).
	logoutDisabled state.Signal[bool]

	// importer adopts a browser session; nil hides that form.
	importer SessionImporter
	cookie   state.Signal[string]

	// signer signs in through a browser window; nil hides that card.
	signer BrowserSignIn
	// signedIn, when set, hears of every confirmed sign-in.
	signedIn func()
}

// useBrowserSignIn offers the browser sign-in.
func (p *accountPanel) useBrowserSignIn(b BrowserSignIn) {
	p.signer = b
	if b.SavedSignIn() {
		p.state.Set(LoginImported)
		p.status.Set("Ai o autentificare salvată, criptată pe acest calculator. Se reînnoiește când deschizi favoritele.")
	}
}

// signIn opens the browser window.
func (p *accountPanel) signIn() {
	if p.loading.Get() || p.signer == nil {
		return
	}
	p.state.Set(LoginPending)
	p.status.Set("S-a deschis o fereastră de browser. Autentifică-te acolo; se închide singură când ai terminat.")
	p.signer.SignIn(p.deliver)
}

// useImporter offers the browser-cookie sign-in.
func (p *accountPanel) useImporter(i SessionImporter) {
	p.importer = i
	if i.ImportedSession() {
		p.state.Set(LoginImported)
		p.status.Set("Există o sesiune importată din browser, salvată criptat. O poți șterge oricând.")
	}
}

// importSession hands the pasted header text to the wiring and drops it.
func (p *accountPanel) importSession(raw string) {
	if p.loading.Get() || p.importer == nil {
		return
	}
	if strings.TrimSpace(raw) == "" {
		p.status.Set("Lipește mai întâi antetele copiate din browser.")
		return
	}
	p.cookie.Set("")
	p.state.Set(LoginPending)
	p.status.Set("Se importă sesiunea și se verifică pe olx.ro…")
	p.importer.ImportSession(raw, p.deliver)
}

func newAccountPanel(a AuthWiring) *accountPanel {
	p := &accountPanel{
		auth:           a,
		state:          state.NewSignal(LoginLoggedOut),
		status:         state.NewSignal(""),
		loading:        state.NewSignal(false),
		logoutDisabled: state.NewSignal(true),
		cookie:         state.NewSignal(""),
	}
	p.state.SubscribeForever(func(s LoginState) {
		p.logoutDisabled.Set(s != LoginLoggedIn && s != LoginImported)
		p.loading.Set(s == LoginPending)
	})
	if a != nil && a.SessionAuthenticated() {
		// A protected session exists on disk, but the live
		// LoginLoggedIn state is not known without a delivery from a
		// verified check; the button stays disabled and the user gets
		// the honest explanation instead of an enabled guess.
		p.status.Set("Există o sesiune protejată salvată, dar starea ei reală nu poate fi " +
			"confirmată fără o verificare pe olx.ro. Deconectarea se activează doar când " +
			"aplicația confirmă o stare autentificată. Sesiunea poate fi ștearsă și din " +
			"directorul de date (session.bin).")
	}
	return p
}

func (p *accountPanel) build(th Theme, info BuildInfo) widget.Widget {
	head := staticWrappedText("Cont OLX", wrappedTextOpts{fontSize: 20, color: th.TextPrimary, bold: true})

	status := newWrappedText(p.status, wrappedTextOpts{fontSize: 13, color: th.TextPrimary, lineHeight: 1.5})

	logoutBtn := secondaryButton(
		button.Text("Ieși din cont"),
		button.DisabledSignal(p.logoutDisabled),
		button.SizeOpt(button.Medium),
		button.OnClick(func() { p.logout() }),
	)

	build := staticWrappedText(
		fmt.Sprintf("OLX Native v%s · etapa %s", info.Version, info.Stage),
		wrappedTextOpts{fontSize: 12, color: th.TextSecondary},
	)

	parts := []widget.Widget{head, status}
	if p.signer != nil {
		parts = append(parts, p.signInCard(th))
	}
	parts = append(parts, primitives.HBox(logoutBtn))
	if p.importer != nil {
		parts = append(parts,
			sectionHeading("Alternativă: antete copiate din browser"),
			p.cookieForm(th))
	}
	parts = append(parts, gap(8), rule(), build, gap(th.SpaceMD))
	content := primitives.VBox(parts...).Gap(th.SpaceMD)

	// The screen scrolls: two forms do not fit a short window.
	column := newMeasured(primitives.Box(newColumn(content, 440, th.SpaceMD, false)).PaddingTop(th.SpaceLG))
	scroll := state.NewSignal[float32](0)
	scroller := scrollview.New(column, scrollview.ScrollYSignal(scroll), scrollview.ScrollStep(48))
	surface := newScrollSurface(scroller, th.GlassSurface).
		withScrollThumb(scroll, func() float32 { return column.height })
	return primitives.Box(primitives.Expanded(surface))
	// No page background fill: the content host's glass panel
	// (Theme.GlassSurface) is the single translucent layer underneath.
}

// signInCard is the primary way in.
func (p *accountPanel) signInCard(th Theme) widget.Widget {
	note := staticWrappedText(
		"Se deschide Microsoft Edge pe un profil separat. Te autentifici pe pagina OLX (parola și CAPTCHA "+
			"rămân între tine și OLX; aplicația nu le vede). Apoi aplicația preia sesiunea și o salvează "+
			"criptat. „Ieși din cont” șterge tot, inclusiv profilul.",
		wrappedTextOpts{fontSize: 13, color: th.TextSecondary, lineHeight: 1.5},
	)
	signIn := primaryButton(
		button.TextSignal(buttonLabelSignal(p.state, "Aștept autentificarea…", "Conectează-te la OLX")),
		button.DisabledSignal(p.loading),
		button.SizeOpt(button.Large),
		button.OnClick(func() { p.signIn() }),
	)
	return primitives.Box(
		primitives.VBox(note, primitives.HBox(primitives.Expanded(signIn))).Gap(th.SpaceMD),
	).
		Padding(th.SpaceLG).
		Background(th.Card).
		Rounded(th.RadiusCard).
		BorderStyle(1, th.Border)
}

// cookieForm is the sign-in with a session copied from the browser.
func (p *accountPanel) cookieForm(th Theme) widget.Widget {
	note := func(text string) widget.Widget {
		return staticWrappedText(text, wrappedTextOpts{fontSize: 13, color: th.TextSecondary, lineHeight: 1.5})
	}
	field := darkField(
		textfield.Placeholder("Lipește aici antetele authorization și cookie"),
		textfield.ValueSignal(p.cookie),
		textfield.A11yLabel("Antete din browser"),
		textfield.OnSubmit(func(v string) { p.importSession(v) }),
	)
	return primitives.Box(
		primitives.VBox(
			note("1. Autentifică-te pe olx.ro în browser și deschide pagina Favorite.\n"+
				"2. Apasă F12, deschide „Network” și alege o cerere care are antetul „authorization”.\n"+
				"3. Copiază antetele „authorization” și „cookie” și lipește-le aici (sau „Importă din clipboard”)."),
			primitives.Box(field).Height(40),
			primitives.HBox(
				primitives.Expanded(secondaryButton(
					button.Text("Importă sesiunea"),
					button.DisabledSignal(p.loading),
					button.SizeOpt(button.Medium),
					button.OnClick(func() { p.importSession(p.cookie.Get()) }),
				)),
				primitives.Expanded(secondaryButton(
					button.Text("Importă din clipboard"),
					button.DisabledSignal(p.loading),
					button.SizeOpt(button.Medium),
					button.OnClick(func() { p.importSession(widget.ClipboardRead()) }),
				)),
			).Gap(th.SpaceSM),
			note("Aceste valori îți dau acces la cont: nu le trimite nimănui. Cookie-urile se salvează "+
				"criptat pe acest calculator; token-ul rămâne doar în memorie și expiră în circa 15 minute."),
		).Gap(12),
	).
		Padding(th.SpaceLG).
		Background(th.Card).
		Rounded(th.RadiusCard).
		BorderStyle(1, th.Border)
}

// buttonLabelSignal is a tiny derived signal: label depends on state.
func buttonLabelSignal(src state.Signal[LoginState], busy, idle string) state.Signal[string] {
	out := state.NewSignal(idle)
	src.SubscribeForever(func(s LoginState) {
		if s == LoginPending {
			out.Set(busy)
		} else {
			out.Set(idle)
		}
	})
	return out
}

func (p *accountPanel) deliver(d LoginDelivery) {
	p.state.Set(d.State)
	p.status.Set(d.Msg)
	if d.State == LoginLoggedIn && p.signedIn != nil {
		p.signedIn()
	}
}

// logout clears protected session state through the wiring.
func (p *accountPanel) logout() {
	p.loading.Set(true)
	p.auth.Logout(func(d LoginDelivery) { p.deliver(d) })
}
