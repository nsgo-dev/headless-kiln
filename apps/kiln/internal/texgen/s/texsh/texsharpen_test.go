package texsh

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

func TestTexSharpenCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			dist := math.Abs(float64(x) - 16.0)
			f := math.Max(0, math.Min(1, 1.0-dist/4.0))
			v := uint8(math.Round((0.3 + 0.4*f) * 255.0))
			a := uint8(255)
			if x < 2 && y < 2 {
				a = 0
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: a})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "sharp.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texsharpen", inPath,
		"-mode", "unsharp",
		"-radius", "3",
		"-amount", "1.5",
		"-threshold", "0.01",
		"-luma-only",
		"-tile=true",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsharpen exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tshpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texsharpen" || doc.Width != 32 || doc.Height != 32 ||
		doc.Mode != "unsharp" || doc.Radius != 3 || doc.Amount != 1.5 ||
		doc.Threshold != 0.01 || !doc.LumaOnly || !doc.Tileable || doc.Output != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MeanEdgeAfter <= doc.MeanEdgeBefore {
		t.Fatalf("expected sharpening to increase edge energy: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(0, 0).A != 0 || got.NRGBAAt(16, 16).A != 255 {
		t.Fatalf("expected alpha preserved in output")
	}

	// Text output with highpass mode and -tile=false.
	hpOut := filepath.Join(dir, "highpass.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texsharpen", inPath,
		"-mode", "highpass",
		"-tile=false",
		"-o", hpOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsharpen highpass exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hpOut) ||
		!strings.Contains(stdout.String(), "mode=highpass") ||
		!strings.Contains(stdout.String(), "tile=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	// Laplacian mode.
	lapOut := filepath.Join(dir, "laplacian.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texsharpen", inPath,
		"-mode", "laplacian",
		"-amount", "1.2",
		"-o", lapOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsharpen laplacian exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mode=laplacian") {
		t.Fatalf("unexpected laplacian text output: %q", stdout.String())
	}
}

func TestTexSharpenCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texsharpen"},
		{"texsharpen", inPath},
		{"texsharpen", inPath, "-mode", "sobel", "-o", outPath},
		{"texsharpen", inPath, "-radius", "0", "-o", outPath},
		{"texsharpen", inPath, "-radius", "33", "-o", outPath},
		{"texsharpen", inPath, "-amount", "-0.5", "-o", outPath},
		{"texsharpen", inPath, "-threshold", "-0.1", "-o", outPath},
		{"texsharpen", inPath, "-threshold", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
