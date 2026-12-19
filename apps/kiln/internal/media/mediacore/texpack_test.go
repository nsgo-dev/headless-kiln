package mediacore

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func TestDilateAlpha(t *testing.T) {
	// 7x7 transparent image with a single opaque red pixel at center (3, 3).
	src := image.NewNRGBA(image.Rect(0, 0, 7, 7))
	island := color.NRGBA{R: 220, G: 40, B: 80, A: 255}
	src.SetNRGBA(3, 3, island)

	out := mediatexpack.DilateAlpha(src, 2, 0)
	// Center island must be untouched.
	if got := out.NRGBAAt(3, 3); got != island {
		t.Fatalf("island pixel = %+v, want %+v", got, island)
	}
	// Pixels within Chebyshev distance <= 2 must inherit island RGB while keeping A=0.
	for y := range 7 {
		for x := range 7 {
			if x == 3 && y == 3 {
				continue
			}
			dist := max(absInt(x-3), absInt(y-3))
			got := out.NRGBAAt(x, y)
			if got.A != 0 {
				t.Errorf("(%d,%d) alpha = %d, want 0", x, y, got.A)
			}
			if dist <= 2 {
				if got.R != island.R || got.G != island.G || got.B != island.B {
					t.Errorf("(%d,%d) dist=%d rgb=(%d,%d,%d), want (%d,%d,%d)",
						x, y, dist, got.R, got.G, got.B, island.R, island.G, island.B)
				}
			} else {
				if got.R != 0 || got.G != 0 || got.B != 0 {
					t.Errorf("(%d,%d) dist=%d rgb=(%d,%d,%d), want (0,0,0)",
						x, y, dist, got.R, got.G, got.B)
				}
			}
		}
	}

	// Verify determinism on two competing islands.
	two := image.NewNRGBA(image.Rect(0, 0, 5, 1))
	two.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 0, B: 0, A: 255})
	two.SetNRGBA(4, 0, color.NRGBA{R: 0, G: 0, B: 200, A: 255})
	a := mediatexpack.DilateAlpha(two, 3, 0)
	b := mediatexpack.DilateAlpha(two, 3, 0)
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("DilateAlpha is not deterministic")
	}
	mid := a.NRGBAAt(2, 0)
	if mid.R != 100 || mid.B != 100 || mid.A != 0 {
		t.Fatalf("midpoint between red and blue islands = %+v, want {100 0 100 0}", mid)
	}
}
