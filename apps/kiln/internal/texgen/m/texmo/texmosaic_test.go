package texmo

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

func TestTexMosaicCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "window.png")
	src := image.NewNRGBA(image.Rect(0, 0, 48, 48))
	for y := range 48 {
		for x := range 48 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / 47),
				G: uint8((y * 255) / 47),
				B: 160,
				A: 255,
			})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON output with hex shape, border, bevel, and wrap.
	outHex := filepath.Join(dir, "hex.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texmosaic", inPath,
		"-shape", "hex",
		"-cell-size", "12",
		"-border", "2",
		"-border-color", "#141418",
		"-bevel", "0.25",
		"-sample", "average",
		"-wrap",
		"-mix", "1",
		"-seed", "7",
		"-o", outHex,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmosaic hex exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmscResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texmosaic" ||
		doc.Width != 48 || doc.Height != 48 ||
		doc.Shape != "hex" || doc.CellSize != 12 ||
		doc.CellCount <= 0 || doc.BorderPixelFraction <= 0 ||
		doc.Output != outHex {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	gotHex := clikittest.ReadNRGBA(t, outHex)
	if gotHex.Bounds().Dx() != 48 || gotHex.Bounds().Dy() != 48 {
		t.Fatalf("output bounds = %v, want 48x48", gotHex.Bounds())
	}

	// Text output with voronoi and zero border.
	outVor := filepath.Join(dir, "voronoi.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texmosaic", inPath,
		"-shape", "voronoi",
		"-cell-size", "16",
		"-jitter", "0.75",
		"-border", "0",
		"-sample", "center",
		"-o", outVor,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmosaic voronoi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outVor) ||
		!strings.Contains(stdout.String(), "shape=voronoi") ||
		!strings.Contains(stdout.String(), "border=0.0000") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexMosaicCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texmosaic"},
		{"texmosaic", inPath},
		{"texmosaic", inPath, "-shape", "pentagon", "-o", outPath},
		{"texmosaic", inPath, "-cell-size", "2", "-o", outPath},
		{"texmosaic", inPath, "-cell-size", "300", "-o", outPath},
		{"texmosaic", inPath, "-jitter", "-0.1", "-o", outPath},
		{"texmosaic", inPath, "-jitter", "1.5", "-o", outPath},
		{"texmosaic", inPath, "-border", "-1", "-o", outPath},
		{"texmosaic", inPath, "-border", "20", "-o", outPath},
		{"texmosaic", inPath, "-border-color", "nothex", "-o", outPath},
		{"texmosaic", inPath, "-bevel", "-0.2", "-o", outPath},
		{"texmosaic", inPath, "-bevel", "1.2", "-o", outPath},
		{"texmosaic", inPath, "-sample", "dominant", "-o", outPath},
		{"texmosaic", inPath, "-mix", "-0.1", "-o", outPath},
		{"texmosaic", inPath, "-mix", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
