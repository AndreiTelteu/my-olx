package parser

// Stage-6 performance benchmark for the pure parser on the golden
// search fixture (offline, byte-for-byte the same input the tests
// pin). Grounds the stage-6 report: the whole page parse runs on a
// worker goroutine before any UI thread sees it.

import (
	"os"
	"testing"
)

func benchmarkGolden(tb testing.TB) []byte {
	tb.Helper()
	raw, err := os.ReadFile("testdata/search_page.html")
	if err != nil {
		tb.Fatalf("golden fixture: %v", err)
	}
	return raw
}

func BenchmarkParseSearchGolden(b *testing.B) {
	raw := benchmarkGolden(b)
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParseSearch(raw, "https://www.olx.ro/oferte/q-bicicleta/"); err != nil {
			b.Fatalf("parse: %v", err)
		}
	}
}

func BenchmarkParseFiltersGolden(b *testing.B) {
	raw := benchmarkGolden(b)
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParseFilters(raw); err != nil {
			b.Fatalf("parse filters: %v", err)
		}
	}
}
