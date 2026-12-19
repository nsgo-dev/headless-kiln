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
	if code := Run([]string{"texquant", inPath, "-palette", "median-cut", "-colors", "8", "-dither", "bayer4", "-json", "-o", mcOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texquant median-cut exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tqntResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texquant" || doc.Palette != "median-cut" || doc.Dither != "bayer4" || doc.Width != 32 || doc.Height != 32 || doc.Output != mcOut {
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
	if code := Run([]string{"texquant", inPath, "-palette", "gameboy", "-dither", "floyd", "-strength", "0.8", "-preserve-alpha=false", "-o", gbOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texquant gameboy exit %d, stderr=%s", code, stderr.String())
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
	if code := Run([]string{"texquant", inPath, "-palette", "ps1-5bit", "-dither", "bayer8", "-json", "-o", ps1Out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texquant ps1-5bit exit %d, stderr=%s", code, stderr.String())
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
		{"texquant"},
		{"texquant", inPath},
		{"texquant", inPath, "-palette", "unknown", "-o", outPath},
		{"texquant", inPath, "-colors", "1", "-o", outPath},
		{"texquant", inPath, "-colors", "300", "-o", outPath},
		{"texquant", inPath, "-dither", "unknown", "-o", outPath},
		{"texquant", inPath, "-strength", "-0.1", "-o", outPath},
		{"texquant", inPath, "-strength", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
