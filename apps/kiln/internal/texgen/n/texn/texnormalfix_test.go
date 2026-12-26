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

func TestTexNormalFixCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "broken_bc5.png")

	// BC5-like 2-channel normal map with zeroed Blue channel (B=0) and non-opaque alpha.
	const w, h = 16, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{
				R: 192, // nx ~ +0.5
				G: 128, // ny = 0
				B: 0,   // missing/corrupt Z
				A: 200,
			})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "fixed.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texnormalfix",
		"-in", inPath,
		"-o", outPath,
		"-reconstruct-z",
		"-flip-y",
		"-strength", "1.0",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texnormalfix exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tnfxResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texnormalfix" {
		t.Fatalf("unexpected envelope: %+v", doc)
	}
	if doc.Input != inPath || doc.Output != outPath || doc.Width != w || doc.Height != h {
		t.Fatalf("unexpected report: %+v", doc.TexNormalFixReport)
	}
	if !doc.ReconstructZ || !doc.FlipY || doc.FlipX || doc.UnpackDXT5nm {
		t.Fatalf("unexpected flags in report: %+v", doc.TexNormalFixReport)
	}
	if doc.NegativeZBefore != w*h {
		t.Fatalf("expected NegativeZBefore=%d, got %d", w*h, doc.NegativeZBefore)
	}
	if math.Abs(doc.AvgLenAfter-1.0) > 0.02 || doc.AvgZAfter < 0.8 {
		t.Fatalf("expected unit length and reconstructed Z > 0.8, got %+v", doc.TexNormalFixReport)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	px := got.NRGBAAt(8, 8)
	if px.B < 220 || px.A != 255 {
		t.Fatalf("expected reconstructed B >= 220 and opaque A=255, got %+v", px)
	}

	// Plain text mode with -strength 0 flattens to (128, 128, 255).
	flatPath := filepath.Join(dir, "flat.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texnormalfix",
		"-in", inPath,
		"-o", flatPath,
		"-strength", "0",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texnormalfix plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), flatPath) || !strings.Contains(stdout.String(), "strength=0.00") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	flatImg := clikittest.ReadNRGBA(t, flatPath)
	if px := flatImg.NRGBAAt(4, 4); px != (color.NRGBA{R: 128, G: 128, B: 255, A: 255}) {
		t.Fatalf("expected flat neutral normal (128,128,255,255), got %+v", px)
	}
}

func TestTexNormalFixKeepAlpha(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, in, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 255, A: 77}))
	for _, c := range []struct {
		args []string
		want uint8
	}{{nil, 255}, {[]string{"-keep-alpha"}, 77}} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"texnormalfix", "-in", in, "-o", out}, c.args...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%v: exit %d, stderr=%s", c.args, code, stderr.String())
		}
		if got := clikittest.ReadNRGBA(t, out).NRGBAAt(1, 1).A; got != c.want {
			t.Errorf("%v: alpha %d, want %d", c.args, got, c.want)
		}
	}
}

func TestTexNormalFixCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))

	usageCases := [][]string{
		{"texnormalfix"},
		{"texnormalfix", "-in", inPath},
		{"texnormalfix", "-o", outPath},
		{"texnormalfix", "-in", inPath, "-o", outPath, "extra"},
		{"texnormalfix", "-in", inPath, "-o", outPath, "-strength", "-0.5"},
		{"texnormalfix", "-in", inPath, "-o", outPath, "-clamp-z", "-0.1"},
		{"texnormalfix", "-in", inPath, "-o", outPath, "-clamp-z", "1.5"},
		{"texnormalfix", "-in", inPath, "-o", outPath, "-keep-alpha", "-unpack-dxt5nm"},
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
		"texnormalfix",
		"-in", filepath.Join(dir, "missing.png"),
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("expected valid failure JSON, got %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texnormalfix" || failDoc.Error == "" {
		t.Fatalf("unexpected failure JSON envelope: %+v", failDoc)
	}
}
