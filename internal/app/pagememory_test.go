package app

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"olxnative/internal/olx/models"
)

func TestPageMemoryRoundTripDropsAccountState(t *testing.T) {
	dir := t.TempDir()
	m := newPageMemory(dir)
	url := "https://www.olx.ro/d/oferta/a-IDa.html"
	d := models.ListingDetail{ListingSummary: models.ListingSummary{ID: "IDa", Title: "T"}, Favorited: true}
	m.save(rememberedPage{URL: url, FetchedAt: time.Unix(1000, 0), Listing: &d})

	got, ok := newPageMemory(dir).load(url)
	if !ok || got.Listing == nil || got.Listing.Title != "T" || !got.FetchedAt.Equal(time.Unix(1000, 0)) {
		t.Fatalf("load = %+v, %v", got, ok)
	}
	if got.Listing.Favorited {
		t.Fatal("the favorite flag must not be stored")
	}
	if !d.Favorited {
		t.Fatal("saving must not change the caller's detail")
	}
	if _, ok := m.load(url + "?x"); ok {
		t.Fatal("unknown page recalled")
	}
	var none *pageMemory
	none.save(rememberedPage{URL: url})
	if _, ok := none.load(url); ok {
		t.Fatal("a nil memory remembers nothing")
	}
}

// TestFetchedPageIsRememberedAcrossServices pins the restart path: a
// page fetched once is recalled by a new service without a request.
func TestFetchedPageIsRememberedAcrossServices(t *testing.T) {
	svc, _, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(searchFixture(t))
	}))
	dir := t.TempDir()
	svc.memory = newPageMemory(dir)
	q, err := models.NewSearchQuery("bicicleta", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if d := svc.fetchSearch(svc.ctx, q); d.Err != nil {
		t.Fatal(d.Err)
	}
	svc.memory = newPageMemory(dir)
	d, ok := svc.RememberedSearch(q, "")
	if !ok || !d.FromCache || d.Result == nil || len(d.Result.Listings) == 0 {
		t.Fatalf("remembered = %+v, %v", d, ok)
	}
}

func searchFixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "olx", "parser", "testdata", "search_page.html"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
