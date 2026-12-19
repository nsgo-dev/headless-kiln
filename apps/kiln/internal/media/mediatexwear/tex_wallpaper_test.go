package mediatexwear

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexWallpaperAllPatternsAndModes(t *testing.T) {
	patterns := ListTexWallpaperPatterns()
	modes := ListTexWallpaperModes()
	if len(patterns) != 5 {
		t.Fatalf("expected 5 patterns, got %d (%v)", len(patterns), patterns)
	}
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d (%v)", len(modes), modes)
	}

	albedoByPattern := make(map[string][]byte, len(patterns))
	for _, patStr := range patterns {
		pat, err := ParseTexWallpaperPattern(patStr)
		if err != nil {
			t.Fatalf("parse pattern %q: %v", patStr, err)
		}
		for _, modeStr := range modes {
			mode, err := ParseTexWallpaperMode(modeStr)
			if err != nil {
				t.Fatalf("parse mode %q: %v", modeStr, err)
			}
			opts := DefaultTexWallpaperOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Pattern = pat
			opts.Mode = mode
			opts.Scale = 4
			opts.Seed = 7

			img, report, err := GenerateTexWallpaper(opts)
			if err != nil {
				t.Fatalf("generate pattern=%s mode=%s: %v", pat, mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("pattern=%s mode=%s: unexpected bounds %v", pat, mode, img.Bounds())
			}
			if report.Pattern != string(pat) || report.Mode != string(mode) || report.Scale != 4 {
				t.Fatalf("pattern=%s mode=%s: unexpected report %+v", pat, mode, report)
			}
			if report.ContrastStdDev <= 0.005 {
				t.Fatalf("pattern=%s mode=%s: expected non-flat contrast, got %v", pat, mode, report.ContrastStdDev)
			}
			if report.MotifFraction <= 0.05 || report.MotifFraction >= 0.95 {
				t.Fatalf("pattern=%s mode=%s: unexpected motif fraction %v", pat, mode, report.MotifFraction)
			}

			if mode != TexWallpaperModeAlbedo {
				twlpAssertGrayscale(t, img, patStr+"/"+modeStr)
			} else {
				albedoByPattern[patStr] = append([]byte(nil), img.Pix...)
			}
		}
	}

	for i := 0; i < len(patterns); i++ {
		for j := i + 1; j < len(patterns); j++ {
			if bytes.Equal(albedoByPattern[patterns[i]], albedoByPattern[patterns[j]]) {
				t.Fatalf("patterns %s and %s produced identical images", patterns[i], patterns[j])
			}
		}
	}
}

func TestTexWallpaperSeamlessWrapContinuity(t *testing.T) {
	for _, patStr := range ListTexWallpaperPatterns() {
		pat, err := ParseTexWallpaperPattern(patStr)
		if err != nil {
			t.Fatalf("parse pattern %q: %v", patStr, err)
		}
		opts := DefaultTexWallpaperOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Pattern = pat
		opts.Scale = 4
		opts.Age = 0.65
		opts.Seed = 13

		p, err := twlpResolveParams(opts)
		if err != nil {
			t.Fatalf("resolve %s: %v", pat, err)
		}

		// Exact mathematical periodicity on [0, 1)^2, including aged stains and grain.
		for _, v := range []float64{0.02, 0.25, 0.5, 0.77, 0.98} {
			for _, u := range []float64{0.01, 0.31, 0.63, 0.95} {
				s0 := twlpEval(p, u, v)
				su := twlpEval(p, u+1.0, v)
				sv := twlpEval(p, u, v+1.0)
				suv := twlpEval(p, u-1.0, v+2.0)
				if !twlpSamplesClose(s0, su) || !twlpSamplesClose(s0, sv) || !twlpSamplesClose(s0, suv) {
					t.Fatalf("pattern=%s periodicity mismatch at (%.2f,%.2f): %+v vs %+v / %+v / %+v", pat, u, v, s0, su, sv, suv)
				}
			}
		}

		_, report, err := GenerateTexWallpaper(opts)
		if err != nil {
			t.Fatalf("generate %s: %v", pat, err)
		}
		if report.HorizSeamMAE > 0.15 || report.VertSeamMAE > 0.15 {
			t.Fatalf("pattern=%s excessive wrap seam MAE: horiz=%.4f vert=%.4f", pat, report.HorizSeamMAE, report.VertSeamMAE)
		}
	}
}

func TestTexWallpaperDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexWallpaperOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexWallpaperDamask
	opts.Age = 0.5
	opts.Seed = 42

	img1, rep1, err := GenerateTexWallpaper(opts)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	img2, rep2, err := GenerateTexWallpaper(opts)
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output for identical seed")
	}

	opts.Seed = 99
	img3, _, err := GenerateTexWallpaper(opts)
	if err != nil {
		t.Fatalf("third generate: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce different output")
	}
}

func TestTexWallpaperAgeWeatheringEffect(t *testing.T) {
	fresh := DefaultTexWallpaperOptions()
	fresh.Width = 96
	fresh.Height = 96
	fresh.Pattern = TexWallpaperArtDeco
	fresh.Age = 0.0
	fresh.Seed = 17
	fresh.OutHeight = "h"
	fresh.OutRoughness = "r"
	fresh.OutMetallic = "m"

	aged := fresh
	aged.Age = 0.85

	freshMaps, _, err := GenerateTexWallpaperMaps(fresh)
	if err != nil {
		t.Fatalf("fresh maps: %v", err)
	}
	agedMaps, _, err := GenerateTexWallpaperMaps(aged)
	if err != nil {
		t.Fatalf("aged maps: %v", err)
	}

	if bytes.Equal(freshMaps.Primary.Pix, agedMaps.Primary.Pix) {
		t.Fatalf("expected -age to alter albedo")
	}
	if bytes.Equal(freshMaps.Height.Pix, agedMaps.Height.Pix) {
		t.Fatalf("expected -age to alter height")
	}
	if bytes.Equal(freshMaps.Roughness.Pix, agedMaps.Roughness.Pix) {
		t.Fatalf("expected -age to alter roughness")
	}
	if bytes.Equal(freshMaps.Metallic.Pix, agedMaps.Metallic.Pix) {
		t.Fatalf("expected -age to alter metallic")
	}

	// Aging should dull foil sheen (lower mean metallic) and increase surface roughness.
	if twlpMeanGray(agedMaps.Roughness) <= twlpMeanGray(freshMaps.Roughness) {
		t.Fatalf("expected aged wallpaper to be rougher: fresh=%.4f aged=%.4f",
			twlpMeanGray(freshMaps.Roughness), twlpMeanGray(agedMaps.Roughness))
	}
	if twlpMeanGray(agedMaps.Metallic) >= twlpMeanGray(freshMaps.Metallic) {
		t.Fatalf("expected aged wallpaper to have lower metallic sheen: fresh=%.4f aged=%.4f",
			twlpMeanGray(freshMaps.Metallic), twlpMeanGray(agedMaps.Metallic))
	}
}

func TestTexWallpaperPBRChannelSeparation(t *testing.T) {
	opts := DefaultTexWallpaperOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Pattern = TexWallpaperDamask
	opts.Age = 0.0
	opts.Seed = 3

	p, err := twlpResolveParams(opts)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	var bgH, bgR, bgM, bgN float64
	var mfH, mfR, mfM, mfN float64
	for y := range 96 {
		v := (float64(y) + 0.5) / 96.0
		for x := range 96 {
			u := (float64(x) + 0.5) / 96.0
			s := twlpEval(p, u, v)
			if s.motifMask > 0.7 {
				mfH += s.height
				mfR += s.roughness
				mfM += s.metallic
				mfN += 1
			} else if s.motifMask < 0.1 {
				bgH += s.height
				bgR += s.roughness
				bgM += s.metallic
				bgN += 1
			}
		}
	}
	if mfN == 0 || bgN == 0 {
		t.Fatalf("expected both motif and paper samples, got motif=%v bg=%v", mfN, bgN)
	}

	if mfH/mfN <= bgH/bgN+0.15 {
		t.Fatalf("expected embossed motif higher than paper: motif=%.3f bg=%.3f", mfH/mfN, bgH/bgN)
	}
	if mfR/mfN >= bgR/bgN-0.25 {
		t.Fatalf("expected satin/foil motif smoother than matte paper: motif=%.3f bg=%.3f", mfR/mfN, bgR/bgN)
	}
	if mfM/mfN <= bgM/bgN+0.25 {
		t.Fatalf("expected embossed motif more metallic than paper: motif=%.3f bg=%.3f", mfM/mfN, bgM/bgN)
	}
}

