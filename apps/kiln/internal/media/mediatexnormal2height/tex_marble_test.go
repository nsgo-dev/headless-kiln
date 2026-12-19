package mediatexnormal2height

import (
	"bytes"
	"image"
	"math"
	"path/filepath"
	"testing"
)

func TestTexMarblePatterns(t *testing.T) {
	for _, patName := range ListTexMarblePatterns() {
		pat, err := ParseTexMarblePattern(patName)
		if err != nil {
			t.Fatalf("parse pattern %q: %v", patName, err)
		}
		opts := DefaultTexMarbleOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Pattern = pat
		img, rep, err := GenerateTexMarble(opts)
		if err != nil {
			t.Fatalf("pattern %q: %v", pat, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("pattern %q: unexpected bounds %v", pat, img.Bounds())
		}
		if rep.Pattern != string(pat) || rep.Preset != string(DefaultTexMarblePreset) || rep.HeightMap {
			t.Fatalf("pattern %q: unexpected report %+v", pat, rep)
		}
		if rep.MeanLuminance <= 0 || rep.MeanLuminance >= 1 {
			t.Fatalf("pattern %q: expected mean luminance in (0,1), got %v", pat, rep.MeanLuminance)
		}
		if rep.ContrastStdDev <= 0.01 {
			t.Fatalf("pattern %q: expected non-flat contrast, got %v", pat, rep.ContrastStdDev)
		}
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] != 255 {
				t.Fatalf("pattern %q: expected opaque alpha 255, got %d", pat, img.Pix[i])
			}
		}
	}
}

func TestTexMarblePresets(t *testing.T) {
	lumByPreset := make(map[string]float64)
	pixByPreset := make(map[string][]byte)
	for _, presetName := range ListTexMarblePresets() {
		preset, err := ParseTexMarblePreset(presetName)
		if err != nil {
			t.Fatalf("parse preset %q: %v", presetName, err)
		}
		opts := DefaultTexMarbleOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Preset = preset
		img, rep, err := GenerateTexMarble(opts)
		if err != nil {
			t.Fatalf("preset %q: %v", preset, err)
		}
		if rep.Preset != string(preset) {
			t.Fatalf("preset %q: report preset = %q", preset, rep.Preset)
		}
		lumByPreset[presetName] = rep.MeanLuminance
		pixByPreset[presetName] = append([]byte(nil), img.Pix...)
	}

	if lumByPreset["carrara"] <= lumByPreset["nero-gold"] {
		t.Fatalf("expected carrara (%v) brighter than nero-gold (%v)", lumByPreset["carrara"], lumByPreset["nero-gold"])
	}
	if bytes.Equal(pixByPreset["carrara"], pixByPreset["emerald"]) {
		t.Fatalf("expected carrara and emerald presets to produce distinct pixels")
	}
	if bytes.Equal(pixByPreset["rose"], pixByPreset["granite-gray"]) {
		t.Fatalf("expected rose and granite-gray presets to produce distinct pixels")
	}
}

func TestTexMarbleHeightMapGrayscale(t *testing.T) {
	for _, patName := range ListTexMarblePatterns() {
		opts := DefaultTexMarbleOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Pattern = TexMarblePattern(patName)
		opts.HeightMap = true

		img, rep, err := GenerateTexMarble(opts)
		if err != nil {
			t.Fatalf("heightmap %q: %v", patName, err)
		}
		if !rep.HeightMap {
			t.Fatalf("heightmap %q: report HeightMap should be true", patName)
		}
		if rep.ContrastStdDev <= 0.005 {
			t.Fatalf("heightmap %q: expected non-flat height variation, got %v", patName, rep.ContrastStdDev)
		}
		for i := 0; i < len(img.Pix); i += 4 {
			r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if r != g || g != b {
				t.Fatalf("heightmap %q: non-grayscale pixel (%d,%d,%d)", patName, r, g, b)
			}
			if a != 255 {
				t.Fatalf("heightmap %q: expected alpha 255, got %d", patName, a)
			}
		}
	}
}

