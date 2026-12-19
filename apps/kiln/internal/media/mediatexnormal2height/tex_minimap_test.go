package mediatexnormal2height

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tmmpMakeRadialIsland(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx := float64(w-1) * 0.5
	cy := float64(h-1) * 0.5
	maxDist := math.Hypot(cx, cy)
	for y := range h {
		for x := range w {
			d := math.Hypot(float64(x)-cx, float64(y)-cy) / maxDist
			v := 1.0 - d
			if v < 0 {
				v = 0
			}
			b := uint8(math.Round(v * 255.0))
			img.SetNRGBA(x, y, color.NRGBA{R: b, G: b, B: b, A: 255})
		}
	}
	return img
}

func tmmpPixelLuma(c color.NRGBA) float64 {
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255.0
}

func TestTexMinimapAllStylesRadialIsland(t *testing.T) {
	island := tmmpMakeRadialIsland(64, 64)
	styles := []string{"topo", "parchment", "tactical", "satellite"}
	outputs := make(map[string]*image.NRGBA, len(styles))

	for _, style := range styles {
		opts := DefaultTexMinimapOptions()
		opts.Style = style
		opts.WaterLevel = 0.25

		out, report, err := TexMinimap(island, opts)
		if err != nil {
			t.Fatalf("style %q: TexMinimap error: %v", style, err)
		}
		if report.Width != 64 || report.Height != 64 || report.Style != style {
			t.Fatalf("style %q: unexpected report metadata: %+v", style, report)
		}
		if report.WaterLevel != 0.25 || report.Contours != opts.Contours {
			t.Fatalf("style %q: unexpected report params: %+v", style, report)
		}
		if report.WaterFraction <= 0.1 || report.LandFraction <= 0.1 {
			t.Fatalf("style %q: expected WaterFraction > 0.1 and LandFraction > 0.1, got water=%.6f land=%.6f",
				style, report.WaterFraction, report.LandFraction)
		}
		if sum := report.LandFraction + report.WaterFraction; math.Abs(sum-1.0) > 1e-6 {
			t.Fatalf("style %q: LandFraction (%.6f) + WaterFraction (%.6f) = %.6f, want 1.0",
				style, report.LandFraction, report.WaterFraction, sum)
		}
		if report.MeanLuma <= 0 || report.MeanLuma >= 1 {
			t.Fatalf("style %q: unexpected MeanLuma %.6f", style, report.MeanLuma)
		}

		// Verify all output pixels are opaque (A=255).
		for i := 3; i < len(out.Pix); i += 4 {
			if out.Pix[i] != 255 {
				t.Fatalf("style %q: expected opaque alpha 255 at byte %d, got %d", style, i, out.Pix[i])
			}
		}
		outputs[style] = out
	}

	// Each style should render a visually distinct map.
	for i := 0; i < len(styles); i++ {
		for j := i + 1; j < len(styles); j++ {
			if bytes.Equal(outputs[styles[i]].Pix, outputs[styles[j]].Pix) {
				t.Fatalf("styles %q and %q produced identical pixels", styles[i], styles[j])
			}
		}
	}
}

func TestTexMinimapContoursToggle(t *testing.T) {
	island := tmmpMakeRadialIsland(64, 64)

	optsWith := DefaultTexMinimapOptions()
	optsWith.Contours = 8
	imgWith, repWith, err := TexMinimap(island, optsWith)
	if err != nil {
		t.Fatalf("contours=8 error: %v", err)
	}

	optsWithout := DefaultTexMinimapOptions()
	optsWithout.Contours = 0
	imgWithout, repWithout, err := TexMinimap(island, optsWithout)
	if err != nil {
		t.Fatalf("contours=0 error: %v", err)
	}

	if repWith.Contours != 8 || repWithout.Contours != 0 {
		t.Fatalf("unexpected contour counts in reports: %d vs %d", repWith.Contours, repWithout.Contours)
	}
	if bytes.Equal(imgWith.Pix, imgWithout.Pix) {
		t.Fatalf("expected Contours=8 and Contours=0 to produce distinct outputs")
	}
}

func TestTexMinimapHillshadeNWvsSE(t *testing.T) {
	island := tmmpMakeRadialIsland(96, 96)
	opts := DefaultTexMinimapOptions()
	opts.Style = "topo"
	opts.WaterLevel = 0.1
	opts.Contours = 0
	opts.Hillshade = 0.8
	opts.HeightScale = 24.0
	opts.SunAzimuth = 315.0 // NW sun

	out, _, err := TexMinimap(island, opts)
	if err != nil {
		t.Fatalf("TexMinimap error: %v", err)
	}

	// Sample symmetric slope points on the NW-facing slope vs SE-facing slope.
	// Center is (47.5, 47.5); NW slope is around (32, 32), SE slope is around (63, 63).
	var nwSum, seSum float64
	count := 0
	for dy := -3; dy <= 3; dy++ {
		for dx := -3; dx <= 3; dx++ {
			nwSum += tmmpPixelLuma(out.NRGBAAt(32+dx, 32+dy))
			seSum += tmmpPixelLuma(out.NRGBAAt(63+dx, 63+dy))
			count++
		}
	}
	nwMean := nwSum / float64(count)
	seMean := seSum / float64(count)
	if nwMean <= seMean+0.05 {
		t.Fatalf("expected NW-facing slope (luma %.4f) to be brighter than SE-facing slope (luma %.4f)", nwMean, seMean)
	}
}

