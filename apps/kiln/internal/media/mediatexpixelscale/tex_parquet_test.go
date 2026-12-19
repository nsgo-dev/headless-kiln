package mediatexpixelscale

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexParquetAllPatternsAndModes(t *testing.T) {
	patterns := ListTexParquetPatterns()
	if len(patterns) != 5 {
		t.Fatalf("expected 5 parquet patterns, got %d (%v)", len(patterns), patterns)
	}
	modes := ListTexParquetModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 parquet modes, got %d (%v)", len(modes), modes)
	}

	albedoHashes := make(map[string]string, len(patterns))

	for _, pat := range patterns {
		t.Run(pat, func(t *testing.T) {
			opts := DefaultTexParquetOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Pattern = pat
			opts.Scale = 2

			maps, report, err := GenerateTexParquetSet(opts)
			if err != nil {
				t.Fatalf("GenerateTexParquetSet(%s): %v", pat, err)
			}
			if report.Pattern != pat || report.Width != 64 || report.Height != 64 || report.Scale != 2 {
				t.Fatalf("unexpected report metadata: %+v", report)
			}
			if report.SeamCoverage <= 0.01 || report.SeamCoverage >= 0.65 {
				t.Fatalf("pattern %s seam coverage out of expected range: %f", pat, report.SeamCoverage)
			}
			if report.MeanLuminance <= 0.05 || report.MeanLuminance >= 0.95 {
				t.Fatalf("pattern %s mean luminance out of expected range: %f", pat, report.MeanLuminance)
			}
			if report.MeanRoughness <= 0.10 || report.MeanRoughness >= 0.90 {
				t.Fatalf("pattern %s mean roughness out of expected range: %f", pat, report.MeanRoughness)
			}

			// Verify all 4 maps are non-flat and grayscale maps have R==G==B, A==255.
			for _, tc := range []struct {
				name      string
				img       []byte
				grayscale bool
			}{
				{"albedo", maps.Albedo.Pix, false},
				{"height", maps.Height.Pix, true},
				{"roughness", maps.Roughness.Pix, true},
				{"mask", maps.Mask.Pix, true},
			} {
				minV, maxV := uint8(255), uint8(0)
				for i := 0; i < len(tc.img); i += 4 {
					r, g, b, a := tc.img[i], tc.img[i+1], tc.img[i+2], tc.img[i+3]
					if a != 255 {
						t.Fatalf("%s/%s pixel alpha=%d, want 255", pat, tc.name, a)
					}
					if tc.grayscale && (r != g || g != b) {
						t.Fatalf("%s/%s not grayscale: (%d,%d,%d)", pat, tc.name, r, g, b)
					}
					if r < minV {
						minV = r
					}
					if r > maxV {
						maxV = r
					}
				}
				if int(maxV)-int(minV) < 30 {
					t.Fatalf("%s/%s has too little contrast: min=%d max=%d", pat, tc.name, minV, maxV)
				}
			}

			// Verify GenerateTexParquet matches each mode of GenerateTexParquetSet byte-for-byte.
			for _, mode := range modes {
				mOpts := opts
				mOpts.Mode = mode
				img, _, err := GenerateTexParquet(mOpts)
				if err != nil {
					t.Fatalf("GenerateTexParquet(%s, %s): %v", pat, mode, err)
				}
				var want []byte
				switch mode {
				case TexParquetModeAlbedo:
					want = maps.Albedo.Pix
				case TexParquetModeHeight:
					want = maps.Height.Pix
				case TexParquetModeRoughness:
					want = maps.Roughness.Pix
				case TexParquetModeMask:
					want = maps.Mask.Pix
				}
				if !bytes.Equal(img.Pix, want) {
					t.Fatalf("GenerateTexParquet(%s, %s) did not match GenerateTexParquetSet", pat, mode)
				}
			}

			sig := string(maps.Albedo.Pix)
			if prev, exists := albedoHashes[sig]; exists {
				t.Fatalf("pattern %s produced identical output to %s", pat, prev)
			}
			albedoHashes[sig] = pat
		})
	}
}

