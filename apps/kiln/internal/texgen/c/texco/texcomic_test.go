package texco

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

func TestTexComicCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	src := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			if x >= 6 && x <= 17 && y >= 6 && y <= 17 {
				src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 60, B: 50, A: 180})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 240, G: 240, B: 235, A: 240})
			}
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Default comic stylization with -json.
	pngOut := filepath.Join(dir, "comic.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texcomic", inPath, "-levels", "4", "-edge-strength", "0.9", "-edge-threshold", "0.2", "-ink-color", "#141018", "-halftone-size", "6", "-halftone-angle", "30", "-halftone-strength", "0.4", "-saturation", "1.3", "-json", "-o", pngOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcomic json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tcmcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texcomic" || doc.Width != 24 || doc.Height != 24 || doc.Levels != 4 || doc.EdgePixels <= 0 || doc.HalftoneSize != 6 || doc.Output != pngOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	got := clikittest.ReadNRGBA(t, pngOut)
	if got.NRGBAAt(0, 0).A != 240 || got.NRGBAAt(10, 10).A != 180 {
		t.Fatalf("expected alpha preserved by default")
	}

	// Halftone disabled + -preserve-alpha=false + plain text output.
	flatOut := filepath.Join(dir, "flat.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texcomic", inPath, "-halftone-size", "0", "-preserve-alpha=false", "-o", flatOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcomic flat exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), flatOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	gotFlat := clikittest.ReadNRGBA(t, flatOut)
	if gotFlat.NRGBAAt(10, 10).A != 255 {
		t.Fatalf("expected opaque alpha when -preserve-alpha=false, got %d", gotFlat.NRGBAAt(10, 10).A)
	}

	// JPEG output.
	jpgOut := filepath.Join(dir, "comic.jpg")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texcomic", inPath, "-o", jpgOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcomic jpg exit %d, stderr=%s", code, stderr.String())
	}
}

func TestTexComicCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texcomic"},
		{"texcomic", inPath},
		{"texcomic", inPath, "-levels", "1", "-o", outPath},
		{"texcomic", inPath, "-levels", "20", "-o", outPath},
		{"texcomic", inPath, "-edge-strength", "-0.1", "-o", outPath},
		{"texcomic", inPath, "-edge-strength", "1.5", "-o", outPath},
		{"texcomic", inPath, "-edge-threshold", "0.01", "-o", outPath},
		{"texcomic", inPath, "-edge-threshold", "0.99", "-o", outPath},
		{"texcomic", inPath, "-ink-color", "101014", "-o", outPath},
		{"texcomic", inPath, "-ink-color", "#XYZ123", "-o", outPath},
		{"texcomic", inPath, "-halftone-size", "1", "-o", outPath},
		{"texcomic", inPath, "-halftone-size", "64", "-o", outPath},
		{"texcomic", inPath, "-halftone-strength", "-0.2", "-o", outPath},
		{"texcomic", inPath, "-halftone-strength", "2.0", "-o", outPath},
		{"texcomic", inPath, "-saturation", "-0.1", "-o", outPath},
		{"texcomic", inPath, "-saturation", "3.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
