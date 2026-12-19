package texbi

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

func TestTexBilateralCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "noisy.png")
	const w, h = 48, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			noise := 12
			if (x+y)%2 == 0 {
				noise = -12
			}
			base := 55
			if x >= w/2 {
				base = 205
			}
			v := uint8(base + noise)
			a := uint8(255)
			if x < 2 && y < 2 {
				a = 64
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: a})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "bilateral.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texbilateral", inPath,
		"-radius", "3",
		"-sigma-space", "2.0",
		"-sigma-color", "0.20",
		"-iterations", "2",
		"-tile=false",
		"-preserve-alpha=true",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texbilateral exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tbltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texbilateral" || doc.Width != w || doc.Height != h ||
		doc.Radius != 3 || doc.SigmaSpace != 2.0 || doc.SigmaColor != 0.20 ||
		doc.Iterations != 2 || doc.Tileable || !doc.PreserveAlpha || doc.Output != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MeanDelta <= 0 {
		t.Fatalf("expected positive meanDelta, got %v", doc.MeanDelta)
	}
	if doc.NoiseVarAfter >= doc.NoiseVarBefore*0.3 {
		t.Fatalf("expected noise variance reduction: before=%.6f after=%.6f", doc.NoiseVarBefore, doc.NoiseVarAfter)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(0, 0).A != 64 || got.NRGBAAt(20, 16).A != 255 {
		t.Fatalf("expected alpha preserved in output")
	}
	if int(got.NRGBAAt(w/2, h/2).R)-int(got.NRGBAAt(w/2-1, h/2).R) < 120 {
		t.Fatalf("expected sharp edge preserved at x=%d..%d", w/2-1, w/2)
	}

	// Text output mode with defaults.
	textOut := filepath.Join(dir, "bilateral_text.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texbilateral", inPath,
		"-iterations", "3",
		"-o", textOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texbilateral text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textOut) ||
		!strings.Contains(stdout.String(), "iterations=3") ||
		!strings.Contains(stdout.String(), "tile=true") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexBilateralCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texbilateral"},
		{"texbilateral", inPath},
		{"texbilateral", inPath, "-radius", "0", "-o", outPath},
		{"texbilateral", inPath, "-radius", "13", "-o", outPath},
		{"texbilateral", inPath, "-sigma-space", "0", "-o", outPath},
		{"texbilateral", inPath, "-sigma-space", "-1", "-o", outPath},
		{"texbilateral", inPath, "-sigma-color", "0", "-o", outPath},
		{"texbilateral", inPath, "-sigma-color", "1.5", "-o", outPath},
		{"texbilateral", inPath, "-iterations", "0", "-o", outPath},
		{"texbilateral", inPath, "-iterations", "9", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
