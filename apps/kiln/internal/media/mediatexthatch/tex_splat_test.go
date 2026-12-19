package mediatexthatch

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func tsplMakeTestTerrain(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		v := float64(y) / float64(max(1, h-1))
		for x := range w {
			u := float64(x) / float64(max(1, w-1))
			// Smooth valley-to-peak elevation with a steep cliff step in the middle.
			elev := v
			if u > 0.6 && u < 0.8 {
				elev = mediatexpack.Clamp01(elev + 0.35*math.Sin((u-0.6)*math.Pi/0.2))
			}
			val := mediatexpack.QuantizeU8(elev)
			img.SetNRGBA(x, y, color.NRGBA{R: val, G: val, B: val, A: 255})
		}
	}
	return img
}

func tsplAssertSum255(t *testing.T, img *image.NRGBA) {
	t.Helper()
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			sum := int(c.R) + int(c.G) + int(c.B) + int(c.A)
			if sum != 255 {
				t.Fatalf("pixel (%d,%d) RGBA=%v sums to %d, want 255", x, y, c, sum)
			}
		}
	}
}

func TestTexSplatPresetsAndInvariant(t *testing.T) {
	src := tsplMakeTestTerrain(32, 32)
	presets := []string{
		TexSplatPresetAlpine,
		TexSplatPresetDesert,
		TexSplatPresetVolcanic,
		TexSplatPresetCoastal,
		TexSplatPresetTundra,
	}

	reports := make(map[string]TexSplatReport, len(presets))
	for _, p := range presets {
		out, rep, err := SynthesizeTexSplat(src, TexSplatOptions{Preset: p})
		if err != nil {
			t.Fatalf("preset %s: unexpected error: %v", p, err)
		}
		if rep.Preset != p || rep.Width != 32 || rep.Height != 32 {
			t.Fatalf("preset %s: unexpected report header: %+v", p, rep)
		}
		tsplAssertSum255(t, out)

		covSum := rep.RockCoverage + rep.GrassCoverage + rep.SandCoverage + rep.SnowCoverage
		if math.Abs(covSum-1.0) > 1e-4 {
			t.Fatalf("preset %s: coverage sum = %f, want ~1.0 (rep=%+v)", p, covSum, rep)
		}
		if rep.MeanSlope <= 0 {
			t.Fatalf("preset %s: expected positive MeanSlope, got %f", p, rep.MeanSlope)
		}
		reports[p] = rep
	}

	// Desert should have substantially more sand coverage than tundra.
	if reports[TexSplatPresetDesert].SandCoverage <= reports[TexSplatPresetTundra].SandCoverage {
		t.Fatalf("expected desert sand (%f) > tundra sand (%f)",
			reports[TexSplatPresetDesert].SandCoverage, reports[TexSplatPresetTundra].SandCoverage)
	}
	// Tundra should have substantially more snow coverage than coastal.
	if reports[TexSplatPresetTundra].SnowCoverage <= reports[TexSplatPresetCoastal].SnowCoverage {
		t.Fatalf("expected tundra snow (%f) > coastal snow (%f)",
			reports[TexSplatPresetTundra].SnowCoverage, reports[TexSplatPresetCoastal].SnowCoverage)
	}
	// Volcanic has a lower rock slope threshold and higher strength, yielding more rock than coastal.
	if reports[TexSplatPresetVolcanic].RockCoverage <= reports[TexSplatPresetCoastal].RockCoverage {
		t.Fatalf("expected volcanic rock (%f) > coastal rock (%f)",
			reports[TexSplatPresetVolcanic].RockCoverage, reports[TexSplatPresetCoastal].RockCoverage)
	}
}

