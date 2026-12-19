package texe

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

func TestTexEmissiveCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	const w, h = 24, 24
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 16, G: 18, B: 22, A: 255})
		}
	}
	// Bright unsaturated white patch (2..5, 2..5).
	for y := 2; y < 6; y++ {
		for x := 2; x < 6; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 245, G: 245, B: 245, A: 255})
		}
	}
	// Bright saturated cyan neon patch (12..16, 12..16).
	for y := 12; y < 16; y++ {
		for x := 12; x < 16; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 255, B: 255, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Chroma mode with glow and -json.
	chromaOut := filepath.Join(dir, "emissive_chroma.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texemissive",
		"-in", inPath,
		"-out", chromaOut,
		"-mode", "chroma",
		"-threshold", "0.75",
		"-min-sat", "0.4",
		"-glow-radius", "2.0",
		"-glow-strength", "0.6",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texemissive chroma exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc temsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texemissive" || doc.Mode != "chroma" ||
		doc.Width != w || doc.Height != h || doc.Input != inPath || doc.Output != chromaOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.EmissiveFraction <= 0 || doc.MeanLuminance <= 0 || doc.PeakLuminance <= 0 {
		t.Fatalf("expected positive emissive metrics, got %+v", doc)
	}
	gotChroma := clikittest.ReadNRGBA(t, chromaOut)
	if p := gotChroma.NRGBAAt(3, 3); p != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("expected white patch rejected in chroma mode, got %+v", p)
	}
	if p := gotChroma.NRGBAAt(14, 14); p.G < 200 || p.B < 200 || p.A != 255 {
		t.Fatalf("expected cyan patch preserved in chroma mode, got %+v", p)
	}
	if p := gotChroma.NRGBAAt(11, 14); p.G == 0 || p.B == 0 {
		t.Fatalf("expected Gaussian glow halo adjacent to cyan patch, got %+v", p)
	}

	// Color mode with tint and plain text output.
	colorOut := filepath.Join(dir, "emissive_color.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texemissive",
		"-in", inPath,
		"-out", colorOut,
		"-mode", "color",
		"-color", "#00ffff",
		"-tolerance", "0.25",
		"-tint", "#00ff80",
		"-intensity", "1.2",
		"-wrap=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texemissive color exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), colorOut) || !strings.Contains(stdout.String(), "mode=color") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
	gotColor := clikittest.ReadNRGBA(t, colorOut)
	if p := gotColor.NRGBAAt(14, 14); p.G < 200 || p.B < 100 || p.R != 0 {
		t.Fatalf("expected tinted cyan emissive pixel, got %+v", p)
	}
}

func TestTexEmissiveCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texemissive"},
		{"texemissive", "-in", inPath},
		{"texemissive", "-out", outPath},
		{"texemissive", "extra.png", "-in", inPath, "-out", outPath},
		{"texemissive", "-in", inPath, "-out", outPath, "-mode", "invalid"},
		{"texemissive", "-in", inPath, "-out", outPath, "-threshold", "-0.1"},
		{"texemissive", "-in", inPath, "-out", outPath, "-threshold", "1.2"},
		{"texemissive", "-in", inPath, "-out", outPath, "-softness", "-0.1"},
		{"texemissive", "-in", inPath, "-out", outPath, "-min-sat", "1.5"},
		{"texemissive", "-in", inPath, "-out", outPath, "-tolerance", "0"},
		{"texemissive", "-in", inPath, "-out", outPath, "-tolerance", "2.0"},
		{"texemissive", "-in", inPath, "-out", outPath, "-intensity", "0"},
		{"texemissive", "-in", inPath, "-out", outPath, "-glow-radius", "-1"},
		{"texemissive", "-in", inPath, "-out", outPath, "-glow-strength", "-0.5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Bad hex color returns ExitFailed (runtime error from media).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texemissive", "-in", inPath, "-out", outPath, "-mode", "color", "-color", "nothex", "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad -color: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Error == "" {
		t.Fatalf("expected failed json envelope, got %+v", errDoc)
	}
}
