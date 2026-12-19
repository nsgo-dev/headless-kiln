package mediatexmagic

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexKnitAllStylesAndModes(t *testing.T) {
	styles := ListTexKnitStyles()
	if len(styles) != 5 {
		t.Fatalf("expected 5 styles, got %d", len(styles))
	}
	modes := ListTexKnitModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d", len(modes))
	}

	styleRough := make(map[string]float64, len(styles))
	styleImgs := make(map[string]*image.NRGBA, len(styles))

	for _, sName := range styles {
		style, err := ParseTexKnitStyle(sName)
		if err != nil {
			t.Fatalf("ParseTexKnitStyle(%q): %v", sName, err)
		}
		for _, mName := range modes {
			mode, err := ParseTexKnitMode(mName)
			if err != nil {
				t.Fatalf("ParseTexKnitMode(%q): %v", mName, err)
			}
			opts := DefaultTexKnitOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Style = style
			opts.Mode = mode
			opts.Rows = 8
			opts.Cols = 8

			maps, report, err := GenerateTexKnit(opts)
			if err != nil {
				t.Fatalf("GenerateTexKnit(style=%s, mode=%s): %v", style, mode, err)
			}
			if report.Width != 64 || report.Height != 64 {
				t.Fatalf("unexpected report dims %dx%d", report.Width, report.Height)
			}
			if report.Style != string(style) || report.Mode != string(mode) {
				t.Fatalf("unexpected style/mode %s/%s", report.Style, report.Mode)
			}
			if maps.Primary == nil || maps.Albedo == nil || maps.Height == nil || maps.Roughness == nil || maps.Mask == nil {
				t.Fatalf("style=%s mode=%s: nil map returned", style, mode)
			}
			if maps.Primary.Bounds().Dx() != 64 || maps.Primary.Bounds().Dy() != 64 {
				t.Fatalf("unexpected image bounds %v", maps.Primary.Bounds())
			}

			switch mode {
			case TexKnitModeAlbedo:
				if maps.Primary != maps.Albedo {
					t.Fatalf("primary map mismatch for albedo")
				}
				styleRough[sName] = report.MeanRoughness
				styleImgs[sName] = maps.Albedo
			case TexKnitModeHeight:
				if maps.Primary != maps.Height {
					t.Fatalf("primary map mismatch for height")
				}
				tkntAssertGrayscaleOpaque(t, maps.Primary, sName+"/height")
			case TexKnitModeRoughness:
				if maps.Primary != maps.Roughness {
					t.Fatalf("primary map mismatch for roughness")
				}
				tkntAssertGrayscaleOpaque(t, maps.Primary, sName+"/roughness")
			case TexKnitModeMask:
				if maps.Primary != maps.Mask {
					t.Fatalf("primary map mismatch for mask")
				}
				tkntAssertGrayscaleOpaque(t, maps.Primary, sName+"/mask")
			}

			if report.YarnCoverage <= 0.35 || report.YarnCoverage >= 0.999 {
				t.Fatalf("style=%s mode=%s: unexpected yarn coverage %.4f", style, mode, report.YarnCoverage)
			}
			if report.MeanHeight <= 0.1 || report.MeanHeight >= 0.95 {
				t.Fatalf("style=%s mode=%s: unexpected mean height %.4f", style, mode, report.MeanHeight)
			}
			if tkntImageStdDev(maps.Height) < 8.0 {
				t.Fatalf("style=%s: heightmap is too flat (stddev=%.2f)", style, tkntImageStdDev(maps.Height))
			}
		}
	}

	// Verify wool styles are ultra-matte (~0.90+) while wicker is noticeably smoother (~0.55).
	for _, wool := range []string{"stockinette", "rib", "cable", "nordic"} {
		if styleRough[wool] < 0.84 {
			t.Fatalf("wool style %s too glossy: meanRoughness=%.4f", wool, styleRough[wool])
		}
		if styleRough["wicker"] >= styleRough[wool]-0.20 {
			t.Fatalf("expected wicker (%.4f) to be significantly smoother than %s (%.4f)",
				styleRough["wicker"], wool, styleRough[wool])
		}
	}
	if styleRough["wicker"] < 0.42 || styleRough["wicker"] > 0.72 {
		t.Fatalf("unexpected wicker meanRoughness=%.4f", styleRough["wicker"])
	}

	// Verify all 5 styles produce visually distinct albedos.
	for i := 0; i < len(styles); i++ {
		for j := i + 1; j < len(styles); j++ {
			if bytes.Equal(styleImgs[styles[i]].Pix, styleImgs[styles[j]].Pix) {
				t.Fatalf("styles %s and %s produced identical albedo", styles[i], styles[j])
			}
		}
	}
}

