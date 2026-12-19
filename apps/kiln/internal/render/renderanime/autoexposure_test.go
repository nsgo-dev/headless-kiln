package renderanime

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
)

// meanLuma returns the mean Rec. 709 luma of img in 8-bit units.
func meanLuma(img *image.RGBA) float64 {
	var sum float64
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			sum += 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
		}
	}
	return sum / float64(b.Dx()*b.Dy())
}

// TestAutoExposureBrightensDimScene checks that environment.autoExposure lifts a dim scene on both the 8-bit path (PostTarget) and the 16-bit path (CPU metering), that the two agree, and that frames are deterministic.
func TestAutoExposureBrightensDimScene(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "basic.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dim := strings.Replace(string(data), "intensity: 3", "intensity: 0.15", 1)
	dim = strings.Replace(dim, "ambientIntensity: 0.3", "ambientIntensity: 0.02", 1)
	auto := strings.Replace(dim, "  exposure: 1\n", "  exposure: 1\n  autoExposure:\n    minEV: -6\n    maxEV: 6\n", 1)
	if auto == dim {
		t.Fatal("autoExposure was not inserted")
	}
	render := func(src string, format string) *image.RGBA {
		t.Helper()
		s := newSession(t, buildScene(t, []byte(src), "auto.scene.yaml"), rendercore.Options{W: 64, H: 36, MSAA: 1, Format: format})
		cam, _ := s.Camera()
		if format == rendercore.FormatPNG16 {
			_, img8, _, err := s.Frame16(cam)
			if err != nil {
				t.Fatal(err)
			}
			return img8
		}
		img, _, err := s.Frame(cam)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	for _, format := range []string{rendercore.FormatPNG, rendercore.FormatPNG16} {
		fixed, adapted := meanLuma(render(dim, format)), meanLuma(render(auto, format))
		t.Logf("%s: fixed %.1f, auto %.1f", format, fixed, adapted)
		if adapted < fixed*1.5 {
			t.Errorf("%s: auto exposure mean luma %.1f, want well above fixed %.1f", format, adapted, fixed)
		}
	}
	a8, a16 := render(auto, rendercore.FormatPNG), render(auto, rendercore.FormatPNG16)
	if d := meanLuma(a8) - meanLuma(a16); d > 4 || d < -4 {
		t.Errorf("png and png16 auto exposure differ by %.1f in mean luma, want within 4", d)
	}
	if meanLuma(render(auto, rendercore.FormatPNG)) != meanLuma(a8) {
		t.Error("auto exposure frame is not deterministic")
	}
}
