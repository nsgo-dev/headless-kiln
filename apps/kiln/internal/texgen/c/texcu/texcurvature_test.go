package texcu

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

func tcrvMapTestBumpNormal(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	cx, cy := float64(size-1)*0.5, float64(size-1)*0.5
	rad := float64(size) * 0.4
	for y := range size {
		for x := range size {
			dx := (float64(x) - cx) / rad
			dy := (float64(y) - cy) / rad
			nx, ny, nz := 0.0, 0.0, 1.0
			if dx*dx+dy*dy < 1.0 {
				nx = dx * 0.85
				ny = -dy * 0.85
				nz = math.Sqrt(math.Max(0.01, 1.0-nx*nx-ny*ny))
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round((nx*0.5 + 0.5) * 255.0)),
				G: uint8(math.Round((ny*0.5 + 0.5) * 255.0)),
				B: uint8(math.Round((nz*0.5 + 0.5) * 255.0)),
				A: 255,
			})
		}
	}
	return img
}

func TestTexCurvatureCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "normal.png")
	clikittest.WriteNRGBA(t, inPath, tcrvMapTestBumpNormal(32))

	outPath := filepath.Join(dir, "curv.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texcurvature",
		"-in", inPath,
		"-out", outPath,
		"-mode", "both",
		"-strength", "3.0",
		"-radius", "4",
		"-multi-scale",
		"-blur", "0.8",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcurvature exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrvMapResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texcurvature" || doc.Width != 32 || doc.Height != 32 ||
		doc.Mode != "both" || doc.Radius != 4 || !doc.MultiScale || !doc.Wrap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Input != inPath || doc.Output != outPath {
		t.Fatalf("unexpected paths: input=%q output=%q", doc.Input, doc.Output)
	}
	if doc.ConvexFraction <= 0 {
		t.Fatalf("expected positive convex fraction, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	center := got.NRGBAAt(16, 16)
	if center.R != center.G || center.G != center.B || center.A != 255 || center.R <= 150 {
		t.Fatalf("expected bright grayscale convex center with A=255, got %+v", center)
	}

	// Plain text output with convex mode, -flip-y, -wrap=false, -invert.
	convexOut := filepath.Join(dir, "convex.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texcurvature",
		"-in", inPath,
		"-out", convexOut,
		"-mode", "convex",
		"-flip-y",
		"-wrap=false",
		"-invert",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcurvature plain exit %d, stderr=%s", code, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, convexOut) || !strings.Contains(text, "mode=convex") || !strings.Contains(text, "flipY=true") || !strings.Contains(text, "wrap=false") {
		t.Fatalf("unexpected plain output: %q", text)
	}
}

func TestTexCurvatureCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))

	cases := [][]string{
		{"texcurvature"},
		{"texcurvature", "-in", inPath},
		{"texcurvature", "-out", outPath},
		{"texcurvature", "-in", inPath, "-out", outPath, "extra"},
		{"texcurvature", "-in", inPath, "-out", outPath, "-mode", "invalid"},
		{"texcurvature", "-in", inPath, "-out", outPath, "-strength", "0"},
		{"texcurvature", "-in", inPath, "-out", outPath, "-strength", "-1"},
		{"texcurvature", "-in", inPath, "-out", outPath, "-radius", "0"},
		{"texcurvature", "-in", inPath, "-out", outPath, "-radius", "17"},
		{"texcurvature", "-in", inPath, "-out", outPath, "-blur", "-0.5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file should return ExitFailed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texcurvature", "-in", filepath.Join(dir, "missing.png"), "-out", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
}