func TestTexKnitSeamlessWrap(t *testing.T) {
	// Test both even and odd stitch grid counts to verify exact toroidal periodicity.
	grids := [][2]int{{16, 16}, {13, 15}}
	for _, sName := range ListTexKnitStyles() {
		style, _ := ParseTexKnitStyle(sName)
		for _, g := range grids {
			opts := DefaultTexKnitOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Style = style
			opts.Cols = g[0]
			opts.Rows = g[1]
			p, err := tkntResolveParams(opts)
			if err != nil {
				t.Fatalf("tkntResolveParams(%s %v): %v", sName, g, err)
			}
			// Exact mathematical periodicity: f(u+1, v) == f(u, v) and f(u, v+1) == f(u, v).
			for i := 0; i < 16; i++ {
				u := (float64(i) + 0.37) / 16.0
				v := (float64(i*7%16) + 0.23) / 16.0
				s0 := tkntEval(p, u, v)
				sU := tkntEval(p, u+1.0, v)
				sV := tkntEval(p, u, v+1.0)
				if math.Abs(s0.height-sU.height) > 1e-9 || math.Abs(s0.height-sV.height) > 1e-9 {
					t.Fatalf("style=%s grid=%v non-periodic height at (%.3f,%.3f): %.6f vs %.6f / %.6f",
						sName, g, u, v, s0.height, sU.height, sV.height)
				}
				if math.Abs(s0.albedo.r-sU.albedo.r) > 1e-9 || math.Abs(s0.albedo.r-sV.albedo.r) > 1e-9 {
					t.Fatalf("style=%s grid=%v non-periodic albedo at (%.3f,%.3f)", sName, g, u, v)
				}
			}

			_, report, err := GenerateTexKnit(opts)
			if err != nil {
				t.Fatalf("GenerateTexKnit(%s %v): %v", sName, g, err)
			}
			maxSeam := 0.12
			if style == TexKnitNordic {
				// High-contrast 2-color Fair-Isle stitches intentionally switch colors across stitch boundaries.
				maxSeam = 0.22
			}
			if report.SeamlessEdgeDiff > maxSeam {
				t.Fatalf("style=%s grid=%v seam MAE too high: %.4f (max %.2f)", sName, g, report.SeamlessEdgeDiff, maxSeam)
			}
		}
	}
}

func TestTexKnitFuzzAndColorEffects(t *testing.T) {
	base := DefaultTexKnitOptions()
	base.Width = 64
	base.Height = 64
	base.Style = TexKnitStockinette
	base.Fuzz = 0.0

	fuzzy := base
	fuzzy.Fuzz = 0.85

	mBase, rBase, err := GenerateTexKnit(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}
	mFuzz, rFuzz, err := GenerateTexKnit(fuzzy)
	if err != nil {
		t.Fatalf("fuzzy: %v", err)
	}
	if bytes.Equal(mBase.Albedo.Pix, mFuzz.Albedo.Pix) {
		t.Fatalf("expected -fuzz 0 vs 0.85 to change albedo")
	}
	if bytes.Equal(mBase.Height.Pix, mFuzz.Height.Pix) {
		t.Fatalf("expected -fuzz 0 vs 0.85 to change height")
	}
	if rFuzz.MeanRoughness <= rBase.MeanRoughness {
		t.Fatalf("expected higher fuzz to increase wool roughness (base=%.4f fuzzy=%.4f)",
			rBase.MeanRoughness, rFuzz.MeanRoughness)
	}

	// Verify nordic 2-color Fair-Isle pattern uses both color1 and color2 prominently.
	n1 := DefaultTexKnitOptions()
	n1.Width = 64
	n1.Height = 64
	n1.Style = TexKnitNordic
	n1.Color1 = "#203060"
	n1.Color2 = "#f5f0e0"
	n2 := n1
	n2.Color2 = "#203060"
	mn1, rn1, err := GenerateTexKnit(n1)
	if err != nil {
		t.Fatalf("nordic1: %v", err)
	}
	mn2, rn2, err := GenerateTexKnit(n2)
	if err != nil {
		t.Fatalf("nordic2: %v", err)
	}
	if bytes.Equal(mn1.Albedo.Pix, mn2.Albedo.Pix) {
		t.Fatalf("expected changing color2 to alter nordic Fair-Isle pattern")
	}
	if rn1.MeanLuminance <= rn2.MeanLuminance+0.05 {
		t.Fatalf("expected bright color2 to raise nordic luminance (%.4f vs %.4f)",
			rn1.MeanLuminance, rn2.MeanLuminance)
	}
}

