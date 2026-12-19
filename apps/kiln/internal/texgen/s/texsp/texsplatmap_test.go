package texsp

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

func TestTexSplatmapCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "height.png")

	w, h := 32, 64
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		v := uint8(math.Round(float64(y) / float64(h-1) * 255.0))
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "splatmap.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texsplatmap",
		"-in", inPath,
		"-out", outPath,
		"-sand-max", "0.25",
		"-snow-min", "0.78",
		"-rock-slope", "0.38",
		"-height-scale", "16",
		"-blend", "0.08",
		"-noise", "0",
		"-seed", "7",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsplatmap exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsplmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texsplatmap" || doc.Width != w || doc.Height != h ||
		doc.SandMax != 0.25 || doc.SnowMin != 0.78 || doc.RockSlope != 0.38 ||
		doc.Output != outPath || doc.Input != inPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	sumMean := doc.MeanWeights[0] + doc.MeanWeights[1] + doc.MeanWeights[2] + doc.MeanWeights[3]
	if math.Abs(sumMean-1.0) > 1e-4 {
		t.Fatalf("expected mean weights summing to ~1.0, got %v", doc.MeanWeights)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	for y := range h {
		for x := range w {
			c := got.NRGBAAt(x, y)
			if s := int(c.R) + int(c.G) + int(c.B) + int(c.A); s != 255 {
				t.Fatalf("pixel (%d,%d) RGBA=%+v sums to %d, want 255", x, y, c, s)
			}
		}
	}
	if got.NRGBAAt(16, 2).R != 255 || got.NRGBAAt(16, h/2).G != 255 || got.NRGBAAt(16, h-2).A != 255 {
		t.Fatalf("unexpected band assignments: bottom=%+v mid=%+v top=%+v",
			got.NRGBAAt(16, 2), got.NRGBAAt(16, h/2), got.NRGBAAt(16, h-2))
	}

	// Plain text output with -wrap.
	wrapOut := filepath.Join(dir, "splatmap_wrap.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texsplatmap",
		"-in", inPath,
		"-out", wrapOut,
		"-wrap",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsplatmap plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), wrapOut) || !strings.Contains(stdout.String(), "wrap=true") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestTexSplatmapCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texsplatmap"},
		{"texsplatmap", "-in", inPath},
		{"texsplatmap", "-out", outPath},
		{"texsplatmap", "extra.png", "-in", inPath, "-out", outPath},
		{"texsplatmap", "-in", inPath, "-out", outPath, "-sand-max", "0.9", "-snow-min", "0.3"},
		{"texsplatmap", "-in", inPath, "-out", outPath, "-height-scale", "0"},
		{"texsplatmap", "-in", inPath, "-out", outPath, "-blend", "0"},
		{"texsplatmap", "-in", inPath, "-out", outPath, "-blend", "0.6"},
		{"texsplatmap", "-in", inPath, "-out", outPath, "-noise", "-0.1"},
		{"texsplatmap", "-in", inPath, "-out", outPath, "-rock-slope", "1.5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
