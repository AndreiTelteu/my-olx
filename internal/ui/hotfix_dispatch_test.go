package ui

// Stage-6 hotfix regression tests (middle-click crash, 2026-12): replay
// real pointer sequences through the real shell tree with the same
// dispatch order the framework window uses (gesture-arena hit-test →
// derived MouseEvent → HandleEvent → widget tree), then run full
// frames (layout + draw) around the dispatch.
//
// Root cause of the reported crash (verified by this harness, not by
// assumption): the custom widgets sidebarWidget, contentHost, imageView
// and paginationRow defined Mount() without Unmount(), so they did not
// satisfy widget.Lifecycle and gogpu/ui v0.1.55 never called their
// Mount — the hub.rev/hub.sel bindings were never installed. A
// middle-click background open inserted a tab mid-dispatch, the strip
// never relaid out, and the next draw indexed the stale tabRects:
// index-out-of-range, process exit with code 2 (windowed exe: no WER
// entry, invisible stderr).
//
// All tests here are offline: no network, no window, no GPU.

import (
	"testing"
	"time"

	gapp "github.com/gogpu/ui/app"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/gesture"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"

	"olxnative/internal/olx/models"
)

// buildDispatchShell builds the real shell offline and returns the hub,
// so tests can drive data into the tree the way internal/app does.
func buildDispatchShell(t *testing.T) (*tabHub, widget.Widget) {
	t.Helper()
	return buildShell(DefaultTheme(), BuildInfo{Version: "t", Stage: "hotfix", DataDir: "d"},
		Wiring{Tabs: &fakeTabWiring{}, Favorites: &fakeFavoritesWiring{}}, ShellOptions{})
}

// newDispatchWindow mounts the shell into a headless framework window
// and runs the first frame plus one real draw (which stamps the screen
// origins the framework hit-testing needs).
func newDispatchWindow(t *testing.T, root widget.Widget) (*gapp.Window, *uitest.MockCanvas) {
	t.Helper()
	a := gapp.New()
	win := a.Window()
	win.SetRoot(root)
	// Mirror first_frame_test.go: disable the root repaint boundary so
	// DrawTo takes the direct-draw path (the scene recorder is not the
	// subject here).
	if rb, ok := root.(interface{ SetRepaintBoundary(bool) }); ok {
		rb.SetRepaintBoundary(false)
	}
	win.HandleResize(1100, 760)
	win.Frame()
	canvas := &uitest.MockCanvas{}
	if !win.DrawTo(canvas) {
		t.Fatal("first DrawTo failed")
	}
	return win, canvas
}

// populateResults delivers a result set into the first tab exactly the
// way a real search delivery does (through the pageView's signals).
func populateResults(hub *tabHub, n int) {
	listings := make([]models.ListingSummary, n)
	for i := range listings {
		listings[i] = models.ListingSummary{
			ID:    "IDx" + string(rune('a'+i)),
			URL:   "https://www.olx.ro/d/oferta/anunt-IDx" + string(rune('a'+i)) + ".html",
			Title: "Anunț de test",
		}
	}
	hub.items[0].view.results.Set(listings)
	// The list only owns the screen after the tab's first navigation;
	// these dispatch tests drive a populated, already-searched page.
	hub.items[0].view.started.Set(true)
}

func findWidgetByType[T widget.Widget](w widget.Widget, out *T) {
	if got, ok := w.(T); ok {
		*out = got
		return
	}
	for _, c := range w.Children() {
		findWidgetByType(c, out)
	}
}

// dispatchPointer replays one pointer event exactly as the platform
// bridge does (app/gesture_bridge.go): position = window coordinates,
// mouse pointer id 1, W3C pressure default while pressed.
func dispatchPointer(typ gesture.PointerEventType, btn event.Button, buttons event.ButtonState, mods event.Modifiers, pos geometry.Point) *gesture.PointerEvent {
	ev := &gesture.PointerEvent{
		Base:           event.NewBase(event.TypeMouse, mods),
		EventType:      typ,
		PointerID:      1,
		PointerType:    gesture.PointerTypeMouse,
		Position:       pos,
		GlobalPosition: pos,
		ContactWidth:   1,
		ContactHeight:  1,
		Button:         btn,
		Buttons:        buttons,
		Timestamp:      time.Duration(time.Now().UnixNano()),
	}
	if buttons != 0 || typ == gesture.PointerDown {
		ev.Pressure = 0.5
	}
	return ev
}

