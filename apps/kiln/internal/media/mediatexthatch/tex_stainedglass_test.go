package mediatexthatch

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexStainedGlassAllPatterns(t *testing.T) {
	patterns := ListTexStainedGlassPatterns()
	if len(patterns) != 5 {
		t.Fatalf("expected 5 patterns, got %d: %v", len(patterns), patterns)
	}
	for _, pat := range patterns {
		p, err := ParseTexStainedGlassPattern(pat)
		if err != nil {
			t.Fatalf("parse pattern %q: %v", pat, err)
		}
		opts := DefaultTexStainedGlassOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Pattern = p

		img, rep, err := GenerateTexStainedGlass(opts)
		if err != nil {
			t.Fatalf("pattern %q failed: %v", pat, err)
		}
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("pattern %q unexpected bounds: %v", pat, img.Bounds())
		}
		if rep.Pattern != pat || rep.Width != 96 || rep.Height != 96 {
			t.Fatalf("pattern %q unexpected report: %+v", pat, rep)
		}
		if rep.GlassFraction <= 0.15 || rep.GlassFraction >= 0.98 {
			t.Fatalf("pattern %q expected balanced glass fraction, got %.4f", pat, rep.GlassFraction)
		}
		if rep.MeanLuminance <= 0.05 || rep.ContrastStdDev <= 0.02 {
			t.Fatalf("pattern %q expected rich luminance/contrast, got luma=%.4f contrast=%.4f", pat, rep.MeanLuminance, rep.ContrastStdDev)
		}
	}
}

func TestTexStainedGlassAllModes(t *testing.T) {
	opts := DefaultTexStainedGlassOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Pattern = TexStainedGlassRose
	opts.Palette = TexStainedGlassCathedral

	set, _, err := GenerateTexStainedGlassSet(opts, true, true, true)
	if err != nil {
		t.Fatalf("generate set: %v", err)
	}

	// Verify standalone mode generation matches the multi-map set byte-for-byte.
	modeImgs := map[TexStainedGlassMode]*image.NRGBA{
		TexStainedGlassAlbedo:    set.Primary,
		TexStainedGlassEmissive:  set.Emissive,
		TexStainedGlassRoughness: set.Roughness,
		TexStainedGlassMask:      set.Mask,
	}
	for _, mStr := range ListTexStainedGlassModes() {
		m, err := ParseTexStainedGlassMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateTexStainedGlass(o2)
		if err != nil {
			t.Fatalf("mode %q failed: %v", mStr, err)
		}
		if rep.Mode != mStr {
			t.Fatalf("mode %q unexpected report mode %q", mStr, rep.Mode)
		}
		if !bytes.Equal(single.Pix, modeImgs[m].Pix) {
			t.Fatalf("mode %q standalone pixels differ from set pixels", mStr)
		}
	}

	// Verify roughness and mask are strictly grayscale, emissive is pure black where mask==0,
	// and glass panes are smoother (lower roughness) than lead/stone frames.
	var glassRoughSum, leadRoughSum float64
	var glassCount, leadCount int
	var glassEmitMax uint8

	for i := 0; i < len(set.Mask.Pix); i += 4 {
		mr, mg, mb := set.Mask.Pix[i], set.Mask.Pix[i+1], set.Mask.Pix[i+2]
		if mr != mg || mg != mb {
			t.Fatalf("mask pixel %d not grayscale: (%d,%d,%d)", i/4, mr, mg, mb)
		}
		rr, rg, rb := set.Roughness.Pix[i], set.Roughness.Pix[i+1], set.Roughness.Pix[i+2]
		if rr != rg || rg != rb {
			t.Fatalf("roughness pixel %d not grayscale: (%d,%d,%d)", i/4, rr, rg, rb)
		}
		er, eg, eb := set.Emissive.Pix[i], set.Emissive.Pix[i+1], set.Emissive.Pix[i+2]
		if mr == 0 {
			if er != 0 || eg != 0 || eb != 0 {
				t.Fatalf("expected black emissive on opaque lead/stone pixel %d, got (%d,%d,%d)", i/4, er, eg, eb)
			}
			leadRoughSum += float64(rr)
			leadCount++
		} else if mr == 255 {
			glassRoughSum += float64(rr)
			glassCount++
			if er > glassEmitMax {
				glassEmitMax = er
			}
			if eg > glassEmitMax {
				glassEmitMax = eg
			}
			if eb > glassEmitMax {
				glassEmitMax = eb
			}
		}
	}
	if glassCount == 0 || leadCount == 0 {
		t.Fatalf("expected both glass (%d) and lead (%d) pixels", glassCount, leadCount)
	}
	if glassEmitMax < 120 {
		t.Fatalf("expected bright backlit glass emissive, max channel was %d", glassEmitMax)
	}
	meanGlassRough := glassRoughSum / float64(glassCount)
	meanLeadRough := leadRoughSum / float64(leadCount)
	if meanGlassRough >= meanLeadRough-60 {
		t.Fatalf("expected glossy glass roughness (%.1f) much lower than matte lead/stone (%.1f)", meanGlassRough, meanLeadRough)
	}
}

