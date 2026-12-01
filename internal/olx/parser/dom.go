package parser

import (
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"olxnative/internal/olx/models"
)

// --- DOM traversal helpers (golang.org/x/net/html) ---

func attrOf(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// walk visits n and all its descendants in document order.
func walk(n *html.Node, fn func(*html.Node)) {
	fn(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, fn)
	}
}

// findTestIDAll returns every element whose data-testid equals id.
func findTestIDAll(n *html.Node, id string) []*html.Node {
	var out []*html.Node
	walk(n, func(x *html.Node) {
		if x.Type == html.ElementNode && attrOf(x, "data-testid") == id {
			out = append(out, x)
		}
	})
	return out
}

func findTestID(n *html.Node, id string) *html.Node {
	var found *html.Node
	walk(n, func(x *html.Node) {
		if found != nil {
			return
		}
		if x.Type == html.ElementNode && attrOf(x, "data-testid") == id {
			found = x
		}
	})
	return found
}

// findTestIDWithin finds the first descendant of n with the test id,
// searching n's subtree but stopping before entering a nested card
// (cards never nest in the real markup; the guard is cheap safety for
// the fixture text).
func findTestIDWithin(n *html.Node, id string) *html.Node {
	if n.Type == html.ElementNode && attrOf(n, "data-testid") == id {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		if attrOf(c, "data-testid") == "l-card" {
			continue
		}
		if x := findTestIDWithin(c, id); x != nil {
			return x
		}
	}
	return nil
}

func findTagWithin(n *html.Node, tag string) *html.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == tag {
			return c
		}
		if x := findTagWithin(c, tag); x != nil {
			return x
		}
	}
	return nil
}

