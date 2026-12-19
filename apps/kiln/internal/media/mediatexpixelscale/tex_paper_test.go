package mediatexpixelscale

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexPaperAllModes(t *testing.T) {
	modes := ListTexPaperModes()
	if len(modes) != 5 {
		t.Fatalf("expected 5 modes, got %d (%v)", len(modes), modes)
	}
	seen := make(map[string]bool)
	for _, raw := range modes {
		m, err := ParseTexPaperMode(raw)
		if err != nil {
			t.Fatalf("ParseTexPaperMode(%q): %v", raw, err)
		}
		img, rep, err := GenerateTexPaper(TexPaperOptions{
			Width:     64,
			Height:    64,
			Mode:      m,
			Preset:    TexPaperPresetAntique,
			Scale:     6,
			Aging:     0.35,
			AgingSet:  true,
			Fibers:    0.35,
			FibersSet: true,
			Seed:      7,
		})
		if err != nil {
			t.Fatalf("mode %s: %v", m, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("mode %s: unexpected bounds %v", m, img.Bounds())
		}
		if rep.Mode != string(m) || rep.Preset != string(TexPaperPresetAntique) || rep.Width != 64 || rep.Height != 64 || rep.Scale != 6 {
			t.Fatalf("mode %s: unexpected report %+v", m, rep)
		}
		if rep.MeanLuminance <= 0.05 || rep.MeanLuminance >= 0.98 {
			t.Fatalf("mode %s: unexpected mean luminance %.4f", m, rep.MeanLuminance)
		}
		if rep.SeamlessEdgeDiff > 0.12 {
			t.Fatalf("mode %s: seamlessEdgeDiff too high: %.6f", m, rep.SeamlessEdgeDiff)
		}
		sig := string(img.Pix[:256])
		if seen[sig] {
			t.Fatalf("mode %s produced identical pixels to another mode", m)
		}
		seen[sig] = true
	}
}

func TestTexPaperAllPresets(t *testing.T) {
	presets := ListTexPaperPresets()
	if len(presets) != 6 {
		t.Fatalf("expected 6 presets, got %d (%v)", len(presets), presets)
	}
	seen := make(map[string]bool)
	for _, raw := range presets {
		p, err := ParseTexPaperPreset(raw)
		if err != nil {
			t.Fatalf("ParseTexPaperPreset(%q): %v", raw, err)
		}
		img, rep, err := GenerateTexPaper(TexPaperOptions{
			Width:  64,
			Height: 64,
			Mode:   TexPaperParchment,
			Preset: p,
			Scale:  6,
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("preset %s: %v", p, err)
		}
		if rep.Preset != string(p) {
			t.Fatalf("preset %s: report preset=%q", p, rep.Preset)
		}
		sig := string(img.Pix[:256])
		if seen[sig] {
			t.Fatalf("preset %s produced identical pixels to another preset", p)
		}
		seen[sig] = true
	}
}

func TestTexPaperSeamlessEdgeContinuity(t *testing.T) {
	for _, raw := range ListTexPaperModes() {
		m, _ := ParseTexPaperMode(raw)
		img, rep, err := GenerateTexPaper(TexPaperOptions{
			Width:     128,
			Height:    128,
			Mode:      m,
			Preset:    TexPaperPresetKraftBrown,
			Scale:     6,
			Aging:     0.4,
			AgingSet:  true,
			Fibers:    0.4,
			FibersSet: true,
			Seed:      13,
		})
		if err != nil {
			t.Fatalf("seamless mode %s: %v", m, err)
		}
		if rep.SeamlessEdgeDiff > 0.10 {
			t.Fatalf("mode %s: report SeamlessEdgeDiff too high: %.6f", m, rep.SeamlessEdgeDiff)
		}

		// Compare wrap-edge MAE against interior neighbor MAE: seamless tile edges should match
		// the local gradient scale of interior pixels.
		var edgeH, edgeV, interiorH, interiorV float64
		for y := range 128 {
			o0 := y * img.Stride
			oLast := o0 + 127*4
			o1 := o0 + 4
			for c := range 3 {
				edgeH += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[oLast+c]))
				interiorH += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[o1+c]))
			}
		}
		for x := range 128 {
			o0 := x * 4
			oLast := 127*img.Stride + x*4
			o1 := img.Stride + x*4
			for c := range 3 {
				edgeV += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[oLast+c]))
				interiorV += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[o1+c]))
			}
		}
		norm := 3.0 * 255.0 * 128.0
		hMAE := edgeH / norm
		vMAE := edgeV / norm
		intHMAE := interiorH / norm
		intVMAE := interiorV / norm
		if hMAE > math.Max(0.08, intHMAE*2.2) {
			t.Fatalf("mode %s: horizontal seam discontinuity hMAE=%.4f (interior=%.4f)", m, hMAE, intHMAE)
		}
		if vMAE > math.Max(0.08, intVMAE*2.2) {
			t.Fatalf("mode %s: vertical seam discontinuity vMAE=%.4f (interior=%.4f)", m, vMAE, intVMAE)
		}
	}
}

