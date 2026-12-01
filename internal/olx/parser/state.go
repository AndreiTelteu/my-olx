package parser

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"olxnative/internal/olx/models"
)

// The secondary structured sources of the current olx.ro markup:
//
//  1. window.__PRERENDERED_STATE__ = "<json-escaped json>" — a double
//     encoded JSON blob with the full listing payload (ads, totals,
//     category tree).
//  2. <script type="application/ld+json"> — schema.org Product data on
//     detail pages.
//
// Both are secondary: the DOM is authoritative for listings, these
// only fill gaps (totals, category tree, filter keys, detail fields
// the DOM does not carry).

// extractPrerenderedState finds and decodes the embedded state blob.
// It returns nil when the page has none (or it does not decode).
func extractPrerenderedState(root *html.Node) map[string]any {
	for _, s := range scriptTexts(root) {
		if !strings.Contains(s, "__PRERENDERED_STATE__") {
			continue
		}
		return decodePrerenderedState(s)
	}
	return nil
}

// scriptTexts returns the text content of every <script> element.
func scriptTexts(root *html.Node) []string {
	var out []string
	walk(root, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "script" && n.FirstChild != nil &&
			n.FirstChild.Type == html.TextNode {
			out = append(out, n.FirstChild.Data)
		}
	})
	return out
}

// decodePrerenderedState unquotes the JS string literal and decodes the
// JSON inside, skipping the assignment statement.
func decodePrerenderedState(script string) map[string]any {
	i := strings.Index(script, `__PRERENDERED_STATE__`)
	if i < 0 {
		return nil
	}
	rest := script[i:]
	// the value is a JS string literal: "…json…" possibly with escaped
	// quotes; find the closing quote of that literal.
	q1 := strings.Index(rest, `"`)
	if q1 < 0 {
		return nil
	}
	body := rest[q1+1:]
	var sb strings.Builder
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch c {
		case '\\':
			if i+1 >= len(body) {
				return nil
			}
			sb.WriteByte('\\')
			sb.WriteByte(body[i+1])
			i++
		case '"':
			// end of the literal
			var inner string
			if err := json.Unmarshal([]byte(`"`+sb.String()+`"`), &inner); err != nil {
				return nil
			}
			var st map[string]any
			dec := json.NewDecoder(strings.NewReader(inner))
			if err := dec.Decode(&st); err != nil {
				return nil
			}
			return st
		default:
			sb.WriteByte(c)
		}
	}
	return nil
}

// stateListing returns the listing payload of a decoded state.
func stateListing(st map[string]any) (map[string]any, bool) {
	l, ok := st["listing"].(map[string]any)
	if !ok {
		return nil, false
	}
	l2, ok := l["listing"].(map[string]any)
	return l2, ok
}

// stateTotals extracts (totalPages, totalEstimate) from the listing
// payload.
func stateTotals(l map[string]any) (int, int64) {
	if l == nil {
		return 0, 0
	}
	tp := jsonInt(l["totalPages"])
	te := jsonInt(l["visibleElements"])
	if te == 0 {
		te = jsonInt(l["totalElements"])
	}
	return int(tp), te
}

func jsonInt(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case json.Number:
		n, _ := x.Int64()
		return n
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	}
	return 0
}

func jsonStr(v any) string {
	s, _ := v.(string)
	return s
}

// walkStateAds visits every ad object in the state's listing payload.
func walkStateAds(st map[string]any, fn func(ad map[string]any)) {
	l, ok := stateListing(st)
	if !ok {
		return
	}
	ads, ok := l["ads"].([]any)
	if !ok {
		return
	}
	for _, a := range ads {
		if am, ok := a.(map[string]any); ok {
			fn(am)
		}
	}
}

// stateThumbnails maps ad id -> its first photo URL, rewritten to the
// small card size the server-rendered markup uses. The DOM cards carry
// a real image src only for the ads visible in the first viewport;
// everything below the fold ships OLX's no_thumbnail placeholder and
// the real photos live only in the embedded state.
func stateThumbnails(st map[string]any) map[int64]string {
	out := make(map[int64]string)
	walkStateAds(st, func(ad map[string]any) {
		id := jsonInt(ad["id"])
		if id == 0 {
			return
		}
		u := firstStatePhoto(ad)
		if u == "" {
			return
		}
		out[id] = thumbSizeURL(u)
	})
	if len(out) == 0 {
		return nil
	}
	return out
}

