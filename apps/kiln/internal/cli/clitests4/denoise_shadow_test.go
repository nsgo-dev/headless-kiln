package clitests4

import (
	"image"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestDenoiseKeepsShadowEdges checks that -denoise keeps a sun shadow on a flat floor, which the G-buffer guiding the filter cannot see: the shadowed/lit luminance ratio of the denoised low-sample render must stay close to a high-sample reference.
func TestDenoiseKeepsShadowEdges(t *testing.T) {
	scene := filepath.Join("testdata", "shadow-edge.scene.yaml")
	dir := t.TempDir()
	render := func(name string, args ...string) *image.RGBA {
		out := filepath.Join(dir, name)
		args = append([]string{"render", scene, "-size", "128x72", "-renderer", "pathtrace", "-o", out}, args...)
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d: %s", args, code, stderr)
		}
		return clitest1.ReadPNG(t, out)
	}
	ref := render("ref.png", "-spp", "256")
	// Both regions lie on the floor: one inside the box's shadow, one in open sunlight.
	shadow := image.Rect(53, 13, 67, 19)
	lit := image.Rect(88, 30, 108, 50)
	want := meanLuma(ref, shadow) / meanLuma(ref, lit)
	if want > 0.85 {
		t.Fatalf("reference shadow/lit ratio %.3f: the scene no longer casts a clear shadow into the sampled region", want)
	}
	for _, spp := range []string{"4", "16", "64"} {
		got := render("dn"+spp+".png", "-spp", spp, "-denoise")
		ratio := meanLuma(got, shadow) / meanLuma(got, lit)
		if d := ratio - want; d > 0.08 || d < -0.08 {
			t.Errorf("-spp %s -denoise: shadow/lit ratio %.3f, reference %.3f", spp, ratio, want)
		}
	}
}

func meanLuma(img *image.RGBA, r image.Rectangle) float64 {
	var sum float64
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			sum += 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
		}
	}
	return sum / float64(r.Dx()*r.Dy())
}
