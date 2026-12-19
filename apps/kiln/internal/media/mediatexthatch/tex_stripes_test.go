package mediatexthatch

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexStripesAllPatternsAndSeamless(t *testing.T) {
	patterns := ListTexStripesPatterns()
	if len(patterns) != 5 {
		t.Fatalf("expected 5 patterns, got %d: %v", len(patterns), patterns)
	}

	seen := make(map[string][]byte, len(patterns))
	for _, patName := range patterns {
		pat, err := ParseTexStripesPattern(patName)
		if err != nil {
			t.Fatalf("ParseTexStripesPattern(%q): %v", patName, err)
		}
		img, rep, err := GenerateTexStripes(TexStripesOptions{
			Width:   128,
			Height:  128,
			Pattern: pat,
			Preset:  TexStripesPresetCaution,
			Repeat:  4,
			Duty:    0.5,
		})
		if err != nil {
			t.Fatalf("pattern %s: %v", patName, err)
		}
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Fatalf("pattern %s: unexpected bounds %v", patName, img.Bounds())
		}
		if rep.Pattern != patName || rep.Preset != "caution" || rep.Repeat != 4 {
			t.Fatalf("pattern %s: unexpected report %+v", patName, rep)
		}
		if rep.PrimaryCoverage <= 0.1 || rep.PrimaryCoverage >= 0.9 {
			t.Fatalf("pattern %s: expected mid-range primaryCoverage, got %v", patName, rep.PrimaryCoverage)
		}
		// Seamless periodic textures have low edge discontinuity across opposite borders.
		if rep.SeamlessEdgeDiff > 0.08 {
			t.Fatalf("pattern %s: seamlessEdgeDiff too high: %v", patName, rep.SeamlessEdgeDiff)
		}
		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("pattern %s produced identical pixels to %s", patName, prevName)
			}
		}
		seen[patName] = append([]byte(nil), img.Pix...)
	}

	// Racing single (repeat=1), twin (repeat=2), and triple (repeat=3) must differ.
	var racingPix [][]byte
	for _, rep := range []int{1, 2, 3} {
		img, _, err := GenerateTexStripes(TexStripesOptions{
			Width:   96,
			Height:  64,
			Pattern: TexStripesPatternRacing,
			Repeat:  rep,
		})
		if err != nil {
			t.Fatalf("racing repeat=%d: %v", rep, err)
		}
		for i, prev := range racingPix {
			if bytes.Equal(prev, img.Pix) {
				t.Fatalf("racing repeat=%d identical to repeat=%d", rep, i+1)
			}
		}
		racingPix = append(racingPix, img.Pix)
	}
}

func TestTexStripesAllPresets(t *testing.T) {
	presets := ListTexStripesPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	for _, presetName := range presets {
		preset, err := ParseTexStripesPreset(presetName)
		if err != nil {
			t.Fatalf("ParseTexStripesPreset(%q): %v", presetName, err)
		}
		img, rep, err := GenerateTexStripes(TexStripesOptions{
			Width:   64,
			Height:  64,
			Pattern: TexStripesPatternHazard,
			Preset:  preset,
			Repeat:  4,
		})
		if err != nil {
			t.Fatalf("preset %s: %v", presetName, err)
		}
		if rep.Preset != presetName {
			t.Fatalf("preset %s: report preset=%q", presetName, rep.Preset)
		}
		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("preset %s produced identical pixels to %s", presetName, prevName)
			}
		}
		seen[presetName] = append([]byte(nil), img.Pix...)
	}
}

func TestTexStripesDutyChangesCoverage(t *testing.T) {
	for _, patName := range ListTexStripesPatterns() {
		pat, _ := ParseTexStripesPattern(patName)
		_, repLow, err := GenerateTexStripes(TexStripesOptions{
			Width:   96,
			Height:  96,
			Pattern: pat,
			Repeat:  4,
			Duty:    0.2,
		})
		if err != nil {
			t.Fatalf("pattern %s duty=0.2: %v", patName, err)
		}
		_, repHigh, err := GenerateTexStripes(TexStripesOptions{
			Width:   96,
			Height:  96,
			Pattern: pat,
			Repeat:  4,
			Duty:    0.8,
		})
		if err != nil {
			t.Fatalf("pattern %s duty=0.8: %v", patName, err)
		}
		if repHigh.PrimaryCoverage <= repLow.PrimaryCoverage+0.1 {
			t.Fatalf("pattern %s: expected duty 0.8 coverage (%v) > duty 0.2 coverage (%v)",
				patName, repHigh.PrimaryCoverage, repLow.PrimaryCoverage)
		}
	}
}

