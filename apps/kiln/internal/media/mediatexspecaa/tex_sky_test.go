package mediatexspecaa

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexSkyPresetsAndSeamlessWrap(t *testing.T) {
	presets := []TexSkyPreset{
		TexSkyDay,
		TexSkySunset,
		TexSkyNight,
		TexSkyAurora,
		TexSkyOvercast,
		TexSkyAlien,
	}

	reports := make(map[TexSkyPreset]TexSkyReport, len(presets))

	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := TexSkyOptions{
				Width:  128,
				Height: 64,
				Preset: preset,
				Seed:   1,
			}
			img, rep, err := GenerateTexSky(opts)
			if err != nil {
				t.Fatalf("GenerateTexSky(%s): %v", preset, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 64 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Preset != string(preset) || rep.Width != 128 || rep.Height != 64 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MeanZenithLuma < 0 || rep.MeanZenithLuma > 1 || rep.MeanHorizonLuma < 0 || rep.MeanHorizonLuma > 1 {
				t.Fatalf("out-of-range luma metrics: %+v", rep)
			}

			// Verify opaque alpha across entire skybox.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255, got %d", preset, img.Pix[i])
				}
			}

			// Verify horizontal 360-degree seamless wrap between x=0 and x=W-1.
			if rep.HorizontalSeamDiff > 0.06 {
				t.Fatalf("%s horizontal seam diff too high: %f", preset, rep.HorizontalSeamDiff)
			}

			interiorH := 0.0
			for y := range 64 {
				oA := y*img.Stride + 63*4
				oB := y*img.Stride + 64*4
				interiorH += math.Abs(float64(img.Pix[oA+0]) - float64(img.Pix[oB+0]))
				interiorH += math.Abs(float64(img.Pix[oA+1]) - float64(img.Pix[oB+1]))
				interiorH += math.Abs(float64(img.Pix[oA+2]) - float64(img.Pix[oB+2]))
			}
			interiorH /= 3.0 * 255.0 * 64.0
			if rep.HorizontalSeamDiff > interiorH*3.5+0.025 {
				t.Fatalf("%s horizontal seam discontinuity: seam=%f interior=%f", preset, rep.HorizontalSeamDiff, interiorH)
			}

			reports[preset] = rep
		})
	}

	// Verify day sky is substantially brighter than night sky.
	dayRep := reports[TexSkyDay]
	nightRep := reports[TexSkyNight]
	if dayRep.MeanZenithLuma <= nightRep.MeanZenithLuma+0.15 {
		t.Fatalf("expected day zenith brighter than night: day=%f night=%f", dayRep.MeanZenithLuma, nightRep.MeanZenithLuma)
	}
	if dayRep.MeanHorizonLuma <= nightRep.MeanHorizonLuma+0.25 {
		t.Fatalf("expected day horizon brighter than night: day=%f night=%f", dayRep.MeanHorizonLuma, nightRep.MeanHorizonLuma)
	}
}

func TestTexSkySunElevationShiftsPeakPosition(t *testing.T) {
	findSunPeakY := func(elev float64) int {
		t.Helper()
		opts := TexSkyOptions{
			Width:           160,
			Height:          80,
			Preset:          TexSkyDay,
			SunElevation:    elev,
			SunElevationSet: true,
			SunAzimuth:      180.0,
			SunAzimuthSet:   true,
			Clouds:          0.0,
			CloudsSet:       true,
			Seed:            1,
		}
		img, _, err := GenerateTexSky(opts)
		if err != nil {
			t.Fatalf("GenerateTexSky(elev=%v): %v", elev, err)
		}
		// Sample the center column (u = 0.5 -> phi = 180 deg) over the upper hemisphere.
		cx := 80
		bestY := 0
		bestLuma := -1.0
		for y := range 40 {
			o := y*img.Stride + cx*4
			luma := 0.2126*float64(img.Pix[o+0]) + 0.7152*float64(img.Pix[o+1]) + 0.0722*float64(img.Pix[o+2])
			if luma > bestLuma {
				bestLuma = luma
				bestY = y
			}
		}
		return bestY
	}

	lowSunY := findSunPeakY(15.0)
	highSunY := findSunPeakY(60.0)
	// Higher elevation places the sun closer to zenith (smaller y row index).
	if highSunY >= lowSunY-10 {
		t.Fatalf("expected higher sun elevation to shift peak upward (smaller y): highSunY=%d lowSunY=%d", highSunY, lowSunY)
	}
}

