package texse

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

func TestTexSeamlessCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "gradient.png")
	const w, h = 48, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8(20 + (220*x)/(w-1))
			g := uint8(20 + (220*y)/(h-1))
			b := uint8((int(r) + int(g)) / 2)
			src.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON mode with blend + high-pass.
	outBlend := filepath.Join(dir, "seamless_blend.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texseamless",
		"-in", inPath,
		"-out", outBlend,
		"-mode", "blend",
		"-feather", "0.25",
		"-sharpness", "1.2",
		"-high-pass", "0.5",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texseamless blend exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsmlsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texseamless" || doc.Width != w || doc.Height != h ||
		doc.Mode != "blend" || doc.Feather != 0.25 || doc.Sharpness != 1.2 ||
		doc.HighPass != 0.5 || doc.Output != outBlend || doc.Input != inPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.SeamErrorAfter >= doc.SeamErrorBefore {
		t.Fatalf("expected seam reduction: before=%.6f after=%.6f", doc.SeamErrorBefore, doc.SeamErrorAfter)
	}
	got := clikittest.ReadNRGBA(t, outBlend)
	if got.Bounds().Dx() != w || got.Bounds().Dy() != h {
		t.Fatalf("unexpected output bounds: %v", got.Bounds())
	}

	// Mirror mode with -double-size=true.
	outMirror := filepath.Join(dir, "seamless_mirror.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texseamless",
		"-in", inPath,
		"-out", outMirror,
		"-mode", "mirror",
		"-double-size",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texseamless mirror exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var mirrorDoc tsmlsResult
	if err := json.Unmarshal(stdout.Bytes(), &mirrorDoc); err != nil {
		t.Fatalf("unmarshal mirror json: %v", err)
	}
	if !mirrorDoc.OK || mirrorDoc.Width != w*2 || mirrorDoc.Height != h*2 || !mirrorDoc.DoubleSize || mirrorDoc.SeamErrorAfter > 1e-6 {
		t.Fatalf("unexpected mirror doc: %+v", mirrorDoc)
	}

	// Plain text output with edge mode.
	outEdge := filepath.Join(dir, "seamless_edge.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texseamless",
		"-in", inPath,
		"-out", outEdge,
		"-mode", "edge",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texseamless edge exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outEdge) ||
		!strings.Contains(stdout.String(), "mode=edge") ||
		!strings.Contains(stdout.String(), "seamError=") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexSeamlessCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texseamless"},
		{"texseamless", "-in", inPath},
		{"texseamless", "-out", outPath},
		{"texseamless", "extra-pos", "-in", inPath, "-out", outPath},
		{"texseamless", "-in", inPath, "-out", outPath, "-mode", "invalid"},
		{"texseamless", "-in", inPath, "-out", outPath, "-feather", "0"},
		{"texseamless", "-in", inPath, "-out", outPath, "-feather", "0.6"},
		{"texseamless", "-in", inPath, "-out", outPath, "-sharpness", "0"},
		{"texseamless", "-in", inPath, "-out", outPath, "-sharpness", "-1"},
		{"texseamless", "-in", inPath, "-out", outPath, "-high-pass", "-0.1"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file should return ExitFailed and a valid JSON error envelope with -json.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texseamless",
		"-in", filepath.Join(dir, "missing.png"),
		"-out", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed", code)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "texseamless" || errDoc.Error == "" {
		t.Fatalf("unexpected error json doc: %+v", errDoc)
	}
}
