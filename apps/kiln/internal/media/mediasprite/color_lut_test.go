package mediasprite

import (
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

func TestColorLUTNeutralIdentityRoundTrip(t *testing.T) {
	opts := mediatrimsheet.DefaultColorGradeOptions()
	opts.Preset = mediatrimsheet.LUTPresetNeutral
	opts.Size = 16

	lut, err := mediatrimsheet.GenerateColorLUT(opts)
	if err != nil {
		t.Fatalf("GenerateColorLUT neutral: %v", err)
	}

	// Build a diverse test image covering corners, midtones, gradients and varying alpha.
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / 31),
				G: uint8((y * 255) / 31),
				B: uint8(((x + y) * 255) / 62),
				A: uint8(128 + (x*127)/31),
			})
		}
	}

	dst := lut.ApplyImage(src)
	if dst.Bounds() != src.Bounds() {
		t.Fatalf("bounds mismatch: got %v, want %v", dst.Bounds(), src.Bounds())
	}
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			sc := src.NRGBAAt(x, y)
			dc := dst.NRGBAAt(x, y)
			if absDiffU8(sc.R, dc.R) > 1 || absDiffU8(sc.G, dc.G) > 1 || absDiffU8(sc.B, dc.B) > 1 {
				t.Fatalf("pixel (%d,%d) neutral round-trip drift > 1/255: src=%v dst=%v", x, y, sc, dc)
			}
			if sc.A != dc.A {
				t.Fatalf("pixel (%d,%d) alpha not preserved: src=%d dst=%d", x, y, sc.A, dc.A)
			}
		}
	}
}

func absDiffU8(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}
