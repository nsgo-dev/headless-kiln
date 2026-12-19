package mediatexwear

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexTilePatternsAndSeamlessness(t *testing.T) {
	patterns := ListTexTilePatterns()
	if len(patterns) != 5 {
		t.Fatalf("expected 5 tile patterns, got %d (%v)", len(patterns), patterns)
	}

	for _, name := range patterns {
		pat, err := ParseTexTilePattern(name)
		if err != nil {
			t.Fatalf("ParseTexTilePattern(%q): %v", name, err)
		}

		// Pass odd cols/rows to verify seamless parity normalization.
		opts := DefaultTexTileOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Pattern = pat
		opts.Cols = 5
		opts.Rows = 7
		opts.Seed = 11

		img, rep, err := GenerateTexTile(opts)
		if err != nil {
			t.Fatalf("GenerateTexTile(pattern=%s): %v", name, err)
		}
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Fatalf("pattern=%s: unexpected bounds %v", name, img.Bounds())
		}
		if rep.Pattern != name || rep.Preset != string(DefaultTexTilePreset) {
			t.Fatalf("pattern=%s: unexpected report %+v", name, rep)
		}
		if rep.GroutFraction <= 0 || rep.GroutFraction >= 1 {
			t.Fatalf("pattern=%s: expected grout fraction in (0, 1), got %v", name, rep.GroutFraction)
		}
		if rep.MeanLuminance <= 0 || rep.MeanLuminance >= 1 {
			t.Fatalf("pattern=%s: expected mean luminance in (0, 1), got %v", name, rep.MeanLuminance)
		}
		if rep.SeamlessEdgeDiff > 0.04 {
			t.Fatalf("pattern=%s: expected seamless edge diff <= 0.04, got %v", name, rep.SeamlessEdgeDiff)
		}
		if (pat == TexTileSubway || pat == TexTileHex || pat == TexTileChecker) && rep.Rows%2 != 0 {
			t.Fatalf("pattern=%s: expected normalized even rows, got %d", name, rep.Rows)
		}
		if pat == TexTileChecker && rep.Cols%2 != 0 {
			t.Fatalf("pattern=%s: expected normalized even cols, got %d", name, rep.Cols)
		}
	}
}

func TestTexTilePresets(t *testing.T) {
	presets := ListTexTilePresets()
	if len(presets) != 6 {
		t.Fatalf("expected 6 tile presets, got %d (%v)", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	for _, name := range presets {
		pre, err := ParseTexTilePreset(name)
		if err != nil {
			t.Fatalf("ParseTexTilePreset(%q): %v", name, err)
		}

		opts := DefaultTexTileOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Pattern = TexTileChecker
		opts.Preset = pre
		opts.Seed = 7

		img, rep, err := GenerateTexTile(opts)
		if err != nil {
			t.Fatalf("GenerateTexTile(preset=%s): %v", name, err)
		}
		if rep.Preset != name {
			t.Fatalf("preset=%s: unexpected report preset %q", name, rep.Preset)
		}
		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("presets %q and %q produced identical pixels", prevName, name)
			}
		}
		seen[name] = append([]byte(nil), img.Pix...)
	}
}

func TestTexTileHeightMapGrayscale(t *testing.T) {
	for _, name := range ListTexTilePatterns() {
		opts := DefaultTexTileOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Pattern = TexTilePattern(name)
		opts.HeightMap = true

		img, rep, err := GenerateTexTile(opts)
		if err != nil {
			t.Fatalf("pattern=%s heightmap: %v", name, err)
		}
		if !rep.HeightMap {
			t.Fatalf("pattern=%s: expected report.HeightMap=true", name)
		}

		minV := uint8(255)
		maxV := uint8(0)
		for i := 0; i < len(img.Pix); i += 4 {
			r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if r != g || g != b {
				t.Fatalf("pattern=%s: non-grayscale pixel (%d,%d,%d)", name, r, g, b)
			}
			if a != 255 {
				t.Fatalf("pattern=%s: expected opaque alpha 255, got %d", name, a)
			}
			if r < minV {
				minV = r
			}
			if r > maxV {
				maxV = r
			}
		}
		if maxV-minV < 120 {
			t.Fatalf("pattern=%s: expected strong height relief between recessed grout and raised tiles, got range [%d..%d]", name, minV, maxV)
		}
	}
}

