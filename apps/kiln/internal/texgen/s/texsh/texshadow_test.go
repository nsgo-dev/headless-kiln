package texsh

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

func TestTexShadowCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 10; y < 22; y++ {
		for x := 10; x < 22; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Drop shadow with -json.
	outJSON := filepath.Join(dir, "shadow.png")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"texshadow",
		"-in", inPath,
		"-out", outJSON,
		"-offset-x", "4",
		"-offset-y", "4",
		"-blur", "2",
		"-spread", "1",
		"-color", "#000000",
		"-opacity", "0.65",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("texshadow json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tshdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texshadow" || doc.Output != outJSON {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.SrcWidth != 32 || doc.SrcHeight != 32 || doc.OutWidth != 32 || doc.OutHeight != 32 {
		t.Fatalf("unexpected dimensions: %+v", doc)
	}
	if doc.ShadowPixels <= 0 {
		t.Fatalf("expected ShadowPixels > 0, got %d", doc.ShadowPixels)
	}
	gotImg := clikittest.ReadNRGBA(t, outJSON)
	if got := gotImg.NRGBAAt(15, 15); got != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("expected preserved red center, got %+v", got)
	}

	// Expanded cyan outer glow + shadow-only with plain text output.
	outGlow := filepath.Join(dir, "glow.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"texshadow",
		"-in", inPath,
		"-out", outGlow,
		"-offset-x", "0",
		"-offset-y", "0",
		"-blur", "2",
		"-spread", "2",
		"-color", "#00ffff",
		"-opacity", "0.8",
		"-expand",
		"-shadow-only",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("texshadow glow exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outGlow) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	glowImg := clikittest.ReadNRGBA(t, outGlow)
	if glowImg.Bounds().Dx() <= 32 || glowImg.Bounds().Dy() <= 32 {
		t.Fatalf("expected expanded canvas > 32x32, got %v", glowImg.Bounds())
	}
	for y := range glowImg.Bounds().Dy() {
		for x := range glowImg.Bounds().Dx() {
			if px := glowImg.NRGBAAt(x, y); px.R != 0 {
				t.Fatalf("expected shadow-only cyan (R=0) at (%d,%d), got %+v", x, y, px)
			}
		}
	}
}

func TestTexShadowCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	usageCases := [][]string{
		{"texshadow"},
		{"texshadow", "-in", inPath},
		{"texshadow", "-out", outPath},
		{"texshadow", "-in", inPath, "-out", outPath, "extra.png"},
		{"texshadow", "-in", inPath, "-out", outPath, "-blur", "-1"},
		{"texshadow", "-in", inPath, "-out", outPath, "-spread", "-2"},
		{"texshadow", "-in", inPath, "-out", outPath, "-opacity", "1.5"},
		{"texshadow", "-in", inPath, "-out", outPath, "-opacity", "-0.1"},
		{"texshadow", "-in", inPath, "-out", outPath, "-color", "not-hex"},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns non-zero runtime error and valid -json failure envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texshadow", "-in", filepath.Join(dir, "missing.png"), "-out", outPath, "-json"}, nil, &stdout, &stderr)
	if code == ExitOK {
		t.Fatalf("expected non-zero exit for missing input file")
	}
	var doc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Command != "texshadow" || doc.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", doc)
	}
}
