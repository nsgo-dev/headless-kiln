package mediatexspecaa

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateShingleAllPresetsAndSeamless(t *testing.T) {
	presets := []TexShinglePreset{
		TexShinglePresetCedar,
		TexShinglePresetFishscale,
		TexShinglePresetAsphalt,
		TexShinglePresetMossy,
		TexShinglePresetDiamond,
	}

	reports := make(map[TexShinglePreset]TexShingleReport, len(presets))

	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := DefaultTexShingleOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Preset = preset
			opts.Rows = 8
			opts.Cols = 6
			opts.Seed = 42

			img, rep, err := GenerateTexShingle(opts)
			if err != nil {
				t.Fatalf("GenerateTexShingle(%s) failed: %v", preset, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("got bounds %v, want 128x128", img.Bounds())
			}
			if rep.Preset != string(preset) {
				t.Fatalf("report preset = %q, want %q", rep.Preset, preset)
			}
			if rep.MeanLuminance <= 0.05 || rep.MeanLuminance >= 0.95 {
				t.Fatalf("preset %s mean luminance out of range: %.4f", preset, rep.MeanLuminance)
			}
			hSeam, vSeam := tshgSeamMAE(img)
			if hSeam > 0.08 || vSeam > 0.08 {
				t.Fatalf("preset %s seam discontinuity too high: hSeam=%.4f vSeam=%.4f", preset, hSeam, vSeam)
			}
			if rep.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("preset %s SeamlessEdgeDiff=%.4f > 0.08", preset, rep.SeamlessEdgeDiff)
			}
			reports[preset] = rep
		})
	}

	// Verify distinct material signatures across presets.
	if reports[TexShinglePresetMossy].MossCoverage <= reports[TexShinglePresetAsphalt].MossCoverage {
		t.Fatalf("expected mossy preset coverage (%.4f) > asphalt coverage (%.4f)",
			reports[TexShinglePresetMossy].MossCoverage, reports[TexShinglePresetAsphalt].MossCoverage)
	}
	if reports[TexShinglePresetAsphalt].MeanRoughness <= reports[TexShinglePresetDiamond].MeanRoughness {
		t.Fatalf("expected asphalt roughness (%.4f) > diamond slate roughness (%.4f)",
			reports[TexShinglePresetAsphalt].MeanRoughness, reports[TexShinglePresetDiamond].MeanRoughness)
	}
}

