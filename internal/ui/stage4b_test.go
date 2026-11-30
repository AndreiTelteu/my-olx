package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gogpu/ui/event"

	"olxnative/internal/olx/models"
)

// --- keyboard shortcuts (pure classification) ---

func keyEv(t event.KeyEventType, k event.Key, mods event.Modifiers) *event.KeyEvent {
	return event.NewKeyEvent(t, k, 0, mods)
}

func TestClassifyAppShortcut(t *testing.T) {
	cases := []struct {
		name string
		ev   *event.KeyEvent
		want appShortcut
	}{
		{"ctrl+T", keyEv(event.KeyPress, event.KeyT, event.ModCtrl), shortcutNewTab},
		{"ctrl+W", keyEv(event.KeyPress, event.KeyW, event.ModCtrl), shortcutCloseTab},
		{"alt+left", keyEv(event.KeyPress, event.KeyLeft, event.ModAlt), shortcutBack},
		{"alt+right", keyEv(event.KeyPress, event.KeyRight, event.ModAlt), shortcutForward},
		{"plain T", keyEv(event.KeyPress, event.KeyT, event.ModNone), shortcutNone},
		{"ctrl+shift+T", keyEv(event.KeyPress, event.KeyT, event.ModCtrl|event.ModShift), shortcutNone},
		{"alt+ctrl+left", keyEv(event.KeyPress, event.KeyLeft, event.ModAlt|event.ModCtrl), shortcutNone},
		{"release", keyEv(event.KeyRelease, event.KeyT, event.ModCtrl), shortcutNone},
		{"repeat", keyEv(event.KeyRepeat, event.KeyT, event.ModCtrl), shortcutNone},
		// documented framework limitation: Tab is consumed by the focus
		// manager before any widget (gogpu/ui v0.1.55), so the cycle
		// shortcut stays unimplemented rather than half-implemented
		{"ctrl+tab (limitation)", keyEv(event.KeyPress, event.KeyTab, event.ModCtrl), shortcutNone},
		{"ctrl+shift+tab (limitation)", keyEv(event.KeyPress, event.KeyTab, event.ModCtrl|event.ModShift), shortcutNone},
	}
	for _, tc := range cases {
		if got := classifyAppShortcut(tc.ev); got != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, got, tc.want)
		}
	}
}

// --- filter logic (pure) ---

func TestUnavailableFilterNote(t *testing.T) {
	groups := []models.FilterGroup{
		{Label: "Pret", Kind: "range", Key: priceKeyFrom},
		{Label: "Brand", Kind: "select", Key: "brand"},
		{Label: "Stare", Kind: "select", Key: "state"},
	}
	note := unavailableFilterNote(groups)
	if !strings.Contains(note, "Brand") || !strings.Contains(note, "Stare") {
		t.Errorf("note must list the unavailable groups: %q", note)
	}
	if !strings.Contains(note, "preț") {
		t.Errorf("note must mention the working price filter: %q", note)
	}

	// a page with only the price range carries no note
	onlyPrice := []models.FilterGroup{{Label: "Pret", Kind: "range", Key: priceKeyFrom}}
	if got := unavailableFilterNote(onlyPrice); got != "" {
		t.Errorf("price-only page must have no note: %q", got)
	}

	// the known price keys are never listed as unavailable
	all := unavailableGroups(groups)
	for _, l := range all {
		if l == "Pret" {
			t.Error("price range must not be listed as unavailable")
		}
	}
}

func TestBuildFilterQuery(t *testing.T) {
	base, err := models.NewSearchQuery("bicicleta", "sport-hobby", 3)
	if err != nil {
		t.Fatal(err)
	}
	q := buildFilterQuery(base, "500", "2.000,50")
	if q.Page != 1 {
		t.Errorf("filter change must reset the page: %d", q.Page)
	}
	if q.Text != "bicicleta" || q.CategoryID != "sport-hobby" {
		t.Errorf("context lost: %+v", q)
	}
	if got := q.Filters[priceKeyFrom]; len(got) != 1 || got[0] != "500" {
		t.Errorf("from = %v", got)
	}
	// a value with thousands separators or commas is refused honestly
	q2 := buildFilterQuery(base, "2.000,50", "")
	if _, ok := q2.Filters[priceKeyFrom]; ok {
		t.Errorf("non-numeric price must be refused: %v", q2.Filters)
	}
	// both empty = no filters at all
	q3 := buildFilterQuery(base, "", "")
	if len(q3.Filters) != 0 {
		t.Errorf("empty range must clear filters: %v", q3.Filters)
	}
}

