package texcr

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

func TestTexCropCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")

	src := image.NewNRGBA(image.Rect(0, 0, 24, 20))
	for y := 6; y < 12; y++ {
		for x := 5; x < 15; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 80, B: 40, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Auto-trim alpha + pad + POT + bottom-center + JSON.
	outAuto := filepath.Join(dir, "auto_pot.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texcrop", inPath,
		"-pad", "2",
		"-pow2",
		"-square",
		"-align", "bottom-center",
		"-bg", "#10203080",
		"-o", outAuto,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcrop auto exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texcrop" ||
		doc.InputWidth != 24 || doc.InputHeight != 20 ||
		doc.CropX != 5 || doc.CropY != 6 || doc.CropWidth != 10 || doc.CropHeight != 6 ||
		doc.OutputWidth != 16 || doc.OutputHeight != 16 ||
		!doc.Auto || doc.TrimBy != "alpha" || !doc.POT || !doc.Square ||
		doc.Align != "bottom-center" || doc.BG != "#10203080" || doc.Output != outAuto {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	got := clikittest.ReadNRGBA(t, outAuto)
	if got.Bounds().Dx() != 16 || got.Bounds().Dy() != 16 {
		t.Fatalf("output size = %dx%d, want 16x16", got.Bounds().Dx(), got.Bounds().Dy())
	}
	if p := got.NRGBAAt(0, 0); p != (color.NRGBA{R: 0x10, G: 0x20, B: 0x30, A: 0x80}) {
		t.Fatalf("margin pixel = %+v, want #10203080", p)
	}

	// Explicit crop + text output.
	outRect := filepath.Join(dir, "rect.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texcrop", inPath,
		"-x", "5",
		"-y", "6",
		"-width", "8",
		"-height", "4",
		"-o", outRect,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcrop rect exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRect) || !strings.Contains(stdout.String(), "out 8x4") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	gotRect := clikittest.ReadNRGBA(t, outRect)
	if gotRect.Bounds().Dx() != 8 || gotRect.Bounds().Dy() != 4 {
		t.Fatalf("rect output size = %dx%d, want 8x4", gotRect.Bounds().Dx(), gotRect.Bounds().Dy())
	}
}

func TestTexCropCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texcrop"},
		{"texcrop", inPath},
		{"texcrop", inPath, "-trim-by", "bogus", "-o", outPath},
		{"texcrop", inPath, "-threshold", "1.5", "-o", outPath},
		{"texcrop", inPath, "-pad", "-2", "-o", outPath},
		{"texcrop", inPath, "-align", "right", "-o", outPath},
		{"texcrop", inPath, "-bg", "notacolor", "-o", outPath},
		{"texcrop", inPath, "-x", "1", "-y", "1", "-o", outPath},
		{"texcrop", inPath, "-x", "-1", "-width", "4", "-height", "4", "-o", outPath},
		{"texcrop", inPath, "-auto=true", "-width", "4", "-height", "4", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
