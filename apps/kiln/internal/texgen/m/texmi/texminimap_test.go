package texmi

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

func TestTexMinimapCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "island.png")

	w, h := 64, 64
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx, cy := float64(w-1)*0.5, float64(h-1)*0.5
	maxDist := math.Hypot(cx, cy)
	for y := range h {
		for x := range w {
			v := 1.0 - math.Hypot(float64(x)-cx, float64(y)-cy)/maxDist
			if v < 0 {
				v = 0
			}
			b := uint8(math.Round(v * 255.0))
			src.SetNRGBA(x, y, color.NRGBA{R: b, G: b, B: b, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "minimap_topo.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texminimap",
		"-in", inPath,
		"-out", outPath,
		"-style", "topo",
		"-water-level", "0.25",
		"-contours", "10",
		"-hillshade", "0.6",
		"-height-scale", "16",
		"-sun-azimuth", "315",
		"-grid", "4",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texminimap exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmmpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texminimap" || doc.Width != w || doc.Height != h ||
		doc.Style != "topo" || doc.WaterLevel != 0.25 || doc.Contours != 10 ||
		doc.Input != inPath || doc.Output != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.LandFraction <= 0.1 || doc.WaterFraction <= 0.1 || math.Abs(doc.LandFraction+doc.WaterFraction-1.0) > 1e-6 {
		t.Fatalf("unexpected land/water fractions: land=%.6f water=%.6f", doc.LandFraction, doc.WaterFraction)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != w || got.Bounds().Dy() != h {
		t.Fatalf("unexpected output bounds: %v", got.Bounds())
	}
	if got.NRGBAAt(0, 0).A != 255 || got.NRGBAAt(w/2, h/2).A != 255 {
		t.Fatalf("expected opaque output PNG")
	}

	// Plain text output with tactical style.
	tacticalOut := filepath.Join(dir, "minimap_tactical.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texminimap",
		"-in", inPath,
		"-out", tacticalOut,
		"-style", "tactical",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texminimap plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), tacticalOut) || !strings.Contains(stdout.String(), "style=tactical") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestTexMinimapCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texminimap"},
		{"texminimap", "-in", inPath},
		{"texminimap", "-out", outPath},
		{"texminimap", "extra.png", "-in", inPath, "-out", outPath},
		{"texminimap", "-in", inPath, "-out", outPath, "-style", "blueprint"},
		{"texminimap", "-in", inPath, "-out", outPath, "-water-level", "-0.1"},
		{"texminimap", "-in", inPath, "-out", outPath, "-water-level", "1.2"},
		{"texminimap", "-in", inPath, "-out", outPath, "-contours", "-1"},
		{"texminimap", "-in", inPath, "-out", outPath, "-contours", "65"},
		{"texminimap", "-in", inPath, "-out", outPath, "-hillshade", "1.5"},
		{"texminimap", "-in", inPath, "-out", outPath, "-height-scale", "0"},
		{"texminimap", "-in", inPath, "-out", outPath, "-grid", "33"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
