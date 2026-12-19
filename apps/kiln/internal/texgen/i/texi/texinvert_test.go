package texi

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexInvertCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "normal.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 200, B: 220, A: 190}))

	// OpenGL <-> DirectX normal Y-flip with renormalization and JSON output.
	outPath := filepath.Join(dir, "normal_dx.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texinvert", inPath,
		"-preset", "normal-y",
		"-renormalize-normal",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texinvert normal-y exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tinvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texinvert" || doc.Width != 8 || doc.Height != 8 ||
		doc.Preset != "normal-y" || doc.InvertedChannels != "g" || !doc.RenormalizeNormal ||
		doc.Linear || doc.Output != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	p := got.NRGBAAt(4, 4)
	if p.A != 190 {
		t.Fatalf("expected alpha=190 preserved, got %d", p.A)
	}
	if p.G >= 128 {
		t.Fatalf("expected flipped normal Y < 128, got %d", p.G)
	}

	// Custom swizzle + text output.
	swizOut := filepath.Join(dir, "swiz.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texinvert", inPath,
		"-swizzle", "rGb1",
		"-o", swizOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texinvert swizzle exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), swizOut) ||
		!strings.Contains(stdout.String(), "swizzle=rGb1") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	gotSwiz := clikittest.ReadNRGBA(t, swizOut).NRGBAAt(4, 4)
	if gotSwiz != (color.NRGBA{R: 128, G: 55, B: 220, A: 255}) {
		t.Fatalf("swizzle rGb1 pixel = %+v, want (128,55,220,255)", gotSwiz)
	}

	// Linear-space inversion.
	linOut := filepath.Join(dir, "linear.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texinvert", inPath,
		"-preset", "rgb",
		"-linear",
		"-o", linOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texinvert linear exit %d, stderr=%s", code, stderr.String())
	}
	var linDoc tinvResult
	if err := json.Unmarshal(stdout.Bytes(), &linDoc); err != nil {
		t.Fatalf("unmarshal linear json: %v", err)
	}
	if !linDoc.Linear || linDoc.Preset != "rgb" || linDoc.InvertedChannels != "rgb" {
		t.Fatalf("unexpected linear doc: %+v", linDoc)
	}
}

func TestTexInvertCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texinvert"},
		{"texinvert", inPath},
		{"texinvert", inPath, "-preset", "bogus", "-o", outPath},
		{"texinvert", inPath, "-preset", "normal-y", "-channels", "r", "-o", outPath},
		{"texinvert", inPath, "-channels", "xyz", "-o", outPath},
		{"texinvert", inPath, "-channels", "gg", "-o", outPath},
		{"texinvert", inPath, "-swizzle", "rgb", "-o", outPath},
		{"texinvert", inPath, "-swizzle", "rgb2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
