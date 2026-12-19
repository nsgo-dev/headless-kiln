package mediatexthatch

import (
	"bytes"
	"image"
	"math"
	"path/filepath"
	"testing"
)

func TestTexStoneModes(t *testing.T) {
	for _, modeName := range ListTexStoneModes() {
		mode, err := ParseTexStoneMode(modeName)
		if err != nil {
			t.Fatalf("parse mode %q: %v", modeName, err)
		}
		opts := DefaultTexStoneOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Mode = mode
		img, rep, err := GenerateTexStone(opts)
		if err != nil {
			t.Fatalf("mode %q: %v", mode, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("mode %q: unexpected bounds %v", mode, img.Bounds())
		}
		if rep.Mode != string(mode) || rep.Preset != string(DefaultTexStonePreset) || rep.Scale != DefaultTexStoneScale || rep.HeightMap {
			t.Fatalf("mode %q: unexpected report %+v", mode, rep)
		}
		if rep.MeanLuminance <= 0 || rep.MeanLuminance >= 1 {
			t.Fatalf("mode %q: expected mean luminance in (0,1), got %v", mode, rep.MeanLuminance)
		}
		if rep.SeamlessEdgeDiff > 0.15 {
			t.Fatalf("mode %q: SeamlessEdgeDiff too high: %v", mode, rep.SeamlessEdgeDiff)
		}
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] != 255 {
				t.Fatalf("mode %q: expected opaque alpha 255, got %d", mode, img.Pix[i])
			}
		}
	}
}

func TestTexStonePresets(t *testing.T) {
	lumByPreset := make(map[string]float64)
	pixByPreset := make(map[string][]byte)
	for _, presetName := range ListTexStonePresets() {
		preset, err := ParseTexStonePreset(presetName)
		if err != nil {
			t.Fatalf("parse preset %q: %v", presetName, err)
		}
		opts := DefaultTexStoneOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Preset = preset
		img, rep, err := GenerateTexStone(opts)
		if err != nil {
			t.Fatalf("preset %q: %v", preset, err)
		}
		if rep.Preset != string(preset) {
			t.Fatalf("preset %q: report preset = %q", preset, rep.Preset)
		}
		lumByPreset[presetName] = rep.MeanLuminance
		pixByPreset[presetName] = append([]byte(nil), img.Pix...)
	}

	if lumByPreset["desert-ochre"] <= lumByPreset["obsidian-basalt"] {
		t.Fatalf("expected desert-ochre (%v) brighter than obsidian-basalt (%v)", lumByPreset["desert-ochre"], lumByPreset["obsidian-basalt"])
	}
	if bytes.Equal(pixByPreset["alpine-granite"], pixByPreset["red-canyon"]) {
		t.Fatalf("expected alpine-granite and red-canyon presets to produce distinct pixels")
	}
	if bytes.Equal(pixByPreset["limestone-cave"], pixByPreset["mossy-cliff"]) {
		t.Fatalf("expected limestone-cave and mossy-cliff presets to produce distinct pixels")
	}

	// Verify mossy-cliff defaults to 0.45 moss when MossSet is false, and respects explicit 0 when MossSet is true.
	pDefault, err := tstnResolveParams(TexStoneOptions{Preset: TexStonePresetMossyCliff})
	if err != nil {
		t.Fatalf("resolve mossy-cliff default: %v", err)
	}
	if math.Abs(pDefault.moss-DefaultTexStoneMossyCliffMoss) > 1e-9 {
		t.Fatalf("mossy-cliff default moss = %v, want %v", pDefault.moss, DefaultTexStoneMossyCliffMoss)
	}
	pZero, err := tstnResolveParams(TexStoneOptions{Preset: TexStonePresetMossyCliff, Moss: 0, MossSet: true})
	if err != nil {
		t.Fatalf("resolve mossy-cliff explicit zero: %v", err)
	}
	if pZero.moss != 0 {
		t.Fatalf("mossy-cliff explicit moss=0 got %v", pZero.moss)
	}
}