func TestTexSkyDeterminismSeedGroundAndFileOutput(t *testing.T) {
	opts := TexSkyOptions{
		Width:  96,
		Height: 48,
		Preset: TexSkyAurora,
		Seed:   42,
	}

	imgA, repA, err := GenerateTexSky(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexSky(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexSky(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different skyboxes")
	}

	// GroundColor override tints the nadir hemisphere.
	optsGround := TexSkyOptions{
		Width:       64,
		Height:      32,
		Preset:      TexSkyDay,
		GroundColor: "#18B830",
	}
	imgGround, _, err := GenerateTexSky(optsGround)
	if err != nil {
		t.Fatalf("ground override: %v", err)
	}
	nadirOff := (31)*imgGround.Stride + 32*4
	if imgGround.Pix[nadirOff+1] <= imgGround.Pix[nadirOff+0] || imgGround.Pix[nadirOff+1] <= imgGround.Pix[nadirOff+2] {
		t.Fatalf("expected green-tinted nadir from GroundColor=#18B830, got RGB=(%d,%d,%d)",
			imgGround.Pix[nadirOff+0], imgGround.Pix[nadirOff+1], imgGround.Pix[nadirOff+2])
	}

	outPath := filepath.Join(t.TempDir(), "sky", "aurora.png")
	fileRep, err := GenerateTexSkyFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexSkyFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexSkyInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexSkyOptions)
	}{
		{"unknown-preset", func(o *TexSkyOptions) { o.Preset = "martian" }},
		{"width-small", func(o *TexSkyOptions) { o.Width = 16 }},
		{"width-large", func(o *TexSkyOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexSkyOptions) { o.Height = 16 }},
		{"height-large", func(o *TexSkyOptions) { o.Height = 5000 }},
		{"sun-el-low", func(o *TexSkyOptions) { o.SunElevation = -45; o.SunElevationSet = true }},
		{"sun-el-high", func(o *TexSkyOptions) { o.SunElevation = 95; o.SunElevationSet = true }},
		{"sun-el-nan", func(o *TexSkyOptions) { o.SunElevation = math.NaN(); o.SunElevationSet = true }},
		{"sun-az-low", func(o *TexSkyOptions) { o.SunAzimuth = -1; o.SunAzimuthSet = true }},
		{"sun-az-high", func(o *TexSkyOptions) { o.SunAzimuth = 365; o.SunAzimuthSet = true }},
		{"clouds-low", func(o *TexSkyOptions) { o.Clouds = -0.1; o.CloudsSet = true }},
		{"clouds-high", func(o *TexSkyOptions) { o.Clouds = 1.2; o.CloudsSet = true }},
		{"stars-invalid-neg", func(o *TexSkyOptions) { o.Stars = -0.5; o.StarsSet = true }},
		{"stars-high", func(o *TexSkyOptions) { o.Stars = 1.5; o.StarsSet = true }},
		{"stars-nan", func(o *TexSkyOptions) { o.Stars = math.NaN(); o.StarsSet = true }},
		{"turbidity-low", func(o *TexSkyOptions) { o.Turbidity = 0.5 }},
		{"turbidity-high", func(o *TexSkyOptions) { o.Turbidity = 12.0 }},
		{"turbidity-inf", func(o *TexSkyOptions) { o.Turbidity = math.Inf(1) }},
		{"bad-ground", func(o *TexSkyOptions) { o.GroundColor = "#GGGGGG" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexSkyOptions()
			opts.Width = 64
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexSky(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexSkyFile("", DefaultTexSkyOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