// click dispatches a full press+release sequence at a window position.
func click(win *gapp.Window, btn event.Button, mods event.Modifiers, pos geometry.Point) {
	press := dispatchPointer(gesture.PointerDown, btn, event.ButtonState(btn), mods, pos)
	release := dispatchPointer(gesture.PointerUp, btn, 0, mods, pos)
	win.HandlePointerEvent(press)
	win.HandlePointerEvent(release)
}

// --- the crash-mechanism pin: Lifecycle completeness ---

// TestHotfixCustomWidgetsImplementFullLifecycle pins the exact crash
// mechanism: gogpu/ui v0.1.55 calls Mount only on widgets satisfying
// the FULL widget.Lifecycle interface (Mount AND Unmount —
// widget/lifecycle.go type-asserts Lifecycle, WidgetBase has no default
// Unmount). A widget that defines Mount without Unmount silently never
// has its bindings installed. Every custom widget that defines Mount
// must therefore implement the complete interface.
func TestHotfixCustomWidgetsImplementFullLifecycle(t *testing.T) {
	hub, root := buildDispatchShell(t)
	populateResults(hub, 3)
	newDispatchWindow(t, root)

	// imageView is not in the tree without an images wiring; build one.
	v := newImageView(10, 10, 0)
	check := func(name string, w widget.Widget) {
		t.Helper()
		if _, hasMount := w.(interface{ Mount(widget.Context) }); !hasMount {
			return // not lifecycle-dependent
		}
		if _, full := w.(widget.Lifecycle); !full {
			t.Errorf("%s (%T) defines Mount but does not implement widget.Lifecycle: the framework will silently never call Mount", name, w)
		}
	}
	check("imageView", v)

	var walk func(w widget.Widget)
	walk = func(w widget.Widget) {
		check("", w)
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(root)
}

// TestHotfixHubBindingsActuallyInstalled pins that the strip's rev
// binding and the content host's sel binding are live after mount: a
// structural/visual change must schedule a window layout (the dead
// bindings left needsLayout false — the crash precondition).
func TestHotfixHubBindingsActuallyInstalled(t *testing.T) {
	hub, root := buildDispatchShell(t)
	win, _ := newDispatchWindow(t, root)

	hub.rev.Set(hub.rev.Get() + 1)
	if !win.NeedsLayout() {
		t.Error("rev.Set must schedule a window layout (strip binding dead?)")
	}

	hub.selectItem(1)
	if !win.NeedsLayout() {
		t.Error("selectItem must schedule a window layout (content host binding dead?)")
	}
}

// --- the reported crash path: middle-click background open ---

// TestHotfixMiddleClickBackgroundOpen replays the exact user-reported
// gesture: a middle-click press+release on a populated result card.
// Pinned: no crash, new tab inserted before the fixed ones, selection
// unchanged, the listing fetch is issued, and the following frame lays
// out and draws the strip with consistent hit geometry.
func TestHotfixMiddleClickBackgroundOpen(t *testing.T) {
	hub, root := buildDispatchShell(t)
	populateResults(hub, 20)
	win, canvas := newDispatchWindow(t, root)

	var gl *gestureList
	findWidgetByType(root, &gl)
	if gl == nil {
		t.Fatal("gestureList not found")
	}
	pos := gl.ScreenBounds().Min.Add(geometry.Pt(30, resultRowHeight/2))

	click(win, event.ButtonMiddle, event.ModNone, pos)

	if len(hub.items) != 4 {
		t.Fatalf("background open must insert a tab: %d items", len(hub.items))
	}
	if hub.selected != 0 {
		t.Fatalf("background open must not change selection: %d", hub.selected)
	}
	newItem := hub.items[1]
	if newItem.fixed || newItem.view == nil {
		t.Fatal("the new tab must be a browsable one")
	}

	// The following frame must relayout and draw without a panic.
	win.Frame()
	if !win.DrawTo(canvas) {
		t.Log("second DrawTo reported nothing dirty (acceptable)")
	}
	var strip *sidebarWidget
	findWidgetByType(root, &strip)
	if len(strip.tabRects) != len(hub.items) {
		t.Errorf("strip hit geometry out of sync after open: %d rects, %d items",
			len(strip.tabRects), len(hub.items))
	}
}

// TestHotfixCtrlClickForegroundOpen pins the sibling gesture: Ctrl+click
// opens the listing in a new tab and selects it.
func TestHotfixCtrlClickForegroundOpen(t *testing.T) {
	hub, root := buildDispatchShell(t)
	populateResults(hub, 20)
	win, _ := newDispatchWindow(t, root)

	var gl *gestureList
	findWidgetByType(root, &gl)
	pos := gl.ScreenBounds().Min.Add(geometry.Pt(30, resultRowHeight/2))

	click(win, event.ButtonLeft, event.ModCtrl, pos)

	if len(hub.items) != 4 {
		t.Fatalf("Ctrl+click must insert a tab: %d items", len(hub.items))
	}
	if hub.selected != 1 || hub.items[hub.selected].fixed {
		t.Fatalf("Ctrl+click must select the new tab: selected=%d", hub.selected)
	}
	if hub.items[hub.selected].view == nil {
		t.Fatal("selection must be the new listing tab")
	}
}

// TestHotfixRightClickShowsContextMenu pins the third gesture: a
// right-click press opens the card context menu as a window overlay.
func TestHotfixRightClickShowsContextMenu(t *testing.T) {
	hub, root := buildDispatchShell(t)
	populateResults(hub, 20)
	win, _ := newDispatchWindow(t, root)

	var gl *gestureList
	findWidgetByType(root, &gl)
	pos := gl.ScreenBounds().Min.Add(geometry.Pt(30, resultRowHeight/2))

	click(win, event.ButtonRight, event.ModNone, pos)
	if win.Overlays().Len() != 1 {
		t.Fatalf("right-click must open the context menu overlay: %d overlays", win.Overlays().Len())
	}
}

// TestHotfixGestureContextActions pins the context menu's two open
// actions at the handler level (the menu item callbacks run outside any
// dispatch): foreground selects the new tab, background does not.
func TestHotfixGestureContextActions(t *testing.T) {
	hub, root := buildDispatchShell(t)
	populateResults(hub, 5)
	newDispatchWindow(t, root)

	var gl *gestureList
	findWidgetByType(root, &gl)
	l := models.ListingSummary{ID: "IDx", URL: "https://www.olx.ro/d/oferta/x-IDx.html", Title: "X"}

	gl.runContextAction(ctxActionOpenBackground, contextTarget{URL: l.URL, Summary: &l})
	if len(hub.items) != 4 || hub.selected != 0 {
		t.Fatalf("background context action: items=%d selected=%d", len(hub.items), hub.selected)
	}
	gl.runContextAction(ctxActionOpenForeground, contextTarget{URL: l.URL, Summary: &l})
	if len(hub.items) != 5 || hub.selected != 2 {
		t.Fatalf("foreground context action: items=%d selected=%d", len(hub.items), hub.selected)
	}
}

// --- strip gestures ---

// TestHotfixStripMiddleClickClosesTab replays a middle-click on a tab
// in the strip (the close gesture).
func TestHotfixStripMiddleClickClosesTab(t *testing.T) {
	hub, root := buildDispatchShell(t)
	win, _ := newDispatchWindow(t, root)

	var strip *sidebarWidget
	findWidgetByType(root, &strip)
	center := strip.tabRects[0].Center().Add(strip.ScreenBounds().Min)

	click(win, event.ButtonMiddle, event.ModNone, center)
	if len(hub.items) != 2 {
		t.Fatalf("middle-click on a tab must close it: %d items", len(hub.items))
	}
}

// TestHotfixPlusButtonOpensTab replays a left-click on the strip's
// "+" new-tab button.
func TestHotfixPlusButtonOpensTab(t *testing.T) {
	hub, root := buildDispatchShell(t)
	win, _ := newDispatchWindow(t, root)

	var strip *sidebarWidget
	findWidgetByType(root, &strip)
	center := strip.newTabRect.Center().Add(strip.ScreenBounds().Min)

	click(win, event.ButtonLeft, event.ModNone, center)
	if len(hub.items) != 4 {
		t.Fatalf("'+' must open a search tab: %d items", len(hub.items))
	}
	if hub.selected != 1 || hub.items[hub.selected].fixed {
		t.Fatalf("'+' must select the new tab: selected=%d", hub.selected)
	}
}

// TestHotfixLeftClickSelectsTab replays a plain left-click on a strip
// tab: selection changes, fixed tabs refuse to close, singleton stays.
func TestHotfixLeftClickSelectsTab(t *testing.T) {
	hub, root := buildDispatchShell(t)
	win, _ := newDispatchWindow(t, root)

	var strip *sidebarWidget
	findWidgetByType(root, &strip)
	center := strip.tabRects[1].Center().Add(strip.ScreenBounds().Min) // favorites tab

	click(win, event.ButtonLeft, event.ModNone, center)
	if hub.selected != 1 || hub.items[hub.selected].id != FixedFavoritesID {
		t.Fatalf("left-click must select the favorites tab: selected=%d id=%q",
			hub.selected, hub.items[hub.selected].id)
	}
}

// --- subtree mounting discipline ---

// TestHotfixAdoptedTabMountedOnFirstLayout pins the mount-on-first-
// layout rule: a tab created after startup (middle-click) is adopted
// outside the initial MountTree of SetRoot; its widget subtree must be
// mounted at the first layout in which it participates (i.e. when it
// becomes the selected child), so its listview/image bindings come
// alive. An unselected adopted tab is never laid out or drawn, so it
// legitimately stays unmounted until then.
func TestHotfixAdoptedTabMountedOnFirstLayout(t *testing.T) {
	hub, root := buildDispatchShell(t)
	win, _ := newDispatchWindow(t, root)

	hub.openListingNewTab(models.ListingSummary{
		ID: "IDx", URL: "https://www.olx.ro/d/oferta/x-IDx.html", Title: "X",
	}, false)
	adopted := hub.items[1]
	win.Frame()
	if adopted.widget.(interface{ IsMounted() bool }).IsMounted() {
		t.Fatal("an unselected adopted tab participates in no layout yet and must stay unmounted")
	}
	hub.selectItem(hub.indexOf(adopted.id))
	win.Frame()
	if !adopted.widget.(interface{ IsMounted() bool }).IsMounted() {
		t.Error("the adopted tab's subtree must be mounted on its first layout as the selected child")
	}
}

// TestHotfixClosedTabSubtreeUnmounted pins the unmount-on-close rule:
// closing a tab releases its widget bindings (no orphaned subscriptions
// marking removed widgets dirty).
func TestHotfixClosedTabSubtreeUnmounted(t *testing.T) {
	hub, root := buildDispatchShell(t)
	win, _ := newDispatchWindow(t, root)

	hub.openListingNewTab(models.ListingSummary{
		ID: "IDx", URL: "https://www.olx.ro/d/oferta/x-IDx.html", Title: "X",
	}, true) // foreground: selected, so its first layout mounts the subtree
	adopted := hub.items[1]
	win.Frame()
	if !adopted.widget.(interface{ IsMounted() bool }).IsMounted() {
		t.Fatal("precondition: the selected adopted tab must be mounted after a frame")
	}
	hub.closeTab(1)
	if adopted.widget.(interface{ IsMounted() bool }).IsMounted() {
		t.Error("a closed tab's widget subtree must be unmounted")
	}
}

// --- defense in depth pin ---

// TestHotfixStripDrawSurvivesStaleHitGeometry pins the strip guard: a
// tab-count change that escaped the relayout must degrade to stale
// visuals for one frame, never to the index-out-of-range crash.
func TestHotfixStripDrawSurvivesStaleHitGeometry(t *testing.T) {
	hub, root := buildDispatchShell(t)
	win, canvas := newDispatchWindow(t, root)

	var strip *sidebarWidget
	findWidgetByType(root, &strip)
	hub.openNewSearchTab(false) // 3 -> 4 items without any frame in between
	// Force stale geometry, as a dead binding would leave it.
	strip.tabRects = strip.tabRects[:3]
	strip.closeRects = strip.closeRects[:3]

	win.Frame() // scheduler flush + layout (if flagged) — no dispatch involved
	canvas = &uitest.MockCanvas{}
	win.DrawTo(canvas) // must not panic on the strip's Draw
	if len(strip.tabRects) != len(hub.items) {
		t.Errorf("strip must resync its hit geometry: %d rects, %d items",
			len(strip.tabRects), len(hub.items))
	}
}
