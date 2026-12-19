package mediaexr

import (
	"bytes"
	"image"
	"math"
	"path/filepath"
	"testing"
)

func TestTexCarpetAllPatternsAndSeamless(t *testing.T) {
	patterns := ListTexCarpetPatterns()
	if len(patterns) != 5 {
		t.Fatalf("expected 5 patterns, got %d: %v", len(patterns), patterns)
	}

	var prevPix []byte
	for _, patName := range patterns {
		pat, err := ParseTexCarpetPattern(patName)
		if err != nil {
			t.Fatalf("ParseTexCarpetPattern(%q): %v", patName, err)
		}
		opts := DefaultTexCarpetOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Pattern = pat
		opts.Scale = 4
		opts.Seed = 7

		img, rep, err := GenerateTexCarpet(opts)
		if err != nil {
			t.Fatalf("GenerateTexCarpet(pattern=%s): %v", patName, err)
		}
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Fatalf("pattern %s: unexpected bounds %v", patName, img.Bounds())
		}
		if rep.Pattern != patName || rep.Width != 128 || rep.Height != 128 || rep.Scale != 4 || rep.HeightMap {
			t.Fatalf("pattern %s: unexpected report %+v", patName, rep)
		}
		if rep.MeanLuminance <= 0.02 || rep.MeanLuminance >= 0.98 {
			t.Fatalf("pattern %s: degenerate mean luminance %.4f", patName, rep.MeanLuminance)
		}
		if rep.SeamlessEdgeDiff > 0.08 {
			t.Fatalf("pattern %s: seamless edge diff too large: %.4f", patName, rep.SeamlessEdgeDiff)
		}

		// Verify strict mathematical periodicity directly via tcrpEval at u=0 vs u=1 and v=0 vs v=1.
		p, err := tcrpResolveParams(opts)
		if err != nil {
			t.Fatalf("tcrpResolveParams: %v", err)
		}
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			sL := tcrpEval(p, 0.0, coord)
			sR := tcrpEval(p, 1.0, coord)
			sT := tcrpEval(p, coord, 0.0)
			sB := tcrpEval(p, coord, 1.0)
			for c := range 3 {
				if math.Abs(sL.rgb[c]-sR.rgb[c]) > 1e-9 || math.Abs(sT.rgb[c]-sB.rgb[c]) > 1e-9 {
					t.Fatalf("pattern %s: non-periodic RGB at coord=%.3f", patName, coord)
				}
			}
			if math.Abs(sL.height-sR.height) > 1e-9 || math.Abs(sT.height-sB.height) > 1e-9 {
				t.Fatalf("pattern %s: non-periodic height at coord=%.3f", patName, coord)
			}
		}

		// Verify opaque alpha across all pixels.
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] != 255 {
				t.Fatalf("pattern %s: expected opaque alpha 255, got %d", patName, img.Pix[i])
			}
		}

		if prevPix != nil && bytes.Equal(prevPix, img.Pix) {
			t.Fatalf("pattern %s produced identical pixels to previous pattern", patName)
		}
		prevPix = append([]byte(nil), img.Pix...)
	}
}

func TestTexCarpetAllPresets(t *testing.T) {
	presets := ListTexCarpetPresets()
	if len(presets) != 6 {
		t.Fatalf("expected 6 presets, got %d: %v", len(presets), presets)
	}

	seen := make([][]byte, 0, len(presets))
	for _, preName := range presets {
		pre, err := ParseTexCarpetPreset(preName)
		if err != nil {
			t.Fatalf("ParseTexCarpetPreset(%q): %v", preName, err)
		}
		opts := DefaultTexCarpetOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Preset = pre
		img, rep, err := GenerateTexCarpet(opts)
		if err != nil {
			t.Fatalf("GenerateTexCarpet(preset=%s): %v", preName, err)
		}
		if rep.Preset != preName {
			t.Fatalf("preset %s: report preset=%q", preName, rep.Preset)
		}
		for i, prev := range seen {
			if bytes.Equal(prev, img.Pix) {
				t.Fatalf("preset %s produced identical pixels to preset #%d", preName, i)
			}
		}
		seen = append(seen, append([]byte(nil), img.Pix...))
	}
}

