package texd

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

func TestTexDitherCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 24))
	for y := range 24 {
		for x := range 32 {
			r := uint8(x * 8)
			g := uint8(y * 10)
			b := uint8((31 - x) * 8)
			a := uint8(((x + y) * 255) / 54)
			src.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON output with atkinson + 1bit + alpha-dither.
	outPath := filepath.Join(dir, "dither_1bit.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texdither", inPath,
		"-method", "atkinson",
		"-palette", "1bit",
		"-strength", "0.9",
		"-serpentine=true",
		"-alpha-dither",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texdither atkinson exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tdthResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texdither" || doc.Width != 32 || doc.Height != 24 ||
		doc.Method != "atkinson" || doc.Palette != "1bit" || !doc.Serpentine ||
		doc.UniqueColors < 1 || doc.UniqueColors > 2 || doc.Output != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	for y := range 24 {
		for x := range 32 {
			a := got.NRGBAAt(x, y).A
			if a != 0 && a != 255 {
				t.Fatalf("expected binary alpha at (%d,%d), got %d", x, y, a)
			}
		}
	}

	// Text output with gameboy palette and floyd-steinberg.
	gbOut := filepath.Join(dir, "gb.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texdither", inPath,
		"-method", "floyd-steinberg",
		"-palette", "gameboy",
		"-serpentine=false",
		"-o", gbOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texdither gameboy exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), gbOut) ||
		!strings.Contains(stdout.String(), "method=floyd-steinberg") ||
		!strings.Contains(stdout.String(), "palette=gameboy") ||
		!strings.Contains(stdout.String(), "serpentine=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexDitherCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texdither"},
		{"texdither", inPath},
		{"texdither", inPath, "-method", "jarvis", "-o", outPath},
		{"texdither", inPath, "-palette", "nes", "-o", outPath},
		{"texdither", inPath, "-levels", "1", "-o", outPath},
		{"texdither", inPath, "-levels", "65", "-o", outPath},
		{"texdither", inPath, "-strength", "-0.1", "-o", outPath},
		{"texdither", inPath, "-strength", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
