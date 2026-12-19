package mediaexr

import (
	"bytes"
	"image"
	"math"
	"path/filepath"
	"testing"
)

func TestTexCobblePatterns(t *testing.T) {
	pixByPattern := make(map[string][]byte)
	for _, patName := range ListTexCobblePatterns() {
		pat, err := ParseTexCobblePattern(patName)
		if err != nil {
			t.Fatalf("parse pattern %q: %v", patName, err)
		}
		opts := DefaultTexCobbleOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Pattern = pat
		img, rep, err := GenerateTexCobble(opts)
		if err != nil {
			t.Fatalf("pattern %q: %v", pat, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("pattern %q: unexpected bounds %v", pat, img.Bounds())
		}
		if rep.Pattern != string(pat) || rep.Preset != string(DefaultTexCobblePreset) || rep.Scale != DefaultTexCobbleScale || rep.HeightMap {
			t.Fatalf("pattern %q: unexpected report %+v", pat, rep)
		}
		if rep.MeanLuminance <= 0 || rep.MeanLuminance >= 1 {
			t.Fatalf("pattern %q: expected mean luminance in (0,1), got %v", pat, rep.MeanLuminance)
		}
		if rep.MortarFraction <= 0.01 || rep.MortarFraction >= 0.85 {
			t.Fatalf("pattern %q: expected realistic mortar fraction, got %v", pat, rep.MortarFraction)
		}
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] != 255 {
				t.Fatalf("pattern %q: expected opaque alpha 255, got %d", pat, img.Pix[i])
			}
		}
		pixByPattern[patName] = append([]byte(nil), img.Pix...)
	}

	if bytes.Equal(pixByPattern["cobble"], pixByPattern["flagstone"]) {
		t.Fatalf("expected cobble and flagstone to produce distinct pixels")
	}
	if bytes.Equal(pixByPattern["sett"], pixByPattern["ashlar"]) {
		t.Fatalf("expected sett and ashlar to produce distinct pixels")
	}
}

func TestTexCobblePresets(t *testing.T) {
	lumByPreset := make(map[string]float64)
	pixByPreset := make(map[string][]byte)
	for _, presetName := range ListTexCobblePresets() {
		preset, err := ParseTexCobblePreset(presetName)
		if err != nil {
			t.Fatalf("parse preset %q: %v", presetName, err)
		}
		opts := DefaultTexCobbleOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Preset = preset
		img, rep, err := GenerateTexCobble(opts)
		if err != nil {
			t.Fatalf("preset %q: %v", preset, err)
		}
		if rep.Preset != string(preset) {
			t.Fatalf("preset %q: report preset = %q", preset, rep.Preset)
		}
		lumByPreset[presetName] = rep.MeanLuminance
		pixByPreset[presetName] = append([]byte(nil), img.Pix...)
	}

	if lumByPreset["roman-travertine"] <= lumByPreset["basalt-wet"] {
		t.Fatalf("expected roman-travertine (%v) brighter than basalt-wet (%v)", lumByPreset["roman-travertine"], lumByPreset["basalt-wet"])
	}
	if lumByPreset["sandstone"] <= lumByPreset["dungeon-slate"] {
		t.Fatalf("expected sandstone (%v) brighter than dungeon-slate (%v)", lumByPreset["sandstone"], lumByPreset["dungeon-slate"])
	}
	if bytes.Equal(pixByPreset["granite"], pixByPreset["mossy-ruin"]) {
		t.Fatalf("expected granite and mossy-ruin presets to produce distinct pixels")
	}

	// mossy-ruin defaults to moss=0.55 when MossSet is false, and respects explicit Moss=0 when MossSet is true.
	ruinDefault := DefaultTexCobbleOptions()
	ruinDefault.Width = 48
	ruinDefault.Height = 48
	ruinDefault.Preset = TexCobblePresetMossyRuin
	pDefault, err := tcblResolve(ruinDefault)
	if err != nil {
		t.Fatalf("resolve mossy-ruin default: %v", err)
	}
	if math.Abs(pDefault.moss-DefaultTexCobbleMossyRuin) > 1e-9 {
		t.Fatalf("expected mossy-ruin default moss=%v, got %v", DefaultTexCobbleMossyRuin, pDefault.moss)
	}

	ruinNoMoss := ruinDefault
	ruinNoMoss.Moss = 0
	ruinNoMoss.MossSet = true
	pNoMoss, err := tcblResolve(ruinNoMoss)
	if err != nil {
		t.Fatalf("resolve mossy-ruin explicit 0 moss: %v", err)
	}
	if pNoMoss.moss != 0 {
		t.Fatalf("expected mossy-ruin explicit moss=0, got %v", pNoMoss.moss)
	}
}

