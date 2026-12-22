package mediatrimsheet

import (
	"bytes"
	"image"
	"math"
	"testing"
)

func TestTrimSheetWeatheredStyles(t *testing.T) {
	const sz = 128
	for _, name := range WeatheredTrimStyles() {
		style := TrimStyle(name)
		t.Run(name, func(t *testing.T) {
			if !style.Weathered() {
				t.Fatalf("%s is not weathered", style)
			}
			res, err := GenerateTrimSheet(TrimSheetOptions{Style: style, Size: sz, Wear: 0.3, WearSet: true, Seed: 42})
			if err != nil {
				t.Fatalf("GenerateTrimSheet(%s): %v", style, err)
			}
			if res.Style != style || res.Size != sz || res.Wear != 0.3 || res.BitDepth != DefaultTrimPackBitDepth {
				t.Fatalf("unexpected metadata: %s %d wear %v bit depth %d", res.Style, res.Size, res.Wear, res.BitDepth)
			}
			maps := map[string]image.Image{"albedo": res.Albedo, "normal": res.Normal, "orm": res.ORM, "roughness": res.Roughness, "metallic": res.Metallic, "ao": res.AO, "height": res.Height}
			glows := style == TrimStyleSciFiPanel || style == TrimStyleCyberTrim
			if (res.Emissive != nil) != glows {
				t.Fatalf("%s emissive map present %v, want %v", style, res.Emissive != nil, glows)
			}
			if glows {
				maps["emissive"] = res.Emissive
			}
			for label, img := range maps {
				if b := img.Bounds(); b.Dx() != sz || b.Dy() != sz {
					t.Fatalf("%s bounds %v, want %dx%d", label, b, sz, sz)
				}
			}
			if _, ok := res.Height.(*image.Gray16); !ok {
				t.Fatalf("height is %T, want the default 16-bit *image.Gray16", res.Height)
			}
			checkTrimORM(t, res)
			checkTrimStrips(t, res, 5)
		})
	}
}

// checkTrimORM holds the separate roughness, metallic and AO maps to the ORM's green, blue and red channels.
func checkTrimORM(t *testing.T, res *TrimSheetResult) {
	t.Helper()
	for y := 0; y < res.Size; y += 7 {
		for x := 0; x < res.Size; x += 7 {
			o := res.ORM.NRGBAAt(x, y)
			if o.R != res.AO.NRGBAAt(x, y).R || o.G != res.Roughness.NRGBAAt(x, y).R || o.B != res.Metallic.NRGBAAt(x, y).R {
				t.Fatalf("%s ORM mismatch at (%d,%d): orm=%+v ao=%d rough=%d metal=%d", res.Style, x, y, o, res.AO.NRGBAAt(x, y).R, res.Roughness.NRGBAAt(x, y).R, res.Metallic.NRGBAAt(x, y).R)
			}
		}
	}
}

// checkTrimStrips holds the strips to contiguous full-width bands covering every row, each with a kiln trim matcher, and one of them the default.
func checkTrimStrips(t *testing.T, res *TrimSheetResult, atLeast int) {
	t.Helper()
	if len(res.Strips) < atLeast {
		t.Fatalf("%s has %d strips, want at least %d", res.Style, len(res.Strips), atLeast)
	}
	defaults, rows := 0, 0
	for i, s := range res.Strips {
		if s.Name == "" || s.Match == "" || s.U0 != 0 || s.U1 != 1 || !s.TileU || s.V1 <= s.V0 {
			t.Fatalf("%s strip %d invalid: %+v", res.Style, i, s)
		}
		if i > 0 && math.Abs(s.V0-res.Strips[i-1].V1) > 1e-12 {
			t.Fatalf("%s strips %d and %d are not contiguous", res.Style, i-1, i)
		}
		if s.Match == "default" {
			defaults++
		}
		rows += s.PixelY[1] - s.PixelY[0]
	}
	if res.Strips[0].V0 != 0 || math.Abs(res.Strips[len(res.Strips)-1].V1-1) > 1e-12 || rows != res.Size {
		t.Fatalf("%s strips cover [%v, %v] over %d rows, want [0, 1] over %d", res.Style, res.Strips[0].V0, res.Strips[len(res.Strips)-1].V1, rows, res.Size)
	}
	if defaults != 1 {
		t.Fatalf("%s has %d default strips, want 1", res.Style, defaults)
	}
}

