package mediaexr

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexCeramicAllStylesAndSeamless(t *testing.T) {
	styles := ListTexCeramicStyles()
	if len(styles) != 5 {
		t.Fatalf("expected 5 styles, got %d: %v", len(styles), styles)
	}

	seenHashes := make(map[string]string)
	for _, sName := range styles {
		style, err := ParseTexCeramicStyle(sName)
		if err != nil {
			t.Fatalf("ParseTexCeramicStyle(%q): %v", sName, err)
		}

		opts := DefaultTexCeramicOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Style = style
		opts.Mode = TexCeramicAlbedo
		opts.Seed = 42

		img, report, err := GenerateTexCeramic(opts)
		if err != nil {
			t.Fatalf("GenerateTexCeramic(%s): %v", style, err)
		}
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Fatalf("%s: unexpected bounds %v", style, img.Bounds())
		}
		if report.Style != string(style) || report.Mode != string(TexCeramicAlbedo) {
			t.Fatalf("%s: unexpected report style/mode: %+v", style, report)
		}
		if report.GroutFraction <= 0.01 || report.GroutFraction >= 0.75 {
			t.Fatalf("%s: unexpected groutFraction %.4f", style, report.GroutFraction)
		}
		if report.HorizSeamMAE > 0.12 || report.VertSeamMAE > 0.12 {
			t.Fatalf("%s: seam MAE too high (horiz=%.4f, vert=%.4f)", style, report.HorizSeamMAE, report.VertSeamMAE)
		}

		// Verify strict mathematical 2D periodicity across unit torus wrap boundaries.
		p, err := tcrmValidateParams(opts)
		if err != nil {
			t.Fatalf("%s: validate: %v", style, err)
		}
		for i := 0; i < 32; i++ {
			tVal := (float64(i) + 0.37) / 32.0
			sL := tcrmEvalSample(p, 0.001, tVal)
			sR := tcrmEvalSample(p, 1.001, tVal)
			if math.Abs(sL.height-sR.height) > 1e-12 || math.Abs(sL.mask-sR.mask) > 1e-12 || math.Abs(sL.roughness-sR.roughness) > 1e-12 {
				t.Fatalf("%s: horizontal periodicity mismatch at v=%.4f: %+v vs %+v", style, tVal, sL, sR)
			}
			sT := tcrmEvalSample(p, tVal, 0.001)
			sB := tcrmEvalSample(p, tVal, 1.001)
			if math.Abs(sT.height-sB.height) > 1e-12 || math.Abs(sT.mask-sB.mask) > 1e-12 || math.Abs(sT.roughness-sB.roughness) > 1e-12 {
				t.Fatalf("%s: vertical periodicity mismatch at u=%.4f: %+v vs %+v", style, tVal, sT, sB)
			}
		}

		sig := string(img.Pix)
		if prev, dup := seenHashes[sig]; dup {
			t.Fatalf("style %s produced identical pixels to %s", style, prev)
		}
		seenHashes[sig] = string(style)
	}
}

func TestTexCeramicAllModesAndGlossyContrast(t *testing.T) {
	opts := DefaultTexCeramicOptions()
	opts.Width = 128
	opts.Height = 128
	opts.Style = TexCeramicSubway
	opts.Seed = 7

	maps, _, err := GenerateTexCeramicSet(opts)
	if err != nil {
		t.Fatalf("GenerateTexCeramicSet: %v", err)
	}

	for name, mode := range map[string]TexCeramicMode{
		"height":    TexCeramicHeight,
		"roughness": TexCeramicRoughness,
		"mask":      TexCeramicMask,
	} {
		o := opts
		o.Mode = mode
		out, rep, err := GenerateTexCeramic(o)
		if err != nil {
			t.Fatalf("mode %s: %v", name, err)
		}
		if rep.Mode != name {
			t.Fatalf("mode %s: report mode=%q", name, rep.Mode)
		}
		var minV, maxV uint8 = 255, 0
		for i := 0; i < len(out.Pix); i += 4 {
			r, g, b, a := out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3]
			if r != g || g != b || a != 255 {
				t.Fatalf("mode %s: expected opaque grayscale pixel, got (%d,%d,%d,%d)", name, r, g, b, a)
			}
			if r < minV {
				minV = r
			}
			if r > maxV {
				maxV = r
			}
		}
		if maxV-minV < 120 {
			t.Fatalf("mode %s: insufficient dynamic range [%d..%d]", name, minV, maxV)
		}
	}

	// Verify glazed tile faces are raised and mirror-glossy (~0.12) while grout is recessed and matte (~0.85).
	var tileH, groutH, tileR, groutR float64
	var tileN, groutN float64
	for i := 0; i < len(maps.Mask.Pix); i += 4 {
		m := maps.Mask.Pix[i]
		h := float64(maps.Height.Pix[i]) / 255.0
		r := float64(maps.Roughness.Pix[i]) / 255.0
		if m >= 245 {
			tileH += h
			tileR += r
			tileN++
		} else if m <= 10 {
			groutH += h
			groutR += r
			groutN++
		}
	}
	if tileN == 0 || groutN == 0 {
		t.Fatalf("expected both tile (%.0f) and grout (%.0f) pixels", tileN, groutN)
	}
	meanTileH := tileH / tileN
	meanGroutH := groutH / groutN
	meanTileR := tileR / tileN
	meanGroutR := groutR / groutN

	if meanTileH <= meanGroutH+0.45 {
		t.Fatalf("expected glazed tiles higher than grout: tile=%.3f grout=%.3f", meanTileH, meanGroutH)
	}
	if meanTileR > 0.25 || meanGroutR < 0.75 || meanGroutR-meanTileR < 0.55 {
		t.Fatalf("expected glossy glaze (~0.12) vs matte grout (~0.85): tileR=%.3f groutR=%.3f", meanTileR, meanGroutR)
	}
}