func TestTexSplatFlatBandsAndSteepSlope(t *testing.T) {
	opts := DefaultTexSplatOptions()
	opts.Noise = 0
	opts.NoiseSet = true

	// Flat low elevation -> B (sand) = 255.
	low := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			low.SetNRGBA(x, y, color.NRGBA{R: 20, G: 20, B: 20, A: 255})
		}
	}
	outLow, repLow, err := SynthesizeTexSplat(low, opts)
	if err != nil {
		t.Fatalf("low: %v", err)
	}
	tsplAssertSum255(t, outLow)
	if c := outLow.NRGBAAt(4, 4); c != (color.NRGBA{R: 0, G: 0, B: 255, A: 0}) {
		t.Fatalf("flat low pixel = %+v, want pure sand (0,0,255,0)", c)
	}
	if repLow.MeanSlope != 0 {
		t.Fatalf("flat low MeanSlope = %f, want 0", repLow.MeanSlope)
	}

	// Flat mid elevation -> G (grass) = 255.
	mid := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			mid.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
		}
	}
	outMid, _, err := SynthesizeTexSplat(mid, opts)
	if err != nil {
		t.Fatalf("mid: %v", err)
	}
	tsplAssertSum255(t, outMid)
	if c := outMid.NRGBAAt(4, 4); c != (color.NRGBA{R: 0, G: 255, B: 0, A: 0}) {
		t.Fatalf("flat mid pixel = %+v, want pure grass (0,255,0,0)", c)
	}

	// Flat high elevation -> A (snow) = 255.
	high := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			high.SetNRGBA(x, y, color.NRGBA{R: 240, G: 240, B: 240, A: 255})
		}
	}
	outHigh, _, err := SynthesizeTexSplat(high, opts)
	if err != nil {
		t.Fatalf("high: %v", err)
	}
	tsplAssertSum255(t, outHigh)
	if c := outHigh.NRGBAAt(4, 4); c != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("flat high pixel = %+v, want pure snow (0,0,0,255)", c)
	}

	// Steep cliff step in the middle -> R (rock) = 255 along the cliff edge.
	cliff := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	for y := range 8 {
		for x := range 16 {
			v := uint8(10)
			if x >= 8 {
				v = 245
			}
			cliff.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	outCliff, repCliff, err := SynthesizeTexSplat(cliff, opts)
	if err != nil {
		t.Fatalf("cliff: %v", err)
	}
	tsplAssertSum255(t, outCliff)
	if c := outCliff.NRGBAAt(7, 4); c.R != 255 {
		t.Fatalf("cliff edge pixel (7,4) = %+v, want R=255", c)
	}
	if c := outCliff.NRGBAAt(8, 4); c.R != 255 {
		t.Fatalf("cliff edge pixel (8,4) = %+v, want R=255", c)
	}
	if repCliff.RockCoverage <= 0 {
		t.Fatalf("cliff expected RockCoverage > 0, got %f", repCliff.RockCoverage)
	}
}

func TestTexSplatDeterminismAndSeeds(t *testing.T) {
	src := tsplMakeTestTerrain(24, 24)
	opts := TexSplatOptions{Preset: TexSplatPresetAlpine, Seed: 42, SeedSet: true}

	a, repA, err := SynthesizeTexSplat(src, opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	b, repB, err := SynthesizeTexSplat(src, opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("expected byte-identical splat maps across identical runs")
	}
	if repA != repB {
		t.Fatalf("expected identical reports, got %+v vs %+v", repA, repB)
	}

	optsDiff := opts
	optsDiff.Seed = 99
	c, _, err := SynthesizeTexSplat(src, optsDiff)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatalf("expected different seed to produce different noise breakup")
	}
}

func TestTexSplatWrapMode(t *testing.T) {
	// Left half low (0), right half high (255). With wrap=false the left border
	// clamps to 0 (flat, zero slope -> sand); with wrap=true it wraps to x=w-1
	// (255), producing a steep cliff at x=0 (rock).
	src := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	for y := range 8 {
		for x := range 16 {
			v := uint8(0)
			if x >= 8 {
				v = 255
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	optsClamp := DefaultTexSplatOptions()
	optsClamp.Noise = 0
	optsClamp.Wrap = false
	outClamp, _, err := SynthesizeTexSplat(src, optsClamp)
	if err != nil {
		t.Fatalf("clamp: %v", err)
	}
	tsplAssertSum255(t, outClamp)
	if c := outClamp.NRGBAAt(0, 4); c.R != 0 || c.B != 255 {
		t.Fatalf("clamp border (0,4) = %+v, want sand (R=0,B=255)", c)
	}

	optsWrap := optsClamp
	optsWrap.Wrap = true
	outWrap, _, err := SynthesizeTexSplat(src, optsWrap)
	if err != nil {
		t.Fatalf("wrap: %v", err)
	}
	tsplAssertSum255(t, outWrap)
	if c := outWrap.NRGBAAt(0, 4); c.R != 255 {
		t.Fatalf("wrap border (0,4) = %+v, want cliff rock (R=255)", c)
	}
}

func TestTexSplatInvalidOptions(t *testing.T) {
	src := tsplMakeTestTerrain(8, 8)

	if _, _, err := SynthesizeTexSplat(nil, TexSplatOptions{}); err == nil {
		t.Fatalf("expected error for nil image")
	}
	empty := image.NewNRGBA(image.Rect(0, 0, 0, 0))
	if _, _, err := SynthesizeTexSplat(empty, TexSplatOptions{}); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []TexSplatOptions{
		{Preset: "mars"},
		{SandHeight: -0.1, SandHeightSet: true},
		{SandHeight: 1.1, SandHeightSet: true},
		{SnowHeight: -0.1, SnowHeightSet: true},
		{SnowHeight: 1.2, SnowHeightSet: true},
		{SandHeight: 0.8, SandHeightSet: true, SnowHeight: 0.3, SnowHeightSet: true},
		{RockSlope: -0.1, RockSlopeSet: true},
		{RockSlope: 1.5, RockSlopeSet: true},
		{Blend: 0.005, BlendSet: true},
		{Blend: 0.6, BlendSet: true},
		{Strength: 0.05, StrengthSet: true},
		{Strength: 25.0, StrengthSet: true},
		{Noise: -0.01, NoiseSet: true},
		{Noise: 0.6, NoiseSet: true},
		{Blend: math.NaN(), BlendSet: true},
	}
	for i, opts := range badOpts {
		if _, _, err := SynthesizeTexSplat(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	dir := t.TempDir()
	if _, err := SynthesizeTexSplatFile("", filepath.Join(dir, "out.png"), TexSplatOptions{}); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := SynthesizeTexSplatFile(filepath.Join(dir, "in.png"), "", TexSplatOptions{}); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := SynthesizeTexSplatFile(filepath.Join(dir, "in.png"), filepath.Join(dir, "out.jpg"), TexSplatOptions{}); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}
}
