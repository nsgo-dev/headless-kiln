package clitests4

import (
	"image"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestDenoiseCloserToReference path traces a small Cornell-style room, lit only by a point light and its interreflections, at 4 and 16 samples per pixel and measures each result's root-mean-square error over 8-bit sRGB channels against a 1024-sample reference (another seed). The default regression filter must cut the error of the À-Trous filter by at least a fifth, and both must beat the noisy render. Rendering twice must give the same bytes.
func TestDenoiseCloserToReference(t *testing.T) {
	scene := filepath.Join("testdata", "denoise-room.scene.yaml")
	dir := t.TempDir()
	render := func(name string, args ...string) *image.RGBA {
		out := filepath.Join(dir, name)
		args = append([]string{"render", scene, "-size", "128x72", "-renderer", "pathtrace", "-device", "cpu", "-o", out}, args...)
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d: %s", args, code, stderr)
		}
		return clitest1.ReadPNG(t, out)
	}
	ref := render("ref.png", "-spp", "1024", "-seed", "7")
	for _, spp := range []string{"4", "16"} {
		raw := rmse(render("raw"+spp+".png", "-spp", spp), ref)
		atrous := rmse(render("atrous"+spp+".png", "-spp", spp, "-denoise", "-denoise-filter", "atrous"), ref)
		got := render("regression"+spp+".png", "-spp", spp, "-denoise")
		regression := rmse(got, ref)
		t.Logf("-spp %s: RMSE noisy %.2f, atrous %.2f, regression %.2f", spp, raw, atrous, regression)
		if regression > 0.8*atrous {
			t.Errorf("-spp %s: regression RMSE %.2f is not at most 80%% of the À-Trous RMSE %.2f", spp, regression, atrous)
		}
		if atrous >= raw || regression >= raw {
			t.Errorf("-spp %s: denoised RMSE (atrous %.2f, regression %.2f) not below the noisy %.2f", spp, atrous, regression, raw)
		}
		again := render("again"+spp+".png", "-spp", spp, "-denoise")
		if string(again.Pix) != string(got.Pix) {
			t.Errorf("-spp %s -denoise: two renders differ", spp)
		}
	}
}

// rmse is the root-mean-square difference of a and b over their RGB channels, in 8-bit units.
func rmse(a, b *image.RGBA) float64 {
	var sum float64
	var n int
	for i := range a.Pix {
		if i%4 == 3 {
			continue
		}
		d := float64(a.Pix[i]) - float64(b.Pix[i])
		sum += d * d
		n++
	}
	return math.Sqrt(sum / float64(n))
}

// TestDenoiseFilterFlag checks that -denoise-filter takes only the known filters and only with -denoise.
func TestDenoiseFilterFlag(t *testing.T) {
	scene := filepath.Join("testdata", "denoise-room.scene.yaml")
	out := filepath.Join(t.TempDir(), "a.png")
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"-renderer", "pathtrace", "-spp", "1", "-denoise", "-denoise-filter", "atrous"}, clicore.ExitOK},
		{[]string{"-renderer", "pathtrace", "-spp", "1", "-denoise", "-denoise-filter", "regression"}, clicore.ExitOK},
		{[]string{"-renderer", "pathtrace", "-spp", "1", "-denoise", "-denoise-filter", "oidn"}, clicore.ExitUsage},
		{[]string{"-renderer", "pathtrace", "-spp", "1", "-denoise-filter", "atrous"}, clicore.ExitUsage},
		{[]string{"-denoise-filter", "atrous"}, clicore.ExitUsage},
	} {
		args := append([]string{"render", scene, "-size", "16x9", "-o", out}, tc.args...)
		if code, _, stderr := clitest1.RunCapture(t, args...); code != tc.want {
			t.Errorf("%v: exit %d, want %d: %s", tc.args, code, tc.want, stderr)
		}
	}
}
