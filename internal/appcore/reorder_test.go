package appcore

import "testing"

func TestReorderTabAppcore(t *testing.T) {
	h := NewHub(nil, nil, nil)
	h.Setup([]TabRestore{
		{ID: "t1", Kind: KindSearch, Title: "Unu"},
		{ID: "t2", Kind: KindSearch, Title: "Doi"},
		{ID: "t3", Kind: KindSearch, Title: "Trei"},
	}, "t1")

	h.ReorderTab("t3", "t2")
	snap, ok := h.Mirror()
	if !ok {
		t.Fatal("mirror was not published")
	}
	if got := tabIDs(snap); !equalStrings(got, []string{"t1", "t3", "t2", FixedFavoritesID, FixedAccountID}) {
		t.Fatalf("order after reorder = %v", got)
	}
	if snap.ActiveID != "t1" {
		t.Fatalf("active tab changed: %q", snap.ActiveID)
	}

	h.ReorderTab("t1", "")
	snap, _ = h.Mirror()
	if got := tabIDs(snap); !equalStrings(got, []string{"t3", "t2", "t1", FixedFavoritesID, FixedAccountID}) {
		t.Fatalf("order after move to end = %v", got)
	}

	h.ReorderTab(FixedFavoritesID, "t3")
	snap, _ = h.Mirror()
	if got := tabIDs(snap); !equalStrings(got, []string{"t3", "t2", "t1", FixedFavoritesID, FixedAccountID}) {
		t.Fatalf("fixed tab moved: %v", got)
	}
}

func tabIDs(snap TabsSnapshot) []string {
	ids := make([]string, 0, len(snap.Tabs))
	for _, tab := range snap.Tabs {
		ids = append(ids, tab.ID)
	}
	return ids
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
