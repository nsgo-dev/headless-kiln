package mediatexnormal2height

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexNebulaPresets(t *testing.T) {
	presets := ListTexNebulaPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultTexNebulaOptions()
			opts.Width = 128
			opts.Height = 64
			opts.Preset = preset
			opts.Seed = 42

			img, rep, err := TexNebula(opts)
			if err != nil {
				t.Fatalf("TexNebula(%s) error: %v", preset, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 64 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Width != 128 || rep.Height != 64 || rep.Preset != preset || !rep.Equirect || rep.Seed != 42 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.StarCount <= 0 {
				t.Fatalf("expected StarCount > 0, got %d", rep.StarCount)
			}
			if !(rep.PeakLuma > rep.MeanLuma) {
				t.Fatalf("expected PeakLuma > MeanLuma, got peak=%f mean=%f", rep.PeakLuma, rep.MeanLuma)
			}
			if rep.MeanLuma <= 0 || rep.PeakLuma > 1.0 {
				t.Fatalf("luma out of expected range: mean=%f peak=%f", rep.MeanLuma, rep.PeakLuma)
			}
			// Every pixel must be opaque (A == 255).
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("pixel alpha at byte %d = %d, want 255", i, img.Pix[i])
				}
			}
		})
	}
}

func TestTexNebulaZeroStarDensityAndZeroNebula(t *testing.T) {
	opts := DefaultTexNebulaOptions()
	opts.Width = 96
	opts.Height = 48
	opts.StarDensity = 0
	opts.Seed = 7

	_, repNoStars, err := TexNebula(opts)
	if err != nil {
		t.Fatalf("TexNebula(StarDensity=0) error: %v", err)
	}
	if repNoStars.StarCount != 0 {
		t.Fatalf("expected StarCount == 0 when StarDensity == 0, got %d", repNoStars.StarCount)
	}
	if !(repNoStars.PeakLuma > repNoStars.MeanLuma) {
		t.Fatalf("expected nebula variation with StarDensity=0: peak=%f mean=%f", repNoStars.PeakLuma, repNoStars.MeanLuma)
	}

	// Pure deep-space starfield without nebula clouds.
	optsStarsOnly := DefaultTexNebulaOptions()
	optsStarsOnly.Width = 96
	optsStarsOnly.Height = 48
	optsStarsOnly.NebulaStrength = 0
	optsStarsOnly.Seed = 7

	_, repStarsOnly, err := TexNebula(optsStarsOnly)
	if err != nil {
		t.Fatalf("TexNebula(NebulaStrength=0) error: %v", err)
	}
	if repStarsOnly.StarCount <= 0 {
		t.Fatalf("expected StarCount > 0 when NebulaStrength == 0, got %d", repStarsOnly.StarCount)
	}
	if repStarsOnly.MeanLuma >= repNoStars.MeanLuma {
		t.Fatalf("expected pure starfield MeanLuma (%f) < pure nebula MeanLuma (%f)", repStarsOnly.MeanLuma, repNoStars.MeanLuma)
	}
}

func TestTexNebulaSeamlessEquirectAndTileable(t *testing.T) {
	// Equirectangular mode: horizontal wrap x=0 <-> x=W-1 must be seamless.
	eqOpts := DefaultTexNebulaOptions()
	eqOpts.Width = 128
	eqOpts.Height = 64
	eqOpts.Equirect = true
	eqOpts.StarDensity = 0 // test pure continuous nebula field seam first
	eqOpts.Seed = 11

	eqImg, _, err := TexNebula(eqOpts)
	if err != nil {
		t.Fatalf("TexNebula(equirect) error: %v", err)
	}
	hSeam := tnblTestHorizSeamMAE(eqImg)
	hInterior := tnblTestHorizInteriorMAE(eqImg)
	if hSeam > hInterior*2.5+2.0 {
		t.Fatalf("equirect horizontal seam not seamless: seamMAE=%.3f interiorMAE=%.3f", hSeam, hInterior)
	}

	// Tileable 2D mode: both horizontal and vertical wraps must be seamless (with stars enabled too).
	tileOpts := DefaultTexNebulaOptions()
	tileOpts.Width = 128
	tileOpts.Height = 128
	tileOpts.Equirect = false
	tileOpts.StarDensity = 1.0
	tileOpts.Seed = 19

	tileImg, rep, err := TexNebula(tileOpts)
	if err != nil {
		t.Fatalf("TexNebula(tileable) error: %v", err)
	}
	if rep.Equirect {
		t.Fatalf("expected rep.Equirect == false")
	}
	thSeam := tnblTestHorizSeamMAE(tileImg)
	thInterior := tnblTestHorizInteriorMAE(tileImg)
	tvSeam := tnblTestVertSeamMAE(tileImg)
	tvInterior := tnblTestVertInteriorMAE(tileImg)
	if thSeam > thInterior*3.0+3.0 {
		t.Fatalf("tileable horizontal seam too large: seamMAE=%.3f interiorMAE=%.3f", thSeam, thInterior)
	}
	if tvSeam > tvInterior*3.0+3.0 {
		t.Fatalf("tileable vertical seam too large: seamMAE=%.3f interiorMAE=%.3f", tvSeam, tvInterior)
	}
}

