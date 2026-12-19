package texg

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

func TestTexGammaCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			src.SetNRGBA(x, y, color.NRGBA{R: 187, G: 187, B: 187, A: 200})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Default op (srgb-to-linear) with -json.
	linOut := filepath.Join(dir, "linear.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texgamma", inPath, "-json", "-o", linOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texgamma srgb-to-linear exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tgamResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texgamma" || doc.Op != "srgb-to-linear" || doc.Width != 8 || doc.Height != 8 || doc.Output != linOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MeanLumaAfter >= doc.MeanLumaBefore {
		t.Fatalf("expected luma drop on srgb-to-linear: %+v", doc)
	}
	gotLin := clikittest.ReadNRGBA(t, linOut)
	if p := gotLin.NRGBAAt(0, 0); math.Abs(float64(p.R)-128) > 1 || p.A != 200 {
		t.Fatalf("unexpected linear pixel: %+v", p)
	}

	// Exposure +1.0 with -preserve-alpha=false (plain text output).
	expOut := filepath.Join(dir, "exp.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texgamma", inPath, "-op", "exposure", "-ev", "-1.0", "-preserve-alpha=false", "-o", expOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texgamma exposure exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), expOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	gotExp := clikittest.ReadNRGBA(t, expOut)
	if p := gotExp.NRGBAAt(0, 0); p.A != 255 || p.R >= 187 {
		t.Fatalf("unexpected exposure pixel: %+v", p)
	}

	// Luma grayscale op.
	lumaOut := filepath.Join(dir, "luma.png")
	colorIn := filepath.Join(dir, "color.png")
	clikittest.WriteNRGBA(t, colorIn, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 255, G: 0, B: 0, A: 255}))
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texgamma", colorIn, "-op", "luma", "-o", lumaOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texgamma luma exit %d, stderr=%s", code, stderr.String())
	}
	gotLuma := clikittest.ReadNRGBA(t, lumaOut)
	if p := gotLuma.NRGBAAt(0, 0); p.R != p.G || p.G != p.B || p.R != 54 {
		t.Fatalf("unexpected luma pixel for pure red: %+v (want 54,54,54,255)", p)
	}
}

func TestTexGammaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texgamma"},
		{"texgamma", inPath},
		{"texgamma", inPath, "-op", "invalid", "-o", outPath},
		{"texgamma", inPath, "-op", "pow", "-gamma", "0.01", "-o", outPath},
		{"texgamma", inPath, "-op", "pow", "-gamma", "11", "-o", outPath},
		{"texgamma", inPath, "-op", "exposure", "-ev", "-11", "-o", outPath},
		{"texgamma", inPath, "-op", "exposure", "-ev", "11", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
