package texg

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

func TestTexGrayscaleCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	const w, h = 4, 2
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		src.SetNRGBA(0, y, color.NRGBA{R: 0, G: 255, B: 0, A: 120})
		src.SetNRGBA(1, y, color.NRGBA{R: 255, G: 0, B: 0, A: 200})
		src.SetNRGBA(2, y, color.NRGBA{R: 80, G: 80, B: 80, A: 255})
		src.SetNRGBA(3, y, color.NRGBA{R: 180, G: 180, B: 180, A: 64})
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Default luma709 with -json and preserved alpha.
	lumaOut := filepath.Join(dir, "gray_luma.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texgrayscale",
		"-in", inPath,
		"-out", lumaOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texgrayscale luma exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tgryResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texgrayscale" || doc.Mode != "luma709" ||
		doc.Width != w || doc.Height != h || doc.Input != inPath || doc.Output != lumaOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	gotLuma := clikittest.ReadNRGBA(t, lumaOut)
	if p := gotLuma.NRGBAAt(0, 0); p != (color.NRGBA{R: 182, G: 182, B: 182, A: 120}) {
		t.Fatalf("pure green luma709: got %+v, want {182 182 182 120}", p)
	}

	// Custom weights + auto-normalize + invert + tint + opaque alpha in plain mode.
	mixOut := filepath.Join(dir, "gray_mix.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texgrayscale",
		"-in", inPath,
		"-out", mixOut,
		"-mode", "weights",
		"-weights", "1,0,0",
		"-auto-normalize",
		"-invert",
		"-tint", "#c8a078",
		"-preserve-alpha=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texgrayscale weights exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), mixOut) || !strings.Contains(stdout.String(), "mode=weights") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
	gotMix := clikittest.ReadNRGBA(t, mixOut)
	// x=0 had R=0 -> normalized 0 -> inverted 1 -> tinted #c8a078 (200,160,120) with A=255.
	if p := gotMix.NRGBAAt(0, 0); p != (color.NRGBA{R: 200, G: 160, B: 120, A: 255}) {
		t.Fatalf("weights+norm+invert+tint x=0: got %+v, want {200 160 120 255}", p)
	}
	// x=1 had R=255 -> normalized 1 -> inverted 0 -> black with A=255.
	if p := gotMix.NRGBAAt(1, 0); p != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("weights+norm+invert+tint x=1: got %+v, want {0 0 0 255}", p)
	}
}

func TestTexGrayscaleCLIUsageAndRuntimeErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	usageCases := [][]string{
		{"texgrayscale"},
		{"texgrayscale", "-in", inPath},
		{"texgrayscale", "-out", outPath},
		{"texgrayscale", "extra.png", "-in", inPath, "-out", outPath},
		{"texgrayscale", "-in", inPath, "-out", outPath, "-mode", "invalid"},
		{"texgrayscale", "-in", inPath, "-out", outPath, "-weights", "1,0"},
		{"texgrayscale", "-in", inPath, "-out", outPath, "-weights", "1,foo,0"},
		{"texgrayscale", "-in", inPath, "-out", outPath, "-weights", "NaN,0,0"},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Bad -tint returns ExitFailed with JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texgrayscale", "-in", inPath, "-out", outPath, "-tint", "nothex", "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad -tint: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Error == "" {
		t.Fatalf("expected failed json envelope, got %+v", errDoc)
	}
}
