package mediatexthatch

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateStuccoAllPresetsAndSeamless(t *testing.T) {
	presets := []TexStuccoPreset{
		TexStuccoMediterranean,
		TexStuccoTuscan,
		TexStuccoAdobe,
		TexStuccoWeathered,
		TexStuccoVenetian,
	}

	lumas := make(map[TexStuccoPreset]float64, len(presets))
	roughs := make(map[TexStuccoPreset]float64, len(presets))
	albedos := make(map[TexStuccoPreset][]byte, len(presets))

	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := DefaultTexStuccoOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Preset = preset
			opts.Scale = 4.0
			opts.Seed = 42

			maps, rep, err := GenerateTexStuccoSet(opts, true, true, true, true)
			if err != nil {
				t.Fatalf("GenerateTexStuccoSet(%s) failed: %v", preset, err)
			}
			if rep.Preset != string(preset) {
				t.Fatalf("report preset = %q, want %q", rep.Preset, preset)
			}
			if maps.Albedo == nil || maps.Normal == nil || maps.Roughness == nil || maps.Height == nil || maps.AO == nil {
				t.Fatalf("expected all 5 PBR maps to be non-nil for preset %s", preset)
			}

			for name, img := range map[string]*struct {
				hSeam, vSeam float64
				maxMAE       float64
			}{
				"albedo":    {maxMAE: 0.06},
				"normal":    {maxMAE: 0.08},
				"roughness": {maxMAE: 0.06},
				"height":    {maxMAE: 0.06},
				"ao":        {maxMAE: 0.06},
			} {
				var target = maps.Albedo
				switch name {
				case "normal":
					target = maps.Normal
				case "roughness":
					target = maps.Roughness
				case "height":
					target = maps.Height
				case "ao":
					target = maps.AO
				}
				if target.Bounds().Dx() != 128 || target.Bounds().Dy() != 128 {
					t.Fatalf("%s bounds = %v, want 128x128", name, target.Bounds())
				}
				img.hSeam, img.vSeam = tstcSeamMAE(target)
				if img.hSeam > img.maxMAE || img.vSeam > img.maxMAE {
					t.Fatalf("preset %s %s seam discontinuity too high: hSeam=%.4f vSeam=%.4f", preset, name, img.hSeam, img.vSeam)
				}
			}

			if rep.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("preset %s reported SeamlessEdgeDiff=%.4f > 0.06", preset, rep.SeamlessEdgeDiff)
			}

			lumas[preset] = rep.MeanLuminance
			roughs[preset] = rep.MeanRoughness
			albedos[preset] = append([]byte(nil), maps.Albedo.Pix...)
		})
	}

	// Verify presets are visually and physically distinct.
	if lumas[TexStuccoMediterranean] <= lumas[TexStuccoTuscan]+0.10 {
		t.Fatalf("expected mediterranean (%.3f) brighter than tuscan (%.3f)", lumas[TexStuccoMediterranean], lumas[TexStuccoTuscan])
	}
	if lumas[TexStuccoMediterranean] <= lumas[TexStuccoAdobe]+0.15 {
		t.Fatalf("expected mediterranean (%.3f) brighter than adobe (%.3f)", lumas[TexStuccoMediterranean], lumas[TexStuccoAdobe])
	}
	if roughs[TexStuccoVenetian] >= roughs[TexStuccoAdobe]-0.35 {
		t.Fatalf("expected venetian roughness (%.3f) much lower than adobe (%.3f)", roughs[TexStuccoVenetian], roughs[TexStuccoAdobe])
	}
	if roughs[TexStuccoVenetian] >= roughs[TexStuccoMediterranean]-0.30 {
		t.Fatalf("expected venetian roughness (%.3f) much lower than mediterranean (%.3f)", roughs[TexStuccoVenetian], roughs[TexStuccoMediterranean])
	}

	for i := range presets {
		for j := i + 1; j < len(presets); j++ {
			if bytes.Equal(albedos[presets[i]], albedos[presets[j]]) {
				t.Fatalf("presets %s and %s produced identical albedo maps", presets[i], presets[j])
			}
		}
	}
}

