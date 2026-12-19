package mediatexnormal2height

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexMarbleTileAllPatternsAndSeamless(t *testing.T) {
	patterns := []TexMarbleTilePattern{
		TexMarbleTileChecker,
		TexMarbleTileGrid,
		TexMarbleTileOctagon,
		TexMarbleTileHex,
		TexMarbleTileBrick,
	}

	for _, pat := range patterns {
		t.Run(string(pat), func(t *testing.T) {
			opts := DefaultTexMarbleTileOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Pattern = pat
			opts.Cols = 4
			opts.Rows = 4
			opts.Grout = 0.03
			opts.Veins = 1.0
			opts.Seed = 42

			img, rep, err := GenerateTexMarbleTile(opts)
			if err != nil {
				t.Fatalf("GenerateTexMarbleTile(%s) failed: %v", pat, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("got bounds %v, want 128x128", img.Bounds())
			}
			if rep.Pattern != string(pat) {
				t.Fatalf("got pattern %q, want %q", rep.Pattern, pat)
			}
			if rep.GroutFraction <= 0.005 || rep.GroutFraction >= 0.45 {
				t.Fatalf("unexpected groutFraction %.4f for %s", rep.GroutFraction, pat)
			}
			// Verify strict seamless wrap continuity across both X and Y borders.
			hSeam, vSeam := tmbtSeamMAE(img)
			if hSeam > 0.06 || vSeam > 0.06 {
				t.Fatalf("pattern %s seam discontinuity too high: hSeam=%.4f vSeam=%.4f", pat, hSeam, vSeam)
			}
			if rep.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("pattern %s reported SeamlessEdgeDiff=%.4f > 0.06", pat, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexMarbleTileAllModes(t *testing.T) {
	modes := []TexMarbleTileMode{
		TexMarbleTileModeAlbedo,
		TexMarbleTileModeHeight,
		TexMarbleTileModeRoughness,
		TexMarbleTileModeMask,
	}

	var heightImg, roughImg, maskImg *image.NRGBA

	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexMarbleTileOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Pattern = TexMarbleTileOctagon
			opts.Mode = mode
			opts.Grout = 0.04
			opts.Seed = 7

			img, rep, err := GenerateTexMarbleTile(opts)
			if err != nil {
				t.Fatalf("GenerateTexMarbleTile(mode=%s) failed: %v", mode, err)
			}
			if rep.Mode != string(mode) {
				t.Fatalf("report mode=%q, want %q", rep.Mode, mode)
			}
			if mode != TexMarbleTileModeAlbedo {
				// Verify strictly grayscale and opaque.
				for i := 0; i < len(img.Pix); i += 4 {
					r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
					if r != g || g != b || a != 255 {
						t.Fatalf("mode %s pixel not opaque grayscale: (%d,%d,%d,%d)", mode, r, g, b, a)
					}
				}
			}
			switch mode {
			case TexMarbleTileModeHeight:
				heightImg = img
			case TexMarbleTileModeRoughness:
				roughImg = img
			case TexMarbleTileModeMask:
				maskImg = img
			}
		})
	}

	// Verify physical PBR relationships using the mask:
	// - Mask has both tile (>=240) and grout (<=15) pixels.
	// - Tile faces are higher than recessed grout in heightmap.
	// - Tile faces are smoother (lower roughness) than rough matte grout.
	var tileH, groutH, tileR, groutR float64
	var tileN, groutN int
	for i := 0; i < len(maskImg.Pix); i += 4 {
		m := maskImg.Pix[i]
		h := float64(heightImg.Pix[i]) / 255.0
		r := float64(roughImg.Pix[i]) / 255.0
		if m >= 240 {
			tileH += h
			tileR += r
			tileN++
		} else if m <= 15 {
			groutH += h
			groutR += r
			groutN++
		}
	}
	if tileN == 0 || groutN == 0 {
		t.Fatalf("expected both tile (%d) and grout (%d) pixels in mask", tileN, groutN)
	}
	tileH /= float64(tileN)
	groutH /= float64(groutN)
	tileR /= float64(tileN)
	groutR /= float64(groutN)

	if tileH <= groutH+0.35 {
		t.Fatalf("expected tile height (%.3f) significantly above grout height (%.3f)", tileH, groutH)
	}
	if tileR >= groutR-0.45 {
		t.Fatalf("expected polished tile roughness (%.3f) significantly below grout roughness (%.3f)", tileR, groutR)
	}
}

func TestTexMarbleTileVeinsToggle(t *testing.T) {
	baseOpts := DefaultTexMarbleTileOptions()
	baseOpts.Width = 64
	baseOpts.Height = 64
	baseOpts.Pattern = TexMarbleTileGrid
	baseOpts.Seed = 11

	noVeins := baseOpts
	noVeins.Veins = 0
	noVeins.VeinsSet = true

	strongVeins := baseOpts
	strongVeins.Veins = 1.8
	strongVeins.VeinsSet = true

	img0, rep0, err := GenerateTexMarbleTile(noVeins)
	if err != nil {
		t.Fatalf("veins=0 failed: %v", err)
	}
	if rep0.Veins != 0 {
		t.Fatalf("expected report veins=0, got %v", rep0.Veins)
	}
	img1, _, err := GenerateTexMarbleTile(strongVeins)
	if err != nil {
		t.Fatalf("veins=1.8 failed: %v", err)
	}
	if bytes.Equal(img0.Pix, img1.Pix) {
		t.Fatalf("expected veins=0 and veins=1.8 to produce different textures")
	}
}

func TestTexMarbleTileDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexMarbleTileOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexMarbleTileChecker
	opts.Seed = 12345

	a, _, err := GenerateTexMarbleTile(opts)
	if err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	b, _, err := GenerateTexMarbleTile(opts)
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("same seed produced non-deterministic output")
	}

	opts.Seed = 67890
	c, _, err := GenerateTexMarbleTile(opts)
	if err != nil {
		t.Fatalf("different seed run failed: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatalf("different seeds produced identical output")
	}
}

func TestTexMarbleTileMultiMapFiles(t *testing.T) {
	dir := t.TempDir()
	out := TexMarbleTileOutputs{
		Primary:   filepath.Join(dir, "albedo.png"),
		Height:    filepath.Join(dir, "height.png"),
		Roughness: filepath.Join(dir, "roughness.png"),
		Mask:      filepath.Join(dir, "mask.png"),
	}
	opts := DefaultTexMarbleTileOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexMarbleTileHex
	opts.Mode = TexMarbleTileModeAlbedo
	opts.Seed = 99

	rep, err := GenerateTexMarbleTileFiles(out, opts)
	if err != nil {
		t.Fatalf("GenerateTexMarbleTileFiles failed: %v", err)
	}
	if rep.Output != out.Primary || rep.OutHeight != out.Height || rep.OutRoughness != out.Roughness || rep.OutMask != out.Mask {
		t.Fatalf("unexpected report output paths: %+v", rep)
	}

	for name, path := range map[string]string{
		"primary":   out.Primary,
		"height":    out.Height,
		"roughness": out.Roughness,
		"mask":      out.Mask,
	} {
		f, err := os.Open(path)
		if err != nil {
			t.Fatalf("open %s (%s): %v", name, path, err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("decode %s PNG: %v", name, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s PNG bounds = %v, want 64x64", name, img.Bounds())
		}
	}

	// Verify companion height map matches direct height-mode generation byte-for-byte.
	maps, _, err := GenerateTexMarbleTileSet(opts, true, true, true)
	if err != nil {
		t.Fatalf("GenerateTexMarbleTileSet failed: %v", err)
	}
	hOpts := opts
	hOpts.Mode = TexMarbleTileModeHeight
	directH, _, err := GenerateTexMarbleTile(hOpts)
	if err != nil {
		t.Fatalf("direct height failed: %v", err)
	}
	if !bytes.Equal(maps.Height.Pix, directH.Pix) {
		t.Fatalf("companion height map differs from direct height mode")
	}
}

func TestTexMarbleTileValidation(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexMarbleTileOptions)
	}{
		{"negative-width", func(o *TexMarbleTileOptions) { o.Width = -1 }},
		{"huge-width", func(o *TexMarbleTileOptions) { o.Width = MaxTexMarbleTileDim + 1 }},
		{"negative-height", func(o *TexMarbleTileOptions) { o.Height = -4 }},
		{"bad-pattern", func(o *TexMarbleTileOptions) { o.Pattern = "zigzag" }},
		{"bad-mode", func(o *TexMarbleTileOptions) { o.Mode = "normal" }},
		{"negative-cols", func(o *TexMarbleTileOptions) { o.Cols = -1 }},
		{"huge-rows", func(o *TexMarbleTileOptions) { o.Rows = MaxTexMarbleTileGrid + 1 }},
		{"grout-too-small", func(o *TexMarbleTileOptions) { o.Grout = 0.001 }},
		{"grout-too-large", func(o *TexMarbleTileOptions) { o.Grout = 0.5 }},
		{"grout-nan", func(o *TexMarbleTileOptions) { o.Grout = math.NaN() }},
		{"veins-negative", func(o *TexMarbleTileOptions) { o.Veins = -0.1; o.VeinsSet = true }},
		{"veins-too-large", func(o *TexMarbleTileOptions) { o.Veins = 2.5; o.VeinsSet = true }},
		{"veins-inf", func(o *TexMarbleTileOptions) { o.Veins = math.Inf(1); o.VeinsSet = true }},
		{"bad-color1", func(o *TexMarbleTileOptions) { o.Color1 = "#XYZ123" }},
		{"bad-color2", func(o *TexMarbleTileOptions) { o.Color2 = "123" }},
		{"bad-vein-color", func(o *TexMarbleTileOptions) { o.VeinColor = "#1234567" }},
		{"bad-grout-color", func(o *TexMarbleTileOptions) { o.GroutColor = "nothex" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexMarbleTileOptions()
			opts.Width = 32
			opts.Height = 32
			tc.edit(&opts)
			if _, _, err := GenerateTexMarbleTile(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexMarbleTileFiles(TexMarbleTileOutputs{}, DefaultTexMarbleTileOptions()); err == nil {
		t.Fatalf("expected error for empty primary output path")
	}
}
