package mediatexspecaa

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexSlimeModesAndSeamlessTiling(t *testing.T) {
	modes := []TexSlimeMode{
		TexSlimeModeBubbles,
		TexSlimeModeVeins,
		TexSlimeModeSwamp,
		TexSlimeModeEctoplasm,
	}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexSlimeOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 3 // odd scale verifies exact integer periodicity
			opts.Phase = 0.37

			img, rep, err := GenerateTexSlime(opts)
			if err != nil {
				t.Fatalf("GenerateTexSlime(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Preset != string(TexSlimePresetToxicGreen) ||
				rep.Width != 128 || rep.Height != 128 || rep.Scale != 3 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MeanLuminance <= 0.02 || rep.MeanLuminance >= 0.98 {
				t.Fatalf("expected balanced MeanLuminance for %s, got %f", mode, rep.MeanLuminance)
			}

			// Verify exact mathematical periodicity at wrap boundaries u=0 vs u=1 and v=0 vs v=1.
			p, err := tslmResolve(opts)
			if err != nil {
				t.Fatalf("tslmResolve(%s): %v", mode, err)
			}
			for i := range 32 {
				tCoord := (float64(i) + 0.5) / 32.0
				a0, e0, h0 := tslmSample(0.0, tCoord, p)
				a1, e1, h1 := tslmSample(1.0, tCoord, p)
				if math.Abs(a0[0]-a1[0]) > 1e-12 || math.Abs(a0[1]-a1[1]) > 1e-12 || math.Abs(a0[2]-a1[2]) > 1e-12 ||
					math.Abs(e0-e1) > 1e-12 || math.Abs(h0-h1) > 1e-12 {
					t.Fatalf("%s horizontal periodicity mismatch at v=%f", mode, tCoord)
				}
				a0, e0, h0 = tslmSample(tCoord, 0.0, p)
				a1, e1, h1 = tslmSample(tCoord, 1.0, p)
				if math.Abs(a0[0]-a1[0]) > 1e-12 || math.Abs(a0[1]-a1[1]) > 1e-12 || math.Abs(a0[2]-a1[2]) > 1e-12 ||
					math.Abs(e0-e1) > 1e-12 || math.Abs(h0-h1) > 1e-12 {
					t.Fatalf("%s vertical periodicity mismatch at u=%f", mode, tCoord)
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom edges.
			hDiff, vDiff := tslmSeamMAE(img)

			interiorH := 0.0
			for x := range 127 {
				for y := range 128 {
					oA := y*img.Stride + x*4
					oB := y*img.Stride + (x+1)*4
					interiorH += math.Abs(float64(img.Pix[oA+0]) - float64(img.Pix[oB+0]))
					interiorH += math.Abs(float64(img.Pix[oA+1]) - float64(img.Pix[oB+1]))
					interiorH += math.Abs(float64(img.Pix[oA+2]) - float64(img.Pix[oB+2]))
				}
			}
			interiorH /= 3.0 * 255.0 * 128.0 * 127.0

			interiorV := 0.0
			for y := range 127 {
				for x := range 128 {
					oA := y*img.Stride + x*4
					oB := (y+1)*img.Stride + x*4
					interiorV += math.Abs(float64(img.Pix[oA+0]) - float64(img.Pix[oB+0]))
					interiorV += math.Abs(float64(img.Pix[oA+1]) - float64(img.Pix[oB+1]))
					interiorV += math.Abs(float64(img.Pix[oA+2]) - float64(img.Pix[oB+2]))
				}
			}
			interiorV /= 3.0 * 255.0 * 128.0 * 127.0

			if hDiff > interiorH*3.0+0.02 {
				t.Fatalf("%s horizontal seam discontinuity: edge=%f interior=%f", mode, hDiff, interiorH)
			}
			if vDiff > interiorV*3.0+0.02 {
				t.Fatalf("%s vertical seam discontinuity: edge=%f interior=%f", mode, vDiff, interiorV)
			}
			if rep.SeamlessEdgeDiff > 0.20 {
				t.Fatalf("%s report SeamlessEdgeDiff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexSlimePresetsDistinct(t *testing.T) {
	presets := []TexSlimePreset{
		TexSlimePresetToxicGreen,
		TexSlimePresetAlienPurple,
		TexSlimePresetSwampMurk,
		TexSlimePresetEctoCyan,
		TexSlimePresetAmberIchor,
	}
	seen := make([][]byte, 0, len(presets))
	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := DefaultTexSlimeOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Preset = preset
			img, rep, err := GenerateTexSlime(opts)
			if err != nil {
				t.Fatalf("GenerateTexSlime(%s): %v", preset, err)
			}
			if rep.Preset != string(preset) {
				t.Fatalf("unexpected preset in report: %+v", rep)
			}
			for _, prev := range seen {
				if bytes.Equal(prev, img.Pix) {
					t.Fatalf("preset %s produced identical pixels to another preset", preset)
				}
			}
			seen = append(seen, img.Pix)
		})
	}
}

func TestTexSlimePeriodicPhaseContinuity(t *testing.T) {
	for _, mode := range []TexSlimeMode{TexSlimeModeBubbles, TexSlimeModeVeins, TexSlimeModeSwamp, TexSlimeModeEctoplasm} {
		t.Run(string(mode), func(t *testing.T) {
			base := DefaultTexSlimeOptions()
			base.Width = 64
			base.Height = 64
			base.Mode = mode
			base.Phase = 0.0

			img0, rep0, err := GenerateTexSlime(base)
			if err != nil {
				t.Fatalf("phase 0: %v", err)
			}

			atOne := base
			atOne.Phase = 1.0
			img1, rep1, err := GenerateTexSlime(atOne)
			if err != nil {
				t.Fatalf("phase 1: %v", err)
			}
			if !bytes.Equal(img0.Pix, img1.Pix) || rep0 != rep1 {
				t.Fatalf("%s: expected phase=0.0 and phase=1.0 to match bit-for-bit", mode)
			}

			mid := base
			mid.Phase = 0.5
			imgMid, _, err := GenerateTexSlime(mid)
			if err != nil {
				t.Fatalf("phase 0.5: %v", err)
			}
			if bytes.Equal(img0.Pix, imgMid.Pix) {
				t.Fatalf("%s: expected phase=0.5 to animate differently from phase=0.0", mode)
			}

			// Verify smooth continuity approaching wrap boundary (phase=0.995 vs phase=0.0).
			nearWrap := base
			nearWrap.Phase = 0.995
			imgNear, _, err := GenerateTexSlime(nearWrap)
			if err != nil {
				t.Fatalf("phase 0.995: %v", err)
			}
			diffSum := 0.0
			for i := 0; i < len(img0.Pix); i += 4 {
				diffSum += math.Abs(float64(img0.Pix[i+0]) - float64(imgNear.Pix[i+0]))
				diffSum += math.Abs(float64(img0.Pix[i+1]) - float64(imgNear.Pix[i+1]))
				diffSum += math.Abs(float64(img0.Pix[i+2]) - float64(imgNear.Pix[i+2]))
			}
			mae := diffSum / (3.0 * 255.0 * float64(base.Width*base.Height))
			if mae > 0.05 {
				t.Fatalf("%s: phase wrap discontinuity between 0.995 and 0.0: mae=%f", mode, mae)
			}
		})
	}
}

func TestTexSlimeEmissiveOnly(t *testing.T) {
	for _, mode := range []TexSlimeMode{TexSlimeModeBubbles, TexSlimeModeVeins, TexSlimeModeSwamp, TexSlimeModeEctoplasm} {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexSlimeOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.EmissiveOnly = true

			img, rep, err := GenerateTexSlime(opts)
			if err != nil {
				t.Fatalf("GenerateTexSlime emissive (%s): %v", mode, err)
			}
			if !rep.EmissiveOnly || rep.HeightMap {
				t.Fatalf("unexpected flags in report: %+v", rep)
			}

			blackPixels := 0
			glowPixels := 0
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b := img.Pix[i+0], img.Pix[i+1], img.Pix[i+2]
				if r == 0 && g == 0 && b == 0 {
					blackPixels++
				} else if r > 100 || g > 100 || b > 100 {
					glowPixels++
				}
			}
			if blackPixels == 0 {
				t.Fatalf("%s emissive: expected pure black (#000000) background pixels", mode)
			}
			if glowPixels == 0 {
				t.Fatalf("%s emissive: expected bright glowing pixels", mode)
			}
		})
	}
}

