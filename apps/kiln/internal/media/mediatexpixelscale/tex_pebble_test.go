package mediatexpixelscale

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestGeneratePebbleAllPresetsAndSeamless(t *testing.T) {
	presets := []TexPebblePreset{
		TexPebblePresetRiver,
		TexPebblePresetZen,
		TexPebblePresetMosaic,
		TexPebblePresetBeach,
		TexPebblePresetStream,
	}

	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := DefaultTexPebbleOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Preset = preset
			opts.Seed = 42

			img, rep, err := GenerateTexPebble(opts)
			if err != nil {
				t.Fatalf("GenerateTexPebble(%s) failed: %v", preset, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("got bounds %v, want 128x128", img.Bounds())
			}
			if rep.Preset != string(preset) {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.PebbleCoverage <= 0.15 || rep.PebbleCoverage >= 0.995 {
				t.Fatalf("unexpected pebbleCoverage %.4f for %s", rep.PebbleCoverage, preset)
			}
			hSeam, vSeam := tpblSeamMAE(img)
			hMax, vMax := tpblMaxInteriorMAE(img)
			if hSeam > hMax+0.02 || vSeam > vMax+0.02 {
				t.Fatalf("preset %s seam discontinuity exceeds interior gradient: hSeam=%.4f (hMax=%.4f) vSeam=%.4f (vMax=%.4f)",
					preset, hSeam, hMax, vSeam, vMax)
			}
			if rep.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("preset %s reported SeamlessEdgeDiff=%.4f > 0.12", preset, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestGeneratePebbleAllModesAndPBRProperties(t *testing.T) {
	modes := []TexPebbleMode{
		TexPebbleModeAlbedo,
		TexPebbleModeNormal,
		TexPebbleModeRoughness,
		TexPebbleModeHeight,
		TexPebbleModeAO,
	}

	imgs := make(map[TexPebbleMode]*image.NRGBA, len(modes))

	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexPebbleOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Preset = TexPebblePresetRiver
			opts.Mode = mode
			opts.Seed = 17

			img, rep, err := GenerateTexPebble(opts)
			if err != nil {
				t.Fatalf("GenerateTexPebble(mode=%s) failed: %v", mode, err)
			}
			if rep.Mode != string(mode) {
				t.Fatalf("report mode=%q, want %q", rep.Mode, mode)
			}

			switch mode {
			case TexPebbleModeRoughness, TexPebbleModeHeight, TexPebbleModeAO:
				for i := 0; i < len(img.Pix); i += 4 {
					r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
					if r != g || g != b || a != 255 {
						t.Fatalf("mode %s pixel not opaque grayscale: (%d,%d,%d,%d)", mode, r, g, b, a)
					}
				}
			case TexPebbleModeNormal:
				var minZ uint8 = 255
				var maxLenErr float64
				for i := 0; i < len(img.Pix); i += 4 {
					nx := float64(img.Pix[i])/127.5 - 1.0
					ny := float64(img.Pix[i+1])/127.5 - 1.0
					nz := float64(img.Pix[i+2])/127.5 - 1.0
					if img.Pix[i+2] < minZ {
						minZ = img.Pix[i+2]
					}
					if img.Pix[i+3] != 255 {
						t.Fatalf("normal pixel alpha=%d, want 255", img.Pix[i+3])
					}
					length := math.Sqrt(nx*nx + ny*ny + nz*nz)
					if errLen := math.Abs(length - 1.0); errLen > maxLenErr {
						maxLenErr = errLen
					}
				}
				if minZ < 128 {
					t.Fatalf("tangent-space normal has Z < 128 (minZ=%d)", minZ)
				}
				if maxLenErr > 0.04 {
					t.Fatalf("normal vector length deviation too large: %.4f", maxLenErr)
				}
			}

			hSeam, vSeam := tpblSeamMAE(img)
			hMax, vMax := tpblMaxInteriorMAE(img)
			// For a strictly periodic texture, the border wrap difference must stay
			// within the natural interior 1-pixel column/row gradient envelope.
			if hSeam > hMax+0.02 || vSeam > vMax+0.02 {
				t.Fatalf("mode %s seam discontinuity exceeds interior gradient envelope: hSeam=%.4f (hMax=%.4f) vSeam=%.4f (vMax=%.4f)",
					mode, hSeam, hMax, vSeam, vMax)
			}
			imgs[mode] = img
		})
	}

	if imgs[TexPebbleModeHeight] == nil || imgs[TexPebbleModeAO] == nil {
		t.Fatalf("missing required mode outputs for dynamic range check")
	}

	// Verify height and AO dynamic range (pebble crowns vs recessed bed crevices).
	var minH, maxH uint8 = 255, 0
	var minAO, maxAO uint8 = 255, 0
	for i := 0; i < len(imgs[TexPebbleModeHeight].Pix); i += 4 {
		hv := imgs[TexPebbleModeHeight].Pix[i]
		if hv < minH {
			minH = hv
		}
		if hv > maxH {
			maxH = hv
		}
		av := imgs[TexPebbleModeAO].Pix[i]
		if av < minAO {
			minAO = av
		}
		if av > maxAO {
			maxAO = av
		}
	}
	if int(maxH)-int(minH) < 80 {
		t.Fatalf("height dynamic range too narrow: min=%d max=%d", minH, maxH)
	}
	if int(maxAO)-int(minAO) < 40 {
		t.Fatalf("AO dynamic range too narrow: min=%d max=%d", minAO, maxAO)
	}
}

func TestGeneratePebblePhysicalParameters(t *testing.T) {
	// Wetness should darken albedo and lower roughness.
	dryOpts := DefaultTexPebbleOptions()
	dryOpts.Width = 64
	dryOpts.Height = 64
	dryOpts.Preset = TexPebblePresetRiver
	dryOpts.Wetness = 0.0
	dryOpts.WetnessSet = true
	dryOpts.Seed = 21

	wetOpts := dryOpts
	wetOpts.Wetness = 0.95
	wetOpts.WetnessSet = true

	_, dryRep, err := GenerateTexPebble(dryOpts)
	if err != nil {
		t.Fatalf("dry run failed: %v", err)
	}
	_, wetRep, err := GenerateTexPebble(wetOpts)
	if err != nil {
		t.Fatalf("wet run failed: %v", err)
	}
	if wetRep.MeanRoughness >= dryRep.MeanRoughness-0.15 {
		t.Fatalf("expected wet roughness (%.4f) significantly lower than dry (%.4f)", wetRep.MeanRoughness, dryRep.MeanRoughness)
	}
	if wetRep.MeanLuminance >= dryRep.MeanLuminance-0.05 {
		t.Fatalf("expected wet albedo luminance (%.4f) darker than dry (%.4f)", wetRep.MeanLuminance, dryRep.MeanLuminance)
	}

	// Stream preset defaults to wetter/glossier than beach preset.
	streamOpts := DefaultTexPebbleOptions()
	streamOpts.Width = 64
	streamOpts.Height = 64
	streamOpts.Preset = TexPebblePresetStream
	beachOpts := streamOpts
	beachOpts.Preset = TexPebblePresetBeach

	_, streamRep, err := GenerateTexPebble(streamOpts)
	if err != nil {
		t.Fatalf("stream run failed: %v", err)
	}
	_, beachRep, err := GenerateTexPebble(beachOpts)
	if err != nil {
		t.Fatalf("beach run failed: %v", err)
	}
	if streamRep.MeanRoughness >= beachRep.MeanRoughness-0.20 {
		t.Fatalf("expected stream roughness (%.4f) significantly lower than beach (%.4f)", streamRep.MeanRoughness, beachRep.MeanRoughness)
	}

	// Higher density should increase pebble coverage.
	sparseOpts := dryOpts
	sparseOpts.Density = 0.25
	denseOpts := dryOpts
	denseOpts.Density = 0.95
	_, sparseRep, err := GenerateTexPebble(sparseOpts)
	if err != nil {
		t.Fatalf("sparse run failed: %v", err)
	}
	_, denseRep, err := GenerateTexPebble(denseOpts)
	if err != nil {
		t.Fatalf("dense run failed: %v", err)
	}
	if denseRep.PebbleCoverage <= sparseRep.PebbleCoverage+0.15 {
		t.Fatalf("expected dense coverage (%.4f) higher than sparse (%.4f)", denseRep.PebbleCoverage, sparseRep.PebbleCoverage)
	}

	// Higher groutDepth should reduce mean AO.
	shallowOpts := dryOpts
	shallowOpts.GroutDepth = 0.05
	shallowOpts.GroutDepthSet = true
	deepOpts := dryOpts
	deepOpts.GroutDepth = 0.95
	deepOpts.GroutDepthSet = true
	_, shallowRep, err := GenerateTexPebble(shallowOpts)
	if err != nil {
		t.Fatalf("shallow grout failed: %v", err)
	}
	_, deepRep, err := GenerateTexPebble(deepOpts)
	if err != nil {
		t.Fatalf("deep grout failed: %v", err)
	}
	if deepRep.MeanAO >= shallowRep.MeanAO-0.05 {
		t.Fatalf("expected deeper grout AO (%.4f) lower than shallow (%.4f)", deepRep.MeanAO, shallowRep.MeanAO)
	}
}

func TestGeneratePebbleDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexPebbleOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexPebblePresetZen
	opts.Seed = 12345

	a, _, err := GenerateTexPebble(opts)
	if err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	b, _, err := GenerateTexPebble(opts)
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("same seed produced non-deterministic output")
	}

	opts.Seed = 67890
	c, _, err := GenerateTexPebble(opts)
	if err != nil {
		t.Fatalf("different seed run failed: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatalf("different seeds produced identical output")
	}
}