func TestGenerateStuccoAllModesAndPBRChannels(t *testing.T) {
	modes := []TexStuccoMode{
		TexStuccoModeAlbedo,
		TexStuccoModeNormal,
		TexStuccoModeRoughness,
		TexStuccoModeHeight,
		TexStuccoModeAO,
	}

	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexStuccoOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Preset = TexStuccoWeathered
			opts.Mode = mode
			opts.Seed = 17

			img, rep, err := GenerateTexStucco(opts)
			if err != nil {
				t.Fatalf("GenerateTexStucco(mode=%s) failed: %v", mode, err)
			}
			if rep.Mode != string(mode) {
				t.Fatalf("report mode = %q, want %q", rep.Mode, mode)
			}

			switch mode {
			case TexStuccoModeRoughness, TexStuccoModeHeight, TexStuccoModeAO:
				for i := 0; i < len(img.Pix); i += 4 {
					r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
					if r != g || g != b || a != 255 {
						t.Fatalf("mode %s pixel not opaque grayscale: (%d,%d,%d,%d)", mode, r, g, b, a)
					}
				}
			case TexStuccoModeNormal:
				var sumZ float64
				count := 0
				for i := 0; i < len(img.Pix); i += 4 {
					nx := float64(img.Pix[i+0])/127.5 - 1.0
					ny := float64(img.Pix[i+1])/127.5 - 1.0
					nz := float64(img.Pix[i+2])/127.5 - 1.0
					if img.Pix[i+3] != 255 {
						t.Fatalf("normal map pixel alpha = %d, want 255", img.Pix[i+3])
					}
					length := math.Sqrt(nx*nx + ny*ny + nz*nz)
					if math.Abs(length-1.0) > 0.05 {
						t.Fatalf("normal vector not unit length: len=%.4f (%d,%d,%d)", length, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
					sumZ += nz
					count++
				}
				if sumZ/float64(count) < 0.7 {
					t.Fatalf("expected tangent-space normal mean Z >= 0.7, got %.4f", sumZ/float64(count))
				}
			}
		})
	}
}

func TestGenerateStuccoParameterEffects(t *testing.T) {
	base := DefaultTexStuccoOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexStuccoWeathered
	base.Seed = 23

	// CrackDensity: 0 vs 0.9
	noCracks := base
	noCracks.CrackDensity = 0
	noCracks.CrackDensitySet = true
	manyCracks := base
	manyCracks.CrackDensity = 0.9
	manyCracks.CrackDensitySet = true

	img0, rep0, err := GenerateTexStucco(noCracks)
	if err != nil {
		t.Fatalf("crackDensity=0 failed: %v", err)
	}
	img1, rep1, err := GenerateTexStucco(manyCracks)
	if err != nil {
		t.Fatalf("crackDensity=0.9 failed: %v", err)
	}
	if rep0.CrackCoverage != 0 {
		t.Fatalf("expected crackCoverage=0 when crackDensity=0, got %.4f", rep0.CrackCoverage)
	}
	if rep1.CrackCoverage <= 0.01 {
		t.Fatalf("expected noticeable crackCoverage when crackDensity=0.9, got %.4f", rep1.CrackCoverage)
	}
	if bytes.Equal(img0.Pix, img1.Pix) {
		t.Fatalf("expected crackDensity=0 and 0.9 to differ")
	}

	// TrowelStrength: 0 vs 1 on height map
	t0 := base
	t0.Mode = TexStuccoModeHeight
	t0.TrowelStrength = 0
	t0.TrowelStrengthSet = true
	t1 := t0
	t1.TrowelStrength = 1.0
	t1.TrowelStrengthSet = true
	h0, _, _ := GenerateTexStucco(t0)
	h1, _, _ := GenerateTexStucco(t1)
	if bytes.Equal(h0.Pix, h1.Pix) {
		t.Fatalf("expected trowelStrength=0 and 1.0 to produce different height maps")
	}

	// Grit: 0 vs 1
	g0 := base
	g0.Grit = 0
	g0.GritSet = true
	g1 := base
	g1.Grit = 1.0
	g1.GritSet = true
	gi0, _, _ := GenerateTexStucco(g0)
	gi1, _, _ := GenerateTexStucco(g1)
	if bytes.Equal(gi0.Pix, gi1.Pix) {
		t.Fatalf("expected grit=0 and 1.0 to produce different textures")
	}

	// Weathering: 0 vs 0.95
	w0 := base
	w0.Weathering = 0
	w0.WeatheringSet = true
	w1 := base
	w1.Weathering = 0.95
	w1.WeatheringSet = true
	wi0, _, _ := GenerateTexStucco(w0)
	wi1, _, _ := GenerateTexStucco(w1)
	if bytes.Equal(wi0.Pix, wi1.Pix) {
		t.Fatalf("expected weathering=0 and 0.95 to produce different textures")
	}
}

func TestGenerateStuccoDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexStuccoOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexStuccoTuscan
	opts.Seed = 12345

	a, _, err := GenerateTexStucco(opts)
	if err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	b, _, err := GenerateTexStucco(opts)
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("same seed produced non-deterministic output")
	}

	opts.Seed = 67890
	c, _, err := GenerateTexStucco(opts)
	if err != nil {
		t.Fatalf("different seed run failed: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatalf("different seeds produced identical output")
	}
}

func TestGenerateStuccoMultiMapFiles(t *testing.T) {
	dir := t.TempDir()
	out := TexStuccoOutputs{
		Primary:   filepath.Join(dir, "albedo.png"),
		Normal:    filepath.Join(dir, "normal.png"),
		Roughness: filepath.Join(dir, "roughness.png"),
		Height:    filepath.Join(dir, "height.png"),
		AO:        filepath.Join(dir, "ao.png"),
	}
	opts := DefaultTexStuccoOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexStuccoAdobe
	opts.Mode = TexStuccoModeAlbedo
	opts.Seed = 99

	rep, err := GenerateTexStuccoFiles(out, opts)
	if err != nil {
		t.Fatalf("GenerateTexStuccoFiles failed: %v", err)
	}
	if rep.Output != out.Primary || rep.OutNormal != out.Normal || rep.OutRoughness != out.Roughness || rep.OutHeight != out.Height || rep.OutAO != out.AO {
		t.Fatalf("unexpected report output paths: %+v", rep)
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

	// Verify companion normal and AO maps match direct mode generation byte-for-byte.
	maps, _, err := GenerateTexStuccoSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("GenerateTexStuccoSet failed: %v", err)
	}
	for _, tc := range []struct {
		mode TexStuccoMode
		pix  []byte
	}{
		{TexStuccoModeNormal, maps.Normal.Pix},
		{TexStuccoModeRoughness, maps.Roughness.Pix},
		{TexStuccoModeHeight, maps.Height.Pix},
		{TexStuccoModeAO, maps.AO.Pix},
	} {
		mOpts := opts
		mOpts.Mode = tc.mode
		direct, _, err := GenerateTexStucco(mOpts)
		if err != nil {
			t.Fatalf("direct %s failed: %v", tc.mode, err)
		}
		if !bytes.Equal(tc.pix, direct.Pix) {
			t.Fatalf("companion %s map differs from direct %s mode", tc.mode, tc.mode)
		}
	}
}

func TestGenerateStuccoValidation(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexStuccoOptions)
	}{
		{"negative-width", func(o *TexStuccoOptions) { o.Width = -1 }},
		{"huge-width", func(o *TexStuccoOptions) { o.Width = MaxTexStuccoDim + 1 }},
		{"negative-height", func(o *TexStuccoOptions) { o.Height = -4 }},
		{"bad-preset", func(o *TexStuccoOptions) { o.Preset = "concrete" }},
		{"bad-mode", func(o *TexStuccoOptions) { o.Mode = "metallic" }},
		{"scale-too-small", func(o *TexStuccoOptions) { o.Scale = 0.1 }},
		{"scale-too-large", func(o *TexStuccoOptions) { o.Scale = 64.0 }},
		{"scale-nan", func(o *TexStuccoOptions) { o.Scale = math.NaN() }},
		{"trowel-negative", func(o *TexStuccoOptions) { o.TrowelStrength = -0.1; o.TrowelStrengthSet = true }},
		{"trowel-too-large", func(o *TexStuccoOptions) { o.TrowelStrength = 1.5; o.TrowelStrengthSet = true }},
		{"grit-negative", func(o *TexStuccoOptions) { o.Grit = -0.2; o.GritSet = true }},
		{"grit-inf", func(o *TexStuccoOptions) { o.Grit = math.Inf(1); o.GritSet = true }},
		{"cracks-negative", func(o *TexStuccoOptions) { o.CrackDensity = -0.1; o.CrackDensitySet = true }},
		{"cracks-too-large", func(o *TexStuccoOptions) { o.CrackDensity = 2.0; o.CrackDensitySet = true }},
		{"weathering-negative", func(o *TexStuccoOptions) { o.Weathering = -0.1; o.WeatheringSet = true }},
		{"weathering-too-large", func(o *TexStuccoOptions) { o.Weathering = 1.2; o.WeatheringSet = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexStuccoOptions()
			opts.Width = 32
			opts.Height = 32
			tc.edit(&opts)
			if _, _, err := GenerateTexStucco(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexStuccoFiles(TexStuccoOutputs{}, DefaultTexStuccoOptions()); err == nil {
		t.Fatalf("expected error for empty primary output path")
	}
}
