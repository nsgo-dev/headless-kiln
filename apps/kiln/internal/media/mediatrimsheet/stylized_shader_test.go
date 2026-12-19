package mediatrimsheet

import (
	"bytes"
	"image/color"
	"math"
	"testing"
)

func nrgbaLuma(c color.NRGBA) float64 {
	return 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
}

func TestGenerateToonRampMonotonicAnd2DSSS(t *testing.T) {
	cases := []struct {
		name string
		opts ToonRampOptions
	}{
		{
			name: "default-1d-3band",
			opts: ToonRampOptions{Width: 128, Height: 16, Bands: 3, Softness: 0.08},
		},
		{
			name: "hard-step-2band",
			opts: ToonRampOptions{Width: 128, Height: 8, Bands: 2, Softness: 0.0},
		},
		{
			name: "smooth-4band-specular",
			opts: ToonRampOptions{
				Width: 128, Height: 8, Bands: 4, Softness: 0.5,
				ShadowColor: "#1b1630", MidColor: "#6c5b8c", LitColor: "#e8dcc8", SpecularColor: "#ffffff",
			},
		},
		{
			name: "2d-skin-sss",
			opts: ToonRampOptions{
				Width: 128, Height: 64, Bands: 3, Softness: 0.06,
				ShadowColor: "#3a2740", MidColor: "#b87a70", LitColor: "#f8dfc8",
				TwoD: true,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := GenerateToonRamp(tc.opts)
			if err != nil {
				t.Fatalf("GenerateToonRamp(%s): %v", tc.name, err)
			}
			if res.Image.Bounds().Dx() != tc.opts.Width || res.Image.Bounds().Dy() != tc.opts.Height {
				t.Fatalf("bounds = %v, want %dx%d", res.Image.Bounds(), tc.opts.Width, tc.opts.Height)
			}

			// Every row must be monotonically non-decreasing in luminance left-to-right
			// (allowing 1.5 luma units for 8-bit quantization rounding).
			for y := 0; y < res.Height; y++ {
				first := nrgbaLuma(res.Image.NRGBAAt(0, y))
				last := nrgbaLuma(res.Image.NRGBAAt(res.Width-1, y))
				if last <= first+20 {
					t.Fatalf("row %d not brighter on right: left=%.1f right=%.1f", y, first, last)
				}
				prev := first
				for x := 1; x < res.Width; x++ {
					cur := nrgbaLuma(res.Image.NRGBAAt(x, y))
					if cur+1.5 < prev {
						t.Fatalf("row %d x=%d luminance decreased: prev=%.2f cur=%.2f", y, x, prev, cur)
					}
					if cur > prev {
						prev = cur
					}
				}
			}

			// For 2D SSS, verify bottom row (high curvature) shifts the terminator warmer (higher R-B) than top row.
			if tc.opts.TwoD {
				termX := res.Width / res.Bands
				top := res.Image.NRGBAAt(termX, 0)
				bot := res.Image.NRGBAAt(termX, res.Height-1)
				topWarmth := int(top.R) - int(top.B)
				botWarmth := int(bot.R) - int(bot.B)
				if botWarmth <= topWarmth {
					t.Fatalf("expected 2D SSS bottom row terminator warmer than top row: top=%v (R-B=%d), bot=%v (R-B=%d)",
						top, topWarmth, bot, botWarmth)
				}
			}
		})
	}
}