func TestTexCobbleSeamlessEdges(t *testing.T) {
	scales := []int{5, 6} // verify both odd and even scales wrap identically
	for _, patName := range ListTexCobblePatterns() {
		for _, scale := range scales {
			opts := DefaultTexCobbleOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Pattern = TexCobblePattern(patName)
			opts.Scale = scale
			opts.Moss = 0.4
			opts.MossSet = true

			p, err := tcblResolve(opts)
			if err != nil {
				t.Fatalf("resolve %q scale=%d: %v", patName, scale, err)
			}

			// Exact torus periodicity: f(0, v) == f(1, v) and f(u, 0) == f(u, 1).
			for i := range 32 {
				tc := (float64(i) + 0.5) / 32.0
				sL := tcblEval(p, 0.0, tc)
				sR := tcblEval(p, 1.0, tc)
				if math.Abs(sL.height-sR.height) > 1e-9 ||
					math.Abs(sL.color[0]-sR.color[0]) > 1e-9 ||
					math.Abs(sL.color[1]-sR.color[1]) > 1e-9 ||
					math.Abs(sL.color[2]-sR.color[2]) > 1e-9 {
					t.Fatalf("pattern %q scale=%d: horizontal periodicity broken at v=%.4f: L=%+v R=%+v", patName, scale, tc, sL, sR)
				}
				sT := tcblEval(p, tc, 0.0)
				sB := tcblEval(p, tc, 1.0)
				if math.Abs(sT.height-sB.height) > 1e-9 ||
					math.Abs(sT.color[0]-sB.color[0]) > 1e-9 ||
					math.Abs(sT.color[1]-sB.color[1]) > 1e-9 ||
					math.Abs(sT.color[2]-sB.color[2]) > 1e-9 {
					t.Fatalf("pattern %q scale=%d: vertical periodicity broken at u=%.4f: T=%+v B=%+v", patName, scale, tc, sT, sB)
				}
			}

			img, rep, err := GenerateTexCobble(opts)
			if err != nil {
				t.Fatalf("pattern %q scale=%d: %v", patName, scale, err)
			}

			seamH, seamV := tcblTestEdgeMAE(img)
			interiorH, interiorV := tcblTestInteriorMAE(img)
			if seamH > interiorH*2.2+0.025 {
				t.Fatalf("pattern %q scale=%d: horizontal seam MAE %.4f exceeds interior step %.4f", patName, scale, seamH, interiorH)
			}
			if seamV > interiorV*2.2+0.025 {
				t.Fatalf("pattern %q scale=%d: vertical seam MAE %.4f exceeds interior step %.4f", patName, scale, seamV, interiorV)
			}
			if rep.SeamlessEdgeDiff < 0 || rep.SeamlessEdgeDiff > 0.25 {
				t.Fatalf("pattern %q scale=%d: unexpected SeamlessEdgeDiff %v", patName, scale, rep.SeamlessEdgeDiff)
			}
		}
	}
}

