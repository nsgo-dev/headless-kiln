package mediatexfoam

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexFabricAllWeaves(t *testing.T) {
	weaves := ListTexFabricWeaves()
	if len(weaves) != 5 {
		t.Fatalf("expected 5 weaves, got %d (%v)", len(weaves), weaves)
	}
	for _, raw := range weaves {
		w, err := ParseTexFabricWeave(raw)
		if err != nil {
			t.Fatalf("ParseTexFabricWeave(%q): %v", raw, err)
		}
		img, rep, err := GenerateTexFabric(TexFabricOptions{
			Width:     64,
			Height:    64,
			Weave:     w,
			Preset:    TexFabricPresetLinen,
			Threads:   16,
			Roughness: 0.15,
			Seed:      7,
		})
		if err != nil {
			t.Fatalf("weave %s: %v", w, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("weave %s: unexpected bounds %v", w, img.Bounds())
		}
		if rep.Weave != string(w) || rep.Width != 64 || rep.Height != 64 || rep.Threads != 16 {
			t.Fatalf("weave %s: unexpected report %+v", w, rep)
		}
		if rep.MeanLuminance <= 0.02 || rep.MeanLuminance >= 0.98 {
			t.Fatalf("weave %s: unexpected mean luminance %.4f", w, rep.MeanLuminance)
		}
		if rep.ContrastStdDev <= 0.005 {
			t.Fatalf("weave %s: expected visible weave contrast, got stdDev=%.5f", w, rep.ContrastStdDev)
		}
	}
}

func TestTexFabricAllPresets(t *testing.T) {
	presets := ListTexFabricPresets()
	if len(presets) != 6 {
		t.Fatalf("expected 6 presets, got %d (%v)", len(presets), presets)
	}
	seen := make(map[string]bool)
	for _, raw := range presets {
		p, err := ParseTexFabricPreset(raw)
		if err != nil {
			t.Fatalf("ParseTexFabricPreset(%q): %v", raw, err)
		}
		img, rep, err := GenerateTexFabric(TexFabricOptions{
			Width:     64,
			Height:    64,
			Weave:     TexFabricPlain,
			Preset:    p,
			Threads:   16,
			Roughness: 0.15,
			Seed:      1,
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

func TestTexFabricHeightMapGrayscaleInvariant(t *testing.T) {
	for _, raw := range ListTexFabricWeaves() {
		w, _ := ParseTexFabricWeave(raw)
		img, rep, err := GenerateTexFabric(TexFabricOptions{
			Width:     64,
			Height:    64,
			Weave:     w,
			Preset:    TexFabricPresetCrimsonTartan,
			Threads:   16,
			Roughness: 0.2,
			HeightMap: true,
			Seed:      3,
		})
		if err != nil {
			t.Fatalf("heightmap weave %s: %v", w, err)
		}
		if !rep.HeightMap {
			t.Fatalf("heightmap weave %s: expected report.HeightMap=true", w)
		}
		minV, maxV := uint8(255), uint8(0)
		for i := 0; i < len(img.Pix); i += 4 {
			r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if r != g || g != b {
				t.Fatalf("heightmap weave %s: non-grayscale pixel (%d,%d,%d) at byte %d", w, r, g, b, i)
			}
			if a != 255 {
				t.Fatalf("heightmap weave %s: expected opaque alpha 255, got %d", w, a)
			}
			if r < minV {
				minV = r
			}
			if r > maxV {
				maxV = r
			}
		}
		if maxV-minV < 30 {
			t.Fatalf("heightmap weave %s: expected dynamic height range, got [%d, %d]", w, minV, maxV)
		}
	}
}

func TestTexFabricSeamlessTilingContinuity(t *testing.T) {
	for _, raw := range ListTexFabricWeaves() {
		w, _ := ParseTexFabricWeave(raw)
		img, _, err := GenerateTexFabric(TexFabricOptions{
			Width:     128,
			Height:    128,
			Weave:     w,
			Preset:    TexFabricPresetGambeson,
			Threads:   16,
			Roughness: 0.15,
			Seed:      11,
		})
		if err != nil {
			t.Fatalf("seamless weave %s: %v", w, err)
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
		if hMAE > math.Max(0.12, intHMAE*2.0) {
			t.Fatalf("weave %s: horizontal seam discontinuity hMAE=%.4f (interior=%.4f)", w, hMAE, intHMAE)
		}
		if vMAE > math.Max(0.12, intVMAE*2.0) {
			t.Fatalf("weave %s: vertical seam discontinuity vMAE=%.4f (interior=%.4f)", w, vMAE, intVMAE)
		}
	}
}

func TestTexFabricCustomHexOverrides(t *testing.T) {
	base, _, err := GenerateTexFabric(TexFabricOptions{
		Width:   64,
		Height:  64,
		Weave:   TexFabricPlain,
		Preset:  TexFabricPresetLinen,
		Threads: 16,
		Seed:    1,
	})
	if err != nil {
		t.Fatalf("base: %v", err)
	}
	custom, _, err := GenerateTexFabric(TexFabricOptions{
		Width:     64,
		Height:    64,
		Weave:     TexFabricPlain,
		Preset:    TexFabricPresetLinen,
		Threads:   16,
		WarpColor: "#ff0000",
		WeftColor: "#0000ff",
		Seed:      1,
	})
	if err != nil {
		t.Fatalf("custom: %v", err)
	}
	if bytes.Equal(base.Pix, custom.Pix) {
		t.Fatal("expected custom warp/weft hex overrides to alter output pixels")
	}
}

func TestTexFabricDeterminismAndFile(t *testing.T) {
	opts := TexFabricOptions{
		Width:     64,
		Height:    64,
		Weave:     TexFabricTartan,
		Preset:    TexFabricPresetCrimsonTartan,
		Threads:   32,
		Roughness: 0.2,
		Seed:      42,
	}
	a, repA, err := GenerateTexFabric(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	b, repB, err := GenerateTexFabric(opts)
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
	c, _, err := GenerateTexFabric(optsDiffSeed)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatal("expected different seed to produce different pixels")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "fabric.png")
	fileRep, err := GenerateTexFabricFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexFabricFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("expected Output=%q, got %q", outPath, fileRep.Output)
	}
}

func TestTexFabricInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts TexFabricOptions
	}{
		{"width too small", TexFabricOptions{Width: 8, Height: 64}},
		{"width too large", TexFabricOptions{Width: 8192, Height: 64}},
		{"height too small", TexFabricOptions{Width: 64, Height: 8}},
		{"height too large", TexFabricOptions{Width: 64, Height: 8192}},
		{"bad weave", TexFabricOptions{Weave: "silk"}},
		{"bad preset", TexFabricOptions{Preset: "velvet"}},
		{"threads too small", TexFabricOptions{Threads: 2}},
		{"threads too large", TexFabricOptions{Threads: 512}},
		{"roughness negative", TexFabricOptions{Roughness: -0.1}},
		{"roughness above 1", TexFabricOptions{Roughness: 1.5}},
		{"roughness NaN", TexFabricOptions{Roughness: math.NaN()}},
		{"bad warp hex", TexFabricOptions{WarpColor: "not-a-color"}},
		{"bad weft hex", TexFabricOptions{WeftColor: "#12345"}},
	}
	for _, tc := range cases {
		if _, _, err := GenerateTexFabric(tc.opts); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}
	if _, err := GenerateTexFabricFile("", DefaultTexFabricOptions()); err == nil {
		t.Error("empty output path: expected error, got nil")
	}
}