func TestGenerateShingleAllPBRModes(t *testing.T) {
	opts := DefaultTexShingleOptions()
	opts.Width = 128
	opts.Height = 128
	opts.Preset = TexShinglePresetDiamond
	opts.Rows = 6
	opts.Cols = 6
	opts.Seed = 17

	set, rep, err := GenerateTexShingleSet(opts)
	if err != nil {
		t.Fatalf("GenerateTexShingleSet failed: %v", err)
	}
	if set.Albedo == nil || set.Normal == nil || set.Roughness == nil || set.Height == nil || set.AO == nil {
		t.Fatalf("expected all 5 PBR maps to be non-nil")
	}
	if rep.MeanAO <= 0.35 || rep.MeanAO >= 0.99 {
		t.Fatalf("unexpected MeanAO %.4f", rep.MeanAO)
	}

	// Verify grayscale maps are strictly opaque grayscale.
	for name, img := range map[string]*struct{ pix []byte }{
		"roughness": {set.Roughness.Pix},
		"height":    {set.Height.Pix},
		"ao":        {set.AO.Pix},
	} {
		for i := 0; i < len(img.pix); i += 4 {
			r, g, b, a := img.pix[i], img.pix[i+1], img.pix[i+2], img.pix[i+3]
			if r != g || g != b || a != 255 {
				t.Fatalf("%s pixel not opaque grayscale: (%d,%d,%d,%d)", name, r, g, b, a)
			}
		}
	}

	// Verify normal map is valid tangent-space RGB (positive Z, non-flat X/Y).
	var minX, maxX, minY, maxY uint8 = 255, 0, 255, 0
	for i := 0; i < len(set.Normal.Pix); i += 4 {
		r, g, b, a := set.Normal.Pix[i], set.Normal.Pix[i+1], set.Normal.Pix[i+2], set.Normal.Pix[i+3]
		if a != 255 {
			t.Fatalf("normal pixel alpha=%d, want 255", a)
		}
		if b < 128 {
			t.Fatalf("normal pixel Z=%d < 128 (inverted tangent normal)", b)
		}
		if r < minX {
			minX = r
		}
		if r > maxX {
			maxX = r
		}
		if g < minY {
			minY = g
		}
		if g > maxY {
			maxY = g
		}
	}
	if maxX-minX < 20 || maxY-minY < 20 {
		t.Fatalf("normal map appears too flat: X=[%d..%d] Y=[%d..%d]", minX, maxX, minY, maxY)
	}

	// Verify seamlessness of normal and AO maps (comparing wrap border MAE against interior 1px step MAE).
	nh, nv := tshgSeamMAE(set.Normal)
	if nh > 0.08 || nv > 0.08 {
		t.Fatalf("normal map seam MAE too high: h=%.4f v=%.4f", nh, nv)
	}
	ah, av := tshgSeamMAE(set.AO)
	// Measure interior adjacent-row MAE on AO to verify the wrap border has no extra discontinuity
	// beyond the 45-degree diagonal pattern's natural 1-pixel slope.
	interiorV := 0.0
	midY := set.AO.Bounds().Dy() / 2
	for x := range set.AO.Bounds().Dx() {
		a0 := float64(set.AO.Pix[midY*set.AO.Stride+x*4]) / 255.0
		a1 := float64(set.AO.Pix[(midY+1)*set.AO.Stride+x*4]) / 255.0
		interiorV += math.Abs(a0 - a1)
	}
	interiorV /= float64(set.AO.Bounds().Dx())
	if ah > 0.08 || av > math.Max(0.08, interiorV*1.25) {
		t.Fatalf("AO map seam MAE too high: h=%.4f v=%.4f (interiorV=%.4f)", ah, av, interiorV)
	}

	// Verify single-mode GenerateTexShingle matches GenerateTexShingleSet byte-for-byte.
	modes := []struct {
		mode TexShingleMode
		pix  []byte
	}{
		{TexShingleModeAlbedo, set.Albedo.Pix},
		{TexShingleModeNormal, set.Normal.Pix},
		{TexShingleModeRoughness, set.Roughness.Pix},
		{TexShingleModeHeight, set.Height.Pix},
		{TexShingleModeAO, set.AO.Pix},
	}
	for _, tc := range modes {
		mOpts := opts
		mOpts.Mode = tc.mode
		img, mRep, err := GenerateTexShingle(mOpts)
		if err != nil {
			t.Fatalf("GenerateTexShingle(mode=%s) failed: %v", tc.mode, err)
		}
		if mRep.Mode != string(tc.mode) {
			t.Fatalf("mode report = %q, want %q", mRep.Mode, tc.mode)
		}
		if !bytes.Equal(img.Pix, tc.pix) {
			t.Fatalf("mode %s differs from GenerateTexShingleSet", tc.mode)
		}
	}
}

func TestGenerateShingleDeterminismAndParameters(t *testing.T) {
	base := DefaultTexShingleOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexShinglePresetCedar
	base.Seed = 1234

	a, _, err := GenerateTexShingle(base)
	if err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	b, _, err := GenerateTexShingle(base)
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("identical seed produced non-deterministic output")
	}

	diffSeed := base
	diffSeed.Seed = 5678
	c, _, err := GenerateTexShingle(diffSeed)
	if err != nil {
		t.Fatalf("different seed failed: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatalf("different seeds produced identical output")
	}

	// Zero moss disables moss completely; high moss increases coverage.
	noMoss := base
	noMoss.MossAmount = 0
	noMoss.MossAmountSet = true
	_, repNoMoss, err := GenerateTexShingle(noMoss)
	if err != nil {
		t.Fatalf("no-moss failed: %v", err)
	}
	if repNoMoss.MossCoverage != 0 {
		t.Fatalf("expected MossCoverage=0 when mossAmount=0, got %.6f", repNoMoss.MossCoverage)
	}

	hiMoss := base
	hiMoss.MossAmount = 0.9
	hiMoss.MossAmountSet = true
	_, repHiMoss, err := GenerateTexShingle(hiMoss)
	if err != nil {
		t.Fatalf("high-moss failed: %v", err)
	}
	if repHiMoss.MossCoverage <= 0.05 {
		t.Fatalf("expected visible moss coverage for mossAmount=0.9, got %.6f", repHiMoss.MossCoverage)
	}

	// Odd rows should still wrap seamlessly vertically.
	oddRows := base
	oddRows.Preset = TexShinglePresetFishscale
	oddRows.Rows = 5
	oddImg, _, err := GenerateTexShingle(oddRows)
	if err != nil {
		t.Fatalf("odd rows failed: %v", err)
	}
	if _, vSeam := tshgSeamMAE(oddImg); vSeam > 0.08 {
		t.Fatalf("odd rows vertical seam too high: %.4f", vSeam)
	}
}

