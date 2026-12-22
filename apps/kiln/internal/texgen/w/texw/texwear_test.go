package texw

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

func TestTexWearCLIStandaloneAndMasked(t *testing.T) {
	dir := t.TempDir()

	// Standalone procedural with JSON output.
	outStandalone := filepath.Join(dir, "chips.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "wear",
		"-out", outStandalone,
		"-width", "48",
		"-height", "32",
		"-style", "chips",
		"-amount", "0.5",
		"-contrast", "0.8",
		"-scale", "5",
		"-scratches", "0.3",
		"-seed", "17",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texwear standalone exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc twrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Width != 48 || doc.Height != 32 || doc.Style != "chips" || doc.Seed != 17 || doc.UsedInputMask {
		t.Fatalf("unexpected standalone doc: %+v", doc)
	}
	if doc.Output != outStandalone || doc.MeanValue <= 0 || doc.MeanValue >= 1 {
		t.Fatalf("unexpected standalone metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outStandalone)
	if got.Bounds().Dx() != 48 || got.Bounds().Dy() != 32 {
		t.Fatalf("unexpected output bounds: %v", got.Bounds())
	}

	// Mask-driven mode with plain text output and -invert.
	inMask := filepath.Join(dir, "curv.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			v := uint8(0)
			if x < 16 {
				v = 255
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inMask, src)

	outMasked := filepath.Join(dir, "rust_masked.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "wear",
		"-in", inMask,
		"-out", outMasked,
		"-style", "rust-edge",
		"-amount", "0.6",
		"-invert",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texwear masked exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMasked) || !strings.Contains(stdout.String(), "style=rust-edge") || !strings.Contains(stdout.String(), "mask=true") {
		t.Fatalf("unexpected plain text output: %q", stdout.String())
	}

	gotMask := clikittest.ReadNRGBA(t, outMasked)
	if gotMask.Bounds().Dx() != 32 || gotMask.Bounds().Dy() != 32 {
		t.Fatalf("unexpected masked output bounds: %v", gotMask.Bounds())
	}
}

func TestTexWearCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "wear"},
		{"gen", "tex", "wear", "extra-arg", "-out", outPath},
		{"gen", "tex", "wear", "-out", outPath, "-style", "bogus"},
		{"gen", "tex", "wear", "-out", outPath, "-width", "0"},
		{"gen", "tex", "wear", "-out", outPath, "-height", "-8"},
		{"gen", "tex", "wear", "-out", outPath, "-amount", "-0.1"},
		{"gen", "tex", "wear", "-out", outPath, "-amount", "1.5"},
		{"gen", "tex", "wear", "-out", outPath, "-contrast", "1.2"},
		{"gen", "tex", "wear", "-out", outPath, "-scale", "0"},
		{"gen", "tex", "wear", "-out", outPath, "-scratches", "-0.2"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns non-zero runtime error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "wear", "-in", filepath.Join(dir, "nope.png"), "-out", outPath, "-json"}, nil, &stdout, &stderr); code == ExitOK {
		t.Fatalf("expected error for missing -in file")
	}
}