func TestTexSlimeHeightMapGrayscale(t *testing.T) {
	for _, mode := range []TexSlimeMode{TexSlimeModeBubbles, TexSlimeModeVeins, TexSlimeModeSwamp, TexSlimeModeEctoplasm} {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexSlimeOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.HeightMap = true

			img, rep, err := GenerateTexSlime(opts)
			if err != nil {
				t.Fatalf("GenerateTexSlime heightmap (%s): %v", mode, err)
			}
			if !rep.HeightMap || rep.EmissiveOnly {
				t.Fatalf("unexpected flags in report: %+v", rep)
			}

			minVal := uint8(255)
			maxVal := uint8(0)
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b := img.Pix[i+0], img.Pix[i+1], img.Pix[i+2]
				if r != g || g != b {
					t.Fatalf("%s heightmap: non-grayscale pixel (%d, %d, %d)", mode, r, g, b)
				}
				if r < minVal {
					minVal = r
				}
				if r > maxVal {
					maxVal = r
				}
			}
			if int(maxVal)-int(minVal) < 60 {
				t.Fatalf("%s heightmap: expected meaningful height dynamic range, got [%d, %d]", mode, minVal, maxVal)
			}
		})
	}
}

func TestTexSlimeDeterminismAndFileOutput(t *testing.T) {
	opts := DefaultTexSlimeOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 42

	imgA, repA, err := GenerateTexSlime(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexSlime(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiff := opts
	optsDiff.Seed = 99
	imgC, _, err := GenerateTexSlime(optsDiff)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "slime.png")
	fileRep, err := GenerateTexSlimeFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexSlimeFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexSlimeInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexSlimeOptions)
	}{
		{"unknown-mode", func(o *TexSlimeOptions) { o.Mode = "ooze-invalid" }},
		{"unknown-preset", func(o *TexSlimeOptions) { o.Preset = "neon-invalid" }},
		{"width-small", func(o *TexSlimeOptions) { o.Width = 8 }},
		{"width-large", func(o *TexSlimeOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexSlimeOptions) { o.Height = 4 }},
		{"height-large", func(o *TexSlimeOptions) { o.Height = 5000 }},
		{"scale-small", func(o *TexSlimeOptions) { o.Scale = 1 }},
		{"scale-large", func(o *TexSlimeOptions) { o.Scale = 64 }},
		{"bubbles-neg", func(o *TexSlimeOptions) { o.Bubbles = -0.1; o.BubblesSet = true }},
		{"bubbles-high", func(o *TexSlimeOptions) { o.Bubbles = 1.5; o.BubblesSet = true }},
		{"bubbles-nan", func(o *TexSlimeOptions) { o.Bubbles = math.NaN(); o.BubblesSet = true }},
		{"phase-nan", func(o *TexSlimeOptions) { o.Phase = math.NaN() }},
		{"phase-inf", func(o *TexSlimeOptions) { o.Phase = math.Inf(1) }},
		{"emissive-and-heightmap", func(o *TexSlimeOptions) { o.EmissiveOnly = true; o.HeightMap = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexSlimeOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexSlime(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexSlimeFile("", DefaultTexSlimeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
