package mediatexdelight

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tcrvGradientImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8((x * 255) / max(1, w-1))
			a := uint8(64 + (y*191)/max(1, h-1))
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: a})
		}
	}
	return img
}

func TestTexCurvesPresets(t *testing.T) {
	src := tcrvGradientImage(64, 16)

	presets := []string{
		TexCurvesPresetSCurve,
		TexCurvesPresetFilmic,
		TexCurvesPresetFadedFilm,
		TexCurvesPresetCrossProcess,
		TexCurvesPresetNoir,
		TexCurvesPresetSolarize,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			out, rep, err := ApplyTexCurves(src, TexCurvesOptions{Preset: preset})
			if err != nil {
				t.Fatalf("ApplyTexCurves(%s): %v", preset, err)
			}
			if rep.Width != 64 || rep.Height != 16 || rep.Preset != preset || rep.MasterPoints < 2 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if bytes.Equal(out.Pix, src.Pix) {
				t.Fatalf("expected preset %s to modify pixels", preset)
			}
		})
	}

	// s-curve must increase RMS contrast.
	_, sRep, err := ApplyTexCurves(src, TexCurvesOptions{Preset: TexCurvesPresetSCurve})
	if err != nil {
		t.Fatalf("s-curve: %v", err)
	}
	if sRep.ContrastAfter <= sRep.ContrastBefore {
		t.Fatalf("expected s-curve to increase contrast: before=%v after=%v", sRep.ContrastBefore, sRep.ContrastAfter)
	}

	// faded-film must lift black (0,0,0) strictly above 0.
	black := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			black.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 200})
		}
	}
	fadedOut, _, err := ApplyTexCurves(black, TexCurvesOptions{Preset: TexCurvesPresetFadedFilm})
	if err != nil {
		t.Fatalf("faded-film: %v", err)
	}
	px := fadedOut.NRGBAAt(0, 0)
	if px.R == 0 || px.G == 0 || px.B == 0 {
		t.Fatalf("expected faded-film to lift black above 0, got (%d,%d,%d)", px.R, px.G, px.B)
	}
	if px.A != 200 {
		t.Fatalf("expected alpha preserved (200), got %d", px.A)
	}

	// cross-process produces teal shadows (B > R) and warm highlights (R > B).
	cpOut, _, err := ApplyTexCurves(src, TexCurvesOptions{Preset: TexCurvesPresetCrossProcess})
	if err != nil {
		t.Fatalf("cross-process: %v", err)
	}
	shadowPx := cpOut.NRGBAAt(12, 0)
	highPx := cpOut.NRGBAAt(52, 0)
	if shadowPx.B <= shadowPx.R {
		t.Fatalf("expected cross-process teal shadows (B > R), got R=%d G=%d B=%d", shadowPx.R, shadowPx.G, shadowPx.B)
	}
	if highPx.R <= highPx.B {
		t.Fatalf("expected cross-process warm highlights (R > B), got R=%d G=%d B=%d", highPx.R, highPx.G, highPx.B)
	}

	// solarize maps mid-gray near 255 and white to 0.
	solOut, _, err := ApplyTexCurves(src, TexCurvesOptions{Preset: TexCurvesPresetSolarize})
	if err != nil {
		t.Fatalf("solarize: %v", err)
	}
	midPx := solOut.NRGBAAt(32, 0)
	whitePx := solOut.NRGBAAt(63, 0)
	if midPx.R < 250 || whitePx.R > 2 {
		t.Fatalf("expected solarize mid-gray near 255 (%d) and white near 0 (%d)", midPx.R, whitePx.R)
	}
}

func TestTexCurvesCustomPointsAndPerChannelIsolation(t *testing.T) {
	mid := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			mid.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: 177})
		}
	}

	// Custom master curve "0:0,0.5:0.75,1:1" maps mid-gray (~0.5) to ~191.
	out, rep, err := ApplyTexCurves(mid, TexCurvesOptions{
		Points: "0:0,0.5:0.75,1:1",
	})
	if err != nil {
		t.Fatalf("custom points: %v", err)
	}
	if rep.Preset != TexCurvesPresetCustom || rep.MasterPoints != 3 {
		t.Fatalf("expected custom preset with 3 master points, got %+v", rep)
	}
	px := out.NRGBAAt(0, 0)
	if math.Abs(float64(px.R)-191.0) > 2 || px.G != px.R || px.B != px.R {
		t.Fatalf("expected mid-gray mapped to ~191 across RGB, got (%d,%d,%d)", px.R, px.G, px.B)
	}
	if px.A != 177 {
		t.Fatalf("expected alpha preserved (177), got %d", px.A)
	}

	// Per-channel isolation: only R changes when RedPoints is set.
	rOut, _, err := ApplyTexCurves(mid, TexCurvesOptions{
		RedPoints: "0:0,0.5:0.8,1:1",
	})
	if err != nil {
		t.Fatalf("red channel only: %v", err)
	}
	rpx := rOut.NRGBAAt(0, 0)
	if rpx.R <= 190 || rpx.G != 128 || rpx.B != 128 {
		t.Fatalf("expected only red channel boosted, got (%d,%d,%d)", rpx.R, rpx.G, rpx.B)
	}

	// Only G changes when GreenPoints is set.
	gOut, _, err := ApplyTexCurves(mid, TexCurvesOptions{
		GreenPoints: "0:0,0.5:0.2,1:1",
	})
	if err != nil {
		t.Fatalf("green channel only: %v", err)
	}
	gpx := gOut.NRGBAAt(0, 0)
	if gpx.R != 128 || gpx.G >= 60 || gpx.B != 128 {
		t.Fatalf("expected only green channel lowered, got (%d,%d,%d)", gpx.R, gpx.G, gpx.B)
	}

	// Only B changes when BluePoints is set.
	bOut, _, err := ApplyTexCurves(mid, TexCurvesOptions{
		BluePoints: "0:0,0.5:0.9,1:1",
	})
	if err != nil {
		t.Fatalf("blue channel only: %v", err)
	}
	bpx := bOut.NRGBAAt(0, 0)
	if bpx.R != 128 || bpx.G != 128 || bpx.B <= 220 {
		t.Fatalf("expected only blue channel boosted, got (%d,%d,%d)", bpx.R, bpx.G, bpx.B)
	}

	// Per-channel curve applies on top of master curve.
	comboOut, _, err := ApplyTexCurves(mid, TexCurvesOptions{
		Points:    "0:0,0.5:0.75,1:1",
		RedPoints: "0:0,0.75:0.25,1:1",
	})
	if err != nil {
		t.Fatalf("master + red channel: %v", err)
	}
	cpx := comboOut.NRGBAAt(0, 0)
	if cpx.R > 70 || cpx.G < 189 || cpx.B < 189 {
		t.Fatalf("expected red channel composed on top of master curve, got (%d,%d,%d)", cpx.R, cpx.G, cpx.B)
	}
}