func TestTexPaperHeightMapGrayscaleInvariant(t *testing.T) {
	for _, raw := range ListTexPaperModes() {
		m, _ := ParseTexPaperMode(raw)
		img, rep, err := GenerateTexPaper(TexPaperOptions{
			Width:     64,
			Height:    64,
			Mode:      m,
			Preset:    TexPaperPresetBlueprintPaper,
			Scale:     6,
			Aging:     0.35,
			AgingSet:  true,
			Fibers:    0.4,
			FibersSet: true,
			HeightMap: true,
			Seed:      5,
		})
		if err != nil {
			t.Fatalf("heightmap mode %s: %v", m, err)
		}
		if !rep.HeightMap {
			t.Fatalf("heightmap mode %s: expected report.HeightMap=true", m)
		}
		minV, maxV := uint8(255), uint8(0)
		for i := 0; i < len(img.Pix); i += 4 {
			r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if r != g || g != b {
				t.Fatalf("heightmap mode %s: non-grayscale pixel (%d,%d,%d) at byte %d", m, r, g, b, i)
			}
			if a != 255 {
				t.Fatalf("heightmap mode %s: expected opaque alpha 255, got %d", m, a)
			}
			if r < minV {
				minV = r
			}
			if r > maxV {
				maxV = r
			}
		}
		if maxV-minV < 30 {
			t.Fatalf("heightmap mode %s: expected dynamic height range, got [%d, %d]", m, minV, maxV)
		}
	}
}

func TestTexPaperAgingVariation(t *testing.T) {
	clean, cleanRep, err := GenerateTexPaper(TexPaperOptions{
		Width:    64,
		Height:   64,
		Mode:     TexPaperParchment,
		Preset:   TexPaperPresetAntique,
		Scale:    6,
		Aging:    0.0,
		AgingSet: true,
		Seed:     11,
	})
	if err != nil {
		t.Fatalf("clean parchment: %v", err)
	}
	aged, agedRep, err := GenerateTexPaper(TexPaperOptions{
		Width:    64,
		Height:   64,
		Mode:     TexPaperParchment,
		Preset:   TexPaperPresetAntique,
		Scale:    6,
		Aging:    0.9,
		AgingSet: true,
		Seed:     11,
	})
	if err != nil {
		t.Fatalf("aged parchment: %v", err)
	}
	if bytes.Equal(clean.Pix, aged.Pix) {
		t.Fatal("expected higher aging to change output pixels")
	}
	if agedRep.MeanLuminance >= cleanRep.MeanLuminance {
		t.Fatalf("expected heavy aging to darken antique parchment: clean=%.4f aged=%.4f",
			cleanRep.MeanLuminance, agedRep.MeanLuminance)
	}
}

func TestTexPaperDeterminismSeedAndFile(t *testing.T) {
	opts := TexPaperOptions{
		Width:     64,
		Height:    64,
		Mode:      TexPaperWashi,
		Preset:    TexPaperPresetRiceWhite,
		Scale:     6,
		Aging:     0.25,
		AgingSet:  true,
		Fibers:    0.55,
		FibersSet: true,
		Seed:      42,
	}
	a, repA, err := GenerateTexPaper(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	b, repB, err := GenerateTexPaper(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("expected identical pixels for identical options and seed")
	}
	if repA != repB {
		t.Fatalf("expected identical reports, got %+v vs %+v", repA, repB)
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	c, _, err := GenerateTexPaper(optsDiffSeed)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatal("expected different seed to produce different pixels")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "washi.png")
	fileRep, err := GenerateTexPaperFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexPaperFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("expected Output=%q, got %q", outPath, fileRep.Output)
	}
}

func TestTexPaperInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts TexPaperOptions
	}{
		{"width too small", TexPaperOptions{Width: 16, Height: 64}},
		{"width too large", TexPaperOptions{Width: 8192, Height: 64}},
		{"height too small", TexPaperOptions{Width: 64, Height: 16}},
		{"height too large", TexPaperOptions{Width: 64, Height: 8192}},
		{"bad mode", TexPaperOptions{Mode: "papyrus"}},
		{"bad preset", TexPaperOptions{Preset: "neon-pink"}},
		{"scale too small", TexPaperOptions{Scale: 1}},
		{"scale too large", TexPaperOptions{Scale: 64}},
		{"aging negative", TexPaperOptions{Aging: -0.1, AgingSet: true}},
		{"aging above 1", TexPaperOptions{Aging: 1.5, AgingSet: true}},
		{"aging NaN", TexPaperOptions{Aging: math.NaN(), AgingSet: true}},
		{"fibers negative", TexPaperOptions{Fibers: -0.1, FibersSet: true}},
		{"fibers above 1", TexPaperOptions{Fibers: 1.5, FibersSet: true}},
		{"fibers NaN", TexPaperOptions{Fibers: math.NaN(), FibersSet: true}},
	}
	for _, tc := range cases {
		if _, _, err := GenerateTexPaper(tc.opts); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}
	if _, err := GenerateTexPaperFile("", DefaultTexPaperOptions()); err == nil {
		t.Error("empty output path: expected error, got nil")
	}
}