func TestTexCobbleHeightMapGrayscale(t *testing.T) {
	for _, patName := range ListTexCobblePatterns() {
		opts := DefaultTexCobbleOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Pattern = TexCobblePattern(patName)
		opts.HeightMap = true

		img, rep, err := GenerateTexCobble(opts)
		if err != nil {
			t.Fatalf("heightmap %q: %v", patName, err)
		}
		if !rep.HeightMap {
			t.Fatalf("heightmap %q: report HeightMap should be true", patName)
		}
		p, err := tcblResolve(opts)
		if err != nil {
			t.Fatalf("resolve %q: %v", patName, err)
		}

		var stoneSum, mortarSum float64
		var stoneN, mortarN int
		invW := 1.0 / float64(opts.Width)
		invH := 1.0 / float64(opts.Height)

		for y := range opts.Height {
			v := (float64(y) + 0.5) * invH
			for x := range opts.Width {
				u := (float64(x) + 0.5) * invW
				off := y*img.Stride + x*4
				r, g, b, a := img.Pix[off], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3]
				if r != g || g != b {
					t.Fatalf("heightmap %q: non-grayscale pixel (%d,%d,%d)", patName, r, g, b)
				}
				if a != 255 {
					t.Fatalf("heightmap %q: expected alpha 255, got %d", patName, a)
				}
				s := tcblEval(p, u, v)
				if s.mortarMask >= 0.5 {
					mortarSum += float64(r)
					mortarN++
				} else if s.mortarMask <= 0.1 {
					stoneSum += float64(r)
					stoneN++
				}
			}
		}
		if stoneN == 0 || mortarN == 0 {
			t.Fatalf("heightmap %q: expected both stone and mortar samples (stone=%d mortar=%d)", patName, stoneN, mortarN)
		}
		if stoneSum/float64(stoneN) <= mortarSum/float64(mortarN)+25.0 {
			t.Fatalf("heightmap %q: expected stones (%.1f) brighter than mortar (%.1f)",
				patName, stoneSum/float64(stoneN), mortarSum/float64(mortarN))
		}
	}
}

func TestTexCobbleMossIncreasesGreenInMortar(t *testing.T) {
	dryOpts := DefaultTexCobbleOptions()
	dryOpts.Width = 64
	dryOpts.Height = 64
	dryOpts.Pattern = TexCobblePatternCobble
	dryOpts.Preset = TexCobblePresetGranite
	dryOpts.Moss = 0.0
	dryOpts.MossSet = true

	mossyOpts := dryOpts
	mossyOpts.Moss = 0.85

	dryImg, _, err := GenerateTexCobble(dryOpts)
	if err != nil {
		t.Fatalf("dry cobble: %v", err)
	}
	mossyImg, _, err := GenerateTexCobble(mossyOpts)
	if err != nil {
		t.Fatalf("mossy cobble: %v", err)
	}
	pDry, err := tcblResolve(dryOpts)
	if err != nil {
		t.Fatalf("resolve dry: %v", err)
	}

	var dryGreenSum, mossyGreenSum float64
	var dryGreenExcess, mossyGreenExcess float64
	var mortarCount int
	invW := 1.0 / float64(dryOpts.Width)
	invH := 1.0 / float64(dryOpts.Height)

	for y := range dryOpts.Height {
		v := (float64(y) + 0.5) * invH
		for x := range dryOpts.Width {
			u := (float64(x) + 0.5) * invW
			if tcblEval(pDry, u, v).mortarMask < 0.5 {
				continue
			}
			off := y*dryImg.Stride + x*4
			dr, dg, db := float64(dryImg.Pix[off]), float64(dryImg.Pix[off+1]), float64(dryImg.Pix[off+2])
			mr, mg, mb := float64(mossyImg.Pix[off]), float64(mossyImg.Pix[off+1]), float64(mossyImg.Pix[off+2])
			dryGreenSum += dg
			mossyGreenSum += mg
			dryGreenExcess += dg - 0.5*(dr+db)
			mossyGreenExcess += mg - 0.5*(mr+mb)
			mortarCount++
		}
	}

	if mortarCount == 0 {
		t.Fatalf("expected mortar pixels to sample")
	}
	if mossyGreenSum/float64(mortarCount) <= dryGreenSum/float64(mortarCount)+8.0 {
		t.Fatalf("expected moss to increase green channel in mortar: dry=%.2f mossy=%.2f",
			dryGreenSum/float64(mortarCount), mossyGreenSum/float64(mortarCount))
	}
	if mossyGreenExcess/float64(mortarCount) <= dryGreenExcess/float64(mortarCount)+10.0 {
		t.Fatalf("expected moss to increase green dominance in mortar: dry=%.2f mossy=%.2f",
			dryGreenExcess/float64(mortarCount), mossyGreenExcess/float64(mortarCount))
	}
}

