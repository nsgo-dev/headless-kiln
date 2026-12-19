package mediaexr

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateBoneAllPresets(t *testing.T) {
	presets := ListTexBonePresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	roughByPreset := make(map[string]float64, len(presets))
	for _, pStr := range presets {
		preset, err := ParseTexBonePreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexBoneOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = preset

		img, rep, err := GenerateBone(opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("preset %q unexpected bounds: %v", pStr, img.Bounds())
		}
		if rep.Preset != pStr || rep.Width != 96 || rep.Height != 96 {
			t.Fatalf("preset %q unexpected report: %+v", pStr, rep)
		}
		if rep.MeanHeight <= 0.10 || rep.MeanHeight >= 0.96 {
			t.Fatalf("preset %q expected balanced mean height, got %.4f", pStr, rep.MeanHeight)
		}
		if rep.MeanRoughness <= 0.08 || rep.MeanRoughness >= 0.98 {
			t.Fatalf("preset %q expected valid roughness, got %.4f", pStr, rep.MeanRoughness)
		}
		if rep.MeanAO <= 0.15 || rep.MeanAO > 1.0 {
			t.Fatalf("preset %q expected valid AO, got %.4f", pStr, rep.MeanAO)
		}
		if rep.MeanLuminance <= 0.05 || rep.ContrastStdDev <= 0.01 {
			t.Fatalf("preset %q expected rich luminance/contrast, got luma=%.4f contrast=%.4f", pStr, rep.MeanLuminance, rep.ContrastStdDev)
		}
		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("preset %q produced identical pixels to %q", pStr, prevName)
			}
		}
		seen[pStr] = append([]byte(nil), img.Pix...)
		roughByPreset[pStr] = rep.MeanRoughness
	}

	// Polished ivory and glossy fossilized bone should be smoother than weathered/porous bone.
	if roughByPreset["ivory"] >= roughByPreset["weathered"] {
		t.Fatalf("expected ivory (%.4f) smoother than weathered (%.4f)", roughByPreset["ivory"], roughByPreset["weathered"])
	}
	if roughByPreset["fossil"] >= roughByPreset["porous"] {
		t.Fatalf("expected fossil (%.4f) smoother than porous (%.4f)", roughByPreset["fossil"], roughByPreset["porous"])
	}
}

func TestGenerateBoneAllModes(t *testing.T) {
	opts := DefaultTexBoneOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexBoneWeathered

	set, _, err := GenerateBoneSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("generate set: %v", err)
	}

	modeImgs := map[TexBoneMode]*image.NRGBA{
		TexBoneAlbedo:    set.Primary,
		TexBoneNormal:    set.Normal,
		TexBoneRoughness: set.Roughness,
		TexBoneHeight:    set.Height,
		TexBoneAO:        set.AO,
	}
	for _, mStr := range ListTexBoneModes() {
		m, err := ParseTexBoneMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateBone(o2)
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

	// Verify height, roughness, and AO are strictly opaque grayscale, and normal map has +Z tangent vectors.
	for i := 0; i < len(set.Height.Pix); i += 4 {
		for name, img := range map[string]*image.NRGBA{
			"height":    set.Height,
			"roughness": set.Roughness,
			"ao":        set.AO,
		} {
			r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if r != g || g != b || a != 255 {
				t.Fatalf("%s pixel %d not opaque grayscale: (%d,%d,%d,%d)", name, i/4, r, g, b, a)
			}
		}
		nr := float64(set.Normal.Pix[i+0])/255.0*2.0 - 1.0
		ng := float64(set.Normal.Pix[i+1])/255.0*2.0 - 1.0
		nb := float64(set.Normal.Pix[i+2])/255.0*2.0 - 1.0
		if set.Normal.Pix[i+3] != 255 || nb <= 0 {
			t.Fatalf("normal pixel %d invalid tangent normal: (%d,%d,%d,%d)", i/4,
				set.Normal.Pix[i+0], set.Normal.Pix[i+1], set.Normal.Pix[i+2], set.Normal.Pix[i+3])
		}
		length := math.Sqrt(nr*nr + ng*ng + nb*nb)
		if math.Abs(length-1.0) > 0.04 {
			t.Fatalf("normal pixel %d not unit length: %.4f", i/4, length)
		}
	}
}

func TestGenerateBoneSeamlessWrap(t *testing.T) {
	for _, pStr := range ListTexBonePresets() {
		preset, err := ParseTexBonePreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexBoneOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Preset = preset
		opts.Scale = 1.35 // non-integer scale must still snap cleanly to periodic integer lattices
		opts.Seed = 42

		set, _, err := GenerateBoneSet(opts, true, false, false, false)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}

		for mapName, img := range map[string]*image.NRGBA{
			"albedo": set.Primary,
			"normal": set.Normal,
		} {
			var seamXDiff, interiorXDiff float64
			for y := 0; y < opts.Height; y++ {
				seamXDiff += tbonPixelDelta(img, 0, y, opts.Width-1, y)
				interiorXDiff += tbonPixelDelta(img, 32, y, 33, y)
			}
			seamXDiff /= float64(opts.Height)
			interiorXDiff /= float64(opts.Height)

			var seamYDiff, interiorYDiff float64
			for x := 0; x < opts.Width; x++ {
				seamYDiff += tbonPixelDelta(img, x, 0, x, opts.Height-1)
				interiorYDiff += tbonPixelDelta(img, x, 32, x, 33)
			}
			seamYDiff /= float64(opts.Width)
			interiorYDiff /= float64(opts.Width)

			if seamXDiff > math.Max(interiorXDiff*2.2, 20.0) {
				t.Fatalf("preset %q %s X wrap discontinuity: seam=%.2f interior=%.2f", pStr, mapName, seamXDiff, interiorXDiff)
			}
			if seamYDiff > math.Max(interiorYDiff*2.2, 20.0) {
				t.Fatalf("preset %q %s Y wrap discontinuity: seam=%.2f interior=%.2f", pStr, mapName, seamYDiff, interiorYDiff)
			}
		}
	}
}

