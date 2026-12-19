package mediatexsandstone

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func trghTestMakeRichImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Gradient plus checkerboard corners to span [0, 1] luma and variance.
			var v uint8
			if x < w/2 {
				v = uint8((x * 255) / max(1, w/2-1))
			} else {
				if (x+y)%2 == 0 {
					v = 255
				} else {
					v = 0
				}
			}
			a := uint8(255)
			if x == 0 && y == 0 {
				a = 64
			}
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: a})
		}
	}
	return img
}

func TestTexRoughnessPresetsAndBounds(t *testing.T) {
	src := trghTestMakeRichImage(32, 32)
	const tol = 1.0/255.0 + 1e-6

	expected := map[string]struct{ min, max, varW float64 }{
		"custom":  {0.15, 0.85, 0.30},
		"metal":   {0.12, 0.45, 0.45},
		"stone":   {0.60, 0.95, 0.35},
		"wood":    {0.35, 0.80, 0.30},
		"plastic": {0.20, 0.55, 0.20},
		"fabric":  {0.75, 0.98, 0.25},
		"wet":     {0.04, 0.30, 0.35},
	}

	for _, name := range ListTexRoughnessPresets() {
		want := expected[name]
		opts := DefaultTexRoughnessOptions()
		opts.Preset = name

		out, rep, err := TexRoughness(src, opts)
		if err != nil {
			t.Fatalf("preset %q: unexpected error: %v", name, err)
		}
		if rep.Preset != name {
			t.Fatalf("preset %q: report preset = %q", name, rep.Preset)
		}
		if math.Abs(rep.Min-want.min) > 1e-6 || math.Abs(rep.Max-want.max) > 1e-6 || math.Abs(rep.VarianceWeight-want.varW) > 1e-6 {
			t.Fatalf("preset %q: got bounds [%v, %v] var=%v, want [%v, %v] var=%v",
				name, rep.Min, rep.Max, rep.VarianceWeight, want.min, want.max, want.varW)
		}
		if rep.Width != 32 || rep.Height != 32 || rep.Smoothness {
			t.Fatalf("preset %q: unexpected report metadata: %+v", name, rep)
		}

		for y := range 32 {
			for x := range 32 {
				c := out.NRGBAAt(x, y)
				if c.R != c.G || c.G != c.B {
					t.Fatalf("preset %q: pixel (%d,%d) not grayscale: %+v", name, x, y, c)
				}
				if c.A != 255 {
					t.Fatalf("preset %q: pixel (%d,%d) alpha = %d, want 255", name, x, y, c.A)
				}
				v := float64(c.R) / 255.0
				if v < want.min-tol || v > want.max+tol {
					t.Fatalf("preset %q: pixel (%d,%d) value %.4f out of bounds [%.4f, %.4f]",
						name, x, y, v, want.min, want.max)
				}
			}
		}
		if rep.ActualMin < want.min-tol || rep.ActualMax > want.max+tol {
			t.Fatalf("preset %q: actual range [%.4f, %.4f] out of [%.4f, %.4f]",
				name, rep.ActualMin, rep.ActualMax, want.min, want.max)
		}
		if rep.MeanValue < rep.ActualMin-1e-6 || rep.MeanValue > rep.ActualMax+1e-6 {
			t.Fatalf("preset %q: mean %.4f outside actual range [%.4f, %.4f]",
				name, rep.MeanValue, rep.ActualMin, rep.ActualMax)
		}
	}

	// Explicit Min/Max override on a preset.
	opts := DefaultTexRoughnessOptions()
	opts.Preset = "metal"
	opts.Min = 0.05
	opts.MinSet = true
	opts.Max = 0.25
	opts.MaxSet = true
	out, rep, err := TexRoughness(src, opts)
	if err != nil {
		t.Fatalf("preset override error: %v", err)
	}
	if rep.Min != 0.05 || rep.Max != 0.25 || rep.VarianceWeight != 0.45 {
		t.Fatalf("preset override report mismatch: %+v", rep)
	}
	for y := range 32 {
		for x := range 32 {
			v := float64(out.NRGBAAt(x, y).R) / 255.0
			if v < 0.05-tol || v > 0.25+tol {
				t.Fatalf("override pixel (%d,%d) %.4f out of [0.05, 0.25]", x, y, v)
			}
		}
	}
}

