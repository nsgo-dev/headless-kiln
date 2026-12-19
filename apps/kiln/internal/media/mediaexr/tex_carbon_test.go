package mediaexr

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexCarbonStylesAndModes(t *testing.T) {
	styles := []TexCarbonStyle{
		TexCarbonTwill,
		TexCarbonPlain,
		TexCarbonKevlar,
		TexCarbonForged,
		TexCarbonHexmesh,
	}
	modes := []TexCarbonMode{
		TexCarbonAlbedo,
		TexCarbonHeight,
		TexCarbonRoughness,
		TexCarbonAnisotropy,
	}

	for _, style := range styles {
		t.Run(string(style), func(t *testing.T) {
			maps, report, err := GenerateTexCarbonSet(TexCarbonOptions{
				Width:     96,
				Height:    96,
				Style:     style,
				Mode:      TexCarbonAlbedo,
				Scale:     8,
				Clearcoat: 0.8,
				Seed:      42,
			})
			if err != nil {
				t.Fatalf("GenerateTexCarbonSet(%s) failed: %v", style, err)
			}
			if report.Width != 96 || report.Height != 96 {
				t.Fatalf("unexpected dims: %dx%d", report.Width, report.Height)
			}
			if report.Style != string(style) {
				t.Fatalf("expected style %q, got %q", style, report.Style)
			}
			if report.ContrastStdDev <= 0.01 {
				t.Fatalf("%s: expected visible albedo contrast, got %.6f", style, report.ContrastStdDev)
			}
			if report.MeanRoughness <= 0.05 || report.MeanRoughness >= 0.50 {
				t.Fatalf("%s: unexpected mean roughness %.4f for clearcoat=0.8", style, report.MeanRoughness)
			}

			for _, m := range modes {
				img, rep, err := GenerateTexCarbon(TexCarbonOptions{
					Width:     96,
					Height:    96,
					Style:     style,
					Mode:      m,
					Scale:     8,
					Clearcoat: 0.8,
					Seed:      42,
				})
				if err != nil {
					t.Fatalf("GenerateTexCarbon(%s, %s) failed: %v", style, m, err)
				}
				if rep.Mode != string(m) {
					t.Fatalf("expected mode %q, got %q", m, rep.Mode)
				}
				if !bytes.Equal(img.Pix, maps.MapForMode(m).Pix) {
					t.Fatalf("%s/%s: single-mode output differs from GenerateTexCarbonSet", style, m)
				}
				if m != TexCarbonAlbedo {
					minV, maxV := uint8(255), uint8(0)
					for i := 0; i < len(img.Pix); i += 4 {
						r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
						if r != g || g != b || a != 255 {
							t.Fatalf("%s/%s: non-grayscale or translucent pixel (%d,%d,%d,%d)", style, m, r, g, b, a)
						}
						if r < minV {
							minV = r
						}
						if r > maxV {
							maxV = r
						}
					}
					if maxV-minV < 25 {
						t.Fatalf("%s/%s: grayscale dynamic range too narrow [%d..%d]", style, m, minV, maxV)
					}
				}
			}
		})
	}
}

func TestTexCarbonKevlarGoldAccent(t *testing.T) {
	kevlar, _, err := GenerateTexCarbon(TexCarbonOptions{
		Width:     64,
		Height:    64,
		Style:     TexCarbonKevlar,
		Mode:      TexCarbonAlbedo,
		Scale:     8,
		Clearcoat: 0.8,
		Seed:      1,
	})
	if err != nil {
		t.Fatalf("kevlar generate: %v", err)
	}
	var warmGoldPx int
	for i := 0; i < len(kevlar.Pix); i += 4 {
		r, g, b := int(kevlar.Pix[i]), int(kevlar.Pix[i+1]), int(kevlar.Pix[i+2])
		if r > b+40 && g > b+20 {
			warmGoldPx++
		}
	}
	if warmGoldPx < 400 {
		t.Fatalf("expected golden-yellow aramid Kevlar weft pixels, got only %d", warmGoldPx)
	}
}