func TestGenerateBoneParameters(t *testing.T) {
	base := DefaultTexBoneOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexBoneWeathered

	imgBase, repBase, err := GenerateBone(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	scaled := base
	scaled.Scale = 2.5
	imgScaled, repScaled, err := GenerateBone(scaled)
	if err != nil {
		t.Fatalf("scale=2.5: %v", err)
	}
	if repScaled.Scale != 2.5 || bytes.Equal(imgBase.Pix, imgScaled.Pix) {
		t.Fatalf("expected scale=2.5 to change output")
	}

	cracked := base
	cracked.CrackDensity = 0.95
	imgCracked, repCracked, err := GenerateBone(cracked)
	if err != nil {
		t.Fatalf("crackDensity=0.95: %v", err)
	}
	if repCracked.CrackDensity != 0.95 || bytes.Equal(imgBase.Pix, imgCracked.Pix) {
		t.Fatalf("expected crackDensity=0.95 to change output")
	}

	porous := base
	porous.Porosity = 0.95
	imgPorous, repPorous, err := GenerateBone(porous)
	if err != nil {
		t.Fatalf("porosity=0.95: %v", err)
	}
	if repPorous.Porosity != 0.95 || bytes.Equal(imgBase.Pix, imgPorous.Pix) {
		t.Fatalf("expected porosity=0.95 to change output")
	}

	aged := base
	aged.Aging = 0.95
	imgAged, repAged, err := GenerateBone(aged)
	if err != nil {
		t.Fatalf("aging=0.95: %v", err)
	}
	if repAged.Aging != 0.95 || bytes.Equal(imgBase.Pix, imgAged.Pix) {
		t.Fatalf("expected aging=0.95 to change output")
	}

	glossy := base
	glossy.Gloss = 0.95
	_, repGlossy, err := GenerateBone(glossy)
	if err != nil {
		t.Fatalf("gloss=0.95: %v", err)
	}
	if repGlossy.MeanRoughness >= repBase.MeanRoughness {
		t.Fatalf("expected gloss=0.95 to lower mean roughness: base=%.4f glossy=%.4f", repBase.MeanRoughness, repGlossy.MeanRoughness)
	}
}

func TestGenerateBoneDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexBoneOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexBoneOssuary
	opts.Seed = 77

	img1, rep1, err := GenerateBone(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateBone(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	opts.Seed = 78
	img3, _, err := GenerateBone(opts)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce distinct output")
	}
}

func TestGenerateBoneFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "bone_albedo.png")
	normalPath := filepath.Join(dir, "sub", "bone_normal.png")
	roughPath := filepath.Join(dir, "sub", "bone_roughness.png")
	heightPath := filepath.Join(dir, "sub", "bone_height.png")
	aoPath := filepath.Join(dir, "sub", "bone_ao.png")

	opts := DefaultTexBoneOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexBoneFossil
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateBoneFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateBoneFile: %v", err)
	}
	if rep.Output != albedoPath || rep.NormalOutput != normalPath ||
		rep.RoughnessOutput != roughPath || rep.HeightOutput != heightPath || rep.AOOutput != aoPath {
		t.Fatalf("unexpected report output paths: %+v", rep)
	}

	for _, p := range []string{albedoPath, normalPath, roughPath, heightPath, aoPath} {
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

func TestGenerateBoneValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexBoneOptions)
	}{
		{"small width", func(o *TexBoneOptions) { o.Width = MinTexBoneDim - 1 }},
		{"huge width", func(o *TexBoneOptions) { o.Width = MaxTexBoneDim + 1 }},
		{"small height", func(o *TexBoneOptions) { o.Height = MinTexBoneDim - 1 }},
		{"huge height", func(o *TexBoneOptions) { o.Height = MaxTexBoneDim + 1 }},
		{"bad preset", func(o *TexBoneOptions) { o.Preset = "marble" }},
		{"bad mode", func(o *TexBoneOptions) { o.Mode = "metallic" }},
		{"scale too low", func(o *TexBoneOptions) { o.Scale = 0.1 }},
		{"scale too high", func(o *TexBoneOptions) { o.Scale = 9.0 }},
		{"scale NaN", func(o *TexBoneOptions) { o.Scale = math.NaN() }},
		{"crack negative", func(o *TexBoneOptions) { o.CrackDensity = -0.1 }},
		{"crack too high", func(o *TexBoneOptions) { o.CrackDensity = 1.2 }},
		{"porosity negative", func(o *TexBoneOptions) { o.Porosity = -0.1 }},
		{"porosity too high", func(o *TexBoneOptions) { o.Porosity = 1.2 }},
		{"aging negative", func(o *TexBoneOptions) { o.Aging = -0.1 }},
		{"aging too high", func(o *TexBoneOptions) { o.Aging = 1.2 }},
		{"gloss negative", func(o *TexBoneOptions) { o.Gloss = -0.1 }},
		{"gloss Inf", func(o *TexBoneOptions) { o.Gloss = math.Inf(1) }},
	}

	for _, tc := range cases {
		opts := DefaultTexBoneOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateBone(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateBoneFile("", DefaultTexBoneOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tbonPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