func TestTexStoneSeamlessEdges(t *testing.T) {
	for _, modeName := range ListTexStoneModes() {
		for _, scale := range []int{5, 6} {
			opts := DefaultTexStoneOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = TexStoneMode(modeName)
			opts.Scale = scale
			opts.Moss = 0.35
			opts.MossSet = true

			p, err := tstnResolveParams(opts)
			if err != nil {
				t.Fatalf("resolve %q scale=%d: %v", modeName, scale, err)
			}

			// Exact torus periodicity: f(0, v) == f(1, v) and f(u, 0) == f(u, 1).
			for i := range 32 {
				tc := (float64(i) + 0.5) / 32.0
				cL, hL := tstnEval(p, 0.0, tc)
				cR, hR := tstnEval(p, 1.0, tc)
				if math.Abs(hL-hR) > 1e-9 || math.Abs(cL[0]-cR[0]) > 1e-9 || math.Abs(cL[1]-cR[1]) > 1e-9 || math.Abs(cL[2]-cR[2]) > 1e-9 {
					t.Fatalf("mode %q scale=%d: horizontal periodicity broken at v=%.4f: left=(%v,%.6f) right=(%v,%.6f)", modeName, scale, tc, cL, hL, cR, hR)
				}
				cT, hT := tstnEval(p, tc, 0.0)
				cB, hB := tstnEval(p, tc, 1.0)
				if math.Abs(hT-hB) > 1e-9 || math.Abs(cT[0]-cB[0]) > 1e-9 || math.Abs(cT[1]-cB[1]) > 1e-9 || math.Abs(cT[2]-cB[2]) > 1e-9 {
					t.Fatalf("mode %q scale=%d: vertical periodicity broken at u=%.4f: top=(%v,%.6f) bottom=(%v,%.6f)", modeName, scale, tc, cT, hT, cB, hB)
				}
			}

			img, rep, err := GenerateTexStone(opts)
			if err != nil {
				t.Fatalf("mode %q scale=%d: %v", modeName, scale, err)
			}
			seamH, seamV := tstnSeamMAE(img)
			intH, intV := tstnTestInteriorMAE(img)
			if seamH > intH*2.2+0.02 {
				t.Fatalf("mode %q scale=%d: horizontal seam MAE %.4f exceeds interior %.4f", modeName, scale, seamH, intH)
			}
			if seamV > intV*2.2+0.02 {
				t.Fatalf("mode %q scale=%d: vertical seam MAE %.4f exceeds interior %.4f", modeName, scale, seamV, intV)
			}
			if rep.SeamlessEdgeDiff > 0.15 {
				t.Fatalf("mode %q scale=%d: SeamlessEdgeDiff %.4f too high", modeName, scale, rep.SeamlessEdgeDiff)
			}
		}
	}
}

func TestTexStoneHeightMapGrayscale(t *testing.T) {
	for _, modeName := range ListTexStoneModes() {
		opts := DefaultTexStoneOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Mode = TexStoneMode(modeName)
		opts.HeightMap = true

		img, rep, err := GenerateTexStone(opts)
		if err != nil {
			t.Fatalf("heightmap %q: %v", modeName, err)
		}
		if !rep.HeightMap {
			t.Fatalf("heightmap %q: report HeightMap should be true", modeName)
		}
		var minV, maxV uint8 = 255, 0
		for i := 0; i < len(img.Pix); i += 4 {
			r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if r != g || g != b {
				t.Fatalf("heightmap %q: non-grayscale pixel (%d,%d,%d)", modeName, r, g, b)
			}
			if a != 255 {
				t.Fatalf("heightmap %q: expected alpha 255, got %d", modeName, a)
			}
			if r < minV {
				minV = r
			}
			if r > maxV {
				maxV = r
			}
		}
		if int(maxV)-int(minV) < 40 {
			t.Fatalf("heightmap %q: expected dynamic relief range, got [%d, %d]", modeName, minV, maxV)
		}
	}
}