func TestTexMarbleSeamlessEdges(t *testing.T) {
	for _, patName := range ListTexMarblePatterns() {
		opts := DefaultTexMarbleOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Pattern = TexMarblePattern(patName)
		opts.Scale = 3.7 // non-integer scale rounds to integer period for exact periodicity
		p, err := tmrbResolve(opts)
		if err != nil {
			t.Fatalf("resolve %q: %v", patName, err)
		}

		// Exact torus periodicity: f(0, v) == f(1, v) and f(u, 0) == f(u, 1).
		for i := range 32 {
			tCoord := (float64(i) + 0.5) / 32.0
			cL, hL := tmrbEval(p, 0.0, tCoord)
			cR, hR := tmrbEval(p, 1.0, tCoord)
			if math.Abs(hL-hR) > 1e-9 || math.Abs(cL[0]-cR[0]) > 1e-9 || math.Abs(cL[1]-cR[1]) > 1e-9 || math.Abs(cL[2]-cR[2]) > 1e-9 {
				t.Fatalf("pattern %q: horizontal periodicity broken at v=%.4f: left=(%v,%.6f) right=(%v,%.6f)", patName, tCoord, cL, hL, cR, hR)
			}
			cT, hT := tmrbEval(p, tCoord, 0.0)
			cB, hB := tmrbEval(p, tCoord, 1.0)
			if math.Abs(hT-hB) > 1e-9 || math.Abs(cT[0]-cB[0]) > 1e-9 || math.Abs(cT[1]-cB[1]) > 1e-9 || math.Abs(cT[2]-cB[2]) > 1e-9 {
				t.Fatalf("pattern %q: vertical periodicity broken at u=%.4f: top=(%v,%.6f) bottom=(%v,%.6f)", patName, tCoord, cT, hT, cB, hB)
			}
		}

		img, _, err := GenerateTexMarble(opts)
		if err != nil {
			t.Fatalf("pattern %q: %v", patName, err)
		}

		seamH, seamV := tmrbTestEdgeMAE(img)
		interiorH, interiorV := tmrbTestInteriorMAE(img)

		// Opposite tile boundaries should transition comparably to interior adjacent pixels.
		if seamH > interiorH*2.2+0.02 {
			t.Fatalf("pattern %q: horizontal seam MAE %.4f exceeds interior step %.4f", patName, seamH, interiorH)
		}
		if seamV > interiorV*2.2+0.02 {
			t.Fatalf("pattern %q: vertical seam MAE %.4f exceeds interior step %.4f", patName, seamV, interiorV)
		}
	}
}

func TestTexMarbleHexOverrides(t *testing.T) {
	baseOpts := DefaultTexMarbleOptions()
	baseOpts.Width = 64
	baseOpts.Height = 64
	orig, _, err := GenerateTexMarble(baseOpts)
	if err != nil {
		t.Fatalf("default marble: %v", err)
	}

	customOpts := baseOpts
	customOpts.BaseColor = "#103060"
	customOpts.VeinColor = "#FF8800"
	custom, _, err := GenerateTexMarble(customOpts)
	if err != nil {
		t.Fatalf("custom marble: %v", err)
	}
	if bytes.Equal(orig.Pix, custom.Pix) {
		t.Fatalf("expected hex overrides to change output pixels")
	}

	// Short #RGB hex syntax is also accepted.
	shortOpts := baseOpts
	shortOpts.BaseColor = "#abc"
	shortOpts.VeinColor = "234"
	if _, _, err := GenerateTexMarble(shortOpts); err != nil {
		t.Fatalf("short hex override: %v", err)
	}
}

func TestTexMarbleDeterminism(t *testing.T) {
	opts := DefaultTexMarbleOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexMarblePatternTerrazzo
	opts.Preset = TexMarblePresetTerrazzoCream
	opts.Seed = 42

	img1, rep1, err := GenerateTexMarble(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexMarble(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("expected deterministic identical pixels")
	}
	if rep1 != rep2 {
		t.Fatalf("expected identical reports, got %+v vs %+v", rep1, rep2)
	}

	opts.Seed = 99
	img3, _, err := GenerateTexMarble(opts)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seeds to produce different pixels")
	}
}

