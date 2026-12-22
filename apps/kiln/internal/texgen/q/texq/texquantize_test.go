package texq

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func tqntTestGradientNRGBA(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8(math.Round(float64(x) / float64(w-1) * 255.0))
			g := uint8(math.Round(float64(y) / float64(h-1) * 255.0))
			b := uint8(math.Round(float64(x+y) / float64(w+h-2) * 255.0))
			a := uint8(100 + ((x+y)*5)%156)
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func TestTexQuantCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grad.png")
	clikittest.WriteNRGBA(t, inPath, tqntTestGradientNRGBA(32, 32))

	// Median-cut with -colors 8 and -json.
	mcOut := filepath.Join(dir, "mc8.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texquantize", inPath, "-palette", "median-cut", "-colors", "8", "-dither", "bayer4", "-json", "-o", mcOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texquantize median-cut exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tqntResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texquantize" || doc.Palette != "median-cut" || doc.Dither != "bayer4" || doc.Width != 32 || doc.Height != 32 || doc.Output != mcOut {
		t.Fatalf("unexpected median-cut doc: %+v", doc)
	}
	if doc.UniqueColorsAfter > 8 || doc.UniqueColorsAfter < 2 {
		t.Fatalf("expected 2..8 unique colors after median-cut, got %d", doc.UniqueColorsAfter)
	}
	gotMC := clikittest.ReadNRGBA(t, mcOut)
	if gotMC.Bounds().Dx() != 32 || gotMC.Bounds().Dy() != 32 {
		t.Fatalf("unexpected output size: %v", gotMC.Bounds())
	}

	// GameBoy palette with text output and -preserve-alpha=false.
	gbOut := filepath.Join(dir, "gb.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texquantize", inPath, "-palette", "gameboy", "-dither", "floyd", "-strength", "0.8", "-preserve-alpha=false", "-o", gbOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texquantize gameboy exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), gbOut) || !strings.Contains(stdout.String(), "palette=gameboy") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	gotGB := clikittest.ReadNRGBA(t, gbOut)
	if gotGB.NRGBAAt(0, 0).A != 255 {
		t.Fatalf("expected opaque alpha with -preserve-alpha=false, got %d", gotGB.NRGBAAt(0, 0).A)
	}

	// PS1 5-bit palette to JPEG.
	ps1Out := filepath.Join(dir, "ps1.jpg")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texquantize", inPath, "-palette", "ps1-5bit", "-dither", "bayer8", "-json", "-o", ps1Out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texquantize ps1-5bit exit %d, stderr=%s", code, stderr.String())
	}
	var ps1Doc tqntResult
	if err := json.Unmarshal(stdout.Bytes(), &ps1Doc); err != nil {
		t.Fatalf("unmarshal ps1 json: %v", err)
	}
	if !ps1Doc.OK || ps1Doc.Palette != "ps1-5bit" || ps1Doc.Dither != "bayer8" || ps1Doc.Output != ps1Out {
		t.Fatalf("unexpected ps1 doc: %+v", ps1Doc)
	}
}

func TestTexQuantCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texquantize"},
		{"texquantize", inPath},
		{"texquantize", inPath, "-palette", "unknown", "-o", outPath},
		{"texquantize", inPath, "-colors", "1", "-o", outPath},
		{"texquantize", inPath, "-colors", "300", "-o", outPath},
		{"texquantize", inPath, "-dither", "unknown", "-o", outPath},
		{"texquantize", inPath, "-strength", "-0.1", "-o", outPath},
		{"texquantize", inPath, "-strength", "1.5", "-o", outPath},
		{"texquantize", inPath, "-palette", "custom", "-o", outPath},
		{"texquantize", inPath, "-palette", "#12345,#ffffff", "-o", outPath},
		{"texquantize", inPath, "-levels", "1", "-o", outPath},
		{"texquantize", inPath, "-levels", "65", "-o", outPath},
		{"texquantize", inPath, "-pixel-size", "0", "-o", outPath},
		{"texquantize", inPath, "-alpha-threshold", "256", "-o", outPath},
		{"texquantize", inPath, "-binary-alpha", "-alpha-dither", "-o", outPath},
		{"texquantize", inPath, "-alpha-dither", "-preserve-alpha=false", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// TestTexQuantCLIPortedFlags runs the flags texquantize took over from texquantize, texposter and texdither.
func TestTexQuantCLIPortedFlags(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grad.png")
	clikittest.WriteNRGBA(t, inPath, tqntTestGradientNRGBA(30, 30))

	run := func(args ...string) tqntResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		full := append([]string{"texquantize", inPath, "-json"}, args...)
		if code := Run(full, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%v: exit %d, stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var doc tqntResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, stdout.String())
		}
		return doc
	}

	customOut := filepath.Join(dir, "custom.png")
	doc := run("-palette", "#000000,#ff0000,#ffffff", "-dither", "none", "-o", customOut)
	if doc.Palette != "custom" || strings.Join(doc.PaletteHex, ",") != "#000000,#FF0000,#FFFFFF" {
		t.Fatalf("custom palette: %+v", doc.TexQuantReport)
	}
	img := clikittest.ReadNRGBA(t, customOut)
	for i := 0; i < len(img.Pix); i += 4 {
		switch [3]uint8{img.Pix[i], img.Pix[i+1], img.Pix[i+2]} {
		case [3]uint8{0, 0, 0}, [3]uint8{255, 0, 0}, [3]uint8{255, 255, 255}:
		default:
			t.Fatalf("custom palette pixel %d = %v", i/4, img.Pix[i:i+3])
		}
	}

	doc = run("-palette", "levels", "-levels", "2", "-dither", "atkinson", "-serpentine", "-o", filepath.Join(dir, "levels.png"))
	if doc.Palette != "levels" || doc.Levels != 2 || doc.Dither != "atkinson" || !doc.Serpentine || doc.UniqueColorsAfter > 8 {
		t.Fatalf("levels: %+v", doc.TexQuantReport)
	}

	doc = run("-palette", "grayscale", "-colors", "4", "-o", filepath.Join(dir, "gray.png"))
	if len(doc.PaletteHex) != 4 {
		t.Fatalf("grayscale: %+v", doc.TexQuantReport)
	}

	for _, pal := range []string{"sweetie16", "sepia", "1bit"} {
		if doc = run("-palette", pal, "-dither", "stucki", "-o", filepath.Join(dir, pal+".png")); doc.Palette != pal {
			t.Fatalf("%s: %+v", pal, doc.TexQuantReport)
		}
	}

	pixOut := filepath.Join(dir, "pix.png")
	doc = run("-palette", "pico8", "-dither", "bayer2", "-pixel-size", "3", "-o", pixOut)
	if doc.PixelSize != 3 || doc.Dither != "bayer2" {
		t.Fatalf("pixel size: %+v", doc.TexQuantReport)
	}
	img = clikittest.ReadNRGBA(t, pixOut)
	if img.NRGBAAt(0, 0) != img.NRGBAAt(2, 2) || img.NRGBAAt(27, 27) != img.NRGBAAt(29, 29) {
		t.Fatalf("pixel size 3 did not make 3x3 blocks")
	}

	binOut := filepath.Join(dir, "bin.png")
	doc = run("-binary-alpha", "-alpha-threshold", "180", "-o", binOut)
	if !doc.BinaryAlpha || doc.AlphaThreshold != 180 {
		t.Fatalf("binary alpha: %+v", doc.TexQuantReport)
	}
	img = clikittest.ReadNRGBA(t, binOut)
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 && img.Pix[i] != 255 {
			t.Fatalf("binary alpha left alpha %d", img.Pix[i])
		}
	}

	ditherOut := filepath.Join(dir, "adither.png")
	doc = run("-palette", "gameboy", "-dither", "sierra-lite", "-alpha-dither", "-o", ditherOut)
	if !doc.AlphaDither || doc.Dither != "sierra-lite" {
		t.Fatalf("alpha dither: %+v", doc.TexQuantReport)
	}
	img = clikittest.ReadNRGBA(t, ditherOut)
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 && img.Pix[i] != 255 {
			t.Fatalf("alpha dither left alpha %d", img.Pix[i])
		}
	}

	// Without the new flags the JSON report carries none of their fields.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texquantize", inPath, "-json", "-o", filepath.Join(dir, "plain.png")}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain: exit %d %s", code, stderr.String())
	}
	for _, field := range []string{"levels", "pixelSize", "serpentine", "binaryAlpha", "alphaThreshold", "alphaDither"} {
		if strings.Contains(stdout.String(), `"`+field+`"`) {
			t.Fatalf("default report has %q: %s", field, stdout.String())
		}
	}
}