func TestTexStoneMossIncreasesGreen(t *testing.T) {
	for _, modeName := range ListTexStoneModes() {
		baseOpts := DefaultTexStoneOptions()
		baseOpts.Width = 64
		baseOpts.Height = 64
		baseOpts.Mode = TexStoneMode(modeName)
		baseOpts.Preset = TexStonePresetObsidianBasalt
		baseOpts.Moss = 0.0
		baseOpts.MossSet = true

		bareImg, _, err := GenerateTexStone(baseOpts)
		if err != nil {
			t.Fatalf("bare %q: %v", modeName, err)
		}

		mossOpts := baseOpts
		mossOpts.Moss = 0.75
		mossOpts.MossSet = true
		mossImg, _, err := GenerateTexStone(mossOpts)
		if err != nil {
			t.Fatalf("mossy %q: %v", modeName, err)
		}

		bareG, bareDom := tstnTestGreenStats(bareImg)
		mossG, mossDom := tstnTestGreenStats(mossImg)
		if mossG <= bareG {
			t.Fatalf("mode %q: expected moss to increase mean green channel (bare=%.4f, mossy=%.4f)", modeName, bareG, mossG)
		}
		if mossDom <= bareDom {
			t.Fatalf("mode %q: expected moss to increase green dominance G-(R+B)/2 (bare=%.4f, mossy=%.4f)", modeName, bareDom, mossDom)
		}
	}
}

func TestTexStoneDeterminism(t *testing.T) {
	opts := DefaultTexStoneOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Mode = TexStoneModeBasalt
	opts.Preset = TexStonePresetObsidianBasalt
	opts.Seed = 42

	img1, rep1, err := GenerateTexStone(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexStone(opts)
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
	img3, _, err := GenerateTexStone(opts)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seeds to produce different pixels")
	}
}

func TestTexStoneFileOutputAndZeroSharpness(t *testing.T) {
	opts := DefaultTexStoneOptions()
	opts.Width = 32
	opts.Height = 32
	opts.Sharpness = 0.0
	opts.SharpnessSet = true

	outPath := filepath.Join(t.TempDir(), "sub", "cliff.png")
	rep, err := GenerateTexStoneFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexStoneFile: %v", err)
	}
	if rep.Output != outPath || rep.Width != 32 || rep.Height != 32 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}

func TestTexStoneInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexStoneOptions)
	}{
		{"width too small", func(o *TexStoneOptions) { o.Width = 8 }},
		{"width too large", func(o *TexStoneOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexStoneOptions) { o.Height = 4 }},
		{"height too large", func(o *TexStoneOptions) { o.Height = 5000 }},
		{"bad mode", func(o *TexStoneOptions) { o.Mode = "magma" }},
		{"bad preset", func(o *TexStoneOptions) { o.Preset = "emerald" }},
		{"scale too small", func(o *TexStoneOptions) { o.Scale = 1 }},
		{"scale too large", func(o *TexStoneOptions) { o.Scale = 64 }},
		{"sharpness negative", func(o *TexStoneOptions) { o.Sharpness = -0.1; o.SharpnessSet = true }},
		{"sharpness too large", func(o *TexStoneOptions) { o.Sharpness = 1.5; o.SharpnessSet = true }},
		{"sharpness NaN", func(o *TexStoneOptions) { o.Sharpness = math.NaN(); o.SharpnessSet = true }},
		{"moss negative", func(o *TexStoneOptions) { o.Moss = -0.1; o.MossSet = true }},
		{"moss too large", func(o *TexStoneOptions) { o.Moss = 1.5; o.MossSet = true }},
		{"moss Inf", func(o *TexStoneOptions) { o.Moss = math.Inf(1); o.MossSet = true }},
	}

	for _, tc := range cases {
		opts := DefaultTexStoneOptions()
		opts.Width = 32
		opts.Height = 32
		tc.mod(&opts)
		if _, _, err := GenerateTexStone(opts); err == nil {
			t.Fatalf("%s: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexStoneFile("   ", DefaultTexStoneOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tstnTestGreenStats(img *image.NRGBA) (meanG, greenDom float64) {
	n := float64(img.Bounds().Dx() * img.Bounds().Dy())
	var sumG, sumDom float64
	for i := 0; i < len(img.Pix); i += 4 {
		r := float64(img.Pix[i+0]) / 255.0
		g := float64(img.Pix[i+1]) / 255.0
		b := float64(img.Pix[i+2]) / 255.0
		sumG += g
		sumDom += g - 0.5*(r+b)
	}
	return sumG / n, sumDom / n
}

func tstnTestInteriorMAE(img *image.NRGBA) (horiz, vert float64) {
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