func TestTexParquetSeamlessWrapContinuity(t *testing.T) {
	const scale = 3
	for _, pat := range ListTexParquetPatterns() {
		t.Run(pat, func(t *testing.T) {
			// Exact mathematical periodicity across X and Y tile periods.
			for i := 0; i < 37; i++ {
				su := (float64(i) + 0.37) / 37.0 * float64(scale)
				for j := 0; j < 37; j++ {
					sv := (float64(j) + 0.61) / 37.0 * float64(scale)
					base := tpqtSamplePattern(pat, su, sv, scale)
					wrapX := tpqtSamplePattern(pat, su+float64(scale), sv, scale)
					wrapY := tpqtSamplePattern(pat, su, sv+float64(scale), scale)
					if base.pieceID != wrapX.pieceID || math.Abs(base.edgeDist-wrapX.edgeDist) > 1e-9 ||
						math.Abs(base.grainU-wrapX.grainU) > 1e-9 || math.Abs(base.grainV-wrapX.grainV) > 1e-9 {
						t.Fatalf("%s X-wrap mismatch at (%.3f, %.3f): base=%+v wrapX=%+v", pat, su, sv, base, wrapX)
					}
					if base.pieceID != wrapY.pieceID || math.Abs(base.edgeDist-wrapY.edgeDist) > 1e-9 ||
						math.Abs(base.grainU-wrapY.grainU) > 1e-9 || math.Abs(base.grainV-wrapY.grainV) > 1e-9 {
						t.Fatalf("%s Y-wrap mismatch at (%.3f, %.3f): base=%+v wrapY=%+v", pat, su, sv, base, wrapY)
					}
				}
			}

			// Visual border continuity check on rendered heightmap.
			opts := DefaultTexParquetOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Pattern = pat
			opts.Mode = TexParquetModeHeight
			opts.Scale = scale
			img, _, err := GenerateTexParquet(opts)
			if err != nil {
				t.Fatalf("GenerateTexParquet(%s): %v", pat, err)
			}

			var seamDiffX, seamDiffY float64
			for y := 0; y < opts.Height; y++ {
				l := img.NRGBAAt(0, y).R
				r := img.NRGBAAt(opts.Width-1, y).R
				seamDiffX += math.Abs(float64(l) - float64(r))
			}
			for x := 0; x < opts.Width; x++ {
				top := img.NRGBAAt(x, 0).R
				bot := img.NRGBAAt(x, opts.Height-1).R
				seamDiffY += math.Abs(float64(top) - float64(bot))
			}
			meanDiffX := seamDiffX / float64(opts.Height)
			meanDiffY := seamDiffY / float64(opts.Width)

			// Compare wrap border gradient against interior 1-pixel gradient.
			var interiorX, interiorY float64
			for y := 0; y < opts.Height; y++ {
				for x := 0; x < opts.Width-1; x++ {
					interiorX += math.Abs(float64(img.NRGBAAt(x, y).R) - float64(img.NRGBAAt(x+1, y).R))
				}
			}
			for y := 0; y < opts.Height-1; y++ {
				for x := 0; x < opts.Width; x++ {
					interiorY += math.Abs(float64(img.NRGBAAt(x, y).R) - float64(img.NRGBAAt(x, y+1).R))
				}
			}
			meanIntX := interiorX / float64(opts.Height*(opts.Width-1))
			meanIntY := interiorY / float64((opts.Height-1)*opts.Width)
			if meanDiffX > meanIntX*1.35+4.0 || meanDiffY > meanIntY*1.35+4.0 {
				t.Fatalf("%s border discontinuity exceeds interior gradient: wrap=(%.2f, %.2f) interior=(%.2f, %.2f)",
					pat, meanDiffX, meanDiffY, meanIntX, meanIntY)
			}
		})
	}
}