func TestNormalizePrice(t *testing.T) {
	yes := map[string]string{
		"500":     "500",
		" 700 ":   "700",
		"99.99":   "99.99",
		"99,5":    "99.5",
		"1.000":   "", // ambiguous thousands separator: refused
		"+150":    "", // sign refused: OLX prices are unsigned here
		"":        "",
		"5 lei":   "",
		"3..4":    "",
		".5":      "",
		"500.":    "",
		"abc":     "",
		"1000.50": "1000.50",
	}
	for in, want := range yes {
		if got := normalizePrice(in); got != want {
			t.Errorf("normalizePrice(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClearFilterQuery(t *testing.T) {
	base, _ := models.NewSearchQuery("bicicleta", "", 4)
	base.Filters[priceKeyTo] = []string{"1000"}
	q := clearFilterQuery(base)
	if len(q.Filters) != 0 || q.Page != 1 || q.Text != "bicicleta" {
		t.Errorf("clear = %+v", q)
	}
}

func TestQueryPriceValuesAndHasFilters(t *testing.T) {
	q, _ := models.NewSearchQuery("x", "", 1)
	f, to := queryPriceValues(q)
	if f != "" || to != "" {
		t.Errorf("empty query prices = %q %q", f, to)
	}
	if hasFilters(q) {
		t.Error("fresh query has no filters")
	}
	q.Filters[priceKeyFrom] = []string{"300"}
	f, _ = queryPriceValues(q)
	if f != "300" {
		t.Errorf("from = %q", f)
	}
	if !hasFilters(q) {
		t.Error("query with a filter value must report filters")
	}
}

// --- pagination (pure) ---

func TestPageWindow(t *testing.T) {
	if got := pageWindow(1, 1); got != nil {
		t.Errorf("single page window = %v", got)
	}
	got := pageWindow(1, 10)
	// cur=1: 1, the next two pages, a gap, the total
	want := []pageLink{{pageLinkNum, 1}, {pageLinkNum, 2}, {pageLinkNum, 3},
		{pageLinkGap, 0}, {pageLinkNum, 10}}
	if len(got) != len(want) {
		t.Fatalf("window = %v", got)
	}
	for i, l := range got {
		if l != want[i] {
			t.Errorf("pos %d = %+v, want %+v", i, l, want[i])
		}
	}
	// middle of a long list: 1, gap, cur-2..cur+2, gap, total
	got = pageWindow(50, 100)
	if len(got) != 9 {
		t.Fatalf("middle window = %v", got)
	}
	if got[0].Num != 1 || got[1].Kind != pageLinkGap || got[2].Num != 48 ||
		got[4].Num != 50 || got[7].Kind != pageLinkGap || got[8].Num != 100 {
		t.Errorf("middle window = %v", got)
	}
	// clamping
	if got := pageWindow(0, 0); got != nil {
		t.Errorf("degenerate window = %v", got)
	}
	if got := pageWindow(99, 10); got[0].Num != 1 {
		t.Errorf("clamped window = %v", got)
	}
}

func TestClampPage(t *testing.T) {
	if clampPage(0) != 1 || clampPage(-5) != 1 || clampPage(3) != 3 {
		t.Error("lower clamp broken")
	}
	if clampPage(models.MaxPage+1) != models.MaxPage {
		t.Error("upper clamp broken")
	}
}

// --- categories (pure) ---

func testCategories() []models.CategoryInfo {
	return []models.CategoryInfo{
		{ID: 1, Name: "Imobiliare", Slug: "imobiliare", ParentID: 0, ListingCount: 200},
		{ID: 2, Name: "Auto", Slug: "auto", ParentID: 0, ListingCount: 300},
		{ID: 3, Name: "Apartamente", Slug: "apartamente", ParentID: 1, ListingCount: 150},
		{ID: 4, Name: "Garsoniere", Slug: "garsoniere", ParentID: 1, ListingCount: 50},
		{ID: 5, Name: "Anvelope", Slug: "anvelope", ParentID: 2, ListingCount: 90},
	}
}

func TestBuildCategoryTree(t *testing.T) {
	tree := buildCategoryTree(testCategories())
	if len(tree) != 2 {
		t.Fatalf("roots = %d, want 2", len(tree))
	}
	// sorted by count desc: auto (300) before imobiliare (200)
	if tree[0].Cat.Slug != "auto" || tree[1].Cat.Slug != "imobiliare" {
		t.Errorf("root order = %s, %s", tree[0].Cat.Slug, tree[1].Cat.Slug)
	}
	var imob catNode
	for _, n := range tree {
		if n.Cat.Slug == "imobiliare" {
			imob = n
		}
	}
	if len(imob.Children) != 2 {
		t.Fatalf("imobiliare children = %d", len(imob.Children))
	}
	if imob.Children[0].Cat.Slug != "apartamente" {
		t.Errorf("child order = %s", imob.Children[0].Cat.Slug)
	}
}

func TestCategoryChain(t *testing.T) {
	cats := testCategories()
	if got := categoryChain(cats, models.CategoryInfo{ID: 1, Slug: "imobiliare"}); got != "imobiliare" {
		t.Errorf("root chain = %q", got)
	}
	if got := categoryChain(cats, models.CategoryInfo{ID: 3, Slug: "apartamente", ParentID: 1}); got != "imobiliare/apartamente" {
		t.Errorf("child chain = %q", got)
	}
	// a category missing from the list is refused, not guessed
	if got := categoryChain(cats, models.CategoryInfo{ID: 99, Slug: "necunoscuta"}); got != "" {
		t.Errorf("unknown category chain = %q", got)
	}
	// a broken parent chain is refused
	if got := categoryChain(cats, models.CategoryInfo{ID: 3, Slug: "apartamente", ParentID: 42}); got != "" {
		t.Errorf("broken chain = %q", got)
	}
}

func TestCategoryMenuItems(t *testing.T) {
	var picked []categorySelection
	items := categoryMenuItems(buildCategoryTree(testCategories()), func(s categorySelection) {
		picked = append(picked, s)
	})
	// "Toate" + 2 roots (submenus with children)
	if len(items) != 3 {
		t.Fatalf("items = %d", len(items))
	}
	// submenu children: "Toate" + children
	sub := items[2]
	if !sub.HasChildren() || len(sub.Children) != 3 {
		t.Fatalf("imobiliare submenu children = %+v", sub.Children)
	}
	// selecting the root's "Toate" yields the root chain
	if sub.Children[0].Label == "" {
		t.Fatal("first child must be labeled")
	}
	// the pick closures resolve the right chains
	for _, it := range items[2].Children {
		it.OnAction()
	}
	chains := map[string]bool{}
	for _, p := range picked {
		chains[p.Chain] = true
	}
	if !chains["imobiliare"] || !chains["imobiliare/apartamente"] || !chains["imobiliare/garsoniere"] {
		t.Errorf("picked chains = %v", picked)
	}
}

func TestCategoryMenuChildrenCap(t *testing.T) {
	cats := make([]models.CategoryInfo, 0, maxPickerChildren+10)
	root := models.CategoryInfo{ID: 1, Name: "Mare", Slug: "mare", ParentID: 0, ListingCount: 1000}
	cats = append(cats, root)
	for i := 0; i < maxPickerChildren+10; i++ {
		cats = append(cats, models.CategoryInfo{
			ID: int64(100 + i), Name: fmtSprintf("Copil %d", i), Slug: fmtSprintf("copil-%d", i),
			ParentID: 1, ListingCount: int64(100 - i),
		})
	}
	items := categoryMenuItems(buildCategoryTree(cats), func(categorySelection) {})
	sub := items[1]                               // after "Toate"
	if len(sub.Children) != maxPickerChildren+2 { // "Toate" + cap + summary
		t.Fatalf("children = %d, want %d + 2", len(sub.Children), maxPickerChildren)
	}
	last := sub.Children[len(sub.Children)-1]
	if !last.Disabled {
		t.Error("the overflow summary must be a disabled honest entry")
	}
}

func TestCategoryLabel(t *testing.T) {
	cats := testCategories()
	if got := categoryLabel(cats, ""); got != "Toate" {
		t.Errorf("empty chain label = %q", got)
	}
	if got := categoryLabel(cats, "imobiliare/apartamente"); got != "Apartamente" {
		t.Errorf("child label = %q", got)
	}
	if got := categoryLabel(cats, "necunoscuta"); got != "necunoscuta" {
		t.Errorf("unknown chain label = %q (honest fallback is the chain itself)", got)
	}
}

func fmtSprintf(format string, args ...interface{}) string {
	return fmt.Sprintf(format, args...)
}