func TestGeneratePebbleMultiMapFiles(t *testing.T) {
	dir := t.TempDir()
	out := TexPebbleOutputs{
		Primary:   filepath.Join(dir, "albedo.png"),
		Normal:    filepath.Join(dir, "normal.png"),
		Roughness: filepath.Join(dir, "roughness.png"),
		Height:    filepath.Join(dir, "height.png"),
		AO:        filepath.Join(dir, "ao.png"),
	}
	opts := DefaultTexPebbleOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexPebblePresetMosaic
	opts.Mode = TexPebbleModeAlbedo
	opts.Seed = 99

	rep, err := GenerateTexPebbleFiles(out, opts)
	if err != nil {
		t.Fatalf("GenerateTexPebbleFiles failed: %v", err)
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

	// Companion normal and AO maps must match direct mode generation byte-for-byte.
	maps, _, err := GenerateTexPebbleSet(opts, true, true, true, true, true)
	if err != nil {
		t.Fatalf("GenerateTexPebbleSet failed: %v", err)
	}
	nOpts := opts
	nOpts.Mode = TexPebbleModeNormal
	directN, _, err := GenerateTexPebble(nOpts)
	if err != nil {
		t.Fatalf("direct normal failed: %v", err)
	}
	if !bytes.Equal(maps.Normal.Pix, directN.Pix) {
		t.Fatalf("companion normal map differs from direct normal mode")
	}
	aoOpts := opts
	aoOpts.Mode = TexPebbleModeAO
	directAO, _, err := GenerateTexPebble(aoOpts)
	if err != nil {
		t.Fatalf("direct ao failed: %v", err)
	}
	if !bytes.Equal(maps.AO.Pix, directAO.Pix) {
		t.Fatalf("companion AO map differs from direct AO mode")
	}
}

func TestGeneratePebbleValidation(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexPebbleOptions)
	}{
		{"negative-width", func(o *TexPebbleOptions) { o.Width = -1 }},
		{"huge-width", func(o *TexPebbleOptions) { o.Width = MaxTexPebbleDim + 1 }},
		{"negative-height", func(o *TexPebbleOptions) { o.Height = -4 }},
		{"bad-preset", func(o *TexPebbleOptions) { o.Preset = "gravel" }},
		{"bad-mode", func(o *TexPebbleOptions) { o.Mode = "metallic" }},
		{"scale-too-small", func(o *TexPebbleOptions) { o.Scale = 0.05 }},
		{"scale-too-large", func(o *TexPebbleOptions) { o.Scale = 10.0 }},
		{"scale-nan", func(o *TexPebbleOptions) { o.Scale = math.NaN() }},
		{"density-too-small", func(o *TexPebbleOptions) { o.Density = 0.01 }},
		{"density-too-large", func(o *TexPebbleOptions) { o.Density = 1.5 }},
		{"roundness-negative", func(o *TexPebbleOptions) { o.Roundness = -0.1; o.RoundnessSet = true }},
		{"roundness-too-large", func(o *TexPebbleOptions) { o.Roundness = 1.2; o.RoundnessSet = true }},
		{"wetness-negative", func(o *TexPebbleOptions) { o.Wetness = -0.1; o.WetnessSet = true }},
		{"wetness-inf", func(o *TexPebbleOptions) { o.Wetness = math.Inf(1); o.WetnessSet = true }},
		{"color-variation-negative", func(o *TexPebbleOptions) { o.ColorVariation = -0.2; o.ColorVariationSet = true }},
		{"grout-depth-too-large", func(o *TexPebbleOptions) { o.GroutDepth = 1.5; o.GroutDepthSet = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexPebbleOptions()
			opts.Width = 32
			opts.Height = 32
			tc.edit(&opts)
			if _, _, err := GenerateTexPebble(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexPebbleFiles(TexPebbleOutputs{}, DefaultTexPebbleOptions()); err == nil {
		t.Fatalf("expected error for empty primary output path")
	}
}

func tpblMaxInteriorMAE(img *image.NRGBA) (hMax, vMax float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	for x := 0; x < w-1; x++ {
		colSum := 0.0
		for y := 0; y < h; y++ {
			o0 := img.PixOffset(b.Min.X+x, b.Min.Y+y)
			o1 := img.PixOffset(b.Min.X+x+1, b.Min.Y+y)
			for c := range 3 {
				colSum += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[o1+c]))
			}
		}
		mae := colSum / (float64(h) * 3.0 * 255.0)
		if mae > hMax {
			hMax = mae
		}
	}

	for y := 0; y < h-1; y++ {
		rowSum := 0.0
		for x := 0; x < w; x++ {
			o0 := img.PixOffset(b.Min.X+x, b.Min.Y+y)
			o1 := img.PixOffset(b.Min.X+x, b.Min.Y+y+1)
			for c := range 3 {
				rowSum += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[o1+c]))
			}
		}
		mae := rowSum / (float64(w) * 3.0 * 255.0)
		if mae > vMax {
			vMax = mae
		}
	}
	return hMax, vMax
}
