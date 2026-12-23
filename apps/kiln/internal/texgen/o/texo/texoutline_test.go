package texo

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

func TestTexOutlineCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 10; y < 22; y++ {
		for x := 10; x < 22; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Outline + glow + shadow + expand + -json.
	outPath := filepath.Join(dir, "outlined.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texoutline", inPath,
		"-outline-width", "2",
		"-outline-color", "#ff0000",
		"-glow-radius", "4",
		"-glow-color", "#ffdd44",
		"-glow-intensity", "0.8",
		"-shadow-dx", "3",
		"-shadow-dy", "3",
		"-shadow-blur", "2",
		"-shadow-color", "#000000",
		"-shadow-opacity", "0.6",
		"-expand",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texoutline exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc toutResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texoutline" || doc.Output != outPath ||
		doc.WidthBefore != 32 || doc.HeightBefore != 32 ||
		doc.WidthAfter <= 32 || doc.HeightAfter <= 32 ||
		doc.OutlineWidth != 2 || doc.GlowRadius != 4 || !doc.HasShadow || doc.PixelsAdded <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != doc.WidthAfter || got.Bounds().Dy() != doc.HeightAfter {
		t.Fatalf("image size %v != report %dx%d", got.Bounds(), doc.WidthAfter, doc.HeightAfter)
	}

	// Plain text output without -expand.
	plainOut := filepath.Join(dir, "plain.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texoutline", inPath, "-outline-width", "2", "-outline-color", "#ff0000", "-o", plainOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texoutline plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), plainOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	gotPlain := clikittest.ReadNRGBA(t, plainOut)
	if gotPlain.NRGBAAt(9, 15) != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("expected opaque red outline at (9,15), got %v", gotPlain.NRGBAAt(9, 15))
	}
	if gotPlain.NRGBAAt(15, 15) != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("expected white interior at (15,15), got %v", gotPlain.NRGBAAt(15, 15))
	}
}

func TestTexOutlineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texoutline"},
		{"texoutline", inPath},
		{"texoutline", inPath, "-alpha-threshold", "-1", "-o", outPath},
		{"texoutline", inPath, "-alpha-threshold", "256", "-o", outPath},
		{"texoutline", inPath, "-outline-width", "-1", "-o", outPath},
		{"texoutline", inPath, "-outline-width", "65", "-o", outPath},
		{"texoutline", inPath, "-outline-color", "red", "-o", outPath},
		{"texoutline", inPath, "-glow-radius", "-1", "-o", outPath},
		{"texoutline", inPath, "-glow-radius", "65", "-o", outPath},
		{"texoutline", inPath, "-glow-color", "#123", "-o", outPath},
		{"texoutline", inPath, "-glow-intensity", "-0.1", "-o", outPath},
		{"texoutline", inPath, "-glow-intensity", "2.5", "-o", outPath},
		{"texoutline", inPath, "-shadow-blur", "-1", "-o", outPath},
		{"texoutline", inPath, "-shadow-blur", "33", "-o", outPath},
		{"texoutline", inPath, "-shadow-color", "000000", "-o", outPath},
		{"texoutline", inPath, "-shadow-opacity", "-0.1", "-o", outPath},
		{"texoutline", inPath, "-shadow-opacity", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
