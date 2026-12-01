package client_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"olxnative/internal/olx/client"
)

// The fixtures are real captures from the ratings CDN, observed live
// 2026-12-01 for seller "Keserii" (uuid c3fef2b0-d417-468a-afe1-06eb7
// -2339453): the score summary of the "Vânzător" cluster and the first
// page of the received ratings.
const (
	kUUID   = "c3fef2b0-d417-468a-afe1-06eb72339453"
	cluster = "6c294204-d2aa-4e1d-a8fd-da636cc3c128"
)

func readRatingFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return string(b)
}

// newRatingServer wires an httptest server that answers the two
// endpoints with the captured fixtures and records every request path.
func newRatingServer(t *testing.T, clustersBody, reviewsBody string) (*httptest.Server, *[]string) {
	t.Helper()
	var paths []string
	mux := http.NewServeMux()
	mux.HandleFunc("/ratings/v1/public/olxro/user/"+kUUID+"/eligibleClusters", func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.String())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(clustersBody))
	})
	mux.HandleFunc("/ratings/v2/public/olxro/user/"+kUUID+"/receivedRatings", func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.String())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(reviewsBody))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &paths
}

func newRatingTestClient(t *testing.T, baseURL string) *client.RatingClient {
	t.Helper()
	return client.NewRatingClient(client.RatingOptions{
		BaseURL:    baseURL,
		RequestGap: time.Millisecond,
		UserAgent:  "OLXNative/test",
	})
}

func TestRatingSellerScoreGolden(t *testing.T) {
	srv, _ := newRatingServer(t,
		readRatingFixture(t, "rating_clusters_keserii.json"),
		readRatingFixture(t, "rating_reviews_keserii.json"))
	rc := newRatingTestClient(t, srv.URL)
	r, err := rc.SellerRating(context.Background(), kUUID)
	if err != nil {
		t.Fatalf("SellerRating: %v", err)
	}
	if r.ZeroRating {
		t.Fatal("captured seller has scores, ZeroRating must be false")
	}
	if r.ClusterUUID != cluster {
		t.Errorf("ClusterUUID = %q, want the captured cluster", r.ClusterUUID)
	}
	if r.Score != 5.0 {
		t.Errorf("Score = %v, want 5.0", r.Score)
	}
	if r.TotalCount != 2 || r.ValidCount != 2 || r.DeletedCount != 0 {
		t.Errorf("counts = %d/%d/%d, want 2/2/0", r.TotalCount, r.ValidCount, r.DeletedCount)
	}
	if r.Stars[5] != 2 || r.Stars[4] != 0 || r.Stars[1] != 0 {
		t.Errorf("star distribution = %v, want stars_5=2 rest 0", r.Stars)
	}
	if len(r.Tags) != 2 || r.Tags[0].Name != "Produsul este conform descrierii" || !r.Tags[0].Positive || r.Tags[0].Quantity != 1 {
		t.Errorf("tags = %+v", r.Tags)
	}
}

func TestRatingReviewsGolden(t *testing.T) {
	srv, paths := newRatingServer(t,
		readRatingFixture(t, "rating_clusters_keserii.json"),
		readRatingFixture(t, "rating_reviews_keserii.json"))
	rc := newRatingTestClient(t, srv.URL)
	p, err := rc.SellerReviews(context.Background(), kUUID, cluster, 0, 0)
	if err != nil {
		t.Fatalf("SellerReviews: %v", err)
	}
	if p.TotalCount != 2 || len(p.Entries) != 2 || p.Offset != 0 {
		t.Fatalf("page = %+v, want totalCount 2, two entries, offset 0", p)
	}
	first := p.Entries[0]
	if first.Stars != 5 || first.BuyerName != "Denisia" ||
		first.AdTitle != "Trusa medicala model Adinish" || !first.Verified || first.Deleted {
		t.Errorf("first entry = %+v", first)
	}
	if first.PlacedAt.Equal(time.Time{}) {
		t.Error("placedAt must come from the captured millisecond date")
	}
	second := p.Entries[1]
	if len(second.Tags) != 2 || second.Tags[1].Name != "Preț corect" {
		t.Errorf("second entry tags = %+v", second.Tags)
	}
	// the request must carry the cluster filter and the default page
	// size the live site uses (limit=20)
	if len(*paths) != 1 {
		t.Fatalf("paths = %v", *paths)
	}
	if !strings.Contains((*paths)[0], "filterByCategoryClusterUUID="+cluster) {
		t.Errorf("request lost the cluster filter: %s", (*paths)[0])
	}
	if !strings.Contains((*paths)[0], "offset=0") || !strings.Contains((*paths)[0], "limit=20") {
		t.Errorf("request lost pagination: %s", (*paths)[0])
	}
}

func TestRatingZeroSeller(t *testing.T) {
	srv, _ := newRatingServer(t,
		`{"clusters":[{"uuid":"6c294204-d2aa-4e1d-a8fd-da636cc3c128","name":"Vânzător","allowStandaloneRating":false,"type":"pay_and_ship"}]}`,
		`{"totalCount":0,"entries":[]}`)
	rc := newRatingTestClient(t, srv.URL)
	r, err := rc.SellerRating(context.Background(), kUUID)
	if err != nil {
		t.Fatalf("SellerRating: %v", err)
	}
	if !r.ZeroRating || r.Score != 0 || r.TotalCount != 0 {
		t.Errorf("seller without scores must be an honest ZeroRating, got %+v", r)
	}
}

func TestRatingReviewsEmptyPage(t *testing.T) {
	srv, _ := newRatingServer(t,
		`{"clusters":[{"uuid":"6c294204-d2aa-4e1d-a8fd-da636cc3c128","name":"Vânzător","allowStandaloneRating":false,"type":"pay_and_ship"}]}`,
		`{"totalCount":0,"entries":[]}`)
	rc := newRatingTestClient(t, srv.URL)
	p, err := rc.SellerReviews(context.Background(), kUUID, cluster, 0, 0)
	if err != nil {
		t.Fatalf("SellerReviews: %v", err)
	}
	if p.TotalCount != 0 || len(p.Entries) != 0 {
		t.Errorf("empty list must stay empty, got %+v", p)
	}
}

func TestRatingRefusesForeignHost(t *testing.T) {
	rc := newRatingTestClient(t, "https://rating-cdn.css.olx.io")
	_, err := rc.SellerRating(context.Background(), "https://example.com/evil")
	if err == nil {
		t.Fatal("a URL in the uuid position must not become a second request target")
	}
}

func TestRatingComment(t *testing.T) {
	srv, _ := newRatingServer(t,
		readRatingFixture(t, "rating_clusters_keserii.json"),
		`{"totalCount":1,"entries":[{"adTitle":"A","ratingUUID":"r1","placedDate":1743244669000,"stars":4,"buyerName":"B","verified":true,"deleted":false,"tags":[],"comment":"  Foarte OK, recomand.  ","commentEdited":true}]}`)
	rc := newRatingTestClient(t, srv.URL)
	p, err := rc.SellerReviews(context.Background(), kUUID, cluster, 0, 0)
	if err != nil {
		t.Fatalf("SellerReviews: %v", err)
	}
	if len(p.Entries) != 1 {
		t.Fatalf("entries = %d", len(p.Entries))
	}
	e := p.Entries[0]
	if e.Comment != "Foarte OK, recomand." {
		t.Errorf("Comment = %q", e.Comment)
	}
	if !e.CommentEdited {
		t.Error("CommentEdited must survive parsing")
	}
}
