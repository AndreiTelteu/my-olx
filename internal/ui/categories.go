package ui

// Category browsing (stage 4b). The category tree arrives inside the
// search page's parsed filter form (models.SearchFilters.Categories)
// and matches the live URL shapes verified 2026-11-29 (see
// docs/research/stage4b-filters-categories-images.md):
//
//   - top-level category:  /<slug>/
//   - subcategory:         /<parent-slug>/<slug>/
//   - category + text:     /<slug-chain>/q-<text>/
//
// The picker UI is the verified context-menu path of stage 4a
// (menu.NewContextMenu with submenus): top-level categories as
// submenu parents, their children as items. Two levels are offered;
// deeper chains exist on the site but only the shapes above were
// verified, and the honest UI matches verified capability.

import (
	"fmt"
	"sort"
	"strings"

	"github.com/gogpu/ui/core/menu"
	"olxnative/internal/olx/models"
)

// catNode is one node of the built category tree.
type catNode struct {
	Cat      models.CategoryInfo
	Children []catNode
}

// buildCategoryTree assembles the flat CategoryInfo list into a tree.
// Roots and children are sorted by ad count, descending (the site's
// own display order), with a stable name tiebreak so the UI is
// deterministic. Categories without ID/slug are dropped (never
// guessed).
func buildCategoryTree(cats []models.CategoryInfo) []catNode {
	byID := make(map[int64]*catNode, len(cats))
	for i := range cats {
		c := cats[i]
		if c.ID == 0 || c.Slug == "" {
			continue
		}
		if _, dup := byID[c.ID]; dup {
			continue
		}
		byID[c.ID] = &catNode{Cat: c}
	}
	var roots []*catNode
	for _, n := range byID {
		if parent, ok := byID[n.Cat.ParentID]; ok && n.Cat.ParentID != n.Cat.ID {
			parent.Children = append(parent.Children, *n)
		} else {
			roots = append(roots, n)
		}
	}
	byCount := func(a, b *catNode) bool {
		if a.Cat.ListingCount != b.Cat.ListingCount {
			return a.Cat.ListingCount > b.Cat.ListingCount
		}
		return a.Cat.Name < b.Cat.Name
	}
	sort.Slice(roots, func(i, j int) bool { return byCount(roots[i], roots[j]) })
	for _, n := range byID {
		ch := n.Children
		sort.Slice(ch, func(i, j int) bool { return byCount(&ch[i], &ch[j]) })
	}
	out := make([]catNode, len(roots))
	for i, r := range roots {
		out[i] = *r
	}
	return out
}

// categoryChain returns the URL slug chain of cat ("a/b" for a
// subcategory under top-level a), walking the parent links inside the
// tree list. Empty when the category is missing from the list or its
// parent chain is broken — the honest "cannot build this URL" answer,
// never a guessed path.
func categoryChain(cats []models.CategoryInfo, cat models.CategoryInfo) string {
	if cat.ID == 0 || cat.Slug == "" {
		return ""
	}
	byID := make(map[int64]models.CategoryInfo, len(cats))
	for _, c := range cats {
		byID[c.ID] = c
	}
	if _, ok := byID[cat.ID]; !ok {
		return ""
	}
	var segs []string
	cur := cat
	for depth := 0; depth < 8; depth++ {
		segs = append([]string{cur.Slug}, segs...)
		if cur.ParentID == 0 {
			break
		}
		parent, ok := byID[cur.ParentID]
		if !ok || parent.ID == cur.ID {
			return "" // broken chain: refuse rather than guess
		}
		cur = parent
	}
	return strings.Join(segs, "/")
}

// maxPickerChildren caps one submenu's children; the rest are
// summarized honestly (the context menu has no scrolling).
const maxPickerChildren = 40

// categorySelection is one resolved picker choice.
type categorySelection struct {
	Name  string
	Chain string // "a" or "a/b"
}

// categoryMenuItems builds the category picker's menu from the tree.
// Every actionable item calls pick with the resolved selection. The
// top-level "Toate" item clears the category.
func categoryMenuItems(nodes []catNode, pick func(categorySelection)) []menu.MenuItem {
	items := []menu.MenuItem{
		menu.Item("Toate categoriile", "", func() { pick(categorySelection{}) }),
	}
	for _, n := range nodes {
		rootChain := n.Cat.Slug
		var children []menu.MenuItem
		all := menu.Item(fmt.Sprintf("Toate (%s)", shortCount(n.Cat.ListingCount)), "", func() {
			pick(categorySelection{Name: n.Cat.Name, Chain: rootChain})
		})
		if len(n.Children) == 0 {
			// a top-level without children navigates directly
			items = append(items, menu.Item(n.Cat.Name, "", func() {
				pick(categorySelection{Name: n.Cat.Name, Chain: rootChain})
			}))
			continue
		}
		children = append(children, all)
		shown := 0
		for _, c := range n.Children {
			if shown >= maxPickerChildren {
				break
			}
			child := c.Cat
			childChain := rootChain + "/" + child.Slug
			children = append(children, menu.Item(child.Name, "", func() {
				pick(categorySelection{Name: child.Name, Chain: childChain})
			}))
			shown++
		}
		if rest := len(n.Children) - shown; rest > 0 {
			children = append(children, menu.ItemDisabled(
				fmt.Sprintf("…încă %d subcategorii — folosește căutarea", rest), ""))
		}
		items = append(items, menu.SubMenu(n.Cat.Name, children...))
	}
	return items
}

// shortCount renders an ad count for menu labels ("206 mii").
func shortCount(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1f mil", float64(n)/1_000_000)
	case n >= 1000:
		return fmt.Sprintf("%.0f mii", float64(n)/1000)
	default:
		return fmt.Sprint(n)
	}
}

// categoryLabel resolves the display name of a slug chain against the
// last-known category list (the picker labels stay honest even when
// the list is gone: the chain itself is shown).
func categoryLabel(cats []models.CategoryInfo, chain string) string {
	if chain == "" {
		return "Toate"
	}
	segs := strings.Split(chain, "/")
	last := segs[len(segs)-1]
	for _, c := range cats {
		if c.Slug == last {
			return c.Name
		}
	}
	return chain
}