func TestGenerateMatCapAllPresetsSymmetryAndPadding(t *testing.T) {
	symmetric := map[MatCapPreset]bool{
		MatCapClay:   true,
		MatCapChrome: true,
		MatCapJade:   true,
		MatCapGold:   true,
		MatCapVelvet: true,
	}

	seenHashes := make(map[string]MatCapPreset)

	for _, name := range MatCapPresets() {
		preset := MatCapPreset(name)
		res, err := GenerateMatCap(MatCapOptions{Preset: preset, Size: 64})
		if err != nil {
			t.Fatalf("GenerateMatCap(%s): %v", name, err)
		}
		if res.Image.Bounds().Dx() != 64 || res.Image.Bounds().Dy() != 64 {
			t.Fatalf("preset %s bounds = %v, want 64x64", name, res.Image.Bounds())
		}

		// Non-empty variance check.
		minL, maxL := 255.0, 0.0
		for y := 0; y < 64; y++ {
			for x := 0; x < 64; x++ {
				c := res.Image.NRGBAAt(x, y)
				if c.A != 255 {
					t.Fatalf("preset %s pixel (%d,%d) alpha=%d, want 255", name, x, y, c.A)
				}
				l := nrgbaLuma(c)
				if l < minL {
					minL = l
				}
				if l > maxL {
					maxL = l
				}
			}
		}
		if maxL-minL < 25 {
			t.Fatalf("preset %s appears flat/empty: luma range [%.1f, %.1f]", name, minL, maxL)
		}

		// Corner pixels (outside unit circle) must have edge padding (non-black, matching radial rim).
		corner := res.Image.NRGBAAt(0, 0)
		if corner.R == 0 && corner.G == 0 && corner.B == 0 {
			t.Fatalf("preset %s corner (0,0) is pure black; expected radial edge padding", name)
		}

		// Horizontal symmetry check for symmetric studio-lit presets.
		if symmetric[preset] {
			for y := 0; y < 64; y++ {
				for x := 0; x < 32; x++ {
					left := res.Image.NRGBAAt(x, y)
					right := res.Image.NRGBAAt(63-x, y)
					dr := math.Abs(float64(left.R) - float64(right.R))
					dg := math.Abs(float64(left.G) - float64(right.G))
					db := math.Abs(float64(left.B) - float64(right.B))
					if dr > 1 || dg > 1 || db > 1 {
						t.Fatalf("preset %s not horizontally symmetric at (%d,%d): left=%v right=%v", name, x, y, left, right)
					}
				}
			}
		}

		// Ensure each preset produces a distinct image.
		key := string(res.Image.Pix)
		if prev, dup := seenHashes[key]; dup {
			t.Fatalf("preset %s identical to %s", name, prev)
		}
		seenHashes[key] = preset
	}
}

func TestGenerateHatchSeamlessAndMonotonicLevels(t *testing.T) {
	for _, name := range HatchPatterns() {
		pattern := HatchPattern(name)
		res, err := GenerateHatch(HatchOptions{
			Pattern: pattern,
			Size:    64,
			Scale:   4,
			Seed:    7,
		})
		if err != nil {
			t.Fatalf("GenerateHatch(%s): %v", name, err)
		}

		var means [4]float64
		for lvl := 0; lvl < 4; lvl++ {
			img := res.Levels[lvl]
			sum := 0.0
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					sum += float64(img.GrayAt(x, y).Y)
				}
			}
			means[lvl] = sum / (64 * 64)

			// Verify packed RGBA channel matches individual level exactly.
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					p := res.Packed.NRGBAAt(x, y)
					var ch uint8
					switch lvl {
					case 0:
						ch = p.R
					case 1:
						ch = p.G
					case 2:
						ch = p.B
					case 3:
						ch = p.A
					}
					if ch != img.GrayAt(x, y).Y {
						t.Fatalf("pattern %s level %d pixel (%d,%d): packed=%d != level=%d", name, lvl, x, y, ch, img.GrayAt(x, y).Y)
					}
				}
			}

			// Seamless wrap check: mean difference across wrapped boundary (x=0 vs x=N-1 and y=0 vs y=N-1)
			// should be comparable to interior 1-pixel neighbor gradient (no seam discontinuity).
			hSeamDiff, hIntDiff := 0.0, 0.0
			vSeamDiff, vIntDiff := 0.0, 0.0
			for i := 0; i < 64; i++ {
				hSeamDiff += math.Abs(float64(img.GrayAt(0, i).Y) - float64(img.GrayAt(63, i).Y))
				hIntDiff += math.Abs(float64(img.GrayAt(31, i).Y) - float64(img.GrayAt(32, i).Y))
				vSeamDiff += math.Abs(float64(img.GrayAt(i, 0).Y) - float64(img.GrayAt(i, 63).Y))
				vIntDiff += math.Abs(float64(img.GrayAt(i, 31).Y) - float64(img.GrayAt(i, 32).Y))
			}
			hSeamMean := hSeamDiff / 64.0
			hIntMean := hIntDiff / 64.0
			vSeamMean := vSeamDiff / 64.0
			vIntMean := vIntDiff / 64.0
			if hSeamMean > hIntMean*2.5+15 {
				t.Fatalf("pattern %s level %d horizontal seam discontinuity: seam=%.2f interior=%.2f", name, lvl, hSeamMean, hIntMean)
			}
			if vSeamMean > vIntMean*2.5+15 {
				t.Fatalf("pattern %s level %d vertical seam discontinuity: seam=%.2f interior=%.2f", name, lvl, vSeamMean, vIntMean)
			}
		}

		// Level 0 (lightest) -> Level 3 (darkest) must get progressively darker (more ink).
		for lvl := 0; lvl < 3; lvl++ {
			if means[lvl] <= means[lvl+1] {
				t.Fatalf("pattern %s TAM levels not progressively darker: means=%v", name, means)
			}
		}
	}
}

