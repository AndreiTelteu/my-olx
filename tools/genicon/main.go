// Command genicon renders the OLX Native application icon and
// writes it as a multi-size Windows .ico file at assets/app.ico.
//
// The artwork is drawn programmatically with the Go standard library image
// packages only (no network assets, no copied files): a rounded square in
// the Night Standard root black taken from internal/ui/theme.go (Root #0A0C0E)
// with a magnifier glyph in the theme accent (Accent #2563EB) whose lens
// doubles as the "O" of OLX.
//
// Usage (from the module root):
//
//	go run ./tools/genicon
//
// Sizes written: 16, 32, 48, 64, 128 and 256 px, all as uncompressed
// 32bpp BMP entries inside the ICO container (the format every Windows
// icon consumer, including Explorer's ExtractAssociatedIcon, supports).
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
)

// Palette (keep in sync with internal/ui DefaultTheme — "The Night Standard").
var (
	primary      = color.RGBA{R: 0x0A, G: 0x0C, B: 0x0E, A: 0xFF} // Theme.Root
	lensInterior = color.RGBA{R: 0x14, G: 0x1A, B: 0x20, A: 0xFF} // Theme.Card (lens glass)
	glyph        = color.RGBA{R: 0x25, G: 0x63, B: 0xEB, A: 0xFF} // Theme.Accent
)

var sizes = []int{16, 32, 48, 64, 128, 256}

// supersample factor per rendered size: heavy AA for small sizes, a
// bounded one for 256 px so the render stays fast and allocation-friendly.
func supersample(s int) int {
	if s <= 64 {
		return 4
	}
	return 3
}

func main() {
	out := filepath.Join("assets", "app.ico")
	if err := writeICO(out); err != nil {
		fmt.Fprintf(os.Stderr, "genicon: %v\n", err)
		os.Exit(1)
	}
	st, _ := os.Stat(out)
	fmt.Printf("genicon: wrote %s (%d bytes), %d sizes: %v\n", out, st.Size(), len(sizes), sizes)
}

// glyphGeometry describes the magnifier glyph in relative canvas units
// (0..1 of the icon side). The lens ring is the "O"; the handle extends
// toward the bottom-right corner.
type glyphGeometry struct {
	lensCx, lensCy float64 // lens center
	lensOuterR     float64 // outer radius of the ring stroke
	stroke         float64 // glyph stroke width (ring + handle)
	handleFrom     float64 // handle start distance from lens center (fraction of lensOuterR)
	handleTo       float64 // handle end distance from lens center
}

// geom scales the glyph geometry to the canvas being drawn (the
// supersampled canvas, not the output size). Small icon sizes get a
// slightly thicker stroke so the glyph stays legible at 16/32 px.
func geom(canvas, size int) glyphGeometry {
	f := func(v float64) float64 { return v * float64(canvas) }
	// Lens sits slightly up-left so the handle reaches the corner.
	stroke := 0.055
	handleLen := 0.24
	if size <= 32 {
		stroke, handleLen = 0.075, 0.26
	}
	return glyphGeometry{
		lensCx: f(0.44), lensCy: f(0.44),
		lensOuterR: f(0.28),
		stroke:     f(stroke),
		handleFrom: f(0.28) * 0.85,
		handleTo:   f(0.28) + f(handleLen),
	}
}

const cornerDir = math.Pi / 4 // handle direction: down-right

// renderSize draws the icon at s*s pixels using s2*s2 supersampling.
func renderSize(s int) image.Image {
	s2 := supersample(s)
	big := s * s2
	bg := roundedSquare(big, s2)
	drawGlyph(bg, geom(big, s), s2)
	return downscale(bg, s2)
}

// roundedSquare returns a canvas filled with the brand green rounded
// square (corner radius = 22% of the side), transparent elsewhere.
func roundedSquare(n, s2 int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, n, n))
	r := 0.22 * float64(n)
	half := float64(n) / 2
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			d := sdRoundRect(float64(x)+0.5, float64(y)+0.5, half, half, half-r, half-r, r)
			if d <= 0 {
				m.SetRGBA(x, y, primary)
			}
		}
	}
	return m
}

// drawGlyph paints the white magnifier (ring = "O" + handle) over bg,
// tinting the lens interior with the glass color.
func drawGlyph(m *image.RGBA, g glyphGeometry, s2 int) {
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			dx, dy := px-g.lensCx, py-g.lensCy
			dl := math.Hypot(dx, dy)
			dh := sdSegment(px, py, g.lensCx, g.lensCy, cornerDir, g.handleFrom, g.handleTo)
			switch {
			case dl < g.lensOuterR-g.stroke:
				m.SetRGBA(x, y, lensInterior) // lens glass
			case dl <= g.lensOuterR+g.stroke, dh <= g.stroke/2:
				m.SetRGBA(x, y, glyph)
			}
		}
	}
}

