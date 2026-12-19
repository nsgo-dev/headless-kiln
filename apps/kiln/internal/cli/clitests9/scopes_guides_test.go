package clitests9

import (
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestScopesModesCLI(t *testing.T) {
	dir := t.TempDir()

	// Create a synthetic colorful PNG for scope mode tests.
	srcPath := filepath.Join(dir, "bars.png")
	src := image.NewRGBA(image.Rect(0, 0, 48, 24))
	for y := range 24 {
		for x := range 48 {
			switch x / 16 {
			case 0:
				src.SetRGBA(x, y, color.RGBA{R: 230, G: 40, B: 40, A: 255})
			case 1:
				src.SetRGBA(x, y, color.RGBA{R: 40, G: 210, B: 60, A: 255})
			default:
				src.SetRGBA(x, y, color.RGBA{R: 50, G: 90, B: 235, A: 255})
			}
		}
	}
	if err := mediaexr.WritePNG(srcPath, src); err != nil {
		t.Fatal(err)
	}

	// Invalid mode rejected with ExitUsage.
	if code, _, _ := clitest1.RunCapture(t, "scopes", srcPath, "-mode", "bogus", "-o", filepath.Join(dir, "bad.png")); code != clicore.ExitUsage {
		t.Errorf("scopes -mode bogus: want exit %d, got %d", clicore.ExitUsage, code)
	}

	// Default mode (histogram) + waveform + parade + vectorscope + all.
	seenHashes := map[string]string{}
	for _, tc := range []struct {
		name     string
		args     []string
		wantMode string
		w, h     int
	}{
		{"default", []string{}, "histogram", 512, 256},
		{"waveform", []string{"-mode", "waveform"}, "waveform", 512, 256},
		{"parade", []string{"-mode", "parade"}, "parade", 512, 256},
		{"vectorscope", []string{"-mode", "vectorscope"}, "vectorscope", 512, 256},
		{"all", []string{"-mode", "all"}, "all", 1024, 512},
	} {
		outPath := filepath.Join(dir, "scope-"+tc.name+".png")
		cmd := append([]string{"scopes", srcPath, "-o", outPath, "-json"}, tc.args...)
		code, stdout, stderr := clitest1.RunCapture(t, cmd...)
		if code != clicore.ExitOK {
			t.Fatalf("scopes %s: exit %d, stderr=%s", tc.name, code, stderr)
		}
		var doc clitintmask.ScopesResult
		clitest1.DecodeOne(t, stdout, &doc)
		if doc.Mode != tc.wantMode {
			t.Errorf("scopes %s: mode=%q, want %q", tc.name, doc.Mode, tc.wantMode)
		}
		img := clitest2.DecodePNGFile(t, outPath)
		if img.Bounds().Dx() != tc.w || img.Bounds().Dy() != tc.h {
			t.Errorf("scopes %s: dims=%v, want %dx%d", tc.name, img.Bounds(), tc.w, tc.h)
		}
		sum := sha256.Sum256(img.Pix)
		h := hex.EncodeToString(sum[:])
		if prev, dup := seenHashes[h]; dup {
			t.Errorf("scopes %s produced identical image to %s", tc.name, prev)
		}
		seenHashes[h] = tc.name
	}
}

func TestRenderGuideStylesCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	// Validation errors.
	for _, args := range [][]string{
		{"render", spinScene, "-size", "32x18", "-guide-style", "bogus", "-o", filepath.Join(dir, "b1.png")},
		{"render", spinScene, "-size", "32x18", "-passepartout", "1.5", "-o", filepath.Join(dir, "b2.png")},
		{"render", spinScene, "-size", "32x18", "-passepartout", "-0.1", "-o", filepath.Join(dir, "b3.png")},
		{"render", spinScene, "-size", "32x18", "-format", "exr", "-guide-style", "golden", "-o", filepath.Join(dir, "b4.exr")},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("args %v: want exit %d, got %d", args, clicore.ExitUsage, code)
		}
	}

	renderHash := func(name string, extra ...string) (string, *image.RGBA) {
		t.Helper()
		out := filepath.Join(dir, name+".png")
		args := append([]string{"render", spinScene, "-size", "48x27", "-o", out, "-json"}, extra...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("render %s: exit %d, stderr=%s", name, code, stderr)
		}
		var doc climesh.RenderResult
		clitest1.DecodeOne(t, stdout, &doc)
		return doc.PixelSHA256, clitest2.DecodePNGFile(t, out)
	}

	hBase, baseImg := renderHash("base")
	hGuides, _ := renderHash("guides", "-guides")
	hClassic, _ := renderHash("classic", "-guide-style", "thirds,center,safe")
	hGolden, _ := renderHash("golden", "-guide-style", "golden")
	hDiag, _ := renderHash("diag", "-guide-style", "diagonals")
	hPP, ppImg := renderHash("pp", "-guide-style", "passepartout", "-passepartout", "0.8")
	hAll, _ := renderHash("all", "-guide-style", "all")

	if hGuides != hClassic {
		t.Errorf("-guides (%s) and -guide-style thirds,center,safe (%s) must be identical", hGuides, hClassic)
	}
	if hGuides == hBase || hGolden == hBase || hDiag == hBase || hPP == hBase || hAll == hBase {
		t.Errorf("expected all guide styles to differ from base render")
	}
	if hGolden == hDiag || hGolden == hPP || hAll == hGuides {
		t.Errorf("expected distinct guide styles to produce distinct hashes")
	}

	// Passepartout 0.8 must visibly darken outer corner (0,0).
	cBase := baseImg.RGBAAt(0, 0)
	cPP := ppImg.RGBAAt(0, 0)
	if int(cPP.R)+int(cPP.G)+int(cPP.B) >= int(cBase.R)+int(cBase.G)+int(cBase.B) {
		t.Errorf("expected -passepartout 0.8 to darken corner (0,0): base=%+v pp=%+v", cBase, cPP)
	}
}
