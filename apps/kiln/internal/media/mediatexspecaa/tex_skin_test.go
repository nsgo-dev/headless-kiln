package mediatexspecaa

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexSkinAllModes(t *testing.T) {
	modes := ListTexSkinModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d (%v)", len(modes), modes)
	}
	seen := make(map[string]bool)
	for _, raw := range modes {
		m, err := ParseTexSkinMode(raw)
		if err != nil {
			t.Fatalf("ParseTexSkinMode(%q): %v", raw, err)
		}
		img, rep, err := GenerateTexSkin(TexSkinOptions{
			Width:     64,
			Height:    64,
			Mode:      m,
			Preset:    TexSkinPresetWarmFair,
			Scale:     16,
			Blemishes: 0.25,
			Depth:     0.5,
			Seed:      7,
		})
		if err != nil {
			t.Fatalf("mode %s: %v", m, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("mode %s: unexpected bounds %v", m, img.Bounds())
		}
		if rep.Mode != string(m) || rep.Width != 64 || rep.Height != 64 || rep.Scale != 16 || rep.HeightMap {
			t.Fatalf("mode %s: unexpected report %+v", m, rep)
		}
		if rep.MeanLuminance <= 0.02 || rep.MeanLuminance >= 0.98 {
			t.Fatalf("mode %s: unexpected mean luminance %.4f", m, rep.MeanLuminance)
		}
		sig := string(img.Pix[:256])
		if seen[sig] {
			t.Fatalf("mode %s produced identical pixels to another mode", m)
		}
		seen[sig] = true
	}
}

func TestTexSkinAllPresets(t *testing.T) {
	presets := ListTexSkinPresets()
	if len(presets) != 6 {
		t.Fatalf("expected 6 presets, got %d (%v)", len(presets), presets)
	}
	seen := make(map[string]bool)
	for _, raw := range presets {
		p, err := ParseTexSkinPreset(raw)
		if err != nil {
			t.Fatalf("ParseTexSkinPreset(%q): %v", raw, err)
		}
		img, rep, err := GenerateTexSkin(TexSkinOptions{
			Width:     64,
			Height:    64,
			Mode:      TexSkinPores,
			Preset:    p,
			Scale:     16,
			Blemishes: 0.25,
			Depth:     0.5,
			Seed:      1,
		})
		if err != nil {
			t.Fatalf("preset %s: %v", p, err)
		}
		if rep.Preset != string(p) {
			t.Fatalf("preset %s: report preset=%q", p, rep.Preset)
		}
		sig := string(img.Pix[:256])
		if seen[sig] {
			t.Fatalf("preset %s produced identical pixels to another preset", p)
		}
		seen[sig] = true
	}
}

func TestTexSkinHeightMapGrayscaleInvariant(t *testing.T) {
	for _, raw := range ListTexSkinModes() {
		m, _ := ParseTexSkinMode(raw)
		img, rep, err := GenerateTexSkin(TexSkinOptions{
			Width:     64,
			Height:    64,
			Mode:      m,
			Preset:    TexSkinPresetOrcGreen,
			Scale:     16,
			Blemishes: 0.3,
			Depth:     0.6,
			HeightMap: true,
			Seed:      3,
		})
		if err != nil {
			t.Fatalf("heightmap mode %s: %v", m, err)
		}
		if !rep.HeightMap {
			t.Fatalf("heightmap mode %s: expected report.HeightMap=true", m)
		}
		minV, maxV := uint8(255), uint8(0)
		for i := 0; i < len(img.Pix); i += 4 {
			r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if r != g || g != b {
				t.Fatalf("heightmap mode %s: non-grayscale pixel (%d,%d,%d) at byte %d", m, r, g, b, i)
			}
			if a != 255 {
				t.Fatalf("heightmap mode %s: expected opaque alpha 255, got %d", m, a)
			}
			if r < minV {
				minV = r
			}
			if r > maxV {
				maxV = r
			}
		}
		if maxV-minV < 30 {
			t.Fatalf("heightmap mode %s: expected dynamic height range, got [%d, %d]", m, minV, maxV)
		}
	}
}

