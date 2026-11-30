// Package ui contains the application's own UI layer: design tokens and
// the native widget tree built on gogpu/ui.
//
// Visual design (DESIGN.md "The Night Standard"): the category-standard
// dark business app executed impeccably — layered near-black surfaces,
// 1px hairline ruling, tabular numerals, one restrained accent
// (#2563EB), native controls in full states, no ornament. Craft bar:
// Linear / Raycast / Notion dark. Interactive widgets take their colors
// from Theme, never inline; the stock gogpu widgets are painted by this
// package's own dark painters (painters.go).
package ui

import "github.com/gogpu/ui/widget"

// Theme holds the design tokens for the whole application.
//
// The palette is dark-only by design brief: there is deliberately no
// light variant to keep the system honest and tuned in one place.
//
// Glass layering: the OS window is created per-pixel transparent
// (gogpu WithTransparent); nothing paints an opaque window background.
// The rail (tab sidebar) is translucent glass, the central panel is
// glass at a much higher alpha — both let the desktop show through at
// their documented alphas. Because the backdrop is the user's desktop,
// translucent fills use low-alpha light overlays for hover states so
// they stay readable over any backdrop.
type Theme struct {
	// Surfaces (layered near-black, root darkest)
	Root    widget.Color // fallback scrim for chrome the framework mounts
	Surface widget.Color // opaque panels inside pages (dialogs, rails)
	Card    widget.Color // cards, result rows, form panels
	Raised  widget.Color // interactive hover fills (opaque surfaces)
	Overlay widget.Color // context menus
	FieldBg widget.Color // text field background
	// Glass surfaces (translucent over the desktop)
	GlassRail    widget.Color // tab sidebar fill (translucent glass)
	GlassSurface widget.Color // central panel fill (near-opaque glass)
	GlassHover   widget.Color // hover fill on glass (light, low alpha)
	// Hairlines
	Border       widget.Color // 1px separators
	BorderStrong widget.Color // borders on focusable controls, chips
	// Text
	TextPrimary   widget.Color // titles, prices, primary copy
	TextSecondary widget.Color // location, meta, labels
	TextMuted     widget.Color // placeholders, decorative captions
	// Accent (used sparingly: primary action, focus, active tab)
	Accent      widget.Color
	AccentHover widget.Color
	AccentSoft  widget.Color // accent at low alpha for selection fills
	OnAccent    widget.Color // text on Accent fills
	// Status
	Success widget.Color
	Warning widget.Color
	Danger  widget.Color
	// Menus & elevation
	MenuShadow widget.Color
	// Shape & spacing (DIP)
	RadiusControl float32 // buttons, inputs, tabs, chips
	RadiusCard    float32 // cards, panels
	RadiusThumb   float32 // thumbnails
	RadiusGallery float32 // gallery rows
	RadiusMenu    float32 // popup menus
	SpaceXS       float32
	SpaceSM       float32
	SpaceMD       float32
	SpaceLG       float32
	SpaceXL       float32
	// Heights
	RailWidth float32 // tab sidebar width
	TabHeight float32 // one tab row
	ControlH  float32 // standard control height (Small)
	// Focus
	FocusRing widget.Color // focus ring color (accent, reduced alpha)
}

// DefaultTheme builds the committed dark-only palette (The Night
// Standard — the category-standard dark business app at full craft
// fidelity; no light variant exists). Every value is documented in
// DESIGN.md; change both together.
func DefaultTheme() Theme {
	return Theme{
		Root:         widget.Hex(0x0A0C0E),
		Surface:      widget.Hex(0x101418),
		Card:         widget.Hex(0x141A20),
		Raised:       widget.Hex(0x1A212A),
		Overlay:      widget.Hex(0x161B22),
		FieldBg:      widget.Hex(0x0C1014),
		Border:       widget.Hex(0x222B33),
		BorderStrong: widget.Hex(0x2E3842),

		TextPrimary:   widget.Hex(0xE8EDF2),
		TextSecondary: widget.Hex(0x9AA8B4),
		TextMuted:     widget.Hex(0x74808C),

		// Accent #2563EB keeps OnAccent text above the 4.5:1 floor
		// (≈5.2:1 with white); the hover step stays ≥4.6:1.
		Accent:      widget.Hex(0x2563EB),
		AccentHover: widget.Hex(0x3D6FE0),
		AccentSoft:  widget.Hex(0x2563EB).WithAlpha(0.16),
		OnAccent:    widget.Hex(0xFFFFFF),

		Success: widget.Hex(0x3FB950),
		Warning: widget.Hex(0xD29922),
		Danger:  widget.Hex(0xF85149),

		// Glass layering over the desktop: the rail stays clearly
		// translucent (see through), the panel is near-opaque so page
		// content keeps full text contrast (DESIGN.md "Glass").
		GlassRail:    widget.HexA(0x0B0F14B8), // alpha ≈0.72
		GlassSurface: widget.HexA(0x101418F0), // alpha ≈0.94
		GlassHover:   widget.HexA(0xE8EDF214), // alpha ≈0.08

		MenuShadow: widget.Hex(0x000000).WithAlpha(0.45),

		RadiusControl: 6,
		RadiusCard:    12,
		RadiusThumb:   6,
		RadiusGallery: 8,
		RadiusMenu:    8,

		SpaceXS: 4,
		SpaceSM: 8,
		SpaceMD: 16,
		SpaceLG: 24,
		SpaceXL: 32,

		RailWidth: 232,
		TabHeight: 36,
		ControlH:  36,
		FocusRing: widget.Hex(0x2563EB).WithAlpha(0.55),
	}
}