func TestTexCarbonSeamlessWrap(t *testing.T) {
	for _, style := range []TexCarbonStyle{
		TexCarbonTwill,
		TexCarbonPlain,
		TexCarbonKevlar,
		TexCarbonForged,
		TexCarbonHexmesh,
	} {
		t.Run(string(style), func(t *testing.T) {
			const size = 128
			maps, _, err := GenerateTexCarbonSet(TexCarbonOptions{
				Width:     size,
				Height:    size,
				Style:     style,
				Mode:      TexCarbonHeight,
				Scale:     7, // odd scale tests seamless snapping/wrapping
				Clearcoat: 0.75,
				Seed:      7,
			})
			if err != nil {
				t.Fatalf("GenerateTexCarbonSet(%s): %v", style, err)
			}

			img := maps.Height
			var seamXSum, seamYSum, interiorXSum, interiorYSum float64
			for y := 0; y < size; y++ {
				left := float64(img.Pix[img.PixOffset(0, y)])
				right := float64(img.Pix[img.PixOffset(size-1, y)])
				seamXSum += math.Abs(left - right)

				midA := float64(img.Pix[img.PixOffset(size/2-1, y)])
				midB := float64(img.Pix[img.PixOffset(size/2, y)])
				interiorXSum += math.Abs(midA - midB)
			}
			for x := 0; x < size; x++ {
				top := float64(img.Pix[img.PixOffset(x, 0)])
				bot := float64(img.Pix[img.PixOffset(x, size-1)])
				seamYSum += math.Abs(top - bot)

				midA := float64(img.Pix[img.PixOffset(x, size/2-1)])
				midB := float64(img.Pix[img.PixOffset(x, size/2)])
				interiorYSum += math.Abs(midA - midB)
			}

			meanSeamX := seamXSum / size
			meanSeamY := seamYSum / size
			meanIntX := interiorXSum / size
			meanIntY := interiorYSum / size

			if meanSeamX > math.Max(18.0, meanIntX*2.5+8.0) {
				t.Errorf("%s: horizontal seam discontinuity too large (seam=%.2f, interior=%.2f)", style, meanSeamX, meanIntX)
			}
			if meanSeamY > math.Max(18.0, meanIntY*2.5+8.0) {
				t.Errorf("%s: vertical seam discontinuity too large (seam=%.2f, interior=%.2f)", style, meanSeamY, meanIntY)
			}
		})
	}
}

func TestTexCarbonClearcoatRoughnessResponse(t *testing.T) {
	rawMaps, rawRep, err := GenerateTexCarbonSet(TexCarbonOptions{
		Width:     64,
		Height:    64,
		Style:     TexCarbonTwill,
		Mode:      TexCarbonRoughness,
		Scale:     8,
		Clearcoat: 0.0,
		Seed:      11,
	})
	if err != nil {
		t.Fatalf("raw generate: %v", err)
	}
	glossyMaps, glossyRep, err := GenerateTexCarbonSet(TexCarbonOptions{
		Width:     64,
		Height:    64,
		Style:     TexCarbonTwill,
		Mode:      TexCarbonRoughness,
		Scale:     8,
		Clearcoat: 1.0,
		Seed:      11,
	})
	if err != nil {
		t.Fatalf("glossy generate: %v", err)
	}

	if bytes.Equal(rawMaps.Roughness.Pix, glossyMaps.Roughness.Pix) {
		t.Fatal("expected clearcoat=1.0 to change roughness compared to clearcoat=0.0")
	}
	if glossyRep.MeanRoughness >= rawRep.MeanRoughness-0.15 {
		t.Fatalf("expected clearcoat=1.0 to substantially lower roughness (glossy=%.4f, raw=%.4f)", glossyRep.MeanRoughness, rawRep.MeanRoughness)
	}
	if glossyRep.MeanRoughness < 0.08 || glossyRep.MeanRoughness > 0.22 {
		t.Fatalf("expected clearcoat=1.0 roughness near ~0.12-0.18, got %.4f", glossyRep.MeanRoughness)
	}
	if rawRep.MeanRoughness < 0.30 || rawRep.MeanRoughness > 0.50 {
		t.Fatalf("expected clearcoat=0.0 raw fiber roughness near ~0.35-0.45, got %.4f", rawRep.MeanRoughness)
	}
}