func TestTexSkinSeamlessEdgeContinuity(t *testing.T) {
	for _, raw := range ListTexSkinModes() {
		m, _ := ParseTexSkinMode(raw)
		for _, scale := range []int{8, 16} {
			img, rep, err := GenerateTexSkin(TexSkinOptions{
				Width:     128,
				Height:    128,
				Mode:      m,
				Preset:    TexSkinPresetOliveTan,
				Scale:     scale,
				Blemishes: 0.35,
				Depth:     0.55,
				Seed:      11,
			})
			if err != nil {
				t.Fatalf("seamless mode %s scale=%d: %v", m, scale, err)
			}
			if rep.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("mode %s scale=%d: SeamlessEdgeDiff too high: %.6f", m, scale, rep.SeamlessEdgeDiff)
			}

			var edgeH, edgeV, interiorH, interiorV float64
			for y := range 128 {
				o0 := y * img.Stride
				oLast := o0 + 127*4
				o1 := o0 + 4
				for c := range 3 {
					edgeH += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[oLast+c]))
					interiorH += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[o1+c]))
				}
			}
			for x := range 128 {
				o0 := x * 4
				oLast := 127*img.Stride + x*4
				o1 := img.Stride + x*4
				for c := range 3 {
					edgeV += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[oLast+c]))
					interiorV += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[o1+c]))
				}
			}
			norm := 3.0 * 255.0 * 128.0
			hMAE := edgeH / norm
			vMAE := edgeV / norm
			intHMAE := interiorH / norm
			intVMAE := interiorV / norm
			if hMAE > math.Max(0.10, intHMAE*2.2) {
				t.Fatalf("mode %s scale=%d: horizontal seam discontinuity hMAE=%.4f (interior=%.4f)", m, scale, hMAE, intHMAE)
			}
			if vMAE > math.Max(0.10, intVMAE*2.2) {
				t.Fatalf("mode %s scale=%d: vertical seam discontinuity vMAE=%.4f (interior=%.4f)", m, scale, vMAE, intVMAE)
			}
		}
	}
}

func TestTexSkinBlemishesVariation(t *testing.T) {
	for _, raw := range ListTexSkinModes() {
		m, _ := ParseTexSkinMode(raw)
		clean, _, err := GenerateTexSkin(TexSkinOptions{
			Width:     64,
			Height:    64,
			Mode:      m,
			Preset:    TexSkinPresetWarmFair,
			Scale:     16,
			Blemishes: 0.0,
			Depth:     0.5,
			Seed:      5,
		})
		if err != nil {
			t.Fatalf("clean mode %s: %v", m, err)
		}
		blemished, _, err := GenerateTexSkin(TexSkinOptions{
			Width:     64,
			Height:    64,
			Mode:      m,
			Preset:    TexSkinPresetWarmFair,
			Scale:     16,
			Blemishes: 0.85,
			Depth:     0.5,
			Seed:      5,
		})
		if err != nil {
			t.Fatalf("blemished mode %s: %v", m, err)
		}
		if bytes.Equal(clean.Pix, blemished.Pix) {
			t.Fatalf("mode %s: expected blemishes=0.85 to alter output pixels compared to blemishes=0.0", m)
		}
	}
}

func TestTexSkinDeterminismSeedAndFile(t *testing.T) {
	opts := TexSkinOptions{
		Width:     64,
		Height:    64,
		Mode:      TexSkinChitin,
		Preset:    TexSkinPresetAlienCrimson,
		Scale:     16,
		Blemishes: 0.3,
		Depth:     0.6,
		Seed:      42,
	}
	a, repA, err := GenerateTexSkin(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	b, repB, err := GenerateTexSkin(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("expected identical pixels for identical options and seed")
	}
	if repA != repB {
		t.Fatalf("expected identical reports, got %+v vs %+v", repA, repB)
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	c, _, err := GenerateTexSkin(optsDiffSeed)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatal("expected different seed to produce different pixels")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "skin.png")
	fileRep, err := GenerateTexSkinFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexSkinFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("expected Output=%q, got %q", outPath, fileRep.Output)
	}
}

func TestTexSkinInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts TexSkinOptions
	}{
		{"width too small", TexSkinOptions{Width: 16, Height: 64}},
		{"width too large", TexSkinOptions{Width: 8192, Height: 64}},
		{"height too small", TexSkinOptions{Width: 64, Height: 16}},
		{"height too large", TexSkinOptions{Width: 64, Height: 8192}},
		{"bad mode", TexSkinOptions{Mode: "fur"}},
		{"bad preset", TexSkinOptions{Preset: "neon-blue"}},
		{"scale too small", TexSkinOptions{Scale: 2}},
		{"scale too large", TexSkinOptions{Scale: 128}},
		{"blemishes negative", TexSkinOptions{Blemishes: -0.1}},
		{"blemishes above 1", TexSkinOptions{Blemishes: 1.5}},
		{"blemishes NaN", TexSkinOptions{Blemishes: math.NaN()}},
		{"blemishes Inf", TexSkinOptions{Blemishes: math.Inf(1)}},
		{"depth too small", TexSkinOptions{Depth: 0.01}},
		{"depth negative", TexSkinOptions{Depth: -0.2}},
		{"depth above 1", TexSkinOptions{Depth: 1.5}},
		{"depth NaN", TexSkinOptions{Depth: math.NaN()}},
		{"depth Inf", TexSkinOptions{Depth: math.Inf(1)}},
	}
	for _, tc := range cases {
		if _, _, err := GenerateTexSkin(tc.opts); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}
	if _, err := GenerateTexSkinFile("", DefaultTexSkinOptions()); err == nil {
		t.Error("empty output path: expected error, got nil")
	}
}