func TestTexMarbleZeroTurbulenceAndFileOutput(t *testing.T) {
	opts := DefaultTexMarbleOptions()
	opts.Width = 32
	opts.Height = 32
	opts.Turbulence = 0
	opts.TurbulenceSet = true

	outPath := filepath.Join(t.TempDir(), "sub", "marble.png")
	rep, err := GenerateTexMarbleFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexMarbleFile: %v", err)
	}
	if rep.Output != outPath || rep.Width != 32 || rep.Height != 32 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}

func TestTexMarbleInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexMarbleOptions)
	}{
		{"width too small", func(o *TexMarbleOptions) { o.Width = 8 }},
		{"width too large", func(o *TexMarbleOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexMarbleOptions) { o.Height = 4 }},
		{"height too large", func(o *TexMarbleOptions) { o.Height = 5000 }},
		{"bad pattern", func(o *TexMarbleOptions) { o.Pattern = "lava" }},
		{"bad preset", func(o *TexMarbleOptions) { o.Preset = "obsidian" }},
		{"scale too small", func(o *TexMarbleOptions) { o.Scale = 0.5 }},
		{"scale too large", func(o *TexMarbleOptions) { o.Scale = 64 }},
		{"scale NaN", func(o *TexMarbleOptions) { o.Scale = math.NaN() }},
		{"turbulence negative", func(o *TexMarbleOptions) { o.Turbulence = -1 }},
		{"turbulence too large", func(o *TexMarbleOptions) { o.Turbulence = 20 }},
		{"turbulence Inf", func(o *TexMarbleOptions) { o.Turbulence = math.Inf(1) }},
		{"sharpness too small", func(o *TexMarbleOptions) { o.VeinSharpness = 0.2 }},
		{"sharpness too large", func(o *TexMarbleOptions) { o.VeinSharpness = 20 }},
		{"bad base hex", func(o *TexMarbleOptions) { o.BaseColor = "#GGGGGG" }},
		{"bad vein hex", func(o *TexMarbleOptions) { o.VeinColor = "#12" }},
	}

	for _, tc := range cases {
		opts := DefaultTexMarbleOptions()
		opts.Width = 32
		opts.Height = 32
		tc.mod(&opts)
		if _, _, err := GenerateTexMarble(opts); err == nil {
			t.Fatalf("%s: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexMarbleFile("   ", DefaultTexMarbleOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tmrbTestEdgeMAE(img *image.NRGBA) (horiz, vert float64) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	var hSum, vSum float64
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	bot := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := bot + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	return hSum / (3.0 * 255.0 * float64(h)), vSum / (3.0 * 255.0 * float64(w))
}

func tmrbTestInteriorMAE(img *image.NRGBA) (horiz, vert float64) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	var hSum, vSum float64
	for y := range h {
		row := y * img.Stride
		for x := 0; x < w-1; x++ {
			o1 := row + x*4
			o2 := row + (x+1)*4
			hSum += math.Abs(float64(img.Pix[o1+0]) - float64(img.Pix[o2+0]))
			hSum += math.Abs(float64(img.Pix[o1+1]) - float64(img.Pix[o2+1]))
			hSum += math.Abs(float64(img.Pix[o1+2]) - float64(img.Pix[o2+2]))
		}
	}
	for y := 0; y < h-1; y++ {
		row1 := y * img.Stride
		row2 := (y + 1) * img.Stride
		for x := range w {
			o1 := row1 + x*4
			o2 := row2 + x*4
			vSum += math.Abs(float64(img.Pix[o1+0]) - float64(img.Pix[o2+0]))
			vSum += math.Abs(float64(img.Pix[o1+1]) - float64(img.Pix[o2+1]))
			vSum += math.Abs(float64(img.Pix[o1+2]) - float64(img.Pix[o2+2]))
		}
	}
	return hSum / (3.0 * 255.0 * float64(h*(w-1))), vSum / (3.0 * 255.0 * float64((h-1)*w))
}
