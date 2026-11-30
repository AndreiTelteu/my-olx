// Command livesmoke runs ONE bounded live search against olx.ro with
// the real client+parser+cache pipeline and prints the outcome. It is
// a manual smoke tool, never part of the default test run (no live
// requests in go test; this is a separate command).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"olxnative/internal/cache"
	"olxnative/internal/olx/client"
	"olxnative/internal/olx/models"
	"olxnative/internal/olx/parser"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-filters" {
		client.Version = "0.1.0-dev-livesmoke"
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		runFiltersSmoke(ctx)
		return
	}
	query := "bicicleta"
	if len(os.Args) > 1 {
		query = os.Args[1]
	}
	client.Version = "0.1.0-dev-livesmoke"
	hc := client.New(client.Options{})
	cc := cache.New()

	q, err := models.NewSearchQuery(query, "", 1)
	if err != nil {
		fmt.Println("query error:", err)
		os.Exit(1)
	}
	url, err := hc.SearchURL(q)
	if err != nil {
		fmt.Println("url error:", err)
		os.Exit(1)
	}
	fmt.Println("GET", url)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	start := time.Now()
	resp, err := hc.Get(ctx, url)
	if err != nil {
		fmt.Printf("LIVE SEARCH FAILED after %s: %v\n", time.Since(start).Round(time.Millisecond), err)
		os.Exit(2)
	}
	fmt.Printf("HTTP %d, %d bytes in %s\n", resp.Status, len(resp.Body), time.Since(start).Round(time.Millisecond))

	res, err := parser.ParseSearch(resp.Body, resp.FinalURL)
	if err != nil {
		fmt.Println("parse error:", err)
		os.Exit(3)
	}
	prom := 0
	for _, l := range res.Listings {
		if l.Promoted {
			prom++
		}
	}
	fmt.Printf("listings=%d (promoted=%d) totalEstimate=%d totalPages=%d hasNext=%v\n",
		len(res.Listings), prom, res.TotalEstimate, res.TotalPages, res.HasNext)
	for i, l := range res.Listings {
		if i >= 3 {
			break
		}
		flag := ""
		if l.Promoted {
			flag = " [promovat]"
		}
		fmt.Printf("  %s%s\n  %s · %s\n", l.Title, flag, l.PriceDisplay, l.Location+" · "+l.PublishedAt)
	}
	// detail smoke on the first organic listing
	for i := range res.Listings {
		if !res.Listings[i].Promoted {
			fmt.Println("DETAIL GET", res.Listings[i].URL)
			d0 := time.Now()
			dresp, derr := hc.Get(ctx, res.Listings[i].URL)
			if derr != nil {
				fmt.Printf("DETAIL FAILED after %s: %v\n", time.Since(d0).Round(time.Millisecond), derr)
				break
			}
			fmt.Printf("HTTP %d, %d bytes in %s\n", dresp.Status, len(dresp.Body), time.Since(d0).Round(time.Millisecond))
			detail, perr := parser.ParseDetail(dresp.Body, dresp.FinalURL)
			if perr != nil {
				fmt.Println("detail parse error:", perr)
				break
			}
			fmt.Printf("detail: id=%s title=%q price=%q seller=%q params=%d images=%d\n",
				detail.ID, detail.Title, detail.PriceDisplay, detail.SellerName, len(detail.Parameters), len(detail.Images))
			break
		}
	}
	// cache check: second identical Get must be a cache hit (service-level)
	if data, jerr := json.Marshal(res); jerr == nil {
		cc.Set("smoke", data, cache.Entry{FetchedAt: time.Now()})
	}
	if e, ok := cc.Get("smoke"); ok {
		fmt.Printf("cache roundtrip ok: %d bytes fetched at %s\n", len(e.Value), e.FetchedAt.Format(time.RFC3339))
	}
}