func TestTexCarpetHeightMapGrayscale(t *testing.T) {
	for _, patName := range ListTexCarpetPatterns() {
		opts := DefaultTexCarpetOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Pattern = TexCarpetPattern(patName)
		opts.HeightMap = true

		img, rep, err := GenerateTexCarpet(opts)
		if err != nil {
			t.Fatalf("heightmap pattern %s: %v", patName, err)
		}
		if !rep.HeightMap {
			t.Fatalf("heightmap pattern %s: report.HeightMap is false", patName)
		}
		minV, maxV := uint8(255), uint8(0)
		for i := 0; i < len(img.Pix); i += 4 {
			r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if r != g || g != b || a != 255 {
				t.Fatalf("heightmap pattern %s: non-grayscale pixel (%d,%d,%d,%d)", patName, r, g, b, a)
			}
			if r < minV {
				minV = r
			}
			if r > maxV {
				maxV = r
			}
		}
		if maxV-minV < 15 {
			t.Fatalf("heightmap pattern %s: insufficient relief range [%d..%d]", patName, minV, maxV)
		}
	}
}

func TestTexCarpetPileAndWearVariation(t *testing.T) {
	base := DefaultTexCarpetOptions()
	base.Width = 64
	base.Height = 64
	base.Pattern = TexCarpetHotel
	base.Pile = 0.0
	base.Wear = 0.0

	imgBase, _, err := GenerateTexCarpet(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	highPile := base
	highPile.Pile = 0.9
	imgPile, _, err := GenerateTexCarpet(highPile)
	if err != nil {
		t.Fatalf("highPile: %v", err)
	}
	if bytes.Equal(imgBase.Pix, imgPile.Pix) {
		t.Fatalf("expected pile=0.9 to differ from pile=0.0")
	}

	highWear := base
	highWear.Wear = 0.85
	imgWear, _, err := GenerateTexCarpet(highWear)
	if err != nil {
		t.Fatalf("highWear: %v", err)
	}
	if bytes.Equal(imgBase.Pix, imgWear.Pix) {
		t.Fatalf("expected wear=0.85 to differ from wear=0.0")
	}
}

func TestTexCarpetDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexCarpetOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexCarpetShag
	opts.Seed = 42

	imgA, repA, err := GenerateTexCarpet(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexCarpet(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output for identical seed")
	}

	opts.Seed = 99
	imgC, _, err := GenerateTexCarpet(opts)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seed to produce different pixels")
	}
}

func TestTexCarpetFileAndInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "sub", "carpet.png")
	opts := DefaultTexCarpetOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexCarpetTatami
	opts.Preset = TexCarpetTatamiStraw

	rep, err := GenerateTexCarpetFile(out, opts)
	if err != nil {
		t.Fatalf("GenerateTexCarpetFile: %v", err)
	}
	if rep.Output != out {
		t.Fatalf("expected report.Output=%q, got %q", out, rep.Output)
	}

	if _, err := GenerateTexCarpetFile("", opts); err == nil {
		t.Fatalf("expected error for empty output path")
	}

	badCases := []struct {
		name string
		mod  func(*TexCarpetOptions)
	}{
		{"width too small", func(o *TexCarpetOptions) { o.Width = 8 }},
		{"width too large", func(o *TexCarpetOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexCarpetOptions) { o.Height = 4 }},
		{"height too large", func(o *TexCarpetOptions) { o.Height = 5000 }},
		{"unknown pattern", func(o *TexCarpetOptions) { o.Pattern = "unknown" }},
		{"unknown preset", func(o *TexCarpetOptions) { o.Preset = "unknown" }},
		{"scale negative", func(o *TexCarpetOptions) { o.Scale = -1 }},
		{"scale too large", func(o *TexCarpetOptions) { o.Scale = 64 }},
		{"pile negative", func(o *TexCarpetOptions) { o.Pile = -0.1 }},
		{"pile too large", func(o *TexCarpetOptions) { o.Pile = 1.2 }},
		{"pile NaN", func(o *TexCarpetOptions) { o.Pile = math.NaN() }},
		{"wear negative", func(o *TexCarpetOptions) { o.Wear = -0.1 }},
		{"wear too large", func(o *TexCarpetOptions) { o.Wear = 1.5 }},
		{"wear Inf", func(o *TexCarpetOptions) { o.Wear = math.Inf(1) }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultTexCarpetOptions()
			o.Width = 64
			o.Height = 64
			tc.mod(&o)
			if _, _, err := GenerateTexCarpet(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	// Ensure tcrpSeamMAE handles 1x1 edge case cleanly.
	tiny := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	h, v := tcrpSeamMAE(tiny)
	if h != 0 || v != 0 {
		t.Fatalf("expected zero seam MAE on 1x1 image, got (%v, %v)", h, v)
	}
}
