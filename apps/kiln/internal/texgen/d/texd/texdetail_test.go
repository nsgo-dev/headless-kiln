package texd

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

func TestTexDetailCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	const w, h = 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			macro := 0.5 + 0.25*math.Sin(2.0*math.Pi*float64(x)/float64(w))
			checker := -0.10
			if (x+y)%2 == 0 {
				checker = 0.10
			}
			v := uint8(math.Round(math.Max(0, math.Min(1, macro+checker)) * 255.0))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. Overlay mode with -json and -grayscale.
	overlayOut := filepath.Join(dir, "detail_overlay.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texdetail",
		"-in", inPath,
		"-out", overlayOut,
		"-mode", "overlay",
		"-radius", "3",
		"-strength", "1.2",
		"-grayscale",
		"-wrap=true",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texdetail overlay exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tdtlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texdetail" || doc.Mode != "overlay" ||
		doc.Width != w || doc.Height != h || !doc.Grayscale || !doc.Wrap ||
		doc.Input != inPath || doc.Output != overlayOut {
		t.Fatalf("unexpected overlay doc: %+v", doc)
	}
	if doc.DetailRMS <= 0.03 {
		t.Fatalf("expected positive DetailRMS, got %v", doc.DetailRMS)
	}
	for ch, mean := range doc.MeanRGB {
		if math.Abs(mean-0.5) > 0.02 {
			t.Fatalf("channel %d mean = %.6f, want ≈ 0.5", ch, mean)
		}
	}
	gotOverlay := clikittest.ReadNRGBA(t, overlayOut)
	if gotOverlay.Bounds().Dx() != w || gotOverlay.Bounds().Dy() != h {
		t.Fatalf("unexpected overlay output bounds: %v", gotOverlay.Bounds())
	}

	// 2. Normal mode with plain text output.
	normIn := filepath.Join(dir, "norm_in.png")
	normOut := filepath.Join(dir, "norm_out.png")
	clikittest.WriteNRGBA(t, normIn, clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 185, G: 150, B: 225, A: 255}))
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texdetail",
		"-in", normIn,
		"-out", normOut,
		"-mode", "normal",
		"-radius", "2",
		"-strength", "1",
		"-wrap=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texdetail normal exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), normOut) ||
		!strings.Contains(stdout.String(), "mode=normal") ||
		!strings.Contains(stdout.String(), "detailRMS=0.000000") {
		t.Fatalf("unexpected plain text stdout: %q", stdout.String())
	}
	gotNorm := clikittest.ReadNRGBA(t, normOut)
	if p := gotNorm.NRGBAAt(8, 8); p.R != 128 || p.G != 128 || p.B != 255 {
		t.Fatalf("expected flattened neutral normal (128,128,255), got %+v", p)
	}
}

func TestTexDetailCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texdetail"},
		{"texdetail", "-in", inPath},
		{"texdetail", "-out", outPath},
		{"texdetail", "-in", inPath, "-out", outPath, "extra"},
		{"texdetail", "-in", inPath, "-out", outPath, "-mode", "invalid"},
		{"texdetail", "-in", inPath, "-out", outPath, "-radius", "0"},
		{"texdetail", "-in", inPath, "-out", outPath, "-radius", "-1"},
		{"texdetail", "-in", inPath, "-out", outPath, "-strength", "0"},
		{"texdetail", "-in", inPath, "-out", outPath, "-strength", "-0.5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file should return ExitFailed with a valid JSON error envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texdetail",
		"-in", filepath.Join(dir, "missing.png"),
		"-out", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "texdetail" || errDoc.Error == "" {
		t.Fatalf("unexpected error json doc: %+v", errDoc)
	}
}