// textOf concatenates and space-joins the text content of n's subtree,
// skipping <style> and <script> subtrees (the live markup embeds CSS
// rules with digits directly inside the elements the parser reads).
func textOf(n *html.Node) string {
	var b strings.Builder
	var collect func(x *html.Node)
	collect = func(x *html.Node) {
		if x.Type == html.ElementNode && (x.Data == "style" || x.Data == "script") {
			return
		}
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
			b.WriteByte(' ')
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			collect(c)
		}
	}
	collect(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

// StripNegotiableSuffix removes OLX's "Prețul e negociabil" label from
// a price text. The UI renders the negotiable flag itself from
// PriceNegotiable ("Negociabil" / "Prețul e negociabil" under the
// price), so leaving the suffix inside PriceDisplay would show it
// twice. Exported because the persisted local-favorite summaries also
// carry it from older builds and must be healed when loaded.
func StripNegotiableSuffix(s string) string {
	if i := strings.Index(s, "Prețul e negociabil"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// firstLine returns the first non-empty line of a text block, used for
// the price display (list cards and detail pages) where the DOM also
// embeds styles inside the <p>.
func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	// the price element may contain a nested span for the negotiable
	// suffix; keep the plain value part before that suffix
	return StripNegotiableSuffix(s)
}

// numericIDOf reads the numeric ad id from the card element id.
func numericIDOf(card *html.Node) int64 {
	id := attrOf(card, "id")
	if id == "" {
		return 0
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// absolutize resolves a navigation href against the page URL. Only
// https olx.ro targets are accepted (the domain policy is for
// navigation), and the query/fragment is dropped: card links carry
// only tracking parameters (search_reason), and the canonical ad URL
// is the bare .html path.
func absolutize(href, pageURL string) string {
	abs := absolutizeMedia(href, pageURL)
	if abs == "" {
		return ""
	}
	u, err := url.Parse(abs)
	if err != nil {
		return ""
	}
	// relative links resolve within the page's own origin (whatever
	// host served it — production is always olx.ro, tests use httptest
	// and the fetch policy enforces the allowed hosts anyway)
	base, _ := url.Parse(pageURL)
	if base != nil && !sameHost(u.Host, base.Host) && !isOLXHost(u.Host) {
		return ""
	}
	if base == nil && !isOLXHost(u.Host) {
		return ""
	}
	u.RawQuery = ""
	u.Fragment = ""
	u.User = nil
	return u.String()
}

// isOLXHost reports whether host is one of the fixed olx.ro domains.
func isOLXHost(host string) bool {
	h := strings.ToLower(host)
	return h == "www.olx.ro" || h == "olx.ro"
}

// sameHost compares hosts case-insensitively.
func sameHost(a, b string) bool {
	return strings.EqualFold(a, b)
}

// absolutizeMedia resolves any https URL (images live on OLX's CDN,
// which is allowed for media but never for navigation). Plain http is
// accepted only when the page itself was served over http — the
// test-origin case; production always serves https.
func absolutizeMedia(href, pageURL string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	base, err := url.Parse(pageURL)
	if err != nil {
		return ""
	}
	abs := base.ResolveReference(u)
	if abs.Scheme != "https" && !(abs.Scheme == "http" && base.Scheme == "http") {
		return ""
	}
	return abs.String()
}

// isPromotedHref detects the promoted marker OLX bakes into result-card
// links: ?search_reason=search|promoted (organic cards carry
// search|organic).
func isPromotedHref(href string) bool {
	return strings.Contains(href, "search_reason=search%7Cpromoted") ||
		strings.Contains(href, "search_reason=search|promoted")
}

// adIDFromURL extracts the short ad code ("IDkAquY") from a listing
// URL of the form /d/oferta/<slug>-IDkAquY.html.
func adIDFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	segs := strings.Split(u.Path, "/")
	last := segs[len(segs)-1]
	if i := strings.Index(last, ".html"); i >= 0 {
		last = last[:i]
	}
	if j := strings.LastIndex(last, "ID"); j >= 0 {
		code := last[j:]
		if len(code) > 2 {
			return code
		}
	}
	return ""
}

// pageOf extracts the ?page= number of the parsed URL, defaulting to 1.
func pageOf(raw string) int {
	u, err := url.Parse(raw)
	if err != nil {
		return 1
	}
	p := u.Query().Get("page")
	if p == "" {
		return 1
	}
	n, err := strconv.Atoi(p)
	if err != nil || n < 1 {
		return 1
	}
	return n
}

// parseTotalPages reads the highest ?page=N linked in the pagination
// block, when present.
func parseTotalPages(root *html.Node) (int, bool) {
	best := 0
	walk(root, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "a" {
			return
		}
		href := attrOf(n, "href")
		if href == "" || !strings.Contains(href, "page=") {
			return
		}
		u, err := url.Parse(href)
		if err != nil {
			return
		}
		if v := u.Query().Get("page"); v != "" {
			if x, err := strconv.Atoi(v); err == nil && x > best {
				best = x
			}
		}
	})
	return best, best > 0
}

// parseLocationDate splits the card's location/date line
// ("Bucuresti, Sectorul 4 - Reactualizat la 27 noiembrie 2026") into
// its two halves; when no " - " separator exists the whole text is the
// location.
func parseLocationDate(txt string) (location, published string) {
	txt = strings.TrimSpace(txt)
	if i := strings.Index(txt, " - "); i >= 0 {
		return strings.TrimSpace(txt[:i]), strings.TrimSpace(txt[i+3:])
	}
	return txt, ""
}

// --- price parsing ---

// parsePriceText extracts the numeric price and currency code from an
// OLX display text. Supported shapes (from the live markup):
//
//	"4 800 lei" / "1 336,91 lei" / "700 EUR" / "350 €"
//	"Gratuit" / "Gratis" / "Prețul e negociabil" / "Schimb" / ""
//
// It returns 0 and "" when no numeric price is present; PriceDisplay
// carries the honest original text.
func parsePriceText(txt string) (float64, string) {
	s := strings.TrimSpace(txt)
	if s == "" {
		return 0, ""
	}
	// price part: leading run of digits, spaces/dots as thousand
	// separators, optional ",xx" decimal part
	numStart := strings.IndexFunc(s, func(r rune) bool { return r >= '0' && r <= '9' })
	if numStart < 0 {
		return 0, currencyOf(s)
	}
	numEnd := numStart
	digits, sep := make([]byte, 0, 16), byte(0)
	dec := ""
	for numEnd < len(s) {
		r := s[numEnd]
		if r >= '0' && r <= '9' {
			digits = append(digits, r)
			numEnd++
			continue
		}
		if r == ',' {
			// decimal comma: consume ",dd" when 1-2 digits follow and
			// the run ends at a non-digit boundary (e.g. ",91 lei")
			rest := s[numEnd+1:]
			dj := 0
			for dj < len(rest) && rest[dj] >= '0' && rest[dj] <= '9' && dj < 3 {
				dj++
			}
			if dj >= 1 && dj <= 2 {
				dec = rest[:dj]
				numEnd += 1 + dj
			}
			break
		}
		if r == '.' || r == ' ' {
			// thousand separator only when followed by exactly 3 digits
			rest := s[numEnd+1:]
			if len(rest) >= 3 && isDigits(rest[:3]) {
				numEnd++
				continue
			}
			break
		}
		break
	}
	if len(digits) == 0 {
		return 0, currencyOf(s)
	}
	val, err := strconv.ParseFloat(string(digits), 64)
	if err != nil {
		return 0, currencyOf(s)
	}
	if dec != "" {
		d, err := strconv.ParseFloat("0."+dec, 64)
		if err == nil {
			val += d
		}
	}
	_ = sep
	return val, currencyOf(s)
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// currencyOf maps the currency token of a display text to an ISO code.
func currencyOf(s string) string {
	low := strings.ToLower(s)
	switch {
	case strings.Contains(low, "lei"):
		return "RON"
	case strings.Contains(low, "eur") || strings.Contains(s, "€"):
		return "EUR"
	case strings.Contains(s, "$"):
		return "USD"
	}
	return ""
}

// containsNegotiable detects the negotiable suffix.
func containsNegotiable(txt string) bool {
	return strings.Contains(txt, "negociabil")
}

// --- filter form parsing ---

// parseFilterGroups reads the filter controls of the listing-filters
// block: labeled multi-select groups (their real <select multiple>
// with <option value=...>), range filters and the category dropdown.
func parseFilterGroups(root *html.Node) []models.FilterGroup {
	var groups []models.FilterGroup
	seen := map[string]int{}
	walk(root, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		switch attrOf(n, "data-testid") {
		case "multi-select-filter":
			g, ok := parseMultiSelect(n)
			if !ok {
				return
			}
			if i, dup := seen[g.Label]; dup {
				groups[i] = g
				return
			}
			seen[g.Label] = len(groups)
			groups = append(groups, g)
		case "range-filter":
			g := models.FilterGroup{Label: "Pret", Kind: "range", Key: "filter_float_price:from"}
			if label := labeledFilterLabel(n); label != "" {
				g.Label = label
			}
			if i, dup := seen[g.Label]; dup {
				groups[i] = g
				return
			}
			seen[g.Label] = len(groups)
			groups = append(groups, g)
		}
	})
	return groups
}

// parseMultiSelect extracts one labeled multi-select group. The
// server-rendered DOM carries a hidden <select multiple> with the
// option values; when only the combobox shell is rendered (options
// load dynamically), the group is still reported with its label.
func parseMultiSelect(n *html.Node) (models.FilterGroup, bool) {
	g := models.FilterGroup{Kind: "select"}
	g.Label = labeledFilterLabel(n)
	if g.Label == "" {
		return g, false
	}
	if sel := findTagWithin(n, "select"); sel != nil {
		for c := sel.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode || c.Data != "option" {
				continue
			}
			v := attrOf(c, "value")
			if v == "" {
				continue // placeholder option
			}
			g.Options = append(g.Options, models.FilterOption{
				Value:    v,
				Label:    strings.TrimSpace(textOf(c)),
				Selected: attrOf(c, "selected") != "",
			})
		}
	}
	return g, true
}

// labeledFilterLabel finds the human label of a filter control. In the
// current markup every filter control renders its label inside a span
// with the design-system class "SKhqU" (the multi-select uses a
// <label class="SKhqU">, the range filter a <span class="SKhqU ...">);
// an aria-label on the container is the fallback.
func labeledFilterLabel(n *html.Node) string {
	var label string
	w := func(x *html.Node) {
		if label != "" || x.Type != html.ElementNode {
			return
		}
		if strings.Contains(attrOf(x, "class"), "SKhqU") {
			if t := textOf(x); t != "" {
				label = strings.TrimSpace(t)
			}
		}
	}
	walk(n, w)
	if label != "" {
		return label
	}
	return strings.TrimSpace(attrOf(n, "aria-label"))
}

// mergeFilterKeysFromAds fills FilterGroup.Key from the filter keys
// observed on the page's ads in the embedded state (label → key match,
// e.g. "Brand" → "brand"). Keys the live URL scheme does not accept
// are still recorded: the client refuses to apply them, and the
// refusal is what keeps behavior honest.
func mergeFilterKeysFromAds(groups []models.FilterGroup, st map[string]any) {
	type keyInfo struct {
		key, typ string
	}
	byLabel := map[string]keyInfo{}
	walkStateAds(st, func(ad map[string]any) {
		params, ok := ad["params"].([]any)
		if !ok {
			return
		}
		for _, p := range params {
			pm, ok := p.(map[string]any)
			if !ok {
				continue
			}
			name, _ := pm["name"].(string)
			key, _ := pm["key"].(string)
			typ, _ := pm["type"].(string)
			if name == "" || key == "" {
				continue
			}
			if _, exists := byLabel[name]; !exists {
				byLabel[name] = keyInfo{key: key, typ: typ}
			}
		}
	})
	for i := range groups {
		if ki, ok := byLabel[groups[i].Label]; ok {
			groups[i].Key = ki.key
			if ki.typ != "" && groups[i].Kind == "select" {
				groups[i].Kind = ki.typ
			}
		}
	}
}

// --- detail helpers ---

// descriptionOf returns the description text preserving line breaks.
// The live markup marks the body-text block with the utility class
// "whitespace-pre-line"; that block is preferred so the "Descriere"
// heading and styles inside the region are not mixed into the text.
func descriptionOf(desc *html.Node) string {
	var target *html.Node
	walk(desc, func(x *html.Node) {
		if target != nil || x.Type != html.ElementNode {
			return
		}
		if strings.Contains(attrOf(x, "class"), "whitespace-pre-line") {
			target = x
		}
	})
	if target == nil {
		target = desc
	}
	var b strings.Builder
	var collect func(x *html.Node)
	collect = func(x *html.Node) {
		if x.Type == html.ElementNode && (x.Data == "style" || x.Data == "script") {
			return
		}
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			collect(c)
		}
	}
	collect(target)
	return strings.TrimSpace(b.String())
}

