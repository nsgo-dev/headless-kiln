package texcr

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

func TestTexCRTCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "screen.png")
	const w, h = 48, 36
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / (w - 1)),
				G: uint8((y * 255) / (h - 1)),
				B: 180,
				A: 255,
			})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. Default CRT pass with -json output.
	outJSON := filepath.Join(dir, "crt_default.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texcrt",
		"-in", inPath,
		"-out", outJSON,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcrt default exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texcrt" || doc.Width != w || doc.Height != h || doc.Output != outJSON {
		t.Fatalf("unexpected default doc: %+v", doc)
	}
	if doc.BezelPixels <= 0 {
		t.Fatalf("expected bezel pixels with default curvature, got %+v", doc)
	}
	got := clikittest.ReadNRGBA(t, outJSON)
	if got.Bounds().Dx() != w || got.Bounds().Dy() != h {
		t.Fatalf("unexpected output dimensions: %dx%d", got.Bounds().Dx(), got.Bounds().Dy())
	}
	if corner := got.NRGBAAt(0, 0); corner != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("expected black bezel corner, got %+v", corner)
	}

	// 2. Plain text output with custom flat scanline settings.
	outText := filepath.Join(dir, "crt_flat.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texcrt",
		"-in", inPath,
		"-out", outText,
		"-curvature", "0",
		"-scanlines", "0.5",
		"-scanline-pitch", "2",
		"-phosphor", "0.3",
		"-chromatic", "2",
		"-vignette", "0.2",
		"-brightness", "1.2",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcrt flat exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outText) || !strings.Contains(stdout.String(), "bezel=0") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexCRTCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texcrt"},
		{"texcrt", "-in", inPath},
		{"texcrt", "-out", outPath},
		{"texcrt", "extra", "-in", inPath, "-out", outPath},
		{"texcrt", "-in", inPath, "-out", outPath, "-curvature", "-0.1"},
		{"texcrt", "-in", inPath, "-out", outPath, "-curvature", "1.5"},
		{"texcrt", "-in", inPath, "-out", outPath, "-scanlines", "1.1"},
		{"texcrt", "-in", inPath, "-out", outPath, "-scanline-pitch", "0.5"},
		{"texcrt", "-in", inPath, "-out", outPath, "-phosphor", "-0.2"},
		{"texcrt", "-in", inPath, "-out", outPath, "-chromatic", "20"},
		{"texcrt", "-in", inPath, "-out", outPath, "-vignette", "1.2"},
		{"texcrt", "-in", inPath, "-out", outPath, "-brightness", "0"},
		{"texcrt", "-in", inPath, "-out", outPath, "-brightness", "5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
