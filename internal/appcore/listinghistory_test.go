package appcore

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"olxnative/internal/olx/models"
)

func historyDetail(id string, numeric int64, price float64) models.ListingDetail {
	return models.ListingDetail{
		ListingSummary: models.ListingSummary{
			ID: id, NumericID: numeric, Title: "SSD test",
			Price: price, Currency: "RON", PriceDisplay: "1 200 lei",
			URL: "https://www.olx.ro/d/oferta/ssd-" + id + ".html",
		},
		Description: "Descriere originală.",
		Parameters:  []models.Parameter{{Key: "Capacitate", Value: "1 TB"}},
	}
}

func TestListingHistoryRecordsOnlyChanges(t *testing.T) {
	dir := t.TempDir()
	h := NewListingHistory(dir)

	if ok, err := h.Record(historyDetail("IDa1b2c", 42, 1200)); err != nil || !ok {
		t.Fatalf("first record: ok=%v err=%v", ok, err)
	}
	// Same data again: no snapshot.
	if ok, err := h.Record(historyDetail("IDa1b2c", 42, 1200)); err != nil || ok {
		t.Fatalf("unchanged re-record must be skipped: ok=%v err=%v", ok, err)
	}
	// Price change: recorded.
	d := historyDetail("IDa1b2c", 42, 1100)
	d.PriceDisplay = "1 100 lei"
	if ok, err := h.Record(d); err != nil || !ok {
		t.Fatalf("price change: ok=%v err=%v", ok, err)
	}
	// A description-only change is also a snapshot (collected now,
	// rendered later).
	d2 := historyDetail("IDa1b2c", 42, 1100)
	d2.Description = "Descriere revizuită."
	if ok, err := h.Record(d2); err != nil || !ok {
		t.Fatalf("description change: ok=%v err=%v", ok, err)
	}
	// A specification change too.
	d3 := historyDetail("IDa1b2c", 42, 1100)
	d3.Parameters = []models.Parameter{{Key: "Capacitate", Value: "2 TB"}}
	if ok, err := h.Record(d3); err != nil || !ok {
		t.Fatalf("parameter change: ok=%v err=%v", ok, err)
	}

	if got := len(h.Snapshots("IDa1b2c", 0)); got != 4 {
		t.Fatalf("snapshots = %d, want 4", got)
	}
	pts := h.Points("IDa1b2c", 0)
	if len(pts) != 4 || pts[0].Price != 1200 || pts[1].Price != 1100 {
		t.Fatalf("price points wrong: %+v", pts)
	}
	// An ad recorded without a short code is keyed by its numeric id.
	noID := historyDetail("", 42, 500)
	if ok, err := h.Record(noID); err != nil || !ok {
		t.Fatalf("numeric-keyed record: %v", err)
	}
	if pts2 := h.Points("", 42); len(pts2) != 1 {
		t.Fatalf("numeric lookup failed: %d points", len(pts2))
	}
	// Unknown ad: no history, no error.
	if pts := h.Points("IDzzz", 0); pts != nil {
		t.Fatalf("unknown ad must have no points: %+v", pts)
	}
}

func TestListingHistoryPersistsAcrossStores(t *testing.T) {
	dir := t.TempDir()
	h := NewListingHistory(dir)
	d := historyDetail("IDa1b2c", 42, 1200)
	if ok, err := h.Record(d); err != nil || !ok {
		t.Fatalf("record: %v", err)
	}
	time.Sleep(10 * time.Millisecond)
	d.Price = 1000
	if ok, err := h.Record(d); err != nil || !ok {
		t.Fatalf("record 2: %v", err)
	}

	h2 := NewListingHistory(dir)
	if got := len(h2.Snapshots("IDa1b2c", 0)); got != 2 {
		t.Fatalf("restored snapshots = %d, want 2", got)
	}
	// The restored store keeps deduping against the last snapshot.
	if ok, err := h2.Record(d); err != nil || ok {
		t.Fatalf("restored dedupe failed: ok=%v err=%v", ok, err)
	}
}

func TestListingHistoryCapsPerListing(t *testing.T) {
	dir := t.TempDir()
	h := NewListingHistory(dir)
	for i := 0; i < historyMaxPerListing+10; i++ {
		d := historyDetail("IDa1b2c", 42, float64(100+i))
		if ok, err := h.Record(d); err != nil || !ok {
			t.Fatalf("record %d: ok=%v err=%v", i, ok, err)
		}
	}
	snaps := h.Snapshots("IDa1b2c", 0)
	if len(snaps) != historyMaxPerListing {
		t.Fatalf("cap failed: %d snapshots", len(snaps))
	}
	// The oldest were dropped, the newest kept, in order.
	if snaps[len(snaps)-1].Price != float64(100+historyMaxPerListing+9) {
		t.Fatalf("newest snapshot lost: %+v", snaps[len(snaps)-1])
	}
}

func TestListingHistoryCorruptFileBackedUpAndReset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, historyFileName)
	if err := os.WriteFile(path, []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := NewListingHistory(dir)
	if pts := h.Points("IDa1b2c", 0); pts != nil {
		t.Fatal("corrupt file must reset the store")
	}
	matches, _ := filepath.Glob(filepath.Join(dir, historyFileName+".corrupt-*.json"))
	if len(matches) != 1 {
		t.Fatalf("corrupt file must be backed up, matches = %v", matches)
	}
	// The store keeps working over the reset state.
	if ok, err := h.Record(historyDetail("IDa1b2c", 1, 10)); err != nil || !ok {
		t.Fatalf("record after reset: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("document must be rewritten after reset: %v", err)
	}
}
