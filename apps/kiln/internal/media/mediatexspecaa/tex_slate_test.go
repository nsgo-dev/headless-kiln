package mediatexspecaa

import (
	"bytes"
	"image"
	"math"
	"path/filepath"
	"testing"
)

func TestTexSlateAllStylesAndModes(t *testing.T) {
	styles := ListTexSlateStyles()
	if len(styles) != 5 {
		t.Fatalf("expected 5 styles, got %d (%v)", len(styles), styles)
	}
	modes := ListTexSlateModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d (%v)", len(modes), modes)
	}

	styleRoughness := make(map[string]float64, len(styles))
	styleAlbedos := make(map[string][]byte, len(styles))

	for _, st := range styles {
		parsedStyle, err := ParseTexSlateStyle(st)
		if err != nil {
			t.Fatalf("ParseTexSlateStyle(%q): %v", st, err)
		}

		set, rep, err := GenerateTexSlateSet(TexSlateOptions{
			Width:        64,
			Height:       64,
			Style:        parsedStyle,
			Mode:         TexSlateAlbedo,
			Scale:        6,
			Sharpness:    0.7,
			SharpnessSet: true,
			Seed:         42,
		})
		if err != nil {
			t.Fatalf("GenerateTexSlateSet(%s): %v", st, err)
		}
		if rep.Width != 64 || rep.Height != 64 || rep.Style != st || rep.Mode != "albedo" || rep.Scale != 6 {
			t.Fatalf("unexpected report for %s: %+v", st, rep)
		}
		if rep.MeanHeight <= 0.05 || rep.MeanHeight >= 0.95 {
			t.Fatalf("style %s: unexpected mean height %.4f", st, rep.MeanHeight)
		}
		if rep.ShelfCoverage <= 0.1 || rep.ShelfCoverage >= 1.0 {
			t.Fatalf("style %s: unexpected shelf coverage %.4f", st, rep.ShelfCoverage)
		}
		if rep.SeamlessEdgeDiff > 0.12 {
			t.Fatalf("style %s: seam diff too high: %.4f", st, rep.SeamlessEdgeDiff)
		}

		// Verify all four maps are non-flat and grayscale maps have R==G==B.
		tsltAssertNonFlat(t, st+" albedo", set.Albedo)
		tsltAssertNonFlat(t, st+" height", set.Height)
		tsltAssertNonFlat(t, st+" roughness", set.Roughness)
		tsltAssertNonFlat(t, st+" mask", set.Mask)

		tsltAssertGrayscale(t, st+" height", set.Height)
		tsltAssertGrayscale(t, st+" roughness", set.Roughness)
		tsltAssertGrayscale(t, st+" mask", set.Mask)

		styleRoughness[st] = rep.MeanRoughness
		styleAlbedos[st] = append([]byte(nil), set.Albedo.Pix...)

		// Verify GenerateTexSlate matches each mode in the set.
		for _, m := range modes {
			parsedMode, err := ParseTexSlateMode(m)
			if err != nil {
				t.Fatalf("ParseTexSlateMode(%q): %v", m, err)
			}
			img, mRep, err := GenerateTexSlate(TexSlateOptions{
				Width:        64,
				Height:       64,
				Style:        parsedStyle,
				Mode:         parsedMode,
				Scale:        6,
				Sharpness:    0.7,
				SharpnessSet: true,
				Seed:         42,
			})
			if err != nil {
				t.Fatalf("GenerateTexSlate(%s, %s): %v", st, m, err)
			}
			if mRep.Mode != m {
				t.Fatalf("expected mode %s, got %s", m, mRep.Mode)
			}
			var want *image.NRGBA
			switch parsedMode {
			case TexSlateHeight:
				want = set.Height
			case TexSlateRoughness:
				want = set.Roughness
			case TexSlateMask:
				want = set.Mask
			default:
				want = set.Albedo
			}
			if !bytes.Equal(img.Pix, want.Pix) {
				t.Fatalf("style %s mode %s: GenerateTexSlate pixel mismatch vs GenerateTexSlateSet", st, m)
			}
		}
	}

	// Obsidian should be notably glossier (lower mean roughness) than cleaved slate, basalt, and shale.
	if styleRoughness["obsidian"] >= styleRoughness["cleaved"]-0.15 {
		t.Fatalf("expected obsidian roughness (%.4f) much lower than cleaved (%.4f)",
			styleRoughness["obsidian"], styleRoughness["cleaved"])
	}
	if styleRoughness["obsidian"] >= 0.40 {
		t.Fatalf("expected glossy obsidian mean roughness < 0.40, got %.4f", styleRoughness["obsidian"])
	}

	// All styles should produce distinct textures.
	for i := 0; i < len(styles); i++ {
		for j := i + 1; j < len(styles); j++ {
			if bytes.Equal(styleAlbedos[styles[i]], styleAlbedos[styles[j]]) {
				t.Fatalf("styles %s and %s produced identical albedo bytes", styles[i], styles[j])
			}
		}
	}
}

