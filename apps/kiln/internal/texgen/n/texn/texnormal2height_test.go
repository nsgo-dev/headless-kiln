package texn

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexNormal2HeightCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "normal.png")

	// Synthetic hemisphere normal map (OpenGL +X right, +Y up).
	const w, h = 48, 48
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx := float64(w-1) * 0.5
	cy := float64(h-1) * 0.5
	rad := 16.0
	for y := range h {
		for x := range w {
			dx := (float64(x) - cx) / rad
			dy := (float64(y) - cy) / rad
			r2 := dx*dx + dy*dy
			nx, ny, nz := 0.0, 0.0, 1.0
			if r2 < 0.9 {
				nx = dx
				ny = -dy
				nz = math.Sqrt(math.Max(1.0-r2, 0.1))
				inv := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= inv
				ny *= inv
				nz *= inv
			}
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round((nx*0.5 + 0.5) * 255.0)),
				G: uint8(math.Round((ny*0.5 + 0.5) * 255.0)),
				B: uint8(math.Round((nz*0.5 + 0.5) * 255.0)),
				A: 255,
			})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "height.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texnormal2height",
		"-in", inPath,
		"-out", outPath,
		"-iterations", "48",
		"-wrap=true",
		"-normalize=true",
		"-scale", "1.0",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texnormal2height exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tn2hResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texnormal2height" {
		t.Fatalf("unexpected envelope: %+v", doc)
	}
	if doc.Input != inPath || doc.Output != outPath || doc.Width != w || doc.Height != h || doc.Iterations != 48 || doc.Levels < 4 {
		t.Fatalf("unexpected report: %+v", doc.TexNormal2HeightReport)
	}
	if !doc.Wrap || !doc.Normalize || doc.FlipY || doc.Invert {
		t.Fatalf("unexpected flags in report: %+v", doc.TexNormal2HeightReport)
	}
	if !(doc.MinHeight < doc.MeanHeight && doc.MeanHeight < doc.MaxHeight) {
		t.Fatalf("expected MinHeight < MeanHeight < MaxHeight, got %+v", doc.TexNormal2HeightReport)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(24, 24).R <= got.NRGBAAt(1, 1).R+80 {
		t.Fatalf("expected center peak (%d) strictly higher than corner (%d)", got.NRGBAAt(24, 24).R, got.NRGBAAt(1, 1).R)
	}
	if got.NRGBAAt(24, 24).A != 255 {
		t.Fatalf("expected opaque alpha 255, got %d", got.NRGBAAt(24, 24).A)
	}

	// Plain text mode with -invert and -flip-y.
	invPath := filepath.Join(dir, "height_inv.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texnormal2height",
		"-in", inPath,
		"-out", invPath,
		"-invert",
		"-flip-y",
		"-wrap=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texnormal2height plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), invPath) || !strings.Contains(stdout.String(), "flipY=true") || !strings.Contains(stdout.String(), "wrap=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexNormal2HeightCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))

	usageCases := [][]string{
		{"texnormal2height"},
		{"texnormal2height", "-in", inPath},
		{"texnormal2height", "-out", outPath},
		{"texnormal2height", "-in", inPath, "-out", outPath, "extra"},
		{"texnormal2height", "-in", inPath, "-out", outPath, "-iterations", "0"},
		{"texnormal2height", "-in", inPath, "-out", outPath, "-iterations", "1025"},
		{"texnormal2height", "-in", inPath, "-out", outPath, "-scale", "0"},
		{"texnormal2height", "-in", inPath, "-out", outPath, "-scale", "-1"},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file should fail with ExitFailed and valid JSON when -json is set.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"texnormal2height",
		"-in", filepath.Join(dir, "missing.png"),
		"-out", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("expected valid failure JSON, got %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texnormal2height" || failDoc.Error == "" {
		t.Fatalf("unexpected failure JSON envelope: %+v", failDoc)
	}
}