func TestTexCobbleDeterminism(t *testing.T) {
	opts := DefaultTexCobbleOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexCobblePatternAshlar
	opts.Preset = TexCobblePresetDungeonSlate
	opts.Seed = 42

	img1, rep1, err := GenerateTexCobble(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexCobble(opts)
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
	img3, _, err := GenerateTexCobble(opts)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seeds to produce different pixels")
	}
}

func TestTexCobbleFileOutput(t *testing.T) {
	opts := DefaultTexCobbleOptions()
	opts.Width = 32
	opts.Height = 32
	opts.Pattern = TexCobblePatternSett
	opts.Preset = TexCobblePresetBasaltWet

	outPath := filepath.Join(t.TempDir(), "sub", "cobble.png")
	rep, err := GenerateTexCobbleFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexCobbleFile: %v", err)
	}
	if rep.Output != outPath || rep.Width != 32 || rep.Height != 32 || rep.Pattern != "sett" || rep.Preset != "basalt-wet" {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}

func TestTexCobbleInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexCobbleOptions)
	}{
		{"width too small", func(o *TexCobbleOptions) { o.Width = 8 }},
		{"width too large", func(o *TexCobbleOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexCobbleOptions) { o.Height = 4 }},
		{"height too large", func(o *TexCobbleOptions) { o.Height = 5000 }},
		{"bad pattern", func(o *TexCobbleOptions) { o.Pattern = "hex" }},
		{"bad preset", func(o *TexCobbleOptions) { o.Preset = "obsidian" }},
		{"scale too small", func(o *TexCobbleOptions) { o.Scale = 1 }},
		{"scale too large", func(o *TexCobbleOptions) { o.Scale = 64 }},
		{"mortar too small", func(o *TexCobbleOptions) { o.Mortar = 0.01 }},
		{"mortar too large", func(o *TexCobbleOptions) { o.Mortar = 0.5 }},
		{"mortar NaN", func(o *TexCobbleOptions) { o.Mortar = math.NaN() }},
		{"moss negative", func(o *TexCobbleOptions) { o.Moss = -0.1; o.MossSet = true }},
		{"moss too large", func(o *TexCobbleOptions) { o.Moss = 1.5; o.MossSet = true }},
		{"moss Inf", func(o *TexCobbleOptions) { o.Moss = math.Inf(1); o.MossSet = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexCobbleOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mod(&opts)
			if _, _, err := GenerateTexCobble(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexCobbleFile("   ", DefaultTexCobbleOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tcblTestEdgeMAE(img *image.NRGBA) (float64, float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var sumH, sumV float64
	for y := range h {
		row := y * img.Stride
		lOff := row
		rOff := row + (w-1)*4
		for c := range 3 {
			sumH += math.Abs(float64(img.Pix[lOff+c]) - float64(img.Pix[rOff+c]))
		}
	}
	topRow := 0
	botRow := (h - 1) * img.Stride
	for x := range w {
		tOff := topRow + x*4
		bOff := botRow + x*4
		for c := range 3 {
			sumV += math.Abs(float64(img.Pix[tOff+c]) - float64(img.Pix[bOff+c]))
		}
	}
	return sumH / (float64(h*3) * 255.0), sumV / (float64(w*3) * 255.0)
}

func tcblTestInteriorMAE(img *image.NRGBA) (float64, float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var sumH, sumV float64
	for y := range h {
		row := y * img.Stride
		for x := range w - 1 {
			aOff := row + x*4
			bOff := row + (x+1)*4
			for c := range 3 {
				sumH += math.Abs(float64(img.Pix[aOff+c]) - float64(img.Pix[bOff+c]))
			}
		}
	}
	for y := range h - 1 {
		rA := y * img.Stride
		rB := (y + 1) * img.Stride
		for x := range w {
			aOff := rA + x*4
			bOff := rB + x*4
			for c := range 3 {
				sumV += math.Abs(float64(img.Pix[aOff+c]) - float64(img.Pix[bOff+c]))
			}
		}
	}
	return sumH / (float64(h*(w-1)*3) * 255.0), sumV / (float64((h-1)*w*3) * 255.0)
}