func TestTexRoughnessVarianceIncreasesRoughness(t *testing.T) {
	// Left half is uniform mid-gray (128); right half is high-frequency checkerboard
	// with the same mean luminance (~128).
	const w, h = 64, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			var v uint8
			if x < w/2 {
				v = 128
			} else {
				if (x+y)%2 == 0 {
					v = 228
				} else {
					v = 28
				}
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	opts := DefaultTexRoughnessOptions()
	opts.Min = 0.0
	opts.MinSet = true
	opts.Max = 1.0
	opts.MaxSet = true
	opts.VarianceWeight = 0.4
	opts.VarianceWeightSet = true
	opts.Radius = 2
	opts.Wrap = false

	out, _, err := TexRoughness(src, opts)
	if err != nil {
		t.Fatalf("TexRoughness error: %v", err)
	}

	// Sample interior of each half, well away from the boundary.
	var flatSum, noisySum float64
	var flatN, noisyN int
	for y := 6; y < h-6; y++ {
		for x := 6; x < w/2-6; x++ {
			flatSum += float64(out.NRGBAAt(x, y).R) / 255.0
			flatN++
		}
		for x := w/2 + 6; x < w-6; x++ {
			noisySum += float64(out.NRGBAAt(x, y).R) / 255.0
			noisyN++
		}
	}
	flatMean := flatSum / float64(flatN)
	noisyMean := noisySum / float64(noisyN)
	if noisyMean <= flatMean+0.1 {
		t.Fatalf("expected noisy region roughness (%.4f) > flat region roughness (%.4f) + 0.1", noisyMean, flatMean)
	}
}

func TestTexRoughnessSmoothnessInvertsRoughness(t *testing.T) {
	src := trghTestMakeRichImage(24, 24)

	optsR := DefaultTexRoughnessOptions()
	optsR.Preset = "wood"
	roughImg, repR, err := TexRoughness(src, optsR)
	if err != nil {
		t.Fatalf("roughness error: %v", err)
	}

	optsS := optsR
	optsS.Smoothness = true
	smoothImg, repS, err := TexRoughness(src, optsS)
	if err != nil {
		t.Fatalf("smoothness error: %v", err)
	}
	if !repS.Smoothness {
		t.Fatalf("expected Smoothness=true in report")
	}

	for y := range 24 {
		for x := range 24 {
			r := int(roughImg.NRGBAAt(x, y).R)
			s := int(smoothImg.NRGBAAt(x, y).R)
			diff := r + s - 255
			if diff < -1 || diff > 1 {
				t.Fatalf("pixel (%d,%d): roughness=%d smoothness=%d sum=%d (want 255 +-1)", x, y, r, s, r+s)
			}
		}
	}
	if math.Abs((repR.MeanValue+repS.MeanValue)-1.0) > 1.0/255.0+1e-5 {
		t.Fatalf("mean roughness (%.4f) + mean smoothness (%.4f) != 1.0", repR.MeanValue, repS.MeanValue)
	}
}

func TestTexRoughnessInvertLumaAndContrast(t *testing.T) {
	// Top half dark (30), bottom half bright (225).
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		v := uint8(30)
		if y >= 8 {
			v = 225
		}
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	// InvertLuma=true (default): dark top should be rougher than bright bottom.
	optsInv := DefaultTexRoughnessOptions()
	optsInv.VarianceWeight = 0
	optsInv.VarianceWeightSet = true
	optsInv.Wrap = false
	outInv, _, err := TexRoughness(src, optsInv)
	if err != nil {
		t.Fatalf("InvertLuma=true error: %v", err)
	}
	if outInv.NRGBAAt(8, 2).R <= outInv.NRGBAAt(8, 13).R {
		t.Fatalf("InvertLuma=true: expected dark pixel (%d) rougher than bright pixel (%d)",
			outInv.NRGBAAt(8, 2).R, outInv.NRGBAAt(8, 13).R)
	}

	// InvertLuma=false: bright bottom should be rougher than dark top.
	optsNoInv := optsInv
	optsNoInv.InvertLuma = false
	outNoInv, _, err := TexRoughness(src, optsNoInv)
	if err != nil {
		t.Fatalf("InvertLuma=false error: %v", err)
	}
	if outNoInv.NRGBAAt(8, 13).R <= outNoInv.NRGBAAt(8, 2).R {
		t.Fatalf("InvertLuma=false: expected bright pixel (%d) rougher than dark pixel (%d)",
			outNoInv.NRGBAAt(8, 13).R, outNoInv.NRGBAAt(8, 2).R)
	}

	// Higher contrast widens the separation between mid-dark (96) and mid-bright (160).
	midSrc := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		v := uint8(96)
		if y >= 8 {
			v = 160
		}
		for x := range 16 {
			midSrc.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	optsC1 := optsInv
	optsC1.Contrast = 1.0
	outC1, _, err := TexRoughness(midSrc, optsC1)
	if err != nil {
		t.Fatalf("contrast 1.0 error: %v", err)
	}
	optsC2 := optsInv
	optsC2.Contrast = 2.5
	outC2, _, err := TexRoughness(midSrc, optsC2)
	if err != nil {
		t.Fatalf("contrast 2.5 error: %v", err)
	}
	spread1 := int(outC1.NRGBAAt(8, 2).R) - int(outC1.NRGBAAt(8, 13).R)
	spread2 := int(outC2.NRGBAAt(8, 2).R) - int(outC2.NRGBAAt(8, 13).R)
	if spread2 <= spread1 {
		t.Fatalf("expected higher contrast spread (%d) > base spread (%d)", spread2, spread1)
	}
}

func TestTexRoughnessDeterminismAndFileRoundTrip(t *testing.T) {
	src := trghTestMakeRichImage(24, 24)
	opts := DefaultTexRoughnessOptions()
	opts.Preset = "stone"

	img1, rep1, err := TexRoughness(src, opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := TexRoughness(src, opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("non-deterministic pixel output")
	}
	if rep1 != rep2 {
		t.Fatalf("non-deterministic report: %+v vs %+v", rep1, rep2)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	outPath := filepath.Join(dir, "roughness.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}

	fileRep, err := TexRoughnessFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexRoughnessFile: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath {
		t.Fatalf("unexpected file paths in report: %+v", fileRep)
	}
	if fileRep.ActualMin != rep1.ActualMin || fileRep.ActualMax != rep1.ActualMax || fileRep.MeanValue != rep1.MeanValue {
		t.Fatalf("file report mismatch: got %+v, want stats from %+v", fileRep, rep1)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if !bytes.Equal(mediatexpack.InternalToNRGBA(decoded).Pix, img1.Pix) {
		t.Fatalf("file round-trip pixels differ from in-memory output")
	}
}

func TestTexRoughnessInvalidOptions(t *testing.T) {
	src := trghTestMakeRichImage(8, 8)

	if _, _, err := TexRoughness(nil, DefaultTexRoughnessOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexRoughness(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexRoughnessOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []struct {
		name string
		edit func(*TexRoughnessOptions)
	}{
		{"unknown preset", func(o *TexRoughnessOptions) { o.Preset = "obsidian" }},
		{"min > max", func(o *TexRoughnessOptions) { o.Min = 0.8; o.MinSet = true; o.Max = 0.2; o.MaxSet = true }},
		{"min < 0", func(o *TexRoughnessOptions) { o.Min = -0.1; o.MinSet = true }},
		{"max > 1", func(o *TexRoughnessOptions) { o.Max = 1.1; o.MaxSet = true }},
		{"min NaN", func(o *TexRoughnessOptions) { o.Min = math.NaN(); o.MinSet = true }},
		{"variance < 0", func(o *TexRoughnessOptions) { o.VarianceWeight = -0.1; o.VarianceWeightSet = true }},
		{"variance > 1", func(o *TexRoughnessOptions) { o.VarianceWeight = 1.2; o.VarianceWeightSet = true }},
		{"radius < 1", func(o *TexRoughnessOptions) { o.Radius = 0; o.RadiusSet = true }},
		{"radius > 16", func(o *TexRoughnessOptions) { o.Radius = 17; o.RadiusSet = true }},
		{"contrast <= 0", func(o *TexRoughnessOptions) { o.Contrast = 0; o.ContrastSet = true }},
		{"contrast Inf", func(o *TexRoughnessOptions) { o.Contrast = math.Inf(1); o.ContrastSet = true }},
	}

	for _, tc := range badOpts {
		opts := DefaultTexRoughnessOptions()
		tc.edit(&opts)
		if _, _, err := TexRoughness(src, opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	dir := t.TempDir()
	if _, err := TexRoughnessFile("", filepath.Join(dir, "out.png"), DefaultTexRoughnessOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := TexRoughnessFile(filepath.Join(dir, "in.png"), "", DefaultTexRoughnessOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := TexRoughnessFile(filepath.Join(dir, "in.png"), filepath.Join(dir, "out.bmp"), DefaultTexRoughnessOptions()); err == nil {
		t.Fatalf("expected error for unsupported output extension")
	}
}