func TestTexSlateSeamlessWrap(t *testing.T) {
	// Verify strict 2D periodicity: evaluating at (u, v) and (u+1, v+1) matches exactly,
	// and edge-to-edge MAE at reasonable resolution is small across all styles.
	for _, st := range ListTexSlateStyles() {
		parsedStyle, _ := ParseTexSlateStyle(st)
		p, err := tsltResolveParams(TexSlateOptions{
			Width:        128,
			Height:       128,
			Style:        parsedStyle,
			Scale:        7, // odd scale tests even-row rounding on basalt and tiles
			Sharpness:    0.75,
			SharpnessSet: true,
			Seed:         9,
		})
		if err != nil {
			t.Fatalf("resolve %s: %v", st, err)
		}

		for _, uv := range [][2]float64{{0.0, 0.25}, {0.37, 0.0}, {0.0, 0.0}, {0.9999, 0.5}} {
			s0 := tsltEvalStyle(p, tsltWrap01(uv[0]), tsltWrap01(uv[1]))
			s1 := tsltEvalStyle(p, tsltWrap01(uv[0]+1.0), tsltWrap01(uv[1]+1.0))
			if math.Abs(s0.height-s1.height) > 1e-9 || math.Abs(s0.roughness-s1.roughness) > 1e-9 || math.Abs(s0.mask-s1.mask) > 1e-9 {
				t.Fatalf("style %s: periodic mismatch at %v: %+v vs %+v", st, uv, s0, s1)
			}
		}

		img, rep, err := GenerateTexSlate(TexSlateOptions{
			Width:        128,
			Height:       128,
			Style:        parsedStyle,
			Mode:         TexSlateHeight,
			Scale:        7,
			Sharpness:    0.75,
			SharpnessSet: true,
			Seed:         9,
		})
		if err != nil {
			t.Fatalf("generate %s: %v", st, err)
		}
		// Compare wrap edge MAE against interior adjacent-pixel MAE to ensure no seam spike.
		intMAE := tsltInteriorAdjMAE(img)
		if rep.SeamlessEdgeDiff > intMAE*1.6+0.02 || rep.SeamlessEdgeDiff > 0.16 {
			t.Fatalf("style %s heightmap seam MAE too high: edge=%.4f interior=%.4f", st, rep.SeamlessEdgeDiff, intMAE)
		}
	}
}

