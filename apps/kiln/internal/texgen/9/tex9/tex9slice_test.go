package tex9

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

func TestTex9SliceCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "panel.png")

	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	cCorner := color.NRGBA{R: 255, G: 215, B: 0, A: 255}
	cEdge := color.NRGBA{R: 120, G: 80, B: 40, A: 255}
	cCenter := color.NRGBA{R: 30, G: 40, B: 60, A: 255}
	for y := range 16 {
		for x := range 16 {
			switch {
			case (x < 4 || x >= 12) && (y < 4 || y >= 12):
				src.SetNRGBA(x, y, cCorner)
			case x < 4 || x >= 12 || y < 4 || y >= 12:
				src.SetNRGBA(x, y, cEdge)
			default:
				src.SetNRGBA(x, y, cCenter)
			}
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. Stretch + -json.
	stretchOut := filepath.Join(dir, "panel_64x32.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"tex9slice",
		"-in", inPath,
		"-out", stretchOut,
		"-width", "64",
		"-height", "32",
		"-border", "4",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("tex9slice stretch exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc t9slResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "tex9slice" ||
		doc.SrcWidth != 16 || doc.SrcHeight != 16 ||
		doc.OutWidth != 64 || doc.OutHeight != 32 ||
		doc.Left != 4 || doc.Right != 4 || doc.Top != 4 || doc.Bottom != 4 ||
		doc.FillMode != "stretch" || doc.Filter != "bilinear" || doc.CornerScale != 1 ||
		doc.Output != stretchOut {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	gotStretch := clikittest.ReadNRGBA(t, stretchOut)
	if gotStretch.Bounds().Dx() != 64 || gotStretch.Bounds().Dy() != 32 {
		t.Fatalf("unexpected output bounds: %v", gotStretch.Bounds())
	}
	if gotStretch.NRGBAAt(0, 0) != cCorner || gotStretch.NRGBAAt(63, 31) != cCorner || gotStretch.NRGBAAt(32, 16) != cCenter {
		t.Fatalf("unexpected stretched pixels: TL=%+v BR=%+v center=%+v",
			gotStretch.NRGBAAt(0, 0), gotStretch.NRGBAAt(63, 31), gotStretch.NRGBAAt(32, 16))
	}

	// 2. Tile + corner-scale=2 + plain text output + asymmetric override (-border 4 -left 2).
	tileOut := filepath.Join(dir, "panel_tiled.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"tex9slice",
		"-in", inPath,
		"-out", tileOut,
		"-width", "48",
		"-height", "40",
		"-border", "4",
		"-left", "2",
		"-fill-mode", "tile",
		"-corner-scale", "2",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("tex9slice tile exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), tileOut) ||
		!strings.Contains(stdout.String(), "border=2/4/4/4") ||
		!strings.Contains(stdout.String(), "fill=tile") ||
		!strings.Contains(stdout.String(), "cornerScale=2") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	gotTile := clikittest.ReadNRGBA(t, tileOut)
	if gotTile.Bounds().Dx() != 48 || gotTile.Bounds().Dy() != 40 {
		t.Fatalf("unexpected tile output bounds: %v", gotTile.Bounds())
	}
}

func TestTex9SliceCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"tex9slice"},
		{"tex9slice", "-in", inPath, "-width", "32", "-height", "32"},
		{"tex9slice", "-out", outPath, "-width", "32", "-height", "32"},
		{"tex9slice", "-in", inPath, "-out", outPath, "-height", "32"},
		{"tex9slice", "-in", inPath, "-out", outPath, "-width", "32"},
		{"tex9slice", "-in", inPath, "-out", outPath, "-width", "32", "-height", "32", "extra"},
		{"tex9slice", "-in", inPath, "-out", outPath, "-width", "32", "-height", "32", "-border", "-1"},
		{"tex9slice", "-in", inPath, "-out", outPath, "-width", "32", "-height", "32", "-left", "-2"},
		{"tex9slice", "-in", inPath, "-out", outPath, "-width", "32", "-height", "32", "-fill-mode", "wrap"},
		{"tex9slice", "-in", inPath, "-out", outPath, "-width", "32", "-height", "32", "-filter", "lanczos"},
		{"tex9slice", "-in", inPath, "-out", outPath, "-width", "32", "-height", "32", "-corner-scale", "0"},
		{"tex9slice", "-in", inPath, "-out", outPath, "-width", "32", "-height", "32", "-corner-scale", "9"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Borders exceeding source size -> ExitFailed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"tex9slice", "-in", inPath, "-out", outPath,
		"-width", "32", "-height", "32", "-left", "8", "-right", "8",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("excessive borders: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}

	// Non-existent input file -> ExitFailed.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"tex9slice", "-in", filepath.Join(dir, "missing.png"), "-out", outPath,
		"-width", "32", "-height", "32",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
}
