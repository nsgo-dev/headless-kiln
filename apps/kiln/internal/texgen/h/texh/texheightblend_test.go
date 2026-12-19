package texh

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

func TestTexHeightBlendCLIOperations(t *testing.T) {
	dir := t.TempDir()
	const w, h = 16, 16

	aPath := filepath.Join(dir, "stone.png")
	bPath := filepath.Join(dir, "moss.png")
	haPath := filepath.Join(dir, "stone_h.png")
	hbPath := filepath.Join(dir, "moss_h.png")
	outPath := filepath.Join(dir, "blended.png")
	maskOutPath := filepath.Join(dir, "blend_mask.png")

	clikittest.WriteNRGBA(t, aPath, clikittest.SolidNRGBA(w, h, color.NRGBA{R: 255, G: 0, B: 0, A: 255}))
	clikittest.WriteNRGBA(t, bPath, clikittest.SolidNRGBA(w, h, color.NRGBA{R: 0, G: 0, B: 255, A: 255}))

	ha := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(230)
			if x < w/2 {
				v = 25
			}
			ha.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, haPath, ha)
	clikittest.WriteNRGBA(t, hbPath, clikittest.SolidNRGBA(w, h, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	// 1. Full height-blend with -mask-out and -json.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texheightblend",
		"-a", aPath,
		"-b", bPath,
		"-height-a", haPath,
		"-height-b", hbPath,
		"-factor", "0.5",
		"-contrast", "0.1",
		"-out", outPath,
		"-mask-out", maskOutPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texheightblend exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc thblResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texheightblend" ||
		doc.Width != w || doc.Height != h ||
		!doc.UsedHeightA || !doc.UsedHeightB || doc.UsedMask ||
		doc.Output != outPath || doc.MaskOut != maskOutPath {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	gotOut := clikittest.ReadNRGBA(t, outPath)
	if px := gotOut.NRGBAAt(2, 8); px != (color.NRGBA{R: 0, G: 0, B: 255, A: 255}) {
		t.Fatalf("groove pixel expected pure blue, got %+v", px)
	}
	if px := gotOut.NRGBAAt(12, 8); px != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("stone pixel expected pure red, got %+v", px)
	}

	gotMask := clikittest.ReadNRGBA(t, maskOutPath)
	if px := gotMask.NRGBAAt(2, 8); px.R != 255 {
		t.Fatalf("groove mask expected 255, got %+v", px)
	}
	if px := gotMask.NRGBAAt(12, 8); px.R != 0 {
		t.Fatalf("stone mask expected 0, got %+v", px)
	}

	// 2. Plain text output with -linear.
	outLin := filepath.Join(dir, "blended_lin.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texheightblend",
		"-a", aPath,
		"-b", bPath,
		"-linear",
		"-out", outLin,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texheightblend plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLin) || !strings.Contains(stdout.String(), "meanB=") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestTexHeightBlendCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	aPath := filepath.Join(dir, "a.png")
	bPath := filepath.Join(dir, "b.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, aPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))
	clikittest.WriteNRGBA(t, bPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 64, G: 64, B: 64, A: 255}))

	cases := [][]string{
		{"texheightblend"},
		{"texheightblend", "-a", aPath, "-b", bPath},
		{"texheightblend", "-a", aPath, "-out", outPath},
		{"texheightblend", "-b", bPath, "-out", outPath},
		{"texheightblend", "extra", "-a", aPath, "-b", bPath, "-out", outPath},
		{"texheightblend", "-a", aPath, "-b", bPath, "-out", outPath, "-factor", "-0.1"},
		{"texheightblend", "-a", aPath, "-b", bPath, "-out", outPath, "-factor", "1.1"},
		{"texheightblend", "-a", aPath, "-b", bPath, "-out", outPath, "-contrast", "0"},
		{"texheightblend", "-a", aPath, "-b", bPath, "-out", outPath, "-contrast", "1.5"},
		{"texheightblend", "-a", aPath, "-b", bPath, "-out", outPath, "-offset", "-1.5"},
		{"texheightblend", "-a", aPath, "-b", bPath, "-out", outPath, "-offset", "1.5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}

	// Missing input file should return ExitFailed with valid -json error envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"texheightblend",
		"-a", filepath.Join(dir, "missing.png"),
		"-b", bPath,
		"-out", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing file expected ExitFailed (%d), got %d", ExitFailed, code)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Error == "" {
		t.Fatalf("expected failure envelope, got %+v", errDoc)
	}
}
