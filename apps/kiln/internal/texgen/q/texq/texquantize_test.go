package texq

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

func TestTexQuantizeCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grad.png")
	const w, h = 48, 48
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			a := uint8(255)
			if x < 4 && y < 4 {
				a = 0
			}
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / (w - 1)),
				G: uint8((y * 255) / (h - 1)),
				B: uint8(((x + y) * 255) / (w + h - 2)),
				A: a,
			})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON mode with median-cut + bayer4 dithering.
	outPath := filepath.Join(dir, "quant.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texquantize",
		"-in", inPath,
		"-out", outPath,
		"-colors", "8",
		"-preset", "median-cut",
		"-dither", "bayer4",
		"-dither-strength", "0.5",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texquantize json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tqntzResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texquantize" || doc.Width != w || doc.Height != h ||
		doc.Preset != "median-cut" || doc.Dither != "bayer4" ||
		doc.RequestedColors != 8 || doc.Output != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.UniqueColorsAfter > 8 || doc.UniqueColorsAfter >= doc.UniqueColorsBefore {
		t.Fatalf("expected color reduction: before=%d after=%d", doc.UniqueColorsBefore, doc.UniqueColorsAfter)
	}
	if len(doc.Palette) == 0 || len(doc.Palette) > 8 {
		t.Fatalf("unexpected palette: %v", doc.Palette)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(1, 1).A != 0 || got.NRGBAAt(20, 20).A != 255 {
		t.Fatalf("expected alpha preserved in output")
	}

	// Plain text mode with custom palette + floyd dithering + binary alpha.
	textOut := filepath.Join(dir, "custom.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texquantize",
		"-in", inPath,
		"-out", textOut,
		"-preset", "custom",
		"-palette", "#ff0000,#00ff00,#0000ff",
		"-dither", "floyd",
		"-dither-strength", "0.6",
		"-alpha-threshold", "128",
		"-binary-alpha",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texquantize text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textOut) ||
		!strings.Contains(stdout.String(), "preset=custom") ||
		!strings.Contains(stdout.String(), "dither=floyd") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexQuantizeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 120, G: 180, B: 200, A: 255}))

	cases := [][]string{
		{"texquantize"},
		{"texquantize", "-in", inPath},
		{"texquantize", "-out", outPath},
		{"texquantize", "extra.png", "-in", inPath, "-out", outPath},
		{"texquantize", "-in", inPath, "-out", outPath, "-colors", "1"},
		{"texquantize", "-in", inPath, "-out", outPath, "-colors", "257"},
		{"texquantize", "-in", inPath, "-out", outPath, "-preset", "invalid"},
		{"texquantize", "-in", inPath, "-out", outPath, "-preset", "custom"},
		{"texquantize", "-in", inPath, "-out", outPath, "-dither", "invalid"},
		{"texquantize", "-in", inPath, "-out", outPath, "-dither-strength", "-0.1"},
		{"texquantize", "-in", inPath, "-out", outPath, "-dither-strength", "1.5"},
		{"texquantize", "-in", inPath, "-out", outPath, "-alpha-threshold", "-1"},
		{"texquantize", "-in", inPath, "-out", outPath, "-alpha-threshold", "256"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Failure with -json emits a valid JSON error envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texquantize", "-in", filepath.Join(dir, "missing.png"), "-out", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "texquantize" || errDoc.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", errDoc)
	}
}
