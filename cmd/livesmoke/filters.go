// Stage-4b live smoke mode: bounded checks of the verified public
// paths (price-range filter, pagination, category/subcategory browse)
// plus one real image fetch through the new ImageClient + imgcache
// pipeline. Manual tool only — never part of the default test run.
package main

import (
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"time"

	"olxnative/internal/imgcache"
	"olxnative/internal/olx/client"
	"olxnative/internal/olx/models"
	"olxnative/internal/olx/parser"
)

func runFiltersSmoke(ctx context.Context) {
	hc := client.New(client.Options{RequestGap: 3 * time.Second})
	ic := client.NewImageClient(client.ImageOptions{})
	runner := func(f func()) { f() } // synchronous stand-in for the UI thread
	store := imgcache.New(ic, runner, imgcache.Options{Dir: filepath.Join(os.TempDir(), "olxnative-smoke-images")})

	probe := func(name string, q models.SearchQuery, wantMinCards int) {
		u, err := hc.SearchURL(q)
		if err != nil {
			fmt.Printf("%-34s URL-ERR %v\n", name, err)
			return
		}
		resp, err := hc.Get(ctx, u)
		if err != nil {
			fmt.Printf("%-34s FAIL %v\n", name, err)
			return
		}
		if berr := client.ClassifyBody(u, resp.Body); berr != nil {
			fmt.Printf("%-34s BLOCK %v\n", name, berr)
			return
		}
		res, perr := parser.ParseSearch(resp.Body, resp.FinalURL)
		if perr != nil {
			fmt.Printf("%-34s PARSE-ERR %v\n", name, perr)
			return
		}
		ok := "OK"
		if len(res.Listings) < wantMinCards {
			ok = "LOW"
		}
		var prices []string
		for i, l := range res.Listings {
			if i >= 3 {
				break
			}
			prices = append(prices, strings.TrimSpace(l.PriceDisplay))
		}
		fmt.Printf("%-34s %s cards=%d total=%d pages=%d prices=[%s]\n",
			name, ok, len(res.Listings), res.TotalEstimate, res.TotalPages, strings.Join(prices, " | "))
	}

	qp, _ := models.NewSearchQuery("bicicleta", "", 1)
	qp.Filters["filter_float_price:from"] = []string{"500"}
	qp.Filters["filter_float_price:to"] = []string{"2000"}
	probe("price 500..2000 (text)", qp, 5)

	qp2, _ := models.NewSearchQuery("bicicleta", "", 2)
	probe("pagination page=2", qp2, 5)

	qc, _ := models.NewSearchQuery("", "imobiliare", 1)
	probe("category /imobiliare/", qc, 5)

	qsc, _ := models.NewSearchQuery("", "imobiliare/apartamente-garsoniere-de-vanzare", 1)
	qsc.Filters["filter_float_price:to"] = []string{"500"}
	probe("subcategory + price<=500", qsc, 3)

	qct, _ := models.NewSearchQuery("decomandat", "imobiliare/apartamente-garsoniere-de-vanzare", 1)
	probe("subcategory + text", qct, 3)

	// one real image through the new pipeline (thumbnail observed in
	// the live search page markup, 2026-11-29)
	const thumb = "https://frankfurt.apollo.olxcdn.com/v1/files/5cv8im30p1fm2-RO/image;s=216x152;q=50"
	done := make(chan imgcache.Delivery, 1)
	store.Request(thumb, 192, 112, true, func(d imgcache.Delivery) { done <- d })
	select {
	case d := <-done:
		if d.Err != nil {
			fmt.Printf("%-34s IMG-FAIL %v\n", "image pipeline", d.Err)
		} else if im, ok := d.Img.(image.Image); ok {
			b := im.Bounds()
			fmt.Printf("%-34s OK %dx%d (cache=%v)\n", "image pipeline", b.Dx(), b.Dy(), d.FromCache)
		}
	case <-time.After(20 * time.Second):
		fmt.Printf("%-34s TIMEOUT\n", "image pipeline")
	}
}