func TestTexSlateDeterminismAndParams(t *testing.T) {
	baseOpts := TexSlateOptions{
		Width:        48,
		Height:       48,
		Style:        TexSlateCleaved,
		Mode:         TexSlateAlbedo,
		Scale:        6,
		Sharpness:    0.7,
		SharpnessSet: true,
		Color1:       "#526070",
		Color2:       "232A33",
		Seed:         123,
	}

	img1, rep1, err := GenerateTexSlate(baseOpts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexSlate(baseOpts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output across identical runs")
	}
	if rep1.Color1 != "#526070" || rep1.Color2 != "#232A33" {
		t.Fatalf("unexpected normalized hex colors: %s, %s", rep1.Color1, rep1.Color2)
	}

	// Different seed changes output.
	diffSeed := baseOpts
	diffSeed.Seed = 456
	imgSeed, _, err := GenerateTexSlate(diffSeed)
	if err != nil {
		t.Fatalf("diff seed: %v", err)
	}
	if bytes.Equal(img1.Pix, imgSeed.Pix) {
		t.Fatalf("expected different seed to change pixels")
	}

	// Different scale changes output.
	diffScale := baseOpts
	diffScale.Scale = 12
	imgScale, _, err := GenerateTexSlate(diffScale)
	if err != nil {
		t.Fatalf("diff scale: %v", err)
	}
	if bytes.Equal(img1.Pix, imgScale.Pix) {
		t.Fatalf("expected different scale to change pixels")
	}

	// Explicit sharpness 0.0 vs 1.0 changes output.
	softOpts := baseOpts
	softOpts.Sharpness = 0.0
	softOpts.SharpnessSet = true
	imgSoft, repSoft, err := GenerateTexSlate(softOpts)
	if err != nil {
		t.Fatalf("soft sharpness: %v", err)
	}
	if repSoft.Sharpness != 0.0 {
		t.Fatalf("expected sharpness 0.0, got %v", repSoft.Sharpness)
	}
	sharpOpts := baseOpts
	sharpOpts.Sharpness = 1.0
	sharpOpts.SharpnessSet = true
	imgSharp, _, err := GenerateTexSlate(sharpOpts)
	if err != nil {
		t.Fatalf("high sharpness: %v", err)
	}
	if bytes.Equal(imgSoft.Pix, imgSharp.Pix) {
		t.Fatalf("expected sharpness 0.0 and 1.0 to differ")
	}
}

func TestTexSlateFilesAndValidation(t *testing.T) {
	dir := t.TempDir()
	outputs := TexSlateOutputs{
		Primary:   filepath.Join(dir, "slate_albedo.png"),
		Height:    filepath.Join(dir, "slate_height.png"),
		Roughness: filepath.Join(dir, "slate_rough.png"),
		Mask:      filepath.Join(dir, "slate_mask.png"),
	}

	rep, err := GenerateTexSlateFiles(outputs, TexSlateOptions{
		Width:        32,
		Height:       32,
		Style:        TexSlateBasalt,
		Mode:         TexSlateAlbedo,
		Scale:        4,
		Sharpness:    0.8,
		SharpnessSet: true,
		Seed:         7,
	})
	if err != nil {
		t.Fatalf("GenerateTexSlateFiles: %v", err)
	}
	if rep.Output != outputs.Primary || rep.HeightOutput != outputs.Height ||
		rep.RoughnessOutput != outputs.Roughness || rep.MaskOutput != outputs.Mask {
		t.Fatalf("unexpected file outputs in report: %+v", rep)
	}

	// Validation error cases.
	badCases := []struct {
		name string
		opts TexSlateOptions
	}{
		{"neg-width", TexSlateOptions{Width: -1, Height: 32}},
		{"huge-height", TexSlateOptions{Width: 32, Height: MaxTexSlateDim + 1}},
		{"bad-style", TexSlateOptions{Width: 32, Height: 32, Style: "granite"}},
		{"bad-mode", TexSlateOptions{Width: 32, Height: 32, Mode: "normal"}},
		{"neg-scale", TexSlateOptions{Width: 32, Height: 32, Scale: -2}},
		{"huge-scale", TexSlateOptions{Width: 32, Height: 32, Scale: MaxTexSlateScale + 1}},
		{"neg-sharpness", TexSlateOptions{Width: 32, Height: 32, Sharpness: -0.1, SharpnessSet: true}},
		{"high-sharpness", TexSlateOptions{Width: 32, Height: 32, Sharpness: 1.5, SharpnessSet: true}},
		{"nan-sharpness", TexSlateOptions{Width: 32, Height: 32, Sharpness: math.NaN(), SharpnessSet: true}},
		{"bad-color1", TexSlateOptions{Width: 32, Height: 32, Color1: "#12345"}},
		{"bad-color2", TexSlateOptions{Width: 32, Height: 32, Color2: "ZZZZZZ"}},
	}
	for _, tc := range badCases {
		if _, _, err := GenerateTexSlate(tc.opts); err == nil {
			t.Errorf("%s: expected validation error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexSlateFile("", DefaultTexSlateOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tsltAssertNonFlat(t *testing.T, label string, img *image.NRGBA) {
	t.Helper()
	if len(img.Pix) < 8 {
		return
	}
	r0, g0, b0 := img.Pix[0], img.Pix[1], img.Pix[2]
	for i := 4; i < len(img.Pix); i += 4 {
		if img.Pix[i] != r0 || img.Pix[i+1] != g0 || img.Pix[i+2] != b0 {
			return
		}
	}
	t.Fatalf("%s: image is completely flat (%d,%d,%d)", label, r0, g0, b0)
}

func tsltAssertGrayscale(t *testing.T, label string, img *image.NRGBA) {
	t.Helper()
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
			t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", label, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
		}
	}
}

func tsltInteriorAdjMAE(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 3 || h < 3 {
		return 0
	}
	hSum := 0.0
	for y := range h {
		o1 := y*img.Stride + (w/2)*4
		o2 := o1 + 4
		hSum += math.Abs(float64(img.Pix[o1+0])-float64(img.Pix[o2+0])) / 255.0
		hSum += math.Abs(float64(img.Pix[o1+1])-float64(img.Pix[o2+1])) / 255.0
		hSum += math.Abs(float64(img.Pix[o1+2])-float64(img.Pix[o2+2])) / 255.0
	}
	vSum := 0.0
	row1 := (h / 2) * img.Stride
	row2 := row1 + img.Stride
	for x := range w {
		o1 := row1 + x*4
		o2 := row2 + x*4
		vSum += math.Abs(float64(img.Pix[o1+0])-float64(img.Pix[o2+0])) / 255.0
		vSum += math.Abs(float64(img.Pix[o1+1])-float64(img.Pix[o2+1])) / 255.0
		vSum += math.Abs(float64(img.Pix[o1+2])-float64(img.Pix[o2+2])) / 255.0
	}
	return 0.5 * (hSum/float64(h*3) + vSum/float64(w*3))
}
