package texh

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

func TestTexHalftoneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			r := uint8(x * 8)
			g := uint8(y * 8)
			b := uint8((31 - x) * 8)
			a := uint8(255)
			if x < 4 && y < 4 {
				a = 80
			}
			src.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON output with CMYK rosette and diamond shape.
	cmykOut := filepath.Join(dir, "cmyk.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texhalftone", inPath,
		"-mode", "cmyk",
		"-shape", "diamond",
		"-cell-size", "6",
		"-angle", "30",
		"-contrast", "1.2",
		"-softness", "0.2",
		"-mix", "0.9",
		"-o", cmykOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texhalftone cmyk exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc thlfResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texhalftone" || doc.Width != 32 || doc.Height != 32 ||
		doc.Mode != "cmyk" || doc.Shape != "diamond" || doc.CellSize != 6 || doc.Angle != 30 ||
		doc.MeanInkCoverage <= 0 || doc.Output != cmykOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	gotCMYK := clikittest.ReadNRGBA(t, cmykOut)
	if gotCMYK.NRGBAAt(0, 0).A != 80 || gotCMYK.NRGBAAt(16, 16).A != 255 {
		t.Fatalf("expected alpha preserved (0,0)=%d (16,16)=%d",
			gotCMYK.NRGBAAt(0, 0).A, gotCMYK.NRGBAAt(16, 16).A)
	}

	// Text output with mono line screen and custom ink/paper colors.
	monoOut := filepath.Join(dir, "mono.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texhalftone", inPath,
		"-mode", "mono",
		"-shape", "line",
		"-ink", "#1a1a2e",
		"-paper", "#f5f0e1",
		"-invert",
		"-o", monoOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texhalftone mono exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), monoOut) ||
		!strings.Contains(stdout.String(), "mode=mono") ||
		!strings.Contains(stdout.String(), "shape=line") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	// Color mode with square shape and mix=0 identity check.
	colorOut := filepath.Join(dir, "color.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texhalftone", inPath,
		"-mode", "color",
		"-shape", "square",
		"-mix", "0",
		"-o", colorOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texhalftone color exit %d, stderr=%s", code, stderr.String())
	}
	gotColor := clikittest.ReadNRGBA(t, colorOut)
	if !bytes.Equal(gotColor.Pix, src.Pix) {
		t.Fatal("expected mix=0 CLI output to match input pixels")
	}
}

func TestTexHalftoneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texhalftone"},
		{"texhalftone", inPath},
		{"texhalftone", inPath, "-mode", "sepia", "-o", outPath},
		{"texhalftone", inPath, "-shape", "star", "-o", outPath},
		{"texhalftone", inPath, "-cell-size", "1", "-o", outPath},
		{"texhalftone", inPath, "-cell-size", "200", "-o", outPath},
		{"texhalftone", inPath, "-contrast", "0.05", "-o", outPath},
		{"texhalftone", inPath, "-contrast", "5.0", "-o", outPath},
		{"texhalftone", inPath, "-softness", "-0.1", "-o", outPath},
		{"texhalftone", inPath, "-softness", "1.1", "-o", outPath},
		{"texhalftone", inPath, "-mix", "-0.1", "-o", outPath},
		{"texhalftone", inPath, "-mix", "1.1", "-o", outPath},
		{"texhalftone", inPath, "-ink", "#12345", "-o", outPath},
		{"texhalftone", inPath, "-paper", "nothex", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns ExitFailed with JSON envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texhalftone", filepath.Join(dir, "missing.png"),
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
}