func TestTexParquetGlossAndDeterminism(t *testing.T) {
	base := DefaultTexParquetOptions()
	base.Width = 64
	base.Height = 64
	base.Pattern = TexParquetPatternHerringbone
	base.Mode = TexParquetModeRoughness
	base.Seed = 77

	matteOpts := base
	matteOpts.Gloss = 0.05
	matteImg, matteRep, err := GenerateTexParquet(matteOpts)
	if err != nil {
		t.Fatalf("matte GenerateTexParquet: %v", err)
	}

	glossOpts := base
	glossOpts.Gloss = 0.95
	glossImg, glossRep, err := GenerateTexParquet(glossOpts)
	if err != nil {
		t.Fatalf("gloss GenerateTexParquet: %v", err)
	}

	if !(glossRep.MeanRoughness < matteRep.MeanRoughness-0.25) {
		t.Fatalf("expected high gloss roughness (%.4f) to be substantially lower than matte (%.4f)",
			glossRep.MeanRoughness, matteRep.MeanRoughness)
	}
	if bytes.Equal(matteImg.Pix, glossImg.Pix) {
		t.Fatalf("expected matte and glossy roughness maps to differ")
	}

	// Determinism check: same seed => byte-identical; different seed => different.
	alb1Opts := DefaultTexParquetOptions()
	alb1Opts.Width = 48
	alb1Opts.Height = 48
	alb1Opts.Pattern = TexParquetPatternChevron
	alb1Opts.Seed = 123
	imgA, repA, err := GenerateTexParquet(alb1Opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	imgB, repB, err := GenerateTexParquet(alb1Opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output for identical seed")
	}

	alb2Opts := alb1Opts
	alb2Opts.Seed = 999
	imgC, _, err := GenerateTexParquet(alb2Opts)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seed to produce different albedo pixels")
	}
}

func TestTexParquetFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "albedo.png")
	outHeight := filepath.Join(dir, "maps", "height.png")
	outRough := filepath.Join(dir, "maps", "roughness.png")
	outMask := filepath.Join(dir, "maps", "mask.png")

	opts := DefaultTexParquetOptions()
	opts.Width = 48
	opts.Height = 48
	opts.Pattern = TexParquetPatternStar
	opts.OutHeight = outHeight
	opts.OutRoughness = outRough
	opts.OutMask = outMask

	rep, err := GenerateTexParquetFile(outAlbedo, opts)
	if err != nil {
		t.Fatalf("GenerateTexParquetFile: %v", err)
	}
	if rep.Output != outAlbedo || rep.HeightOutput != outHeight || rep.RoughOutput != outRough || rep.MaskOutput != outMask {
		t.Fatalf("unexpected multi-map report paths: %+v", rep)
	}
	for _, p := range []string{outAlbedo, outHeight, outRough, outMask} {
		info, err := os.Stat(p)
		if err != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty PNG at %s (err=%v)", p, err)
		}
	}
}

func TestTexParquetValidationErrors(t *testing.T) {
	dir := t.TempDir()
	valid := DefaultTexParquetOptions()
	valid.Width = 32
	valid.Height = 32

	badCases := []struct {
		name   string
		mutate func(*TexParquetOptions)
	}{
		{"width too small", func(o *TexParquetOptions) { o.Width = 4 }},
		{"width too large", func(o *TexParquetOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexParquetOptions) { o.Height = 8 }},
		{"height too large", func(o *TexParquetOptions) { o.Height = 5000 }},
		{"unknown pattern", func(o *TexParquetOptions) { o.Pattern = "parquet99" }},
		{"unknown mode", func(o *TexParquetOptions) { o.Mode = "specular" }},
		{"scale too large", func(o *TexParquetOptions) { o.Scale = 99 }},
		{"negative scale", func(o *TexParquetOptions) { o.Scale = -1 }},
		{"gap too small", func(o *TexParquetOptions) { o.Gap = 0.001 }},
		{"gap too large", func(o *TexParquetOptions) { o.Gap = 0.2 }},
		{"gap NaN", func(o *TexParquetOptions) { o.Gap = math.NaN() }},
		{"gloss negative", func(o *TexParquetOptions) { o.Gloss = -0.1 }},
		{"gloss > 1", func(o *TexParquetOptions) { o.Gloss = 1.5 }},
		{"bad color1", func(o *TexParquetOptions) { o.Color1 = "not-a-color" }},
		{"bad color2", func(o *TexParquetOptions) { o.Color2 = "#12345" }},
		{"bad gap-color", func(o *TexParquetOptions) { o.GapColor = "#ZZZZZZ" }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			o := valid
			tc.mutate(&o)
			if _, _, err := GenerateTexParquet(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexParquetFile("", valid); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := GenerateTexParquetFile(filepath.Join(dir, "ok.png"), valid); err != nil {
		t.Fatalf("unexpected error for valid options: %v", err)
	}
}
