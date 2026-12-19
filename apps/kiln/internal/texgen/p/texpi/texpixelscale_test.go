package texpi

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexPixelScaleCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	bg := color.NRGBA{R: 20, G: 30, B: 50, A: 255}
	fg := color.NRGBA{R: 240, G: 200, B: 60, A: 255}
	for y := range 8 {
		for x := range 8 {
			if y >= x {
				src.SetNRGBA(x, y, fg)
			} else {
				src.SetNRGBA(x, y, bg)
			}
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. Default scale2x with -scale 4 -wrap -json.
	outScale2x := filepath.Join(dir, "sprite_4x.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texpixelscale",
		"-in", inPath,
		"-out", outScale2x,
		"-algo", "scale2x",
		"-scale", "4",
		"-wrap",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpixelscale json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tpxsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texpixelscale" || doc.Input != inPath || doc.Output != outScale2x {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.SrcWidth != 8 || doc.SrcHeight != 8 || doc.OutWidth != 32 || doc.OutHeight != 32 ||
		doc.Algo != "scale2x" || doc.Scale != 4 || doc.Passes != 2 || !doc.Wrap ||
		doc.UniqueColorsBefore != 2 || doc.UniqueColorsAfter != 2 {
		t.Fatalf("unexpected report fields: %+v", doc)
	}
	got4x := clikittest.ReadNRGBA(t, outScale2x)
	if got4x.Bounds().Dx() != 32 || got4x.Bounds().Dy() != 32 {
		t.Fatalf("expected 32x32 output, got %v", got4x.Bounds())
	}

	// 2. Plain text output with scale3x default scale (3x).
	outScale3x := filepath.Join(dir, "sprite_3x.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texpixelscale",
		"-in", inPath,
		"-out", outScale3x,
		"-algo", "scale3x",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpixelscale plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outScale3x) ||
		!strings.Contains(stdout.String(), "8x8 -> 24x24") ||
		!strings.Contains(stdout.String(), "algo=scale3x") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	got3x := clikittest.ReadNRGBA(t, outScale3x)
	if got3x.Bounds().Dx() != 24 || got3x.Bounds().Dy() != 24 {
		t.Fatalf("expected 24x24 output, got %v", got3x.Bounds())
	}
}

func TestTexPixelScaleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 100, G: 100, B: 100, A: 255}))

	cases := [][]string{
		{"texpixelscale"},
		{"texpixelscale", "-in", inPath},
		{"texpixelscale", "-out", outPath},
		{"texpixelscale", "-in", inPath, "-out", outPath, "-algo", "bilinear"},
		{"texpixelscale", "-in", inPath, "-out", outPath, "-algo", "scale2x", "-scale", "3"},
		{"texpixelscale", "-in", inPath, "-out", outPath, "-algo", "scale3x", "-scale", "2"},
		{"texpixelscale", "-in", inPath, "-out", outPath, "-algo", "nearest", "-scale", "17"},
		{"texpixelscale", "-in", inPath, "-out", outPath, "extra.png"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file with -json should return ExitFailed and a JSON error document.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texpixelscale", "-in", filepath.Join(dir, "missing.png"), "-out", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "texpixelscale" || errDoc.Error == "" {
		t.Fatalf("unexpected error json doc: %+v", errDoc)
	}
}