func TestTexCurvesMixZeroAlphaDeterminism(t *testing.T) {
	src := tcrvGradientImage(32, 16)

	// Mix=0 must produce bit-for-bit identity.
	opts := DefaultTexCurvesOptions()
	opts.Preset = TexCurvesPresetSolarize
	opts.Mix = 0
	out0, rep0, err := ApplyTexCurves(src, opts)
	if err != nil {
		t.Fatalf("mix=0: %v", err)
	}
	if !bytes.Equal(out0.Pix, src.Pix) {
		t.Fatal("expected mix=0 to preserve input pixels bit-for-bit")
	}
	if rep0.MeanLumaBefore != rep0.MeanLumaAfter || rep0.ContrastBefore != rep0.ContrastAfter {
		t.Fatalf("expected equal luma/contrast for mix=0, got %+v", rep0)
	}

	// Alpha preservation and determinism across repeated runs.
	out1, rep1, err := ApplyTexCurves(src, TexCurvesOptions{Preset: TexCurvesPresetCrossProcess})
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, rep2, err := ApplyTexCurves(src, TexCurvesOptions{Preset: TexCurvesPresetCrossProcess})
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatal("expected deterministic output across repeated runs")
	}
	for y := range 16 {
		for x := range 32 {
			if out1.NRGBAAt(x, y).A != src.NRGBAAt(x, y).A {
				t.Fatalf("alpha changed at (%d,%d): got %d want %d", x, y, out1.NRGBAAt(x, y).A, src.NRGBAAt(x, y).A)
			}
		}
	}
}

func TestTexCurvesInvalidOptions(t *testing.T) {
	src := tcrvGradientImage(8, 8)

	if _, _, err := ApplyTexCurves(nil, DefaultTexCurvesOptions()); err == nil {
		t.Fatal("expected error for nil image")
	}
	if _, _, err := ApplyTexCurves(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexCurvesOptions()); err == nil {
		t.Fatal("expected error for empty image")
	}

	cases := []struct {
		name string
		opts TexCurvesOptions
	}{
		{"unknown preset", TexCurvesOptions{Preset: "velvia"}},
		{"mix below 0", TexCurvesOptions{Mix: -0.1, MixSet: true}},
		{"mix above 1", TexCurvesOptions{Mix: 1.5, MixSet: true}},
		{"mix nan", TexCurvesOptions{Mix: math.NaN(), MixSet: true}},
		{"mix inf", TexCurvesOptions{Mix: math.Inf(1), MixSet: true}},
		{"single point", TexCurvesOptions{Points: "0.5:0.5"}},
		{"unsorted x", TexCurvesOptions{Points: "0:0,0.8:0.7,0.4:0.5,1:1"}},
		{"duplicate x", TexCurvesOptions{Points: "0:0,0.5:0.4,0.5:0.6,1:1"}},
		{"x below 0", TexCurvesOptions{Points: "-0.1:0,1:1"}},
		{"x above 1", TexCurvesOptions{Points: "0:0,1.2:1"}},
		{"y below 0", TexCurvesOptions{Points: "0:-0.2,1:1"}},
		{"y above 1", TexCurvesOptions{Points: "0:0,1:1.1"}},
		{"malformed point", TexCurvesOptions{Points: "0:0,bad,1:1"}},
		{"invalid red points", TexCurvesOptions{RedPoints: "0.5:0.5"}},
		{"invalid green points", TexCurvesOptions{GreenPoints: "0:0,0:1"}},
		{"invalid blue points", TexCurvesOptions{BluePoints: "0:0,1:2"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := ApplyTexCurves(src, tc.opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestTexCurvesFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	src := tcrvGradientImage(16, 16)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	rep, err := ApplyTexCurvesFile(inPath, outPath, TexCurvesOptions{Preset: TexCurvesPresetNoir})
	if err != nil {
		t.Fatalf("ApplyTexCurvesFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Preset != TexCurvesPresetNoir {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	if _, err := ApplyTexCurvesFile("", outPath, DefaultTexCurvesOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := ApplyTexCurvesFile(inPath, "", DefaultTexCurvesOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
	if _, err := ApplyTexCurvesFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexCurvesOptions()); err == nil {
		t.Fatal("expected error for non-png output extension")
	}
}
