package texco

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

func TestTexColorizeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cloak.png")

	// 4x2 image: left half pure red, right half neutral gray, with alpha on top-right.
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := range 2 {
		for x := range 4 {
			if x < 2 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
			} else {
				a := uint8(255)
				if x == 3 && y == 0 {
					a = 128
				}
				src.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: a})
			}
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Selective HSV hue shift with -json.
	outHSV := filepath.Join(dir, "blue_cloak.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texcolorize",
		"-in", inPath,
		"-o", outHSV,
		"-mode", "hsv",
		"-target-hue", "0",
		"-hue-range", "30",
		"-hue-shift", "240",
		"-min-sat", "0.15",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcolorize hsv exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tclrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texcolorize" || doc.Mode != "hsv" || doc.Width != 4 || doc.Height != 2 || doc.ModifiedPixels != 4 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Input != inPath || doc.Output != outHSV {
		t.Fatalf("unexpected paths: in=%q out=%q", doc.Input, doc.Output)
	}

	got := clikittest.ReadNRGBA(t, outHSV)
	if got.NRGBAAt(0, 0) != (color.NRGBA{R: 0, G: 0, B: 255, A: 255}) {
		t.Fatalf("expected blue cloak pixel, got %+v", got.NRGBAAt(0, 0))
	}
	if got.NRGBAAt(2, 0) != (color.NRGBA{R: 128, G: 128, B: 128, A: 255}) {
		t.Fatalf("expected neutral gray untouched, got %+v", got.NRGBAAt(2, 0))
	}
	if got.NRGBAAt(3, 0).A != 128 {
		t.Fatalf("expected alpha preserved, got %d", got.NRGBAAt(3, 0).A)
	}

	// Plain-text output.
	outTint := filepath.Join(dir, "tint.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texcolorize", "-in", inPath, "-o", outTint, "-mode", "colorize", "-target-hue", "210"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcolorize colorize exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTint) || !strings.Contains(stdout.String(), "mode=colorize") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestTexColorizeCLIUsageAndRuntimeErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 255, G: 0, B: 0, A: 255}))

	cases := [][]string{
		{"texcolorize"},
		{"texcolorize", "-in", inPath},
		{"texcolorize", "-o", outPath},
		{"texcolorize", "extra", "-in", inPath, "-o", outPath},
		{"texcolorize", "-in", inPath, "-o", outPath, "-mode", "invalid"},
		{"texcolorize", "-in", inPath, "-o", outPath, "-hue-shift", "400"},
		{"texcolorize", "-in", inPath, "-o", outPath, "-target-hue", "360"},
		{"texcolorize", "-in", inPath, "-o", outPath, "-hue-range", "200"},
		{"texcolorize", "-in", inPath, "-o", outPath, "-min-sat", "1.5"},
		{"texcolorize", "-in", inPath, "-o", outPath, "-saturation", "5"},
		{"texcolorize", "-in", inPath, "-o", outPath, "-val-scale", "-1"},
		{"texcolorize", "-in", inPath, "-o", outPath, "-target-saturation", "-0.5"},
		{"texcolorize", "-in", inPath, "-o", outPath, "-mode", "colorize", "-saturation", "0.5"},
		{"texcolorize", "-in", inPath, "-o", outPath, "-mix", "1.5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns ExitFailed with valid JSON error envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texcolorize",
		"-in", filepath.Join(dir, "missing.png"),
		"-hue-shift", "30",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing -in: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "texcolorize" || errDoc.Error == "" {
		t.Fatalf("unexpected error json doc: %+v", errDoc)
	}
}

// TestTexColorizeGradientModes checks that the duotone and tritone modes, which are kiln texgradientmap now, say so.
func TestTexColorizeGradientModes(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.png")
	clikittest.WriteNRGBA(t, in, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 255, A: 255}))
	for _, args := range [][]string{{"-mode", "duotone"}, {"-mode", "tritone"}, {"-shadow", "#101020"}, {"-midtone", "#808080"}, {"-highlight", "#ffe080"}} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"texcolorize", "-in", in, "-o", filepath.Join(dir, "out.png")}, args...), nil, &stdout, &stderr); code != ExitUsage || !strings.Contains(stderr.String(), "texgradientmap") {
			t.Errorf("%v: exit %d, stderr %q, want a usage error naming texgradientmap", args, code, stderr.String())
		}
	}
}