func TestTexCarbonDeterminism(t *testing.T) {
	opts := TexCarbonOptions{
		Width:     64,
		Height:    64,
		Style:     TexCarbonForged,
		Mode:      TexCarbonAlbedo,
		Scale:     8,
		Clearcoat: 0.85,
		Seed:      99,
	}
	a, repA, err := GenerateTexCarbon(opts)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	b, repB, err := GenerateTexCarbon(opts)
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("expected byte-identical deterministic output for identical seed")
	}
	if repA != repB {
		t.Fatalf("expected identical reports, got %+v vs %+v", repA, repB)
	}

	opts.Seed = 100
	c, _, err := GenerateTexCarbon(opts)
	if err != nil {
		t.Fatalf("different seed generate: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatal("expected different seed to produce different output")
	}
}

func TestTexCarbonMultiMapFiles(t *testing.T) {
	dir := t.TempDir()
	paths := TexCarbonOutputPaths{
		Primary:    filepath.Join(dir, "albedo.png"),
		Height:     filepath.Join(dir, "height.png"),
		Roughness:  filepath.Join(dir, "roughness.png"),
		Anisotropy: filepath.Join(dir, "anisotropy.png"),
	}
	report, err := GenerateTexCarbonFiles(paths, TexCarbonOptions{
		Width:     48,
		Height:    48,
		Style:     TexCarbonHexmesh,
		Mode:      TexCarbonAlbedo,
		Scale:     6,
		Clearcoat: 0.75,
		Seed:      5,
	})
	if err != nil {
		t.Fatalf("GenerateTexCarbonFiles: %v", err)
	}
	if report.Output != paths.Primary || report.OutHeight != paths.Height ||
		report.OutRoughness != paths.Roughness || report.OutAnisotropy != paths.Anisotropy {
		t.Fatalf("unexpected report paths: %+v", report)
	}

	for name, p := range map[string]string{
		"primary":    paths.Primary,
		"height":     paths.Height,
		"roughness":  paths.Roughness,
		"anisotropy": paths.Anisotropy,
	} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s (%s): %v", name, p, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s PNG: %v", name, err)
		}
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s: expected 48x48, got %dx%d", name, img.Bounds().Dx(), img.Bounds().Dy())
		}
	}
}

func TestTexCarbonValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts TexCarbonOptions
	}{
		{"width-small", TexCarbonOptions{Width: 4, Height: 64}},
		{"height-large", TexCarbonOptions{Width: 64, Height: 9999}},
		{"bad-style", TexCarbonOptions{Width: 64, Height: 64, Style: "fiberglass"}},
		{"bad-mode", TexCarbonOptions{Width: 64, Height: 64, Mode: "normal"}},
		{"scale-negative", TexCarbonOptions{Width: 64, Height: 64, Scale: -2}},
		{"scale-large", TexCarbonOptions{Width: 64, Height: 64, Scale: 999}},
		{"clearcoat-negative", TexCarbonOptions{Width: 64, Height: 64, Clearcoat: -0.1}},
		{"clearcoat-high", TexCarbonOptions{Width: 64, Height: 64, Clearcoat: 1.5}},
		{"bad-color1", TexCarbonOptions{Width: 64, Height: 64, Color1: "nothex"}},
		{"bad-color2", TexCarbonOptions{Width: 64, Height: 64, Color2: "#ZZZZZZ"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := GenerateTexCarbon(tc.opts); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
	if _, err := GenerateTexCarbonFile("", TexCarbonOptions{Width: 32, Height: 32}); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