func TestTexStripesWearAndSeeds(t *testing.T) {
	cleanImg, cleanRep, err := GenerateTexStripes(TexStripesOptions{
		Width:   96,
		Height:  96,
		Pattern: TexStripesPatternCrosswalk,
		Preset:  TexStripesPresetRoad,
		Repeat:  4,
		Wear:    0.0,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("clean: %v", err)
	}

	wornImg1, wornRep1, err := GenerateTexStripes(TexStripesOptions{
		Width:   96,
		Height:  96,
		Pattern: TexStripesPatternCrosswalk,
		Preset:  TexStripesPresetRoad,
		Repeat:  4,
		Wear:    0.75,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("worn seed=7: %v", err)
	}

	wornImg2, _, err := GenerateTexStripes(TexStripesOptions{
		Width:   96,
		Height:  96,
		Pattern: TexStripesPatternCrosswalk,
		Preset:  TexStripesPresetRoad,
		Repeat:  4,
		Wear:    0.75,
		Seed:    42,
	})
	if err != nil {
		t.Fatalf("worn seed=42: %v", err)
	}

	if bytes.Equal(cleanImg.Pix, wornImg1.Pix) {
		t.Fatalf("expected wear=0.75 to modify pixels relative to wear=0")
	}
	if wornRep1.PrimaryCoverage >= cleanRep.PrimaryCoverage {
		t.Fatalf("expected worn primaryCoverage (%v) < clean (%v)", wornRep1.PrimaryCoverage, cleanRep.PrimaryCoverage)
	}
	if wornRep1.Wear != 0.75 {
		t.Fatalf("expected report wear=0.75, got %v", wornRep1.Wear)
	}
	if bytes.Equal(wornImg1.Pix, wornImg2.Pix) {
		t.Fatalf("expected different wear seeds to produce distinct distress patterns")
	}
	if wornRep1.SeamlessEdgeDiff > 0.08 {
		t.Fatalf("worn texture lost seamlessness: seamlessEdgeDiff=%v", wornRep1.SeamlessEdgeDiff)
	}
}

func TestTexStripesTransparentAndHexOverrides(t *testing.T) {
	img, _, err := GenerateTexStripes(TexStripesOptions{
		Width:       64,
		Height:      64,
		Pattern:     TexStripesPatternCrosswalk,
		Repeat:      4,
		Duty:        0.5,
		ColorA:      "#00FF80",
		Transparent: true,
	})
	if err != nil {
		t.Fatalf("transparent: %v", err)
	}

	zeroAlpha := 0
	fullAlphaGreen := 0
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
		if a == 0 {
			zeroAlpha++
		}
		if a == 255 && r == 0 && g == 255 && b == 128 {
			fullAlphaGreen++
		}
	}
	if zeroAlpha == 0 {
		t.Fatalf("expected transparent background pixels with alpha=0")
	}
	if fullAlphaGreen == 0 {
		t.Fatalf("expected opaque #00FF80 primary stripe pixels")
	}

	// Non-transparent custom ColorA + ColorB override.
	imgCustom, _, err := GenerateTexStripes(TexStripesOptions{
		Width:   64,
		Height:  64,
		Pattern: TexStripesPatternHazard,
		Repeat:  2,
		ColorA:  "#112233",
		ColorB:  "#AABBCC",
	})
	if err != nil {
		t.Fatalf("custom colors: %v", err)
	}
	foundA, foundB := false, false
	for i := 0; i < len(imgCustom.Pix); i += 4 {
		r, g, b, a := imgCustom.Pix[i], imgCustom.Pix[i+1], imgCustom.Pix[i+2], imgCustom.Pix[i+3]
		if a != 255 {
			t.Fatalf("expected opaque pixel, got alpha=%d", a)
		}
		if r == 0x11 && g == 0x22 && b == 0x33 {
			foundA = true
		}
		if r == 0xAA && g == 0xBB && b == 0xCC {
			foundB = true
		}
	}
	if !foundA || !foundB {
		t.Fatalf("expected both custom colors in output (foundA=%v, foundB=%v)", foundA, foundB)
	}
}

func TestTexStripesDeterminism(t *testing.T) {
	opts := TexStripesOptions{
		Width:   96,
		Height:  96,
		Pattern: TexStripesPatternChevron,
		Preset:  TexStripesPresetCyber,
		Repeat:  5,
		Duty:    0.45,
		Wear:    0.4,
		Seed:    12345,
	}
	img1, rep1, err := GenerateTexStripes(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexStripes(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("expected byte-identical output on repeated runs")
	}
	if rep1 != rep2 {
		t.Fatalf("expected identical reports: %+v vs %+v", rep1, rep2)
	}
}

func TestTexStripesInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts TexStripesOptions
	}{
		{"bad pattern", TexStripesOptions{Pattern: "plaid"}},
		{"bad preset", TexStripesOptions{Preset: "neon-lime"}},
		{"width too small", TexStripesOptions{Width: 8}},
		{"width too large", TexStripesOptions{Width: 8192}},
		{"height too small", TexStripesOptions{Height: 4}},
		{"height too large", TexStripesOptions{Height: 5000}},
		{"repeat too small", TexStripesOptions{Repeat: -1}},
		{"repeat too large", TexStripesOptions{Repeat: 128}},
		{"duty too small", TexStripesOptions{Duty: 0.01}},
		{"duty too large", TexStripesOptions{Duty: 0.99}},
		{"duty NaN", TexStripesOptions{Duty: math.NaN()}},
		{"wear negative", TexStripesOptions{Wear: -0.1}},
		{"wear too large", TexStripesOptions{Wear: 1.5}},
		{"wear Inf", TexStripesOptions{Wear: math.Inf(1)}},
		{"bad color-a", TexStripesOptions{ColorA: "#GGGGGG"}},
		{"bad color-b", TexStripesOptions{ColorB: "12345"}},
	}

	for _, tc := range cases {
		if _, _, err := GenerateTexStripes(tc.opts); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexStripesFile("", DefaultTexStripesOptions()); err == nil {
		t.Errorf("empty output path: expected error, got nil")
	}
}

func TestTexStripesFileWrite(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "nested", "hazard.png")
	opts := DefaultTexStripesOptions()
	opts.Width = 64
	opts.Height = 64

	rep, err := GenerateTexStripesFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexStripesFile: %v", err)
	}
	if rep.Output != outPath || rep.Width != 64 || rep.Height != 64 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open png: %v", err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
		t.Fatalf("unexpected png size: %v", img.Bounds())
	}
}
