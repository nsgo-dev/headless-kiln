package mediaexr

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexConcreteAllModesAndPresets(t *testing.T) {
	modes := ListTexConcreteModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d: %v", len(modes), modes)
	}
	presets := ListTexConcretePresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	modeImages := make(map[string][]byte, len(modes))
	for _, m := range modes {
		mode, err := ParseTexConcreteMode(m)
		if err != nil {
			t.Fatalf("ParseTexConcreteMode(%q): %v", m, err)
		}
		opts := DefaultTexConcreteOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Mode = mode
		img, rep, err := GenerateTexConcrete(opts)
		if err != nil {
			t.Fatalf("GenerateTexConcrete(mode=%s): %v", m, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("mode %s: unexpected bounds %v", m, img.Bounds())
		}
		if rep.Mode != m || rep.Preset != string(DefaultTexConcretePreset) || rep.Scale != DefaultTexConcreteScale || rep.HeightMap {
			t.Fatalf("mode %s: unexpected report %+v", m, rep)
		}
		if rep.MeanLuminance <= 0 || rep.MeanLuminance >= 1 {
			t.Fatalf("mode %s: expected interior luminance, got %v", m, rep.MeanLuminance)
		}
		modeImages[m] = append([]byte(nil), img.Pix...)
	}

	// Ensure every mode produces distinct output.
	for i := range modes {
		for j := i + 1; j < len(modes); j++ {
			if bytes.Equal(modeImages[modes[i]], modeImages[modes[j]]) {
				t.Fatalf("modes %q and %q produced identical pixels", modes[i], modes[j])
			}
		}
	}

	// Verify all 5 presets produce distinct palettes.
	presetImages := make(map[string][]byte, len(presets))
	for _, pr := range presets {
		preset, err := ParseTexConcretePreset(pr)
		if err != nil {
			t.Fatalf("ParseTexConcretePreset(%q): %v", pr, err)
		}
		opts := DefaultTexConcreteOptions()
		opts.Width = 48
		opts.Height = 48
		opts.Preset = preset
		img, rep, err := GenerateTexConcrete(opts)
		if err != nil {
			t.Fatalf("GenerateTexConcrete(preset=%s): %v", pr, err)
		}
		if rep.Preset != pr {
			t.Fatalf("preset %s: unexpected report %+v", pr, rep)
		}
		presetImages[pr] = append([]byte(nil), img.Pix...)
	}
	for i := range presets {
		for j := i + 1; j < len(presets); j++ {
			if bytes.Equal(presetImages[presets[i]], presetImages[presets[j]]) {
				t.Fatalf("presets %q and %q produced identical pixels", presets[i], presets[j])
			}
		}
	}
}

func TestTexConcreteSeamlessEdges(t *testing.T) {
	for _, m := range ListTexConcreteModes() {
		mode, _ := ParseTexConcreteMode(m)
		opts := DefaultTexConcreteOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Mode = mode
		opts.Scale = 4
		opts.Cracks = 0.4
		opts.Grime = 0.5
		img, rep, err := GenerateTexConcrete(opts)
		if err != nil {
			t.Fatalf("mode %s: %v", m, err)
		}
		if rep.SeamlessEdgeDiff > 0.12 {
			t.Fatalf("mode %s: expected low seamless edge diff, got %.6f", m, rep.SeamlessEdgeDiff)
		}

		// Verify exact mathematical torus continuity: f(u+1, v) == f(u, v) and f(u, v+1) == f(u, v).
		p, err := tcncResolve(opts)
		if err != nil {
			t.Fatalf("tcncResolve(%s): %v", m, err)
		}
		for _, coord := range []float64{0.0, 0.13, 0.37, 0.71, 0.99} {
			c0, h0 := tcncEval(p, 0.0, coord)
			c1, h1 := tcncEval(p, 1.0, coord)
			if math.Abs(h0-h1) > 1e-9 || math.Abs(c0[0]-c1[0]) > 1e-9 || math.Abs(c0[1]-c1[1]) > 1e-9 || math.Abs(c0[2]-c1[2]) > 1e-9 {
				t.Fatalf("mode %s: horizontal wrap mismatch at v=%.2f: (%v,%v) vs (%v,%v)", m, coord, c0, h0, c1, h1)
			}
			c2, h2 := tcncEval(p, coord, 0.0)
			c3, h3 := tcncEval(p, coord, 1.0)
			if math.Abs(h2-h3) > 1e-9 || math.Abs(c2[0]-c3[0]) > 1e-9 || math.Abs(c2[1]-c3[1]) > 1e-9 || math.Abs(c2[2]-c3[2]) > 1e-9 {
				t.Fatalf("mode %s: vertical wrap mismatch at u=%.2f: (%v,%v) vs (%v,%v)", m, coord, c2, h2, c3, h3)
			}
		}

		// Alpha channel must be opaque everywhere.
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] != 255 {
				t.Fatalf("mode %s: expected opaque alpha 255, got %d", m, img.Pix[i])
			}
		}
	}
}

