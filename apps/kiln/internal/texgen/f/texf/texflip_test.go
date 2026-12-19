package texf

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

func TestTexFlipCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "normal.png")
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := range 2 {
		for x := range 4 {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 128, B: 200, A: 255})
		}
	}
	src.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 140, B: 210, A: 255})
	clikittest.WriteNRGBA(t, inPath, src)

	// Horizontal normal-map flip with -json.
	outFlip := filepath.Join(dir, "flipped.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texflip", "-in", inPath, "-out", outFlip, "-horizontal", "-normal-map", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texflip json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tflpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texflip" || doc.Input != inPath || doc.Output != outFlip {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.SrcWidth != 4 || doc.SrcHeight != 2 || doc.OutWidth != 4 || doc.OutHeight != 2 || !doc.Horizontal || !doc.NormalMap {
		t.Fatalf("unexpected report fields: %+v", doc)
	}
	gotFlip := clikittest.ReadNRGBA(t, outFlip)
	// (0,0) -> (3,0) with R flipped 200 -> 55.
	if got, want := gotFlip.NRGBAAt(3, 0), (color.NRGBA{R: 55, G: 140, B: 210, A: 255}); got != want {
		t.Fatalf("flipped corner: got %+v, want %+v", got, want)
	}

	// Plain output with -rotate 90 -directx -normal-map -swap-normal-y.
	outRot := filepath.Join(dir, "rot90.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texflip", "-in", inPath, "-out", outRot, "-rotate", "90", "-normal-map", "-directx", "-swap-normal-y"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texflip plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRot) || !strings.Contains(stdout.String(), "4x2 -> 2x4") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	gotRot := clikittest.ReadNRGBA(t, outRot)
	if gotRot.Bounds().Dx() != 2 || gotRot.Bounds().Dy() != 4 {
		t.Fatalf("expected 2x4 output, got %v", gotRot.Bounds())
	}
}

func TestTexFlipCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 2, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))

	cases := [][]string{
		{"texflip"},
		{"texflip", "-in", inPath},
		{"texflip", "-out", outPath},
		{"texflip", "-in", inPath, "-out", outPath, "-rotate", "45"},
		{"texflip", "-in", inPath, "-out", outPath, "extra.png"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file with -json should return ExitFailed and a JSON error document.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texflip", "-in", filepath.Join(dir, "missing.png"), "-out", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "texflip" || errDoc.Error == "" {
		t.Fatalf("unexpected error json doc: %+v", errDoc)
	}
}