func TestGenerateShingleMultiMapFiles(t *testing.T) {
	dir := t.TempDir()
	out := TexShingleOutputs{
		Primary:   filepath.Join(dir, "shingle_albedo.png"),
		Normal:    filepath.Join(dir, "shingle_normal.png"),
		Roughness: filepath.Join(dir, "shingle_roughness.png"),
		Height:    filepath.Join(dir, "shingle_height.png"),
		AO:        filepath.Join(dir, "shingle_ao.png"),
	}
	opts := DefaultTexShingleOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexShinglePresetMossy
	opts.Seed = 99

	rep, err := GenerateTexShingleFiles(out, opts)
	if err != nil {
		t.Fatalf("GenerateTexShingleFiles failed: %v", err)
	}
	if rep.Output != out.Primary || rep.OutNormal != out.Normal || rep.OutRoughness != out.Roughness || rep.OutHeight != out.Height || rep.OutAO != out.AO {
		t.Fatalf("unexpected output paths in report: %+v", rep)
	}

	for name, path := range map[string]string{
		"primary":   out.Primary,
		"normal":    out.Normal,
		"roughness": out.Roughness,
		"height":    out.Height,
		"ao":        out.AO,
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
}

func TestGenerateShingleValidation(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexShingleOptions)
	}{
		{"small-width", func(o *TexShingleOptions) { o.Width = 8 }},
		{"huge-width", func(o *TexShingleOptions) { o.Width = MaxTexShingleDim + 1 }},
		{"negative-height", func(o *TexShingleOptions) { o.Height = -4 }},
		{"bad-preset", func(o *TexShingleOptions) { o.Preset = "bamboo" }},
		{"bad-mode", func(o *TexShingleOptions) { o.Mode = "metallic" }},
		{"small-rows", func(o *TexShingleOptions) { o.Rows = 1 }},
		{"huge-cols", func(o *TexShingleOptions) { o.Cols = MaxTexShingleCols + 1 }},
		{"overlap-low", func(o *TexShingleOptions) { o.Overlap = 0.01 }},
		{"overlap-high", func(o *TexShingleOptions) { o.Overlap = 0.9 }},
		{"overlap-nan", func(o *TexShingleOptions) { o.Overlap = math.NaN() }},
		{"grain-neg", func(o *TexShingleOptions) { o.GrainStrength = -0.1; o.GrainStrengthSet = true }},
		{"grain-high", func(o *TexShingleOptions) { o.GrainStrength = 2.0; o.GrainStrengthSet = true }},
		{"weathering-neg", func(o *TexShingleOptions) { o.Weathering = -0.1; o.WeatheringSet = true }},
		{"weathering-high", func(o *TexShingleOptions) { o.Weathering = 1.5; o.WeatheringSet = true }},
		{"moss-neg", func(o *TexShingleOptions) { o.MossAmount = -0.1; o.MossAmountSet = true }},
		{"moss-inf", func(o *TexShingleOptions) { o.MossAmount = math.Inf(1); o.MossAmountSet = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexShingleOptions()
			opts.Width = 32
			opts.Height = 32
			tc.edit(&opts)
			if _, _, err := GenerateTexShingle(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexShingleFiles(TexShingleOutputs{}, DefaultTexShingleOptions()); err == nil {
		t.Fatalf("expected error for empty primary output path")
	}
}
