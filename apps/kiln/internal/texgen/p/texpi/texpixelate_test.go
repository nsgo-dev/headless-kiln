package texpi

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

func TestTexPixelateCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	src := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := 8; y < 16; y++ {
		for x := 8; x < 16; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 220, G: 80, B: 40, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON output with downscale, dominant mode, and silhouette outline.
	outDown := filepath.Join(dir, "down.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texpixelate", inPath,
		"-block", "8",
		"-mode", "dominant",
		"-downscale",
		"-outline",
		"-outline-color", "#141013",
		"-o", outDown,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpixelate downscale exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tpxlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texpixelate" ||
		doc.SrcWidth != 24 || doc.SrcHeight != 24 ||
		doc.OutWidth != 3 || doc.OutHeight != 3 ||
		doc.BlockSize != 8 || doc.GridCols != 3 || doc.GridRows != 3 ||
		doc.Mode != "dominant" || doc.OutlineBlocks != 4 ||
		doc.Output != outDown {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	gotDown := clikittest.ReadNRGBA(t, outDown)
	if gotDown.Bounds().Dx() != 3 || gotDown.Bounds().Dy() != 3 {
		t.Fatalf("downscaled image bounds = %v, want 3x3", gotDown.Bounds())
	}
	if got := gotDown.NRGBAAt(1, 0); got != (color.NRGBA{R: 0x14, G: 0x10, B: 0x13, A: 255}) {
		t.Fatalf("outline pixel (1,0) = %+v, want #141013", got)
	}

	// Text output with upscaled grid lines and continuous alpha.
	outGrid := filepath.Join(dir, "grid.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texpixelate", inPath,
		"-block", "4",
		"-mode", "center",
		"-alpha-threshold", "0",
		"-grid-alpha", "0.25",
		"-o", outGrid,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpixelate grid exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outGrid) ||
		!strings.Contains(stdout.String(), "24x24 -> 24x24") ||
		!strings.Contains(stdout.String(), "mode=center") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexPixelateCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texpixelate"},
		{"texpixelate", inPath},
		{"texpixelate", inPath, "-block", "0", "-o", outPath},
		{"texpixelate", inPath, "-block", "300", "-o", outPath},
		{"texpixelate", inPath, "-mode", "nearest", "-o", outPath},
		{"texpixelate", inPath, "-alpha-threshold", "-1", "-o", outPath},
		{"texpixelate", inPath, "-alpha-threshold", "256", "-o", outPath},
		{"texpixelate", inPath, "-outline-color", "nothex", "-o", outPath},
		{"texpixelate", inPath, "-grid-alpha", "-0.1", "-o", outPath},
		{"texpixelate", inPath, "-grid-alpha", "1.2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