func TestTexCeramicWearToggle(t *testing.T) {
	clean := DefaultTexCeramicOptions()
	clean.Width = 64
	clean.Height = 64
	clean.Style = TexCeramicZellige
	clean.Wear = 0.0
	clean.Seed = 11

	worn := clean
	worn.Wear = 0.85

	mapsClean, _, err := GenerateTexCeramicSet(clean)
	if err != nil {
		t.Fatalf("clean set: %v", err)
	}
	mapsWorn, _, err := GenerateTexCeramicSet(worn)
	if err != nil {
		t.Fatalf("worn set: %v", err)
	}

	if bytes.Equal(mapsClean.Albedo.Pix, mapsWorn.Albedo.Pix) {
		t.Fatalf("expected -wear to affect albedo")
	}
	if bytes.Equal(mapsClean.Roughness.Pix, mapsWorn.Roughness.Pix) {
		t.Fatalf("expected -wear to affect roughness")
	}
	if bytes.Equal(mapsClean.Height.Pix, mapsWorn.Height.Pix) {
		t.Fatalf("expected -wear to affect height")
	}
}

func TestTexCeramicDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexCeramicOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexCeramicAzulejo
	opts.Seed = 123

	img1, _, err := GenerateTexCeramic(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, _, err := GenerateTexCeramic(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("expected deterministic output for identical seed")
	}

	opts.Seed = 999
	img3, _, err := GenerateTexCeramic(opts)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different output for different seed")
	}
}

func TestTexCeramicMultiMapFiles(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "ceramic_albedo.png")
	outHeight := filepath.Join(dir, "ceramic_height.png")
	outRough := filepath.Join(dir, "ceramic_roughness.png")
	outMask := filepath.Join(dir, "ceramic_mask.png")

	opts := DefaultTexCeramicOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexCeramicScallop
	opts.OutHeight = outHeight
	opts.OutRoughness = outRough
	opts.OutMask = outMask

	rep, err := GenerateTexCeramicFiles(outAlbedo, opts)
	if err != nil {
		t.Fatalf("GenerateTexCeramicFiles: %v", err)
	}
	if rep.Output != outAlbedo || rep.OutHeight != outHeight || rep.OutRoughness != outRough || rep.OutMask != outMask {
		t.Fatalf("unexpected report paths: %+v", rep)
	}
	for _, p := range []string{outAlbedo, outHeight, outRough, outMask} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s: unexpected bounds %v", p, img.Bounds())
		}
	}
}

func TestTexCeramicValidation(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexCeramicOptions)
	}{
		{"zero width", func(o *TexCeramicOptions) { o.Width = 0 }},
		{"negative height", func(o *TexCeramicOptions) { o.Height = -4 }},
		{"bad style", func(o *TexCeramicOptions) { o.Style = "marble" }},
		{"bad mode", func(o *TexCeramicOptions) { o.Mode = "normal" }},
		{"negative rows", func(o *TexCeramicOptions) { o.Rows = -1 }},
		{"too many cols", func(o *TexCeramicOptions) { o.Cols = MaxTexCeramicCols + 1 }},
		{"grout too small", func(o *TexCeramicOptions) { o.Grout = 0.001 }},
		{"grout too large", func(o *TexCeramicOptions) { o.Grout = 0.5 }},
		{"wear too large", func(o *TexCeramicOptions) { o.Wear = 1.5 }},
		{"bad color1", func(o *TexCeramicOptions) { o.Color1 = "not-a-color" }},
		{"bad color2", func(o *TexCeramicOptions) { o.Color2 = "#12" }},
		{"bad grout-color", func(o *TexCeramicOptions) { o.GroutColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexCeramicOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mod(&opts)
			if _, _, err := GenerateTexCeramic(opts); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexCeramicFiles("", DefaultTexCeramicOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