func TestGenerateRimLUTGrazingBrightest(t *testing.T) {
	res, err := GenerateRimLUT(RimLUTOptions{
		Width:     64,
		Height:    64,
		Power:     3.0,
		Threshold: 0.45,
		Softness:  0.10,
		RimColor:  "#66eeff",
	})
	if err != nil {
		t.Fatalf("GenerateRimLUT: %v", err)
	}

	// Grazing angle (x=0, N·V=0) on lit row (y=0, N·L=1) must be brightest; facing (x=W-1, N·V=1) must be 0.
	grazingLit := nrgbaLuma(res.Image.NRGBAAt(0, 0))
	facingLit := nrgbaLuma(res.Image.NRGBAAt(63, 0))
	grazingShadow := nrgbaLuma(res.Image.NRGBAAt(0, 63))

	if grazingLit < 150 {
		t.Fatalf("expected bright grazing rim at (0,0), got luma=%.1f", grazingLit)
	}
	if facingLit > 1.0 {
		t.Fatalf("expected dark camera-facing center at (63,0), got luma=%.1f", facingLit)
	}
	if grazingLit <= grazingShadow {
		t.Fatalf("expected lit grazing rim (%.1f) brighter than shadowed grazing rim (%.1f)", grazingLit, grazingShadow)
	}

	// Each row must be monotonically non-increasing from grazing (left) to facing (right).
	for y := 0; y < 64; y++ {
		prev := nrgbaLuma(res.Image.NRGBAAt(0, y))
		for x := 1; x < 64; x++ {
			cur := nrgbaLuma(res.Image.NRGBAAt(x, y))
			if cur > prev+1.5 {
				t.Fatalf("row %d x=%d rim brightness increased with N·V: prev=%.2f cur=%.2f", y, x, prev, cur)
			}
			if cur < prev {
				prev = cur
			}
		}
	}
}

func TestGenerateShaderPackAndDeterminism(t *testing.T) {
	opts := ShaderPackOptions{
		ToonRamp: ToonRampOptions{Width: 64, Height: 16, Bands: 3, Softness: 0.08},
		MatCap:   MatCapOptions{Preset: MatCapAnimeSkin, Size: 64},
		Hatch:    HatchOptions{Pattern: HatchCrosshatch, Size: 64, Scale: 4, Seed: 11},
		RimLUT:   RimLUTOptions{Width: 64, Height: 64, Power: 3.0, Threshold: 0.5, Softness: 0.08},
	}

	p1, err := GenerateShaderPack(opts)
	if err != nil {
		t.Fatalf("GenerateShaderPack run 1: %v", err)
	}
	p2, err := GenerateShaderPack(opts)
	if err != nil {
		t.Fatalf("GenerateShaderPack run 2: %v", err)
	}

	if !bytes.Equal(p1.ToonRamp.Image.Pix, p2.ToonRamp.Image.Pix) {
		t.Fatal("toon-ramp output is not deterministic")
	}
	if !bytes.Equal(p1.MatCap.Image.Pix, p2.MatCap.Image.Pix) {
		t.Fatal("matcap output is not deterministic")
	}
	if !bytes.Equal(p1.Hatch.Packed.Pix, p2.Hatch.Packed.Pix) {
		t.Fatal("hatch packed output is not deterministic")
	}
	if !bytes.Equal(p1.RimLUT.Image.Pix, p2.RimLUT.Image.Pix) {
		t.Fatal("rim-lut output is not deterministic")
	}
}

func TestStylizedShaderValidationErrors(t *testing.T) {
	if _, err := ParseShaderType("invalid"); err == nil {
		t.Fatal("expected error for unknown shader type")
	}
	if _, err := ParseMatCapPreset("invalid"); err == nil {
		t.Fatal("expected error for unknown matcap preset")
	}
	if _, err := ParseHatchPattern("invalid"); err == nil {
		t.Fatal("expected error for unknown hatch pattern")
	}
	if _, err := GenerateToonRamp(ToonRampOptions{Bands: 1}); err == nil {
		t.Fatal("expected error for bands < 2")
	}
	if _, err := GenerateToonRamp(ToonRampOptions{Softness: 1.5}); err == nil {
		t.Fatal("expected error for softness > 1")
	}
	if _, err := GenerateToonRamp(ToonRampOptions{ShadowColor: "not-a-hex"}); err == nil {
		t.Fatal("expected error for invalid shadow color")
	}
	if _, err := GenerateRimLUT(RimLUTOptions{Power: -1}); err == nil {
		t.Fatal("expected error for negative rim power")
	}
	if _, err := GenerateRimLUT(RimLUTOptions{Threshold: 1.2}); err == nil {
		t.Fatal("expected error for threshold > 1")
	}
}
