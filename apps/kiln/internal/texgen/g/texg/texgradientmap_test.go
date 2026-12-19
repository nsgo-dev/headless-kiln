package texg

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

func TestTexGradientMapCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "ramp.png")
	const w, h = 64, 8
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8((x * 255) / (w - 1))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 220})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. Custom stops with -json output.
	customOut := filepath.Join(dir, "custom.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texgradientmap",
		"-in", inPath,
		"-out", customOut,
		"-stops", "0:#000000,0.5:#ff0000,1:#ffffff",
		"-interp", "linear",
		"-source", "luma",
		"-mix", "1.0",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texgradientmap custom exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tgrmpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texgradientmap" || doc.Preset != "custom" ||
		doc.Interp != "linear" || doc.Source != "luma" || doc.StopCount != 3 ||
		doc.Width != w || doc.Height != h || doc.Input != inPath || doc.Output != customOut {
		t.Fatalf("unexpected custom doc: %+v", doc)
	}
	got := clikittest.ReadNRGBA(t, customOut)
	if p := got.NRGBAAt(0, 0); p != (color.NRGBA{R: 0, G: 0, B: 0, A: 220}) {
		t.Fatalf("left pixel = %+v, want black with alpha 220", p)
	}
	if p := got.NRGBAAt(w-1, 0); p != (color.NRGBA{R: 255, G: 255, B: 255, A: 220}) {
		t.Fatalf("right pixel = %+v, want white with alpha 220", p)
	}

	// 2. Built-in preset with -invert, -linear, and plain text output.
	presetOut := filepath.Join(dir, "fire.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texgradientmap",
		"-in", inPath,
		"-out", presetOut,
		"-preset", "fire",
		"-interp", "smooth",
		"-invert",
		"-linear",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texgradientmap fire exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), presetOut) ||
		!strings.Contains(stdout.String(), "preset=fire") ||
		!strings.Contains(stdout.String(), "interp=smooth") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
	gotFire := clikittest.ReadNRGBA(t, presetOut)
	if gotFire.NRGBAAt(0, 0).R <= gotFire.NRGBAAt(w-1, 0).R {
		t.Fatalf("expected inverted fire ramp bright on left, dark on right: left=%+v right=%+v",
			gotFire.NRGBAAt(0, 0), gotFire.NRGBAAt(w-1, 0))
	}
}

func TestTexGradientMapCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texgradientmap"},
		{"texgradientmap", "-in", inPath},
		{"texgradientmap", "-out", outPath},
		{"texgradientmap", "extra.png", "-in", inPath, "-out", outPath, "-preset", "fire"},
		{"texgradientmap", "-in", inPath, "-out", outPath},
		{"texgradientmap", "-in", inPath, "-out", outPath, "-preset", "unknown"},
		{"texgradientmap", "-in", inPath, "-out", outPath, "-preset", "fire", "-interp", "cubic"},
		{"texgradientmap", "-in", inPath, "-out", outPath, "-preset", "fire", "-source", "hsv"},
		{"texgradientmap", "-in", inPath, "-out", outPath, "-preset", "fire", "-mix", "-0.1"},
		{"texgradientmap", "-in", inPath, "-out", outPath, "-preset", "fire", "-mix", "1.5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Runtime error in JSON mode (malformed stops).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texgradientmap",
		"-in", inPath,
		"-out", outPath,
		"-stops", "#000000",
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("expected ExitFailed on single stop, got %d; stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Error == "" {
		t.Fatalf("expected error JSON document, got %+v", errDoc)
	}
}