// sdRoundRect is the signed distance of (x,y) to a rounded rectangle
// centered at (cx,cy) with half-extents (hx,hy) and corner radius r.
// Negative inside, positive outside.
func sdRoundRect(x, y, cx, cy, hx, hy, r float64) float64 {
	qx, qy := math.Abs(x-cx)-hx, math.Abs(y-cy)-hy
	mx, my := math.Max(qx, 0), math.Max(qy, 0)
	return math.Hypot(mx, my) + math.Min(math.Max(qx, qy), 0) - r
}

// sdSegment is the signed distance from (x,y) to the segment starting at
// (sx,sy) in direction dir (radians), from t0 to t1 along that direction.
func sdSegment(x, y, sx, sy, dir, t0, t1 float64) float64 {
	ux, uy := math.Cos(dir), math.Sin(dir)
	t := (x-sx)*ux + (y-sy)*uy
	t = math.Min(math.Max(t, t0), t1)
	return math.Hypot(x-(sx+t*ux), y-(sy+t*uy))
}

// downscale averages each block of s2*s2 pixels into one output pixel,
// treating transparent pixels as zero-weight so edges stay crisp.
func downscale(m *image.RGBA, s2 int) image.Image {
	n := m.Bounds().Max.X / s2
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var r, g, b, a, w int
			for dy := 0; dy < s2; dy++ {
				for dx := 0; dx < s2; dx++ {
					c := m.RGBAAt(x*s2+dx, y*s2+dy)
					if c.A == 0 {
						continue
					}
					r += int(c.R)
					g += int(c.G)
					b += int(c.B)
					a += int(c.A)
					w++
				}
			}
			if w == 0 {
				continue
			}
			out.SetRGBA(x, y, color.RGBA{
				R: uint8(r / w), G: uint8(g / w), B: uint8(b / w), A: uint8(a / w),
			})
		}
	}
	return out
}

// --- ICO container (BMP entries, 32bpp BGRA + AND mask) ---

func writeICO(path string) error {
	entries := make([][]byte, len(sizes))
	for i, s := range sizes {
		img, ok := renderSize(s).(*image.RGBA)
		if !ok {
			return fmt.Errorf("render %d: unexpected image type", s)
		}
		entries[i] = bmpEntry(img)
	}

	var buf bytes.Buffer
	total := 6 + 16*len(entries)
	for _, e := range entries {
		total += len(e)
	}
	buf.Grow(total)

	var hdr [6]byte // ICONDIR: reserved=0, type=1 (icon), count
	binary.LittleEndian.PutUint16(hdr[2:], 1)
	binary.LittleEndian.PutUint16(hdr[4:], uint16(len(entries)))
	buf.Write(hdr[:])

	offset := 6 + 16*len(entries)
	for i, s := range sizes {
		var e [16]byte
		if s == 256 {
			e[0], e[1] = 0, 0 // 0 means 256
		} else {
			e[0], e[1] = byte(s), byte(s)
		}
		e[2], e[3] = 0, 0 // palette colors, reserved
		binary.LittleEndian.PutUint16(e[4:], 1)
		binary.LittleEndian.PutUint16(e[6:], 32)
		binary.LittleEndian.PutUint32(e[8:], uint32(len(entries[i])))
		binary.LittleEndian.PutUint32(e[12:], uint32(offset))
		buf.Write(e[:])
		offset += len(entries[i])
	}
	for _, e := range entries {
		buf.Write(e)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// bmpEntry encodes img as the BITMAPINFOHEADER + XOR (BGRA, bottom-up) +
// AND mask payload of one ICO directory entry.
func bmpEntry(img *image.RGBA) []byte {
	w := img.Bounds().Max.X
	h := img.Bounds().Max.Y
	xorLen := w * h * 4
	maskStride := ((w + 31) / 32) * 4 // dword-padded
	maskLen := maskStride * h

	buf := make([]byte, 40+xorLen+maskLen)

	// BITMAPINFOHEADER (biHeight is doubled: XOR + AND planes).
	binary.LittleEndian.PutUint32(buf[0:], 40)
	binary.LittleEndian.PutUint32(buf[4:], uint32(w))
	binary.LittleEndian.PutUint32(buf[8:], uint32(2*h))
	binary.LittleEndian.PutUint16(buf[12:], 1)
	binary.LittleEndian.PutUint16(buf[14:], 32)
	// compression BI_RGB, rest zero.

	// XOR plane: BGRA, bottom-up.
	for y := 0; y < h; y++ {
		row := buf[40+(h-1-y)*w*4:]
		for x := 0; x < w; x++ {
			c := img.RGBAAt(x, y)
			row[x*4+0] = c.B
			row[x*4+1] = c.G
			row[x*4+2] = c.R
			row[x*4+3] = c.A
		}
	}
	// AND mask: all zeros (alpha comes from the 32bpp XOR plane).
	return buf
}
