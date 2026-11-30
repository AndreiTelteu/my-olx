package imgcache

// Stage-6 performance benchmarks for the pure (offline) parts of the
// image pipeline: decode and scale, the per-image work every worker
// does. They exist to ground the frame/memory estimates in the stage-6
// report, not to gate anything. The HTTP and disk parts are covered by
// the correctness tests; a burst benchmark for the throttled disk
// cleanup lives below (scaleFitBurst).

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"strconv"
	"testing"
	"time"
)

// gradientImage builds a w×h test image with smooth variation, close
// enough to photographic content for scaling cost purposes.
func gradientImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.NRGBA{
				R: uint8(x * 255 / w),
				G: uint8(y * 255 / h),
				B: uint8((x + y) * 255 / (w + h)),
				A: 255,
			})
		}
	}
	return img
}

// jpegBytes encodes img as a medium-quality JPEG (the format the real
// CDN serves dominates; the decoder sniffs, so the exact format only
// changes the decode cost, which is the point).
func jpegBytes(tb testing.TB, img image.Image, q int) []byte {
	tb.Helper()
	var w bytes.Buffer
	if err := jpeg.Encode(&w, img, &jpeg.Options{Quality: q}); err != nil {
		tb.Fatalf("encode jpeg: %v", err)
	}
	return w.Bytes()
}

// BenchmarkScaleFitThumb measures the per-card-thumbnail scaling: a
// ~512×512 CDN variant into the 192×112 physical thumb box (cover).
func BenchmarkScaleFitThumb(b *testing.B) {
	src := gradientImage(512, 512)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		scaleFit(src, 192, 112, true)
	}
}

// BenchmarkScaleFitGallery measures the per-gallery-image scaling: a
// ~1024×1024 source into the 720×450 physical gallery box (contain).
func BenchmarkScaleFitGallery(b *testing.B) {
	src := gradientImage(1024, 1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		scaleFit(src, 720, 450, false)
	}
}

// BenchmarkDecodeJPEG50KB measures the decode half of the worker job
// on a ~50 KB JPEG (the typical CDN thumbnail size observed).
func BenchmarkDecodeJPEG50KB(b *testing.B) {
	raw := jpegBytes(b, gradientImage(640, 640), 70)
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := decode(raw); err != nil {
			b.Fatalf("decode: %v", err)
		}
	}
}

// BenchmarkDiskCleanupScan measures one full disk-cap maintenance scan
// over a directory with 40 cached files (a realistic first page). This
// is the cost the stage-6 throttle avoids repeating after every single
// write in a burst.
func BenchmarkDiskCleanupScan(b *testing.B) {
	dir := b.TempDir()
	s := &Store{opts: resolved{dir: dir, maxDiskBytes: 512 << 10, now: time.Now}}
	for n := 0; n < 40; n++ {
		s.diskWrite("https://cdn.example/img-"+strconv.Itoa(n), testPNG(192, 112))
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.cleanupDiskLocked()
	}
}

// BenchmarkDiskWriteBurst measures a realistic result-page burst: ~40
// thumbnail writes back to back, each followed by the (throttled)
// disk-cap maintenance. With the stage-6 throttle the whole burst does
// at most one full directory scan per cleanupEveryWrites writes.
func BenchmarkDiskWriteBurst(b *testing.B) {
	for i := 0; i < b.N; i++ {
		dir := b.TempDir()
		s := &Store{opts: resolved{dir: dir, maxDiskBytes: 512 << 10, now: time.Now}}
		b.StartTimer()
		for n := 0; n < 40; n++ {
			s.diskWrite("https://cdn.example/img-"+strconv.Itoa(n), testPNG(192, 112))
		}
		b.StopTimer()
		os.RemoveAll(dir)
	}
}
