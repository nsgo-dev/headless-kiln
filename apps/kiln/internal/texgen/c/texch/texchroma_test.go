package texch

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

func TestTexChromaCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	src := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			c := color.NRGBA{R: 0, G: 255, B: 0, A: 255}
			if x >= 6 && x < 18 && y >= 6 && y < 18 {
				c = color.NRGBA{R: 220, G: 60, B: 50, A: 255}
			}
			src.SetNRGBA(x, y, c)
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "cutout.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texchroma", inPath,
		"-key", "auto",
		"-space", "ycbcr",
		"-tolerance", "0.15",
		"-softness", "0.10",
		"-despill", "0.8",
		"-erode", "1",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texchroma exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tchrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texchroma" || doc.Width != 24 || doc.Height != 24 ||
		doc.Key != "#00ff00" || doc.Space != "ycbcr" || doc.Erode != 1 || doc.Output != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.TransparentFraction <= 0 || doc.OpaqueFraction <= 0 {
		t.Fatalf("expected both transparent and opaque pixels, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("expected corner transparent, got A=%d", got.NRGBAAt(0, 0).A)
	}
	if got.NRGBAAt(12, 12).A != 255 {
		t.Fatalf("expected center opaque, got A=%d", got.NRGBAAt(12, 12).A)
	}

	// Text output with rgb space and invert.
	invOut := filepath.Join(dir, "mask.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texchroma", inPath,
		"-key", "green",
		"-space", "rgb",
		"-invert",
		"-o", invOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texchroma text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), invOut) ||
		!strings.Contains(stdout.String(), "key=#00ff00") ||
		!strings.Contains(stdout.String(), "space=rgb") ||
		!strings.Contains(stdout.String(), "invert=true") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexChromaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 0, G: 255, B: 0, A: 255}))

	cases := [][]string{
		{"texchroma"},
		{"texchroma", inPath},
		{"texchroma", inPath, "-key", "purple", "-o", outPath},
		{"texchroma", inPath, "-space", "hsv", "-o", outPath},
		{"texchroma", inPath, "-tolerance", "-0.1", "-o", outPath},
		{"texchroma", inPath, "-tolerance", "1.5", "-o", outPath},
		{"texchroma", inPath, "-softness", "-0.1", "-o", outPath},
		{"texchroma", inPath, "-despill", "1.2", "-o", outPath},
		{"texchroma", inPath, "-erode", "-1", "-o", outPath},
		{"texchroma", inPath, "-erode", "5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
