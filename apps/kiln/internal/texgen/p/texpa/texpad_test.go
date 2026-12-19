package texpa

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

func TestTexPadCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "island.png")
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	islandColor := color.NRGBA{R: 200, G: 90, B: 45, A: 255}
	for y := 6; y < 10; y++ {
		for x := 6; x < 10; x++ {
			src.SetNRGBA(x, y, islandColor)
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Dilate + -json.
	dilateOut := filepath.Join(dir, "dilate.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texpad", "-in", inPath, "-out", dilateOut, "-pixels", "3", "-mode", "dilate", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpad dilate exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tpadResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	// 4x4 expanded by 3 on each side -> 10x10 = 100 -> 16 valid, 84 padded, 156 remaining.
	if !doc.OK || doc.Command != "texpad" || doc.Mode != "dilate" || doc.Width != 16 || doc.Height != 16 ||
		doc.Pixels != 3 || doc.InitialValidPixels != 16 || doc.PaddedPixels != 84 || doc.RemainingEmptyPixels != 156 ||
		doc.PreserveAlpha || doc.Output != dilateOut {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	gotDilate := clikittest.ReadNRGBA(t, dilateOut)
	if gotDilate.NRGBAAt(3, 6) != islandColor {
		t.Fatalf("expected padded opaque pixel at (3,6) = %+v, got %+v", islandColor, gotDilate.NRGBAAt(3, 6))
	}

	// Voronoi infinite bleed + -preserve-alpha + plain text output.
	voronoiOut := filepath.Join(dir, "voronoi.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texpad", "-in", inPath, "-out", voronoiOut, "-pixels", "0", "-mode", "voronoi", "-preserve-alpha", "-wrap"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpad voronoi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), voronoiOut) || !strings.Contains(stdout.String(), "mode=voronoi") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	gotVoronoi := clikittest.ReadNRGBA(t, voronoiOut)
	wantCorner := color.NRGBA{R: 200, G: 90, B: 45, A: 0}
	if gotVoronoi.NRGBAAt(0, 0) != wantCorner {
		t.Fatalf("expected corner RGB bled with A=0, got %+v", gotVoronoi.NRGBAAt(0, 0))
	}
}

func TestTexPadCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texpad"},
		{"texpad", "-in", inPath},
		{"texpad", "-out", outPath},
		{"texpad", "-in", inPath, "-out", outPath, "extra"},
		{"texpad", "-in", inPath, "-out", outPath, "-pixels", "-1"},
		{"texpad", "-in", inPath, "-out", outPath, "-mode", "unknown"},
		{"texpad", "-in", inPath, "-out", outPath, "-alpha-threshold", "-1"},
		{"texpad", "-in", inPath, "-out", outPath, "-alpha-threshold", "255"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Non-existent input file returns ExitFailed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texpad", "-in", filepath.Join(dir, "missing.png"), "-out", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
}
