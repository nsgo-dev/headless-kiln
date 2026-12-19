package texpo

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexPosterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			r := uint8(x * 8)
			g := uint8(y * 8)
			b := uint8((31 - x) * 8)
			a := uint8(255)
			if x < 4 && y < 4 {
				a = 64
			}
			src.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON output with gameboy palette, bayer4 dithering, pixel-size=2, alpha-cut=0.5.
	outPath := filepath.Join(dir, "gb.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texposter", inPath,
		"-palette", "gameboy",
		"-dither", "bayer4",
		"-dither-strength", "0.4",
		"-pixel-size", "2",
		"-alpha-cut", "0.5",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texposter gameboy exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tpstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texposter" || doc.Width != 32 || doc.Height != 32 ||
		doc.Palette != "gameboy" || doc.Dither != "bayer4" || doc.DitherStrength != 0.4 ||
		doc.PixelSize != 2 || doc.AlphaCut != 0.5 || doc.PaletteSize != 4 ||
		doc.UniqueColorsOut < 1 || doc.UniqueColorsOut > 4 || doc.Output != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(0, 0).A != 0 || got.NRGBAAt(16, 16).A != 255 {
		t.Fatalf("expected alpha-cut snapping (0,0)=%d (16,16)=%d",
			got.NRGBAAt(0, 0).A, got.NRGBAAt(16, 16).A)
	}

	// Text output with custom palette and dither=none.
	customOut := filepath.Join(dir, "custom.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texposter", inPath,
		"-palette", "custom",
		"-colors", "#000000,#ff0055,#ffffff",
		"-dither", "none",
		"-o", customOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texposter custom exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), customOut) ||
		!strings.Contains(stdout.String(), "palette=custom") ||
		!strings.Contains(stdout.String(), "dither=none") ||
		!strings.Contains(stdout.String(), "paletteSize=3") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	// Default levels mode with alpha preserved.
	levelsOut := filepath.Join(dir, "levels.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texposter", inPath,
		"-levels", "4",
		"-dither", "bayer8",
		"-o", levelsOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texposter levels exit %d, stderr=%s", code, stderr.String())
	}
	gotLevels := clikittest.ReadNRGBA(t, levelsOut)
	if gotLevels.NRGBAAt(0, 0).A != 64 {
		t.Fatalf("expected original alpha 64 preserved, got %d", gotLevels.NRGBAAt(0, 0).A)
	}
}

func TestTexPosterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texposter"},
		{"texposter", inPath},
		{"texposter", inPath, "-palette", "nes", "-o", outPath},
		{"texposter", inPath, "-palette", "custom", "-o", outPath},
		{"texposter", inPath, "-levels", "1", "-o", outPath},
		{"texposter", inPath, "-levels", "65", "-o", outPath},
		{"texposter", inPath, "-dither", "floyd", "-o", outPath},
		{"texposter", inPath, "-dither-strength", "-0.1", "-o", outPath},
		{"texposter", inPath, "-dither-strength", "1.1", "-o", outPath},
		{"texposter", inPath, "-pixel-size", "0", "-o", outPath},
		{"texposter", inPath, "-alpha-cut", "-0.1", "-o", outPath},
		{"texposter", inPath, "-alpha-cut", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
