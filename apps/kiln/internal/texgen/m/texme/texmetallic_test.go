package texme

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

func TestTexMetallicCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			var c color.NRGBA
			if x < 16 {
				c = color.NRGBA{R: 185, G: 190, B: 195, A: 255}
			} else {
				c = color.NRGBA{R: 195, G: 42, B: 35, A: 255}
			}
			if x < 2 && y < 2 {
				c.A = 0
			}
			src.SetNRGBA(x, y, c)
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "metallic.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texmetallic", inPath,
		"-mode", "painted",
		"-luma-min", "0.35",
		"-sat-max", "0.35",
		"-edge-wear", "0.7",
		"-rust-cut", "0.6",
		"-scale", "1.5",
		"-seed", "9",
		"-wrap=true",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmetallic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmetResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texmetallic" || doc.Width != 32 || doc.Height != 32 || doc.Mode != "painted" || !doc.Tileable || doc.Binary {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: got %q want %q", doc.Output, outPath)
	}
	if doc.MetallicFraction < 0.4 || doc.MeanMetallic < 0.4 {
		t.Fatalf("expected ~0.5 metallic fraction, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(0, 0).A != 0 || got.NRGBAAt(8, 16).A != 255 {
		t.Fatalf("expected alpha preserved in output")
	}
	if got.NRGBAAt(8, 16).R <= got.NRGBAAt(24, 16).R {
		t.Fatalf("expected steel side brighter than painted red side")
	}

	// Text mode with binary threshold & invert.
	binPath := filepath.Join(dir, "metallic_bin.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texmetallic", inPath,
		"-mode", "threshold",
		"-threshold", "0.5",
		"-softness", "0.1",
		"-binary",
		"-invert",
		"-wrap=false",
		"-o", binPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmetallic binary exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), binPath) || !strings.Contains(stdout.String(), "binary=true") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	bin := clikittest.ReadNRGBA(t, binPath)
	for y := range 32 {
		for x := range 32 {
			v := bin.NRGBAAt(x, y).R
			if v != 0 && v != 255 {
				t.Fatalf("expected binary 0 or 255 at (%d,%d), got %d", x, y, v)
			}
		}
	}
}

func TestTexMetallicCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texmetallic"},
		{"texmetallic", inPath},
		{"texmetallic", inPath, "-mode", "invalid", "-o", outPath},
		{"texmetallic", inPath, "-threshold", "-0.1", "-o", outPath},
		{"texmetallic", inPath, "-threshold", "1.1", "-o", outPath},
		{"texmetallic", inPath, "-softness", "-0.1", "-o", outPath},
		{"texmetallic", inPath, "-luma-min", "1.5", "-o", outPath},
		{"texmetallic", inPath, "-sat-max", "-0.1", "-o", outPath},
		{"texmetallic", inPath, "-edge-wear", "1.2", "-o", outPath},
		{"texmetallic", inPath, "-rust-cut", "-0.1", "-o", outPath},
		{"texmetallic", inPath, "-scale", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