func TestTexKnitDeterminism(t *testing.T) {
	opts := DefaultTexKnitOptions()
	opts.Width = 48
	opts.Height = 48
	opts.Style = TexKnitCable
	opts.Seed = 42

	m1, r1, err := GenerateTexKnit(opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	m2, r2, err := GenerateTexKnit(opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) || !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
		t.Fatalf("expected identical output for same seed")
	}
	if r1 != r2 {
		t.Fatalf("expected identical report for same seed: %+v vs %+v", r1, r2)
	}

	opts.Seed = 99
	m3, _, err := GenerateTexKnit(opts)
	if err != nil {
		t.Fatalf("run 3: %v", err)
	}
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatalf("expected different seeds to produce different yarn variation")
	}
}

func TestTexKnitFileAndCompanionMaps(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "sweater_albedo.png")
	outHeight := filepath.Join(dir, "maps", "sweater_height.png")
	outRough := filepath.Join(dir, "maps", "sweater_rough.png")
	outMask := filepath.Join(dir, "maps", "sweater_mask.png")

	opts := DefaultTexKnitOptions()
	opts.Width = 48
	opts.Height = 32
	opts.Style = TexKnitNordic
	opts.OutHeight = outHeight
	opts.OutRoughness = outRough
	opts.OutMask = outMask

	report, err := GenerateTexKnitFile(outAlbedo, opts)
	if err != nil {
		t.Fatalf("GenerateTexKnitFile: %v", err)
	}
	if report.Output != outAlbedo || report.OutHeight != outHeight || report.OutRoughness != outRough || report.OutMask != outMask {
		t.Fatalf("unexpected report paths: %+v", report)
	}
	for _, p := range []string{outAlbedo, outHeight, outRough, outMask} {
		img := tkntDecodePNG(t, p)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 32 {
			t.Fatalf("%s: expected 48x32, got %v", p, img.Bounds())
		}
	}
}

func TestTexKnitValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexKnitOptions)
	}{
		{"width too small", func(o *TexKnitOptions) { o.Width = 4 }},
		{"height too large", func(o *TexKnitOptions) { o.Height = 8192 }},
		{"bad style", func(o *TexKnitOptions) { o.Style = "denim" }},
		{"bad mode", func(o *TexKnitOptions) { o.Mode = "metallic" }},
		{"rows too small", func(o *TexKnitOptions) { o.Rows = 1 }},
		{"cols too large", func(o *TexKnitOptions) { o.Cols = 256 }},
		{"fuzz negative", func(o *TexKnitOptions) { o.Fuzz = -0.1 }},
		{"fuzz over 1", func(o *TexKnitOptions) { o.Fuzz = 1.5 }},
		{"fuzz NaN", func(o *TexKnitOptions) { o.Fuzz = math.NaN() }},
		{"bad color1", func(o *TexKnitOptions) { o.Color1 = "not-hex" }},
		{"bad color2", func(o *TexKnitOptions) { o.Color2 = "#12345" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexKnitOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mod(&opts)
			if _, _, err := GenerateTexKnit(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexKnitFile("   ", DefaultTexKnitOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := os.Stat(filepath.Join(t.TempDir(), "nonexistent.png")); !os.IsNotExist(err) {
		t.Fatalf("unexpected file")
	}
}

func tkntDecodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png %s: %v", path, err)
	}
	return img
}

func tkntAssertGrayscaleOpaque(t *testing.T, img *image.NRGBA, label string) {
	t.Helper()
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
		if r != g || g != b || a != 255 {
			t.Fatalf("%s: expected opaque grayscale pixel, got (%d,%d,%d,%d)", label, r, g, b, a)
		}
	}
}

func tkntImageStdDev(img *image.NRGBA) float64 {
	n := float64(len(img.Pix) / 4)
	if n == 0 {
		return 0
	}
	sum := 0.0
	for i := 0; i < len(img.Pix); i += 4 {
		sum += float64(img.Pix[i])
	}
	mean := sum / n
	varSum := 0.0
	for i := 0; i < len(img.Pix); i += 4 {
		d := float64(img.Pix[i]) - mean
		varSum += d * d
	}
	return math.Sqrt(varSum / n)
}
