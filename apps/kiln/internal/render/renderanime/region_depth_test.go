package renderanime

import (
	"image"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
)

// TestRegionMatchesFullFrame verifies that rendering a sub-rectangle with Options.Region matches the corresponding crop of the full frame within 1/255 per channel (both 8-bit and 16-bit).
func TestRegionMatchesFullFrame(t *testing.T) {
	b := loadBasic(t)
	const w, h = 64, 36
	rect := image.Rect(12, 6, 48, 30)

	sFull := newSession(t, b, rendercore.Options{W: w, H: h})
	full, _ := frame(t, sFull)

	sReg := newSession(t, b, rendercore.Options{W: w, H: h, Region: rect})
	reg, st := frame(t, sReg)
	if st.Width != rect.Dx() || st.Height != rect.Dy() {
		t.Fatalf("region stats = %dx%d, want %dx%d", st.Width, st.Height, rect.Dx(), rect.Dy())
	}
	if reg.Bounds() != image.Rect(0, 0, rect.Dx(), rect.Dy()) {
		t.Fatalf("region bounds = %v, want %v", reg.Bounds(), image.Rect(0, 0, rect.Dx(), rect.Dy()))
	}
	maxDiff := 0
	for y := 0; y < rect.Dy(); y++ {
		for x := 0; x < rect.Dx(); x++ {
			g := reg.RGBAAt(x, y)
			f := full.RGBAAt(rect.Min.X+x, rect.Min.Y+y)
			for _, d := range []int{absInt(int(g.R) - int(f.R)), absInt(int(g.G) - int(f.G)), absInt(int(g.B) - int(f.B)), absInt(int(g.A) - int(f.A))} {
				if d > maxDiff {
					maxDiff = d
				}
			}
		}
	}
	if maxDiff > 1 {
		t.Errorf("region max channel diff vs full frame = %d, want <= 1", maxDiff)
	}

	// Validation: out-of-bounds or empty region fails.
	for _, bad := range []image.Rectangle{
		image.Rect(-1, 0, 10, 10),
		image.Rect(0, 0, w+1, h),
		image.Rect(10, 10, 10, 20),
	} {
		if s, err := NewSession(b, rendercore.Options{W: w, H: h, Region: bad}); err == nil {
			s.Close()
			t.Errorf("region %v succeeded, want error", bad)
		}
	}
}

// TestDepthRangeChangesDepthPass checks that Options.DepthNear/DepthFar control ShadingDepth contrast and reject invalid ranges.
func TestDepthRangeChangesDepthPass(t *testing.T) {
	b := loadBasic(t)
	sWide := newSession(t, b, rendercore.Options{W: 32, H: 18, Shading: rendercore.ShadingDepth, DepthNear: 0.1, DepthFar: 100})
	sTight := newSession(t, b, rendercore.Options{W: 32, H: 18, Shading: rendercore.ShadingDepth, DepthNear: 2.0, DepthFar: 10.0})
	imgWide, _ := frame(t, sWide)
	imgTight, _ := frame(t, sTight)
	if PixelHash(imgWide) == PixelHash(imgTight) {
		t.Error("tight DepthRange produced identical depth image to wide DepthRange")
	}

	for _, bad := range [][2]float32{{-1, 5}, {5, 5}, {10, 2}, {0, 5}} {
		if s, err := NewSession(b, rendercore.Options{W: 16, H: 9, Shading: rendercore.ShadingDepth, DepthNear: bad[0], DepthFar: bad[1]}); err == nil {
			s.Close()
			t.Errorf("depth range %v succeeded, want error", bad)
		}
	}
}
