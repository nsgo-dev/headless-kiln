package text

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexTrimCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")

	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 12; y < 18; y++ {
		for x := 10; x < 18; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 220, G: 80, B: 40, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON output with padding + square + pot.
	outPOT := filepath.Join(dir, "icon_pot.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"textrim",
		"-in", inPath,
		"-out", outPOT,
		"-padding", "2",
		"-square",
		"-pot",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("textrim json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc ttrmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "textrim" ||
		doc.OrigWidth != 32 || doc.OrigHeight != 32 ||
		doc.TrimX != 10 || doc.TrimY != 12 || doc.TrimWidth != 8 || doc.TrimHeight != 6 ||
		doc.OutWidth != 16 || doc.OutHeight != 16 ||
		doc.Empty || doc.Output != outPOT {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	// Pivot: padLeft=4, padTop=5 -> (16-10+4)/16 = 10/16 = 0.625, (16-12+5)/16 = 9/16 = 0.5625.
	if math.Abs(doc.PivotX-0.625) > 1e-9 || math.Abs(doc.PivotY-0.5625) > 1e-9 {
		t.Fatalf("pivot = (%v, %v), want (0.625, 0.5625)", doc.PivotX, doc.PivotY)
	}

	got := clikittest.ReadNRGBA(t, outPOT)
	if got.Bounds().Dx() != 16 || got.Bounds().Dy() != 16 {
		t.Fatalf("output size = %dx%d, want 16x16", got.Bounds().Dx(), got.Bounds().Dy())
	}
	if got.NRGBAAt(4, 5) != (color.NRGBA{R: 220, G: 80, B: 40, A: 255}) {
		t.Fatalf("centered sprite pixel mismatch: %+v", got.NRGBAAt(4, 5))
	}

	// Plain text output with color mode.
	bgPath := filepath.Join(dir, "magenta.png")
	bgImg := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			bgImg.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 255, A: 255})
		}
	}
	for y := 4; y < 9; y++ {
		for x := 3; x < 10; x++ {
			bgImg.SetNRGBA(x, y, color.NRGBA{R: 20, G: 180, B: 90, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, bgPath, bgImg)

	outEven := filepath.Join(dir, "even.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"textrim",
		"-in", bgPath,
		"-out", outEven,
		"-mode", "color",
		"-bg-color", "#ff00ff",
		"-even",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("textrim color exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outEven) || !strings.Contains(stdout.String(), "16x16 -> 8x6") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	gotEven := clikittest.ReadNRGBA(t, outEven)
	if gotEven.Bounds().Dx() != 8 || gotEven.Bounds().Dy() != 6 {
		t.Fatalf("even output size = %dx%d, want 8x6", gotEven.Bounds().Dx(), gotEven.Bounds().Dy())
	}
}

func TestTexTrimCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"textrim"},
		{"textrim", "-in", inPath},
		{"textrim", "-out", outPath},
		{"textrim", "-in", inPath, "-out", outPath, "extra"},
		{"textrim", "-in", inPath, "-out", outPath, "-mode", "invalid"},
		{"textrim", "-in", inPath, "-out", outPath, "-alpha-threshold", "-1"},
		{"textrim", "-in", inPath, "-out", outPath, "-alpha-threshold", "255"},
		{"textrim", "-in", inPath, "-out", outPath, "-tolerance", "-1"},
		{"textrim", "-in", inPath, "-out", outPath, "-tolerance", "256"},
		{"textrim", "-in", inPath, "-out", outPath, "-padding", "-2"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns ExitFailed with JSON error document.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"textrim",
		"-in", filepath.Join(dir, "missing.png"),
		"-out", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing file: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "textrim" || errDoc.Error == "" {
		t.Fatalf("unexpected error doc: %+v", errDoc)
	}
}