func TestTexWallpaperFileAndAuxiliaryMaps(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "wall_albedo.png")
	outHeight := filepath.Join(dir, "wall_height.png")
	outRough := filepath.Join(dir, "wall_rough.png")
	outMetal := filepath.Join(dir, "wall_metal.png")

	opts := DefaultTexWallpaperOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexWallpaperSeigaiha
	opts.Mode = TexWallpaperModeAlbedo
	opts.Scale = 3
	opts.Age = 0.25
	opts.Seed = 11
	opts.OutHeight = outHeight
	opts.OutRoughness = outRough
	opts.OutMetallic = outMetal

	report, err := GenerateTexWallpaperFile(outAlbedo, opts)
	if err != nil {
		t.Fatalf("GenerateTexWallpaperFile: %v", err)
	}
	if report.Output != outAlbedo || report.OutHeight != outHeight || report.OutRoughness != outRough || report.OutMetallic != outMetal {
		t.Fatalf("unexpected report paths: %+v", report)
	}

	for _, p := range []string{outAlbedo, outHeight, outRough, outMetal} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatalf("expected output file %s: %v", p, err)
		}
		if info.Size() == 0 {
			t.Fatalf("empty output file %s", p)
		}
	}

	// Verify auxiliary height map matches generating directly in height mode.
	optsHeight := opts
	optsHeight.Mode = TexWallpaperModeHeight
	optsHeight.OutHeight = ""
	optsHeight.OutRoughness = ""
	optsHeight.OutMetallic = ""
	directHeight, _, err := GenerateTexWallpaper(optsHeight)
	if err != nil {
		t.Fatalf("direct height: %v", err)
	}
	loadedHeight := twlpReadPNG(t, outHeight)
	if !bytes.Equal(directHeight.Pix, loadedHeight.Pix) {
		t.Fatalf("auxiliary height PNG does not match direct height mode output")
	}
}

func TestTexWallpaperValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexWallpaperOptions)
	}{
		{"negative width", func(o *TexWallpaperOptions) { o.Width = -1 }},
		{"huge width", func(o *TexWallpaperOptions) { o.Width = MaxTexWallpaperDim + 1 }},
		{"negative height", func(o *TexWallpaperOptions) { o.Height = -4 }},
		{"bad pattern", func(o *TexWallpaperOptions) { o.Pattern = "floral" }},
		{"bad mode", func(o *TexWallpaperOptions) { o.Mode = "specular" }},
		{"negative scale", func(o *TexWallpaperOptions) { o.Scale = -2 }},
		{"huge scale", func(o *TexWallpaperOptions) { o.Scale = MaxTexWallpaperScale + 1 }},
		{"negative age", func(o *TexWallpaperOptions) { o.Age = -0.1 }},
		{"age over 1", func(o *TexWallpaperOptions) { o.Age = 1.2 }},
		{"age NaN", func(o *TexWallpaperOptions) { o.Age = math.NaN() }},
		{"bad bg-color", func(o *TexWallpaperOptions) { o.BgColor = "not-a-color" }},
		{"bad pattern-color", func(o *TexWallpaperOptions) { o.PatternColor = "#12345" }},
	}

	for _, tc := range cases {
		opts := DefaultTexWallpaperOptions()
		opts.Width = 32
		opts.Height = 32
		tc.mutate(&opts)
		if _, _, err := GenerateTexWallpaper(opts); err == nil {
			t.Fatalf("case %q: expected validation error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexWallpaperFile("", DefaultTexWallpaperOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func twlpAssertGrayscale(t *testing.T, img *image.NRGBA, label string) {
	t.Helper()
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
			t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", label, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
		}
		if img.Pix[i+3] != 255 {
			t.Fatalf("%s: expected opaque alpha 255, got %d", label, img.Pix[i+3])
		}
	}
}

func twlpSamplesClose(a, b twlpSample) bool {
	const eps = 1e-9
	return math.Abs(a.albedo[0]-b.albedo[0]) <= eps &&
		math.Abs(a.albedo[1]-b.albedo[1]) <= eps &&
		math.Abs(a.albedo[2]-b.albedo[2]) <= eps &&
		math.Abs(a.height-b.height) <= eps &&
		math.Abs(a.roughness-b.roughness) <= eps &&
		math.Abs(a.metallic-b.metallic) <= eps &&
		math.Abs(a.motifMask-b.motifMask) <= eps
}

func twlpReadPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if nrgba, ok := src.(*image.NRGBA); ok {
		return nrgba
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

func twlpMeanGray(img *image.NRGBA) float64 {
	sum := 0.0
	n := len(img.Pix) / 4
	for i := 0; i < len(img.Pix); i += 4 {
		sum += float64(img.Pix[i]) / 255.0
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}