// firstStatePhoto returns the first photo of a state ad, whether OLX
// encodes photos as plain URL strings or as objects with a link field.
func firstStatePhoto(ad map[string]any) string {
	photos, ok := ad["photos"].([]any)
	if !ok || len(photos) == 0 {
		return ""
	}
	switch p := photos[0].(type) {
	case string:
		return p
	case map[string]any:
		return jsonStr(p["link"])
	}
	return ""
}

// thumbSizeURL swaps the CDN size suffix for the card thumbnail size
// the server-rendered cards use.
func thumbSizeURL(u string) string {
	i := strings.Index(u, ";s=")
	if i < 0 {
		return u
	}
	return u[:i+3] + "216x152"
}

// parseCategories extracts the category tree from the state.
func parseCategories(st map[string]any) []models.CategoryInfo {
	cats, ok := st["categories"].(map[string]any)
	if !ok {
		return nil
	}
	list, ok := cats["list"].(map[string]any)
	if !ok {
		return nil
	}
	counts, _ := cats["counts"].(map[string]any)
	var out []models.CategoryInfo
	for id, v := range list {
		vm, ok := v.(map[string]any)
		if !ok {
			continue
		}
		ci := models.CategoryInfo{
			ID:       jsonInt(vm["id"]),
			Name:     jsonStr(vm["name"]),
			Slug:     jsonStr(vm["normalizedName"]),
			ParentID: jsonInt(vm["parentId"]),
		}
		if ci.ID == 0 {
			ci.ID, _ = strconv.ParseInt(id, 10, 64)
		}
		if counts != nil {
			ci.ListingCount = jsonInt(counts[id])
		}
		out = append(out, ci)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// --- JSON-LD (detail pages) ---

// extractJSONLD decodes the first application/ld+json script. To avoid
// accidentally matching unrelated inline scripts, only scripts that
// carry the schema.org markers are considered.
func extractJSONLD(root *html.Node) map[string]any {
	for _, n := range findScripts(root) {
		if attrOf(n, "type") != "application/ld+json" {
			continue
		}
		if n.FirstChild == nil || n.FirstChild.Type != html.TextNode {
			continue
		}
		var ld map[string]any
		if err := json.Unmarshal([]byte(n.FirstChild.Data), &ld); err == nil {
			return ld
		}
	}
	return nil
}

// findScripts returns every <script> element node.
func findScripts(root *html.Node) []*html.Node {
	var out []*html.Node
	walk(root, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "script" {
			out = append(out, n)
		}
	})
	return out
}

// fillDetailFromJSONLD fills detail fields the DOM left empty.
func fillDetailFromJSONLD(d *models.ListingDetail, ld map[string]any) {
	if d.NumericID == 0 {
		d.NumericID = jsonInt(ld["sku"])
	}
	if offers, ok := ld["offers"].(map[string]any); ok {
		if d.Price == 0 {
			d.Price = jsonFloat(offers["price"])
		}
		if d.Currency == "" {
			d.Currency = jsonStr(offers["priceCurrency"])
		}
		if area, ok := offers["areaServed"].(map[string]any); ok {
			if d.Location == "" {
				d.Location = jsonStr(area["name"])
			}
		}
	}
	if len(d.Images) == 0 {
		switch imgs := ld["image"].(type) {
		case []any:
			for _, im := range imgs {
				if s := jsonStr(im); s != "" {
					d.Images = append(d.Images, s)
				}
			}
		case string:
			d.Images = []string{imgs}
		}
	}
}

func jsonFloat(v any) float64 {
	f, _ := v.(float64)
	return f
}

// parseCount extracts the integer of "Am găsit peste 1.000 rezultate
// pentru tine" / "Am găsit 40 rezultate pentru tine". Dots are
// thousand separators in the ro-RO formatting.
func parseCount(txt string) (int64, bool) {
	i := strings.IndexFunc(txt, func(r rune) bool { return r >= '0' && r <= '9' })
	if i < 0 {
		return 0, false
	}
	j := i
	for j < len(txt) && (txt[j] >= '0' && txt[j] <= '9' || txt[j] == '.' || txt[j] == ',') {
		j++
	}
	num := strings.NewReplacer(".", "", ",", "", " ", "").Replace(txt[i:j])
	if num == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(num, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// parseStateTime is a small helper for future stages (timestamps in
// the state are RFC3339 with +03:00 offsets).
func parseStateTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil
}