// parseDetailParams reads the ordered "Key: Value" / "Standalone"
// attribute paragraphs of the detail page.
func parseDetailParams(container *html.Node) []models.Parameter {
	var out []models.Parameter
	walk(container, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "p" {
			return
		}
		txt := strings.TrimSpace(textOf(n))
		if txt == "" {
			return
		}
		if i := strings.Index(txt, ":"); i > 0 {
			out = append(out, models.Parameter{Key: strings.TrimSpace(txt[:i]), Value: strings.TrimSpace(txt[i+1:])})
			return
		}
		out = append(out, models.Parameter{Value: txt})
	})
	return out
}

// parseGalleryImages collects the detail gallery image URLs.
func parseGalleryImages(root *html.Node) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range findTestIDAll(root, "swiper-image") {
		if img := findTagWithin(n, "img"); img != nil {
			if src := attrOf(img, "src"); src != "" && !seen[src] {
				seen[src] = true
				out = append(out, src)
			}
		}
	}
	return out
}

// parseBreadcrumbCategory extracts the category breadcrumb URLs
// (outermost first), https-absolute.
func parseBreadcrumbCategory(root *html.Node, pageURL string) []string {
	crumb := findTestID(root, "breadcrumbs")
	if crumb == nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	walk(crumb, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "a" {
			return
		}
		href := attrOf(n, "href")
		if href == "" {
			return
		}
		abs := absolutize(href, pageURL)
		if abs == "" {
			return
		}
		u, err := url.Parse(abs)
		if err != nil {
			return
		}
		// category links are plain paths; listing links contain /d/oferta/
		// and the bare homepage is not a category
		if strings.Contains(u.Path, "/d/oferta/") || u.Path == "/" || u.Path == "" {
			return
		}
		if !seen[abs] {
			seen[abs] = true
			out = append(out, abs)
		}
	})
	return out
}
