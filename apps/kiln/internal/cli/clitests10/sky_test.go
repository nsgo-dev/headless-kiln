package clitests10

import (
	"bytes"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestSkyCommandOutputsAndPresets(t *testing.T) {
	dir := t.TempDir()

	// 1. Radiance .hdr output with -json
	hdrPath := filepath.Join(dir, "noon.hdr")
	code, stdout, stderr := clitest1.RunCapture(t, "sky", "-preset", "noon", "-size", "128x64", "-o", hdrPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln sky .hdr failed (%d): %s", code, stderr)
	}
	var hdrDoc cliuv.SkyResult
	if err := json.Unmarshal([]byte(stdout), &hdrDoc); err != nil {
		t.Fatalf("unmarshal sky json: %v\nstdout: %s", err, stdout)
	}
	if !hdrDoc.OK || hdrDoc.Format != "hdr" || hdrDoc.Width != 128 || hdrDoc.Height != 64 || hdrDoc.Preset != "noon" {
		t.Fatalf("unexpected sky json: %+v", hdrDoc)
	}
	if hdrDoc.PixelHash == "" || hdrDoc.ZenithLuminance <= 0 || hdrDoc.HorizonLuminance <= 0 || hdrDoc.SunIntensity <= 0 {
		t.Fatalf("expected positive sky metrics and hash, got %+v", hdrDoc)
	}
	hdrBytes, err := os.ReadFile(hdrPath)
	if err != nil {
		t.Fatalf("read hdr: %v", err)
	}
	decodedHDR, err := render3d.DecodeHDR(bytes.NewReader(hdrBytes))
	if err != nil {
		t.Fatalf("DecodeHDR: %v", err)
	}
	if decodedHDR.Width != 128 || decodedHDR.Height != 64 {
		t.Fatalf("decoded HDR size = %dx%d, want 128x64", decodedHDR.Width, decodedHDR.Height)
	}

	// 2. OpenEXR .exr output with preset + explicit override
	exrPath := filepath.Join(dir, "golden.exr")
	code, stdout, stderr = clitest1.RunCapture(t, "sky", "-preset", "golden-hour", "-sun-azimuth", "210", "-size", "64x32", "-o", exrPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln sky .exr failed (%d): %s", code, stderr)
	}
	var exrDoc cliuv.SkyResult
	if err := json.Unmarshal([]byte(stdout), &exrDoc); err != nil {
		t.Fatalf("unmarshal exr json: %v", err)
	}
	if !exrDoc.OK || exrDoc.Format != "exr" || exrDoc.Preset != "golden-hour" {
		t.Fatalf("unexpected exr json: %+v", exrDoc)
	}
	exrBytes, err := os.ReadFile(exrPath)
	if err != nil {
		t.Fatalf("read exr: %v", err)
	}
	if len(exrBytes) < 8 || !bytes.Equal(exrBytes[:4], []byte{0x76, 0x2f, 0x31, 0x01}) {
		t.Fatalf("invalid EXR magic header")
	}

	// 3. Tone-mapped .png output (plain text mode)
	pngPath := filepath.Join(dir, "sunset.png")
	code, stdout, stderr = clitest1.RunCapture(t, "sky", "-preset", "sunset", "-size", "64x32", "-exposure", "0.25", "-tonemap", "agx", "-o", pngPath)
	if code != clicore.ExitOK {
		t.Fatalf("kiln sky .png failed (%d): %s", code, stderr)
	}
	if stdout == "" {
		t.Fatalf("expected non-empty plain text summary on stdout")
	}
	f, err := os.Open(pngPath)
	if err != nil {
		t.Fatalf("open png: %v", err)
	}
	defer f.Close()
	im, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if im.Bounds().Dx() != 64 || im.Bounds().Dy() != 32 {
		t.Fatalf("png bounds = %v, want 64x32", im.Bounds())
	}
}

// TestSkiesShareOneAzimuth puts the sun of kiln sky and of a style of each engine of kiln gen tex sky at the same azimuth: it stands in the same column, the middle one at 0 (+X) and the one three quarters across at 90 (+Z).
func TestSkiesShareOneAzimuth(t *testing.T) {
	out := filepath.Join(t.TempDir(), "sky.png")
	const w, h = 256, 128
	for azimuth, want := range map[string]float64{"0": w / 2, "90": 3 * w / 4, "200": w/2 + 200*w/360.0 - w} {
		for _, sky := range [][]string{
			{"sky", "-preset", "noon"},
			{"gen", "tex", "sky", "-style", "day", "-clouds", "0"},
			{"gen", "tex", "sky", "-style", "hazy-day", "-clouds", "0"},
		} {
			args := append(slices.Clone(sky), "-sun-azimuth", azimuth, "-sun-elevation", "40", "-size", "256x128", "-o", out)
			if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
				t.Fatalf("kiln %v: exit %d, %s", args, code, stderr)
			}
			img := clitest1.ReadPNG(t, out)
			best, sum, count := -1, 0.0, 0.0
			for y := range h {
				for x := range w {
					r, g, b, _ := img.At(x, y).RGBA()
					switch v := int(r>>8) + int(g>>8) + int(b>>8); {
					case v > best:
						best, sum, count = v, float64(x)+0.5, 1
					case v == best:
						sum += float64(x) + 0.5
						count++
					}
				}
			}
			if got := sum / count; math.Abs(got-want) > 2 {
				t.Errorf("kiln %v: the sun is in column %.1f, want %.1f", args, got, want)
			}
		}
	}
}

func TestSkyCommandUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"sky"}, // missing -o
		{"sky", "-o", filepath.Join(dir, "bad.jpg")},
		{"sky", "-o", filepath.Join(dir, "a.hdr"), "-preset", "invalid"},
		{"sky", "-o", filepath.Join(dir, "a.hdr"), "-sun-elevation", "95"},
		{"sky", "-o", filepath.Join(dir, "a.hdr"), "extra-arg"},
	}
	for _, args := range cases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("kiln %v exited %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

func TestSkyRenderIntegration(t *testing.T) {
	scenePath := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")
	dir := t.TempDir()

	baseOut := filepath.Join(dir, "base.png")
	code, stdout, stderr := clitest1.RunCapture(t, "render", "-device", "cpu", "-size", "32x24", "-json", "-o", baseOut, scenePath)
	if code != clicore.ExitOK {
		t.Fatalf("baseline render failed (%d): %s", code, stderr)
	}
	var baseDoc climesh.RenderResult
	if err := json.Unmarshal([]byte(stdout), &baseDoc); err != nil {
		t.Fatalf("unmarshal baseline: %v", err)
	}

	nishitaOut := filepath.Join(dir, "nishita.png")
	code, stdout, stderr = clitest1.RunCapture(t, "render",
		"-device", "cpu",
		"-size", "32x24",
		"-sky", "nishita",
		"-sun-elevation", "15",
		"-sun-azimuth", "200",
		"-json",
		"-o", nishitaOut,
		scenePath,
	)
	if code != clicore.ExitOK {
		t.Fatalf("nishita render failed (%d): %s", code, stderr)
	}
	var nishitaDoc climesh.RenderResult
	if err := json.Unmarshal([]byte(stdout), &nishitaDoc); err != nil {
		t.Fatalf("unmarshal nishita: %v", err)
	}
	if !nishitaDoc.OK || nishitaDoc.PixelSHA256 == "" {
		t.Fatalf("unexpected nishita render result: %+v", nishitaDoc)
	}
	if nishitaDoc.PixelSHA256 == baseDoc.PixelSHA256 {
		t.Fatalf("nishita sky render matched baseline pixel hash %s", baseDoc.PixelSHA256)
	}

	presetOut := filepath.Join(dir, "golden.png")
	code, _, stderr = clitest1.RunCapture(t, "render",
		"-device", "cpu",
		"-size", "32x24",
		"-sky-preset", "golden-hour",
		"-o", presetOut,
		scenePath,
	)
	if code != clicore.ExitOK {
		t.Fatalf("sky-preset render failed (%d): %s", code, stderr)
	}

	// Usage validation checks on render sky flags.
	badCases := [][]string{
		{"render", "-sun-elevation", "30", "-o", filepath.Join(dir, "x.png"), scenePath},
		{"render", "-sky", "invalid", "-o", filepath.Join(dir, "x.png"), scenePath},
		{"render", "-sky", "nishita", "-hdri", filepath.Join(dir, "x.hdr"), "-o", filepath.Join(dir, "x.png"), scenePath},
	}
	for _, args := range badCases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("kiln %v exited %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