func TestTexNebulaDeterminism(t *testing.T) {
	opts := DefaultTexNebulaOptions()
	opts.Width = 96
	opts.Height = 48
	opts.Preset = TexNebulaPresetOrion
	opts.Seed = 12345

	imgA, repA, err := TexNebula(opts)
	if err != nil {
		t.Fatalf("first TexNebula error: %v", err)
	}
	imgB, repB, err := TexNebula(opts)
	if err != nil {
		t.Fatalf("second TexNebula error: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) {
		t.Fatalf("same seed produced different pixel buffers")
	}
	if repA != repB {
		t.Fatalf("same seed produced different reports: %+v vs %+v", repA, repB)
	}

	opts.Seed = 54321
	imgC, _, err := TexNebula(opts)
	if err != nil {
		t.Fatalf("different seed TexNebula error: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("different seeds produced identical pixel buffers")
	}
}

func TestTexNebulaFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "skybox.png")

	opts := DefaultTexNebulaOptions()
	opts.Width = 128
	opts.Height = 64
	opts.Preset = TexNebulaPresetEmerald
	opts.Seed = 99

	rep, err := TexNebulaFile(outPath, opts)
	if err != nil {
		t.Fatalf("TexNebulaFile error: %v", err)
	}
	if rep.Output != outPath {
		t.Fatalf("expected report.Output=%q, got %q", outPath, rep.Output)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output PNG: %v", err)
	}
	defer f.Close()

	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode output PNG: %v", err)
	}
	if decoded.Bounds().Dx() != 128 || decoded.Bounds().Dy() != 64 {
		t.Fatalf("decoded bounds = %v, want 128x64", decoded.Bounds())
	}
}

func TestTexNebulaInvalidOptions(t *testing.T) {
	base := DefaultTexNebulaOptions()
	base.Width = 64
	base.Height = 32

	cases := []struct {
		name   string
		mutate func(*TexNebulaOptions)
	}{
		{"width too small", func(o *TexNebulaOptions) { o.Width = 16 }},
		{"width too large", func(o *TexNebulaOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexNebulaOptions) { o.Height = 8 }},
		{"height too large", func(o *TexNebulaOptions) { o.Height = 5000 }},
		{"unknown preset", func(o *TexNebulaOptions) { o.Preset = "andromeda" }},
		{"negative star density", func(o *TexNebulaOptions) { o.StarDensity = -0.1 }},
		{"star density too high", func(o *TexNebulaOptions) { o.StarDensity = 5.5 }},
		{"nan star density", func(o *TexNebulaOptions) { o.StarDensity = math.NaN() }},
		{"negative nebula strength", func(o *TexNebulaOptions) { o.NebulaStrength = -1.0 }},
		{"nebula strength too high", func(o *TexNebulaOptions) { o.NebulaStrength = 3.5 }},
		{"inf nebula strength", func(o *TexNebulaOptions) { o.NebulaStrength = math.Inf(1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mutate(&o)
			if _, _, err := TexNebula(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := TexNebulaFile("", base); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tnblTestHorizSeamMAE(img *image.NRGBA) float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	sum := 0.0
	for y := range h {
		l := y * img.Stride
		r := l + (w-1)*4
		sum += math.Abs(float64(img.Pix[l]) - float64(img.Pix[r]))
		sum += math.Abs(float64(img.Pix[l+1]) - float64(img.Pix[r+1]))
		sum += math.Abs(float64(img.Pix[l+2]) - float64(img.Pix[r+2]))
	}
	return sum / float64(h*3)
}

func tnblTestHorizInteriorMAE(img *image.NRGBA) float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	mid := w / 2
	sum := 0.0
	for y := range h {
		l := y*img.Stride + mid*4
		r := l + 4
		sum += math.Abs(float64(img.Pix[l]) - float64(img.Pix[r]))
		sum += math.Abs(float64(img.Pix[l+1]) - float64(img.Pix[r+1]))
		sum += math.Abs(float64(img.Pix[l+2]) - float64(img.Pix[r+2]))
	}
	return sum / float64(h*3)
}

func tnblTestVertSeamMAE(img *image.NRGBA) float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	topRow := 0
	botRow := (h - 1) * img.Stride
	sum := 0.0
	for x := range w {
		t := topRow + x*4
		b := botRow + x*4
		sum += math.Abs(float64(img.Pix[t]) - float64(img.Pix[b]))
		sum += math.Abs(float64(img.Pix[t+1]) - float64(img.Pix[b+1]))
		sum += math.Abs(float64(img.Pix[t+2]) - float64(img.Pix[b+2]))
	}
	return sum / float64(w*3)
}

func tnblTestVertInteriorMAE(img *image.NRGBA) float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	r0 := (h / 2) * img.Stride
	r1 := r0 + img.Stride
	sum := 0.0
	for x := range w {
		t := r0 + x*4
		b := r1 + x*4
		sum += math.Abs(float64(img.Pix[t]) - float64(img.Pix[b]))
		sum += math.Abs(float64(img.Pix[t+1]) - float64(img.Pix[b+1]))
		sum += math.Abs(float64(img.Pix[t+2]) - float64(img.Pix[b+2]))
	}
	return sum / float64(w*3)
}
