package ui

// Stale-tab regression: the framework builds its layer tree by walking
// Children() with no visibility check (app/layer_tree.go,
// updateLayerRecursive), and the compositor blits a texture for every
// repaint boundary in that tree. When contentHost.Children() returned
// every tab's page, each tab's listview boundary stayed a live texture
// at the same screen rect: a previously drawn page remained painted
// over the new tab ("pagina inițială rămâne peste conținut").
//
// These tests pin the contract at the mechanism, not at the pixels:
// only the selected page may appear in Children() and therefore in the
// layer tree.

import (
	"testing"

	gapp "github.com/gogpu/ui/app"
	"github.com/gogpu/ui/compositor"
	"github.com/gogpu/ui/widget"
)

func TestContentHostOnlyExposesSelectedPage(t *testing.T) {
	hub, root := buildDispatchShell(t)
	win, _ := newDispatchWindow(t, root)

	var host *contentHost
	findWidgetByType(root, &host)
	if host == nil {
		t.Fatal("contentHost not found")
	}
	if got := host.Children(); len(got) != 1 || got[0] != host.current() {
		t.Fatalf("Children() = %d entries, want exactly the selected page", len(got))
	}

	first, other := hub.items[0].widget, hub.items[1].widget
	if first == nil || other == nil {
		t.Fatal("both fixed pages must exist")
	}
	// Make each page root a repaint boundary so the layer tree records
	// it by key — the same mechanism the listview boundary uses.
	first.(interface{ SetRepaintBoundary(bool) }).SetRepaintBoundary(true)
	other.(interface{ SetRepaintBoundary(bool) }).SetRepaintBoundary(true)
	keyFirst := first.(interface{ BoundaryCacheKey() uint64 }).BoundaryCacheKey()
	keyOther := other.(interface{ BoundaryCacheKey() uint64 }).BoundaryCacheKey()
	if keyFirst == 0 || keyOther == 0 {
		t.Fatal("boundary keys must be assigned")
	}

	keys := layerBoundaryKeys(root)
	if _, ok := keys[keyFirst]; !ok {
		t.Error("selected page boundary missing from the layer tree")
	}
	if _, ok := keys[keyOther]; ok {
		t.Error("hidden tab boundary is in the layer tree: its texture would composite over the selected tab")
	}

	hub.selectItem(1)
	win.Frame()
	keys = layerBoundaryKeys(root)
	if _, ok := keys[keyOther]; !ok {
		t.Error("newly selected page boundary missing from the layer tree")
	}
	if _, ok := keys[keyFirst]; ok {
		t.Error("deselected page boundary is still in the layer tree (stale texture)")
	}
}

// layerBoundaryKeys collects every PictureLayer's boundary key from the
// layer tree the app builds for the current widget tree.
func layerBoundaryKeys(root widget.Widget) map[uint64]struct{} {
	keys := map[uint64]struct{}{}
	var walk func(l compositor.Layer)
	walk = func(l compositor.Layer) {
		if l == nil {
			return
		}
		if pic, ok := l.(*compositor.PictureLayerImpl); ok {
			keys[pic.BoundaryCacheKey()] = struct{}{}
		}
		if c, ok := l.(compositor.ContainerLayer); ok {
			for _, ch := range c.Children() {
				walk(ch)
			}
		}
	}
	walk(gapp.UpdateLayerTree(root, nil))
	return keys
}
