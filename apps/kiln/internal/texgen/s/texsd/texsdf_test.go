package texsd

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

func TestTexSDFCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "mask.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			a := uint8(0)
			if x >= 10 && x < 22 && y >= 10 && y < 22 {
				a = 255
			}
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: a})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "sdf.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texsdf", inPath,
		"-channel", "alpha",
		"-mode", "signed",
		"-threshold", "0.5",
		"-spread", "8.0",
		"-alpha-copy",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsdf exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsdfResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texsdf" || doc.Width != 32 || doc.Height != 32 ||
		doc.Channel != "alpha" || doc.Mode != "signed" || doc.Spread != 8.0 || doc.Threshold != 0.5 || !doc.AlphaCopy {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: got %q want %q", doc.Output, outPath)
	}
	if doc.InsideFraction <= 0 || doc.InsideFraction >= 1 {
		t.Fatalf("expected partial inside fraction, got %v", doc.InsideFraction)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	center := got.NRGBAAt(16, 16)
	corner := got.NRGBAAt(0, 0)
	if center.R <= 180 || center.R != center.G || center.G != center.B || center.A != center.R {
		t.Fatalf("expected bright interior with alphaCopy, got %+v", center)
	}
	if corner.R >= 64 || corner.A != corner.R {
		t.Fatalf("expected dark exterior with alphaCopy, got %+v", corner)
	}

	// Text output with luma channel, unsigned mode, invert, and tile.
	lumaPath := filepath.Join(dir, "luma.png")
	lumaSrc := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			v := uint8(0)
			if x == 0 {
				v = 255
			}
			lumaSrc.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, lumaPath, lumaSrc)
	unsignedOut := filepath.Join(dir, "unsigned.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texsdf", lumaPath,
		"-channel", "luma",
		"-mode", "unsigned",
		"-spread", "4",
		"-wrap",
		"-invert",
		"-o", unsignedOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsdf text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), unsignedOut) ||
		!strings.Contains(stdout.String(), "channel=luma") ||
		!strings.Contains(stdout.String(), "mode=unsigned") ||
		!strings.Contains(stdout.String(), "tile=true") ||
		!strings.Contains(stdout.String(), "invert=true") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexSDFCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texsdf"},
		{"texsdf", inPath},
		{"texsdf", inPath, "-channel", "hue", "-o", outPath},
		{"texsdf", inPath, "-mode", "radial", "-o", outPath},
		{"texsdf", inPath, "-threshold", "-0.1", "-o", outPath},
		{"texsdf", inPath, "-threshold", "1.5", "-o", outPath},
		{"texsdf", inPath, "-spread", "0", "-o", outPath},
		{"texsdf", inPath, "-spread", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
