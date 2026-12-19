package texma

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

func TestTexMaskCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "decal.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			if x >= 8 && x < 24 && y >= 8 && y < 24 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// SDF + -json.
	sdfOut := filepath.Join(dir, "sdf.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texmask", inPath, "-mode", "sdf", "-spread", "8", "-json", "-o", sdfOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmask sdf exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tmskResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texmask" || doc.Mode != "sdf" || doc.Source != "luma" || doc.Width != 32 || doc.Height != 32 || doc.Output != sdfOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	gotSDF := clikittest.ReadNRGBA(t, sdfOut)
	if gotSDF.NRGBAAt(16, 16).R <= 128 || gotSDF.NRGBAAt(0, 0).R >= 128 {
		t.Fatalf("unexpected SDF values: center=%d corner=%d", gotSDF.NRGBAAt(16, 16).R, gotSDF.NRGBAAt(0, 0).R)
	}

	// Threshold with -source alpha and -invert.
	thrOut := filepath.Join(dir, "thr.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texmask", inPath, "-mode", "threshold", "-source", "alpha", "-threshold", "0.5", "-softness", "0.0", "-invert", "-o", thrOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmask threshold exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), thrOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	gotThr := clikittest.ReadNRGBA(t, thrOut)
	if gotThr.NRGBAAt(16, 16).R != 0 || gotThr.NRGBAAt(0, 0).R != 255 {
		t.Fatalf("expected inverted threshold pixels, center=%d corner=%d", gotThr.NRGBAAt(16, 16).R, gotThr.NRGBAAt(0, 0).R)
	}

	// Sobel, erode, dilate.
	for _, tc := range [][]string{
		{"texmask", inPath, "-mode", "sobel", "-o", filepath.Join(dir, "sobel.png")},
		{"texmask", inPath, "-mode", "erode", "-radius", "2", "-o", filepath.Join(dir, "erode.png")},
		{"texmask", inPath, "-mode", "dilate", "-radius", "2", "-o", filepath.Join(dir, "dilate.png")},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := Run(tc, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("args %v exit %d, stderr=%s", tc, code, stderr.String())
		}
	}
}

func TestTexMaskCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texmask"},
		{"texmask", inPath},
		{"texmask", inPath, "-mode", "unknown", "-o", outPath},
		{"texmask", inPath, "-source", "cmyk", "-o", outPath},
		{"texmask", inPath, "-threshold", "-0.1", "-o", outPath},
		{"texmask", inPath, "-threshold", "1.5", "-o", outPath},
		{"texmask", inPath, "-softness", "-0.1", "-o", outPath},
		{"texmask", inPath, "-softness", "0.8", "-o", outPath},
		{"texmask", inPath, "-spread", "0.5", "-o", outPath},
		{"texmask", inPath, "-spread", "200", "-o", outPath},
		{"texmask", inPath, "-radius", "0", "-o", outPath},
		{"texmask", inPath, "-radius", "40", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