func TestTexMinimapGridLines(t *testing.T) {
	island := tmmpMakeRadialIsland(64, 64)

	optsNoGrid := DefaultTexMinimapOptions()
	optsNoGrid.Style = "tactical"
	optsNoGrid.GridLines = 0
	imgNoGrid, _, err := TexMinimap(island, optsNoGrid)
	if err != nil {
		t.Fatalf("grid=0 error: %v", err)
	}

	optsGrid := optsNoGrid
	optsGrid.GridLines = 4
	imgGrid, _, err := TexMinimap(island, optsGrid)
	if err != nil {
		t.Fatalf("grid=4 error: %v", err)
	}

	if bytes.Equal(imgNoGrid.Pix, imgGrid.Pix) {
		t.Fatalf("expected GridLines=4 to draw visible grid lines")
	}

	// Grid line at x=16, y=16 should differ from no-grid, while an interior non-grid pixel (x=5, y=5) should match.
	if imgGrid.NRGBAAt(16, 5) == imgNoGrid.NRGBAAt(16, 5) {
		t.Fatalf("expected vertical grid line at x=16 to modify pixel (16, 5)")
	}
	if imgGrid.NRGBAAt(5, 32) == imgNoGrid.NRGBAAt(5, 32) {
		t.Fatalf("expected horizontal grid line at y=32 to modify pixel (5, 32)")
	}
	if imgGrid.NRGBAAt(5, 5) != imgNoGrid.NRGBAAt(5, 5) {
		t.Fatalf("expected off-grid pixel (5, 5) to remain unchanged")
	}
}

func TestTexMinimapDeterministicAndFileRoundTrip(t *testing.T) {
	island := tmmpMakeRadialIsland(48, 48)
	opts := DefaultTexMinimapOptions()
	opts.Style = "parchment"
	opts.GridLines = 4

	a, repA, err := TexMinimap(island, opts)
	if err != nil {
		t.Fatalf("first TexMinimap: %v", err)
	}
	b, repB, err := TexMinimap(island, opts)
	if err != nil {
		t.Fatalf("second TexMinimap: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "height.png")
	outPath := filepath.Join(dir, "minimap.png")
	if err := mediaexr.WritePNG(inPath, island); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	fileRep, err := TexMinimapFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexMinimapFile: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath || fileRep.Width != 48 || fileRep.Height != 48 || fileRep.Style != "parchment" {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}
	if fileRep.LandFraction != repA.LandFraction || fileRep.WaterFraction != repA.WaterFraction || fileRep.MeanLuma != repA.MeanLuma {
		t.Fatalf("file report metrics mismatch: got %+v want %+v", fileRep, repA)
	}
}

func TestTexMinimapInvalidOptions(t *testing.T) {
	island := tmmpMakeRadialIsland(16, 16)

	if _, _, err := TexMinimap(nil, DefaultTexMinimapOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexMinimap(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexMinimapOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badCases := []struct {
		name   string
		mutate func(*TexMinimapOptions)
	}{
		{"unknown style", func(o *TexMinimapOptions) { o.Style = "neon" }},
		{"water level < 0", func(o *TexMinimapOptions) { o.WaterLevel = -0.1 }},
		{"water level > 1", func(o *TexMinimapOptions) { o.WaterLevel = 1.1 }},
		{"contours < 0", func(o *TexMinimapOptions) { o.Contours = -1 }},
		{"contours > 64", func(o *TexMinimapOptions) { o.Contours = 65 }},
		{"hillshade < 0", func(o *TexMinimapOptions) { o.Hillshade = -0.01 }},
		{"hillshade > 1", func(o *TexMinimapOptions) { o.Hillshade = 1.5 }},
		{"height scale == 0", func(o *TexMinimapOptions) { o.HeightScale = 0 }},
		{"height scale < 0", func(o *TexMinimapOptions) { o.HeightScale = -4 }},
		{"sun azimuth NaN", func(o *TexMinimapOptions) { o.SunAzimuth = math.NaN() }},
		{"grid < 0", func(o *TexMinimapOptions) { o.GridLines = -1 }},
		{"grid > 32", func(o *TexMinimapOptions) { o.GridLines = 33 }},
	}

	for _, tc := range badCases {
		opts := DefaultTexMinimapOptions()
		tc.mutate(&opts)
		if _, _, err := TexMinimap(island, opts); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, island); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	if _, err := TexMinimapFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexMinimapOptions()); err == nil {
		t.Fatalf("expected error for unsupported .jpg output extension")
	}
	if _, err := TexMinimapFile(filepath.Join(dir, "missing.png"), filepath.Join(dir, "out.png"), DefaultTexMinimapOptions()); err == nil {
		t.Fatalf("expected error for missing input file")
	}
}