func TestTexStainedGlassAllPalettes(t *testing.T) {
	palettes := ListTexStainedGlassPalettes()
	if len(palettes) != 5 {
		t.Fatalf("expected 5 palettes, got %d: %v", len(palettes), palettes)
	}
	seen := make([][]byte, 0, len(palettes))
	for _, palStr := range palettes {
		pal, err := ParseTexStainedGlassPalette(palStr)
		if err != nil {
			t.Fatalf("parse palette %q: %v", palStr, err)
		}
		opts := DefaultTexStainedGlassOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Pattern = TexStainedGlassArcane
		opts.Palette = pal
		img, rep, err := GenerateTexStainedGlass(opts)
		if err != nil {
			t.Fatalf("palette %q failed: %v", palStr, err)
		}
		if rep.Palette != palStr {
			t.Fatalf("unexpected palette %q in report", rep.Palette)
		}
		for i, prev := range seen {
			if bytes.Equal(prev, img.Pix) {
				t.Fatalf("palette %q produced identical image to palette #%d", palStr, i)
			}
		}
		seen = append(seen, img.Pix)
	}
}

func TestTexStainedGlassSeamlessWrap(t *testing.T) {
	for _, pat := range []TexStainedGlassPattern{TexStainedGlassDiamond, TexStainedGlassMosaic} {
		opts := DefaultTexStainedGlassOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Pattern = pat
		opts.Scale = 6
		opts.Seed = 42

		img, _, err := GenerateTexStainedGlass(opts)
		if err != nil {
			t.Fatalf("pattern %q failed: %v", pat, err)
		}

		// Compare opposite boundary seams against interior step deltas to confirm periodicity.
		var seamXDiff, interiorXDiff float64
		for y := 0; y < opts.Height; y++ {
			seamXDiff += tsglPixelDelta(img, 0, y, opts.Width-1, y)
			interiorXDiff += tsglPixelDelta(img, 32, y, 33, y)
		}
		seamXDiff /= float64(opts.Height)
		interiorXDiff /= float64(opts.Height)

		var seamYDiff, interiorYDiff float64
		for x := 0; x < opts.Width; x++ {
			seamYDiff += tsglPixelDelta(img, x, 0, x, opts.Height-1)
			interiorYDiff += tsglPixelDelta(img, x, 32, x, 33)
		}
		seamYDiff /= float64(opts.Width)
		interiorYDiff /= float64(opts.Width)

		// Seam difference should be comparable to an interior 1-pixel step (well below a hard discontinuity).
		if seamXDiff > math.Max(interiorXDiff*2.2, 22.0) {
			t.Fatalf("pattern %q X wrap discontinuity: seam=%.2f interior=%.2f", pat, seamXDiff, interiorXDiff)
		}
		if seamYDiff > math.Max(interiorYDiff*2.2, 22.0) {
			t.Fatalf("pattern %q Y wrap discontinuity: seam=%.2f interior=%.2f", pat, seamYDiff, interiorYDiff)
		}
	}
}

func TestTexStainedGlassDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexStainedGlassOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexStainedGlassMosaic
	opts.Seed = 77

	img1, rep1, err := GenerateTexStainedGlass(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexStainedGlass(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	opts.Seed = 78
	img3, _, err := GenerateTexStainedGlass(opts)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce distinct output")
	}
}

func TestTexStainedGlassFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "glass_albedo.png")
	emissivePath := filepath.Join(dir, "sub", "glass_emissive.png")
	roughPath := filepath.Join(dir, "sub", "glass_roughness.png")
	maskPath := filepath.Join(dir, "sub", "glass_mask.png")

	opts := DefaultTexStainedGlassOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexStainedGlassLancet
	opts.OutEmissive = emissivePath
	opts.OutRoughness = roughPath
	opts.OutMask = maskPath

	rep, err := GenerateTexStainedGlassFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexStainedGlassFile: %v", err)
	}
	if rep.Output != albedoPath || rep.EmissiveOutput != emissivePath ||
		rep.RoughnessOutput != roughPath || rep.MaskOutput != maskPath {
		t.Fatalf("unexpected report output paths: %+v", rep)
	}

	for _, p := range []string{albedoPath, emissivePath, roughPath, maskPath} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s unexpected bounds %v", p, img.Bounds())
		}
	}
}

func TestTexStainedGlassValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexStainedGlassOptions)
	}{
		{"negative width", func(o *TexStainedGlassOptions) { o.Width = -1 }},
		{"huge width", func(o *TexStainedGlassOptions) { o.Width = MaxTexStainedGlassDim + 1 }},
		{"negative height", func(o *TexStainedGlassOptions) { o.Height = -4 }},
		{"huge height", func(o *TexStainedGlassOptions) { o.Height = MaxTexStainedGlassDim + 1 }},
		{"bad pattern", func(o *TexStainedGlassOptions) { o.Pattern = "invalid" }},
		{"bad mode", func(o *TexStainedGlassOptions) { o.Mode = "normal" }},
		{"bad palette", func(o *TexStainedGlassOptions) { o.Palette = "neon" }},
		{"petals too low", func(o *TexStainedGlassOptions) { o.Petals = 3 }},
		{"petals too high", func(o *TexStainedGlassOptions) { o.Petals = 25 }},
		{"scale too low", func(o *TexStainedGlassOptions) { o.Scale = 1 }},
		{"scale too high", func(o *TexStainedGlassOptions) { o.Scale = 65 }},
		{"lead too thin", func(o *TexStainedGlassOptions) { o.Lead = 0.005 }},
		{"lead too thick", func(o *TexStainedGlassOptions) { o.Lead = 0.20 }},
		{"lead NaN", func(o *TexStainedGlassOptions) { o.Lead = math.NaN() }},
		{"bad lead color", func(o *TexStainedGlassOptions) { o.LeadColor = "not-hex" }},
	}

	for _, tc := range cases {
		opts := DefaultTexStainedGlassOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateTexStainedGlass(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexStainedGlassFile("", DefaultTexStainedGlassOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tsglPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
