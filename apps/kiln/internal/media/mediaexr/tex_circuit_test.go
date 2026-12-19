package mediaexr

import (
	"bytes"
	"image"
	"math"
	"path/filepath"
	"testing"
)

func tcrcMeanLuminance(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	sum := 0.0
	for y := range h {
		row := y * img.Stride
		for x := range w {
			o := row + x*4
			r := float64(img.Pix[o+0]) / 255.0
			g := float64(img.Pix[o+1]) / 255.0
			bl := float64(img.Pix[o+2]) / 255.0
			sum += 0.2126*r + 0.7152*g + 0.0722*bl
		}
	}
	return sum / float64(w*h)
}

func TestTexCircuitAllPresetsAndSeamless(t *testing.T) {
	presets := ListTexCircuitPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	for _, name := range presets {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexCircuitOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Preset = TexCircuitPreset(name)
			opts.Grid = 16
			opts.Chips = 3
			opts.Seed = 42

			img, rep, err := GenerateTexCircuit(opts)
			if err != nil {
				t.Fatalf("GenerateTexCircuit(%s): %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Preset != name {
				t.Fatalf("report preset = %q, want %q", rep.Preset, name)
			}
			if rep.TracesRouted <= 0 {
				t.Fatalf("%s: expected TracesRouted > 0, got %d", name, rep.TracesRouted)
			}
			if rep.ViasPlaced <= 0 {
				t.Fatalf("%s: expected ViasPlaced > 0, got %d", name, rep.ViasPlaced)
			}
			if rep.ChipsPlaced <= 0 {
				t.Fatalf("%s: expected ChipsPlaced > 0, got %d", name, rep.ChipsPlaced)
			}
			if rep.TraceCoverage <= 0 || rep.TraceCoverage >= 1 {
				t.Fatalf("%s: unexpected TraceCoverage %f", name, rep.TraceCoverage)
			}
			if rep.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("%s: SeamlessEdgeDiff too high: %f", name, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexCircuitHeightMapGrayscale(t *testing.T) {
	opts := DefaultTexCircuitOptions()
	opts.Width = 128
	opts.Height = 128
	opts.Grid = 16
	opts.Chips = 2
	opts.HeightMap = true
	opts.Seed = 7

	img, rep, err := GenerateTexCircuit(opts)
	if err != nil {
		t.Fatalf("GenerateTexCircuit heightmap: %v", err)
	}
	if !rep.HeightMap {
		t.Fatalf("expected report.HeightMap = true")
	}

	minVal := uint8(255)
	maxVal := uint8(0)
	for y := range 128 {
		row := y * img.Stride
		for x := range 128 {
			o := row + x*4
			r, g, b, a := img.Pix[o+0], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3]
			if r != g || g != b {
				t.Fatalf("non-grayscale pixel at (%d,%d): rgb=(%d,%d,%d)", x, y, r, g, b)
			}
			if a != 255 {
				t.Fatalf("expected opaque alpha 255 at (%d,%d), got %d", x, y, a)
			}
			if r < minVal {
				minVal = r
			}
			if r > maxVal {
				maxVal = r
			}
		}
	}
	if maxVal-minVal < 120 {
		t.Fatalf("heightmap contrast too low: min=%d max=%d", minVal, maxVal)
	}
}

func TestTexCircuitGlowIncreasesCoverageAndLuminance(t *testing.T) {
	baseOpts := DefaultTexCircuitOptions()
	baseOpts.Width = 128
	baseOpts.Height = 128
	baseOpts.Preset = TexCircuitPresetPCBGreen
	baseOpts.Grid = 16
	baseOpts.Glow = 0.0
	baseOpts.Seed = 11

	baseImg, baseRep, err := GenerateTexCircuit(baseOpts)
	if err != nil {
		t.Fatalf("base GenerateTexCircuit: %v", err)
	}

	glowOpts := baseOpts
	glowOpts.Glow = 5.0
	glowImg, glowRep, err := GenerateTexCircuit(glowOpts)
	if err != nil {
		t.Fatalf("glow GenerateTexCircuit: %v", err)
	}

	if glowRep.TraceCoverage <= baseRep.TraceCoverage {
		t.Fatalf("expected glow TraceCoverage (%f) > base (%f)", glowRep.TraceCoverage, baseRep.TraceCoverage)
	}
	baseLum := tcrcMeanLuminance(baseImg)
	glowLum := tcrcMeanLuminance(glowImg)
	if glowLum <= baseLum {
		t.Fatalf("expected glow luminance (%f) > base (%f)", glowLum, baseLum)
	}
}

func TestTexCircuitHexOverrides(t *testing.T) {
	defOpts := DefaultTexCircuitOptions()
	defOpts.Width = 96
	defOpts.Height = 96
	defOpts.Grid = 12
	defOpts.Chips = 0
	defOpts.ChipsSet = true
	defImg, _, err := GenerateTexCircuit(defOpts)
	if err != nil {
		t.Fatalf("default GenerateTexCircuit: %v", err)
	}

	customOpts := defOpts
	customOpts.BgColor = "#220033"
	customOpts.TraceColor = "#00FF88"
	customOpts.PadColor = "#FFFFFF"
	customImg, customRep, err := GenerateTexCircuit(customOpts)
	if err != nil {
		t.Fatalf("custom GenerateTexCircuit: %v", err)
	}
	if customRep.ChipsPlaced != 0 {
		t.Fatalf("expected 0 chips placed when Chips=0, got %d", customRep.ChipsPlaced)
	}
	if bytes.Equal(defImg.Pix, customImg.Pix) {
		t.Fatalf("expected hex color overrides to change output pixels")
	}
}

func TestTexCircuitDeterminismAndSeedVariation(t *testing.T) {
	optsA := TexCircuitOptions{
		Width:   96,
		Height:  96,
		Grid:    16,
		Seed:    12345,
		SeedSet: true,
	}
	imgA1, repA1, err := GenerateTexCircuit(optsA)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	imgA2, repA2, err := GenerateTexCircuit(optsA)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(imgA1.Pix, imgA2.Pix) {
		t.Fatalf("same seed produced different pixels")
	}
	if repA1 != repA2 {
		t.Fatalf("same seed produced different reports: %+v vs %+v", repA1, repA2)
	}

	optsB := optsA
	optsB.Seed = 99999
	imgB, _, err := GenerateTexCircuit(optsB)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(imgA1.Pix, imgB.Pix) {
		t.Fatalf("different seeds produced identical pixels")
	}
}

func TestTexCircuitInvalidOptionsAndFile(t *testing.T) {
	cases := []struct {
		name string
		opts TexCircuitOptions
	}{
		{"unknown preset", TexCircuitOptions{Preset: "neon-pink"}},
		{"width too small", TexCircuitOptions{Width: 8}},
		{"width too large", TexCircuitOptions{Width: 5000}},
		{"height too small", TexCircuitOptions{Height: 4}},
		{"height too large", TexCircuitOptions{Height: 8192}},
		{"grid too small", TexCircuitOptions{Grid: 4}},
		{"grid too large", TexCircuitOptions{Grid: 256}},
		{"density too low", TexCircuitOptions{Density: 0.01, DensitySet: true}},
		{"density too high", TexCircuitOptions{Density: 1.5, DensitySet: true}},
		{"density NaN", TexCircuitOptions{Density: math.NaN(), DensitySet: true}},
		{"traceWidth too small", TexCircuitOptions{TraceWidth: 0.1, TraceWidthSet: true}},
		{"traceWidth too large", TexCircuitOptions{TraceWidth: 20.0, TraceWidthSet: true}},
		{"chips negative", TexCircuitOptions{Chips: -1, ChipsSet: true}},
		{"chips too many", TexCircuitOptions{Chips: 64, ChipsSet: true}},
		{"glow negative", TexCircuitOptions{Glow: -1.0}},
		{"glow too large", TexCircuitOptions{Glow: 15.0}},
		{"bad bg hex", TexCircuitOptions{BgColor: "#GGGGGG"}},
		{"bad trace hex", TexCircuitOptions{TraceColor: "123"}},
		{"bad pad hex", TexCircuitOptions{PadColor: "#12345"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := GenerateTexCircuit(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexCircuitFile("   ", DefaultTexCircuitOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}

	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "circuit.png")
	opts := DefaultTexCircuitOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Grid = 12
	rep, err := GenerateTexCircuitFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexCircuitFile: %v", err)
	}
	if rep.Output != outPath || rep.Width != 64 || rep.Height != 64 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}
