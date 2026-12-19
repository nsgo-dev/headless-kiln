package renderpasses

import (
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestFalseColor(t *testing.T) {
	mid := rendercore.ApplyFalseColor(math3d.Vec3{X: 0.18, Y: 0.18, Z: 0.18}, 1.0)
	if math.Abs(float64(mid.X-0.5)) > 1e-3 || math.Abs(float64(mid.Y-0.5)) > 1e-3 || math.Abs(float64(mid.Z-0.5)) > 1e-3 {
		t.Fatalf("18%% grey false color = %v, want ~0.5 grey", mid)
	}
	clip := rendercore.ApplyFalseColor(math3d.Vec3{X: 100, Y: 100, Z: 100}, 1.0)
	if clip.X < 0.99 || clip.Y < 0.99 || clip.Z < 0.99 {
		t.Fatalf("clipped false color = %v, want white", clip)
	}
	lin := &LinearImage{Width: 2, Height: 1, Pix: []float32{0, 0, 0, 1, 0.18, 0.18, 0.18, 1}}
	img := FalseColorImage(lin, 1.0)
	if img.RGBAAt(0, 0) != (color.RGBA{0, 0, 0, 255}) {
		t.Fatalf("zero radiance pixel = %v, want black", img.RGBAAt(0, 0))
	}
	if c := img.RGBAAt(1, 0); c.R < 120 || c.R > 135 {
		t.Fatalf("18%% grey pixel = %v, want ~128", c)
	}
}