func TestTrimSheetPlainStylesSplitORM(t *testing.T) {
	for _, name := range TrimStyles() {
		res, err := GenerateTrimSheet(TrimSheetOptions{Style: TrimStyle(name), Size: 64, Seed: 3})
		if err != nil {
			t.Fatalf("GenerateTrimSheet(%s): %v", name, err)
		}
		if res.Emissive != nil || res.Wear != 0 {
			t.Fatalf("%s: plain styles have no emissive map or wear: %+v", name, res.Wear)
		}
		checkTrimORM(t, res)
		checkTrimStrips(t, res, 6)
	}
}

func TestTrimSheetWeatheredSeamless(t *testing.T) {
	const sz = 128
	for _, name := range WeatheredTrimStyles() {
		t.Run(name, func(t *testing.T) {
			res, err := GenerateTrimSheet(TrimSheetOptions{Style: TrimStyle(name), Size: sz, Seed: 7, BitDepth: 8})
			if err != nil {
				t.Fatalf("GenerateTrimSheet: %v", err)
			}
			height := res.Height.(*image.Gray)
			var seamHeightDiff, adjHeightDiff, seamAlbedoDiff, adjAlbedoDiff float64
			for y := range sz {
				h0, h1, hLast := float64(height.GrayAt(0, y).Y), float64(height.GrayAt(1, y).Y), float64(height.GrayAt(sz-1, y).Y)
				seamHeightDiff += math.Abs(h0 - hLast)
				adjHeightDiff += math.Abs(h0 - h1)
				a0, a1, aLast := res.Albedo.NRGBAAt(0, y), res.Albedo.NRGBAAt(1, y), res.Albedo.NRGBAAt(sz-1, y)
				seamAlbedoDiff += (math.Abs(float64(a0.R)-float64(aLast.R)) + math.Abs(float64(a0.G)-float64(aLast.G)) + math.Abs(float64(a0.B)-float64(aLast.B))) / 3
				adjAlbedoDiff += (math.Abs(float64(a0.R)-float64(a1.R)) + math.Abs(float64(a0.G)-float64(a1.G)) + math.Abs(float64(a0.B)-float64(a1.B))) / 3
			}
			// The delta across the wrap from x=sz-1 to x=0 must stay close to the delta between adjacent interior pixels.
			if seamHeightDiff/sz > math.Max(12, adjHeightDiff/sz*2.5+2) {
				t.Fatalf("height seam discontinuity: seam=%.2f adj=%.2f", seamHeightDiff/sz, adjHeightDiff/sz)
			}
			if seamAlbedoDiff/sz > math.Max(12, adjAlbedoDiff/sz*2.5+2) {
				t.Fatalf("albedo seam discontinuity: seam=%.2f adj=%.2f", seamAlbedoDiff/sz, adjAlbedoDiff/sz)
			}
		})
	}
}

