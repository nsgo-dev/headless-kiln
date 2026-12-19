package texsp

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

func TestTexSpriteTintCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 4; y < 12; y++ {
		for x := 4; x < 12; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 220, G: 30, B: 20, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Hit-flash with -json.
	outFlash := filepath.Join(dir, "flash.png")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"texspritetint",
		"-in", inPath,
		"-out", outFlash,
		"-preset", "hit-flash",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("texspritetint json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tsptResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texspritetint" || doc.Output != outFlash {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Preset != "hit-flash" || doc.Blend != "flash" || doc.Color != "#ffffff" || doc.OpaquePixels != 64 {
		t.Fatalf("unexpected report fields: %+v", doc.TexSpriteTintReport)
	}
	flashImg := clikittest.ReadNRGBA(t, outFlash)
	if bg := flashImg.NRGBAAt(0, 0); bg != (color.NRGBA{0, 0, 0, 0}) {
		t.Fatalf("expected transparent background, got %+v", bg)
	}
	if fg := flashImg.NRGBAAt(8, 8); fg.R < 245 || fg.G < 210 || fg.B < 210 || fg.A != 255 {
		t.Fatalf("expected bright white hit-flash pixel, got %+v", fg)
	}

	// Silhouette with custom color override and plain text output.
	outSil := filepath.Join(dir, "silhouette.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"texspritetint",
		"-in", inPath,
		"-out", outSil,
		"-preset", "silhouette",
		"-color", "#102030",
		"-strength", "1.0",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("texspritetint silhouette exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSil) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	silImg := clikittest.ReadNRGBA(t, outSil)
	if fg := silImg.NRGBAAt(8, 8); fg != (color.NRGBA{R: 16, G: 32, B: 48, A: 255}) {
		t.Fatalf("expected exact silhouette (16,32,48,255), got %+v", fg)
	}
	if bg := silImg.NRGBAAt(0, 0); bg != (color.NRGBA{0, 0, 0, 0}) {
		t.Fatalf("expected transparent background, got %+v", bg)
	}
}

func TestTexSpriteTintCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	usageCases := [][]string{
		{"texspritetint"},
		{"texspritetint", "-in", inPath},
		{"texspritetint", "-out", outPath},
		{"texspritetint", "-in", inPath, "-out", outPath, "extra.png"},
		{"texspritetint", "-in", inPath, "-out", outPath, "-preset", "bogus"},
		{"texspritetint", "-in", inPath, "-out", outPath, "-blend", "bogus"},
		{"texspritetint", "-in", inPath, "-out", outPath, "-color", "not-hex"},
		{"texspritetint", "-in", inPath, "-out", outPath, "-strength", "1.5"},
		{"texspritetint", "-in", inPath, "-out", outPath, "-strength", "-0.1"},
		{"texspritetint", "-in", inPath, "-out", outPath, "-alpha-scale", "1.5"},
		{"texspritetint", "-in", inPath, "-out", outPath, "-alpha-scale", "-0.1"},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns non-zero runtime error and valid -json failure envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texspritetint", "-in", filepath.Join(dir, "missing.png"), "-out", outPath, "-json"}, nil, &stdout, &stderr)
	if code == ExitOK {
		t.Fatalf("expected non-zero exit for missing input file")
	}
	var doc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Command != "texspritetint" || doc.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", doc)
	}
}