func TestTexTileGroutIncreasesFraction(t *testing.T) {
	for _, name := range ListTexTilePatterns() {
		lo := DefaultTexTileOptions()
		lo.Width = 96
		lo.Height = 96
		lo.Pattern = TexTilePattern(name)
		lo.Grout = 0.02

		hi := lo
		hi.Grout = 0.20

		_, repLo, err := GenerateTexTile(lo)
		if err != nil {
			t.Fatalf("pattern=%s lo grout: %v", name, err)
		}
		_, repHi, err := GenerateTexTile(hi)
		if err != nil {
			t.Fatalf("pattern=%s hi grout: %v", name, err)
		}
		if repHi.GroutFraction <= repLo.GroutFraction {
			t.Fatalf("pattern=%s: expected grout=0.20 fraction (%v) > grout=0.02 fraction (%v)",
				name, repHi.GroutFraction, repLo.GroutFraction)
		}
	}
}

func TestTexTileHexColorOverrides(t *testing.T) {
	baseOpts := DefaultTexTileOptions()
	baseOpts.Width = 64
	baseOpts.Height = 64
	baseOpts.Pattern = TexTileSquare
	baseOpts.Preset = TexTileWhiteSubway
	baseOpts.Variation = 0

	baseImg, baseRep, err := GenerateTexTile(baseOpts)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	darkOpts := baseOpts
	darkOpts.TileColor = "#102030"
	darkOpts.GroutColor = "#ff0000"

	darkImg, darkRep, err := GenerateTexTile(darkOpts)
	if err != nil {
		t.Fatalf("override: %v", err)
	}
	if bytes.Equal(baseImg.Pix, darkImg.Pix) {
		t.Fatalf("expected hex overrides to change rendered pixels")
	}
	if darkRep.MeanLuminance >= baseRep.MeanLuminance {
		t.Fatalf("expected dark tile override luminance (%v) < white preset luminance (%v)",
			darkRep.MeanLuminance, baseRep.MeanLuminance)
	}
}

func TestTexTileDeterminismAndSeedVariation(t *testing.T) {
	optsA := DefaultTexTileOptions()
	optsA.Width = 64
	optsA.Height = 64
	optsA.Pattern = TexTileMoroccan
	optsA.Preset = TexTileEmeraldZellige
	optsA.Variation = 0.4
	optsA.Seed = 42

	img1, rep1, err := GenerateTexTile(optsA)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	img2, rep2, err := GenerateTexTile(optsA)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output for identical seed")
	}

	optsB := optsA
	optsB.Seed = 999
	img3, _, err := GenerateTexTile(optsB)
	if err != nil {
		t.Fatalf("run 3: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce different pixels")
	}
}

func TestTexTileInvalidOptionsAndFileOutput(t *testing.T) {
	badCases := []struct {
		name string
		mod  func(*TexTileOptions)
	}{
		{"width-small", func(o *TexTileOptions) { o.Width = 8 }},
		{"width-large", func(o *TexTileOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexTileOptions) { o.Height = 8 }},
		{"height-large", func(o *TexTileOptions) { o.Height = 8192 }},
		{"pattern", func(o *TexTileOptions) { o.Pattern = "zigzag" }},
		{"preset", func(o *TexTileOptions) { o.Preset = "unknown" }},
		{"cols-small", func(o *TexTileOptions) { o.Cols = 1 }},
		{"cols-large", func(o *TexTileOptions) { o.Cols = 65 }},
		{"rows-small", func(o *TexTileOptions) { o.Rows = 1 }},
		{"rows-large", func(o *TexTileOptions) { o.Rows = 65 }},
		{"grout-small", func(o *TexTileOptions) { o.Grout = 0.001 }},
		{"grout-large", func(o *TexTileOptions) { o.Grout = 0.5 }},
		{"grout-nan", func(o *TexTileOptions) { o.Grout = math.NaN() }},
		{"bevel-neg", func(o *TexTileOptions) { o.Bevel = -0.01 }},
		{"bevel-large", func(o *TexTileOptions) { o.Bevel = 0.5 }},
		{"variation-neg", func(o *TexTileOptions) { o.Variation = -0.1 }},
		{"variation-large", func(o *TexTileOptions) { o.Variation = 1.5 }},
		{"tile-color", func(o *TexTileOptions) { o.TileColor = "not-a-hex" }},
		{"grout-color", func(o *TexTileOptions) { o.GroutColor = "#12345" }},
	}

	for _, tc := range badCases {
		opts := DefaultTexTileOptions()
		opts.Width = 64
		opts.Height = 64
		tc.mod(&opts)
		if _, _, err := GenerateTexTile(opts); err == nil {
			t.Fatalf("case %s: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexTileFile("", DefaultTexTileOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "tile.png")
	opts := DefaultTexTileOptions()
	opts.Width = 64
	opts.Height = 64
	rep, err := GenerateTexTileFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexTileFile: %v", err)
	}
	if rep.Output != outPath {
		t.Fatalf("expected report.Output=%q, got %q", outPath, rep.Output)
	}
}