// TestTrimSheetDirectXNormalFlip flips only the normal map's green channel, for a weathered and a plain style alike.
func TestTrimSheetDirectXNormalFlip(t *testing.T) {
	const sz = 128
	for _, style := range []TrimStyle{TrimStyleSciFiPanel, TrimStyleIndustrial} {
		gl, err := GenerateTrimSheet(TrimSheetOptions{Style: style, Size: sz, Seed: 1})
		if err != nil {
			t.Fatalf("%s OpenGL: %v", style, err)
		}
		dx, err := GenerateTrimSheet(TrimSheetOptions{Style: style, Size: sz, Seed: 1, DirectX: true})
		if err != nil {
			t.Fatalf("%s DirectX: %v", style, err)
		}
		if !dx.DirectX || gl.DirectX {
			t.Fatalf("%s results do not record -directx", style)
		}
		flipped := 0
		for y := range sz {
			for x := range sz {
				pGL, pDX := gl.Normal.NRGBAAt(x, y), dx.Normal.NRGBAAt(x, y)
				if pGL.R != pDX.R || pGL.B != pDX.B {
					t.Fatalf("%s normal R/B changed at (%d,%d): gl=%+v dx=%+v", style, x, y, pGL, pDX)
				}
				if sum := int(pGL.G) + int(pDX.G); sum < 254 || sum > 256 {
					t.Fatalf("%s normal G not inverted at (%d,%d): gl.G=%d dx.G=%d", style, x, y, pGL.G, pDX.G)
				}
				if math.Abs(float64(pGL.G)-float64(pDX.G)) > 20 {
					flipped++
				}
			}
		}
		if flipped == 0 {
			t.Fatalf("%s: expected sloped normals for -directx to flip", style)
		}
		if !bytes.Equal(gl.Albedo.Pix, dx.Albedo.Pix) {
			t.Fatalf("%s: -directx changed the albedo", style)
		}
	}
}

func TestTrimSheetWeatheredDeterminismAndWear(t *testing.T) {
	opts := TrimSheetOptions{Style: TrimStyleIndustrialMetal, Size: 128, Wear: 0.4, WearSet: true, Seed: 1337}
	a, err := GenerateTrimSheet(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	b, err := GenerateTrimSheet(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	for label, pair := range map[string][2]*image.NRGBA{"albedo": {a.Albedo, b.Albedo}, "normal": {a.Normal, b.Normal}, "orm": {a.ORM, b.ORM}} {
		if !bytes.Equal(pair[0].Pix, pair[1].Pix) {
			t.Fatalf("%s differed across identical seeded runs", label)
		}
	}
	opts.Seed = 9999
	c, err := GenerateTrimSheet(opts)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(a.Albedo.Pix, c.Albedo.Pix) {
		t.Fatal("a different seed gave the same albedo")
	}
	opts.Seed, opts.Wear = 1337, 0
	d, err := GenerateTrimSheet(opts)
	if err != nil {
		t.Fatalf("run D: %v", err)
	}
	if d.Wear != 0 || bytes.Equal(a.Albedo.Pix, d.Albedo.Pix) {
		t.Fatalf("an explicit wear of 0 should turn the wear off: wear %v", d.Wear)
	}
	unset, err := GenerateTrimSheet(TrimSheetOptions{Style: TrimStyleIndustrialMetal, Size: 64})
	if err != nil || unset.Wear != DefaultTrimWear {
		t.Fatalf("an unset wear should default to %v: %v, %v", DefaultTrimWear, unset, err)
	}
}

func TestTrimSheetWeatheredValidation(t *testing.T) {
	cases := []struct {
		name string
		opts TrimSheetOptions
	}{
		{"wear on a plain style", TrimSheetOptions{Style: TrimStyleWood, Size: 64, WearSet: true, Wear: 0.5}},
		{"wear above 1", TrimSheetOptions{Style: TrimStyleOrnateWood, Size: 64, WearSet: true, Wear: 1.5}},
		{"weathered size above its bound", TrimSheetOptions{Style: TrimStyleCyberTrim, Size: MaxWeatheredTrimSize + 1}},
		{"weathered size below the minimum", TrimSheetOptions{Style: TrimStyleCyberTrim, Size: 16}},
	}
	for _, tc := range cases {
		if _, err := GenerateTrimSheet(tc.opts); err == nil {
			t.Fatalf("%s: expected an error", tc.name)
		}
	}
	if _, err := ParseTrimStyle("Cyber-Trim"); err != nil {
		t.Fatalf("ParseTrimStyle should take a weathered style in any case: %v", err)
	}
}
