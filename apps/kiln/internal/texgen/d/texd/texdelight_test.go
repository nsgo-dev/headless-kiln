package texd

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexDelightCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	const w, h = 64, 64
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			light := 0.725 + 0.275*math.Cos(2.0*math.Pi*float64(x)/float64(w))
			r := uint8(math.Round(180 * light))
			g := uint8(math.Round(120 * light))
			b := uint8(math.Round(90 * light))
			a := uint8(255)
			if x < 2 && y < 2 {
				a = 0
			}
			src.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "delit.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texdelight", inPath,
		"-mode", "ratio",
		"-radius", "8",
		"-strength", "1.0",
		"-shadow-floor", "0.08",
		"-max-gain", "3.0",
		"-preserve-chroma=true",
		"-tile=true",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texdelight exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tdltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texdelight" || doc.Width != w || doc.Height != h ||
		doc.Mode != "ratio" || doc.Radius != 8 || doc.Strength != 1.0 ||
		!doc.Tileable || !doc.PreserveChroma || doc.Output != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.LumaStdAfter >= doc.LumaStdBefore*0.5 {
		t.Fatalf("expected lighting variance reduction: before=%.6f after=%.6f", doc.LumaStdBefore, doc.LumaStdAfter)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(0, 0).A != 0 || got.NRGBAAt(32, 32).A != 255 {
		t.Fatalf("expected alpha preserved in output")
	}

	// Text output with highpass mode and -tile=false.
	hpOut := filepath.Join(dir, "highpass.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texdelight", inPath,
		"-mode", "highpass",
		"-radius", "10",
		"-tile=false",
		"-o", hpOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texdelight highpass exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hpOut) ||
		!strings.Contains(stdout.String(), "mode=highpass") ||
		!strings.Contains(stdout.String(), "tile=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexDelightCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texdelight"},
		{"texdelight", inPath},
		{"texdelight", inPath, "-mode", "multiply", "-o", outPath},
		{"texdelight", inPath, "-radius", "0", "-o", outPath},
		{"texdelight", inPath, "-radius", "129", "-o", outPath},
		{"texdelight", inPath, "-strength", "-0.1", "-o", outPath},
		{"texdelight", inPath, "-strength", "1.5", "-o", outPath},
		{"texdelight", inPath, "-shadow-floor", "0.005", "-o", outPath},
		{"texdelight", inPath, "-shadow-floor", "0.6", "-o", outPath},
		{"texdelight", inPath, "-max-gain", "0.5", "-o", outPath},
		{"texdelight", inPath, "-max-gain", "9", "-o", outPath},
		{"texdelight", inPath, "-target-luma", "-0.1", "-o", outPath},
		{"texdelight", inPath, "-target-luma", "1.2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