func TestTexConcreteHeightMapGrayscale(t *testing.T) {
	for _, m := range ListTexConcreteModes() {
		mode, _ := ParseTexConcreteMode(m)
		opts := DefaultTexConcreteOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Mode = mode
		opts.Cracks = 0.5
		opts.Grime = 0.4
		opts.HeightMap = true

		img, rep, err := GenerateTexConcrete(opts)
		if err != nil {
			t.Fatalf("mode %s heightmap: %v", m, err)
		}
		if !rep.HeightMap {
			t.Fatalf("mode %s: expected report.HeightMap=true", m)
		}

		var minV, maxV uint8 = 255, 0
		for i := 0; i < len(img.Pix); i += 4 {
			r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if r != g || g != b {
				t.Fatalf("mode %s heightmap pixel %d not grayscale: (%d,%d,%d)", m, i/4, r, g, b)
			}
			if a != 255 {
				t.Fatalf("mode %s heightmap alpha=%d, want 255", m, a)
			}
			if r < minV {
				minV = r
			}
			if r > maxV {
				maxV = r
			}
		}
		if maxV-minV < 30 {
			t.Fatalf("mode %s heightmap has insufficient relief range: [%d..%d]", m, minV, maxV)
		}
	}
}

func TestTexConcreteCracksAndGrimeVariation(t *testing.T) {
	base := DefaultTexConcreteOptions()
	base.Width = 64
	base.Height = 64
	base.Cracks = 0.0
	base.CracksSet = true
	base.Grime = 0.0
	base.GrimeSet = true

	imgClean, repClean, err := GenerateTexConcrete(base)
	if err != nil {
		t.Fatalf("clean: %v", err)
	}

	cracked := base
	cracked.Cracks = 0.85
	imgCracked, repCracked, err := GenerateTexConcrete(cracked)
	if err != nil {
		t.Fatalf("cracked: %v", err)
	}
	if bytes.Equal(imgClean.Pix, imgCracked.Pix) {
		t.Fatalf("expected cracks=0.85 to differ from cracks=0")
	}
	if repCracked.MeanLuminance >= repClean.MeanLuminance {
		t.Fatalf("expected heavy cracks to darken mean luminance: clean=%.4f cracked=%.4f", repClean.MeanLuminance, repCracked.MeanLuminance)
	}

	grimy := base
	grimy.Grime = 0.85
	imgGrimy, repGrimy, err := GenerateTexConcrete(grimy)
	if err != nil {
		t.Fatalf("grimy: %v", err)
	}
	if bytes.Equal(imgClean.Pix, imgGrimy.Pix) {
		t.Fatalf("expected grime=0.85 to differ from grime=0")
	}
	if repGrimy.MeanLuminance >= repClean.MeanLuminance {
		t.Fatalf("expected heavy grime to darken mean luminance: clean=%.4f grimy=%.4f", repClean.MeanLuminance, repGrimy.MeanLuminance)
	}
}

func TestTexConcreteDeterminismAndSeedVariation(t *testing.T) {
	optsA := DefaultTexConcreteOptions()
	optsA.Width = 64
	optsA.Height = 64
	optsA.Mode = TexConcreteAggregate
	optsA.Seed = 42

	img1, rep1, err := GenerateTexConcrete(optsA)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	img2, rep2, err := GenerateTexConcrete(optsA)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected bit-exact determinism for same seed")
	}

	optsB := optsA
	optsB.Seed = 99
	img3, _, err := GenerateTexConcrete(optsB)
	if err != nil {
		t.Fatalf("run 3: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce different texture")
	}
}

func TestTexConcreteInvalidOptionsAndFileOutput(t *testing.T) {
	badCases := []struct {
		name string
		opts TexConcreteOptions
	}{
		{"width-too-small", TexConcreteOptions{Width: 8, Height: 64}},
		{"width-too-large", TexConcreteOptions{Width: 5000, Height: 64}},
		{"height-too-small", TexConcreteOptions{Width: 64, Height: 4}},
		{"height-too-large", TexConcreteOptions{Width: 64, Height: 5000}},
		{"bad-mode", TexConcreteOptions{Mode: "cobblestone"}},
		{"bad-preset", TexConcreteOptions{Preset: "neon-pink"}},
		{"scale-negative", TexConcreteOptions{Scale: -2}},
		{"scale-too-large", TexConcreteOptions{Scale: 64}},
		{"cracks-negative", TexConcreteOptions{Cracks: -0.1, CracksSet: true}},
		{"cracks-too-large", TexConcreteOptions{Cracks: 1.5, CracksSet: true}},
		{"cracks-nan", TexConcreteOptions{Cracks: math.NaN(), CracksSet: true}},
		{"grime-negative", TexConcreteOptions{Grime: -0.2, GrimeSet: true}},
		{"grime-too-large", TexConcreteOptions{Grime: 1.2, GrimeSet: true}},
		{"grime-inf", TexConcreteOptions{Grime: math.Inf(1), GrimeSet: true}},
	}

	for _, tc := range badCases {
		if _, _, err := GenerateTexConcrete(tc.opts); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexConcreteFile("", DefaultTexConcreteOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "concrete.png")
	opts := DefaultTexConcreteOptions()
	opts.Width = 48
	opts.Height = 48
	rep, err := GenerateTexConcreteFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexConcreteFile: %v", err)
	}
	if rep.Output != outPath || rep.Width != 48 || rep.Height != 48 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}
