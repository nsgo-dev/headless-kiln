package texcu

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

func TestTexCurvCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "height.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			v := uint8(128)
			if x == 8 {
				v = 255
			} else if x == 24 {
				v = 0
			}
			a := uint8(255)
			if x < 2 && y < 2 {
				a = 0
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: a})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "curv.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texcurvature", inPath,
		"-input", "height",
		"-mode", "signed",
		"-radius", "3",
		"-strength", "4.0",
		"-contrast", "1.2",
		"-tile=true",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcurvature exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texcurvature" || doc.Width != 32 || doc.Height != 32 ||
		doc.InputMode != "height" || doc.OutputMode != "signed" || doc.Radius != 3 || !doc.Tileable {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: got %q want %q", doc.Output, outPath)
	}
	if doc.ConvexFraction <= 0 || doc.ConcaveFraction <= 0 {
		t.Fatalf("expected positive convex and concave fractions: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(0, 0).A != 0 || got.NRGBAAt(16, 16).A != 255 {
		t.Fatalf("expected alpha preserved in output")
	}
	ridge := got.NRGBAAt(8, 16)
	groove := got.NRGBAAt(24, 16)
	if ridge.R != ridge.G || ridge.G != ridge.B || ridge.R <= 160 {
		t.Fatalf("expected bright grayscale ridge, got %+v", ridge)
	}
	if groove.R >= 96 {
		t.Fatalf("expected dark groove, got %+v", groove)
	}

	// Text output with normal input, directx, convex mode, and -tile=false.
	normPath := filepath.Join(dir, "normal.png")
	clikittest.WriteNRGBA(t, normPath, clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))
	convexOut := filepath.Join(dir, "convex.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texcurvature", normPath,
		"-input", "normal",
		"-mode", "convex",
		"-directx",
		"-tile=false",
		"-o", convexOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcurvature normal exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), convexOut) || !strings.Contains(stdout.String(), "input=normal") || !strings.Contains(stdout.String(), "mode=convex") || !strings.Contains(stdout.String(), "tile=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexCurvCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texcurvature"},
		{"texcurvature", inPath},
		{"texcurvature", inPath, "-input", "albedo", "-o", outPath},
		{"texcurvature", inPath, "-mode", "mask", "-o", outPath},
		{"texcurvature", inPath, "-radius", "0", "-o", outPath},
		{"texcurvature", inPath, "-radius", "17", "-o", outPath},
		{"texcurvature", inPath, "-strength", "0", "-o", outPath},
		{"texcurvature", inPath, "-contrast", "-1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
