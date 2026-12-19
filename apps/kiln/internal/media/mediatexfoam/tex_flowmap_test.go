package mediatexfoam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexFlowmapAllModes(t *testing.T) {
	modes := []string{"curl", "swirl", "radial", "river", "waves"}
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			opts := DefaultTexFlowmapOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Mode = mode
			opts.Seed = 42

			img, rep, err := TexFlowmap(opts)
			if err != nil {
				t.Fatalf("TexFlowmap(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Width != 64 || rep.Height != 64 || rep.Mode != mode || rep.Seed != 42 || rep.FlipY {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			if rep.AvgSpeed <= 0.05 {
				t.Fatalf("mode %s expected non-trivial AvgSpeed > 0.05, got %v", mode, rep.AvgSpeed)
			}
			if rep.MaxSpeed < rep.AvgSpeed || rep.MaxSpeed > 1.0 {
				t.Fatalf("mode %s invalid MaxSpeed=%v AvgSpeed=%v", mode, rep.MaxSpeed, rep.AvgSpeed)
			}
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("mode %s expected alpha 255 at byte %d, got %d", mode, i, img.Pix[i])
				}
			}
		})
	}
}

func TestTexFlowmapRiverDirection(t *testing.T) {
	opts := DefaultTexFlowmapOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Mode = "river"
	opts.Angle = 0
	opts.Turbulence = 0

	_, rep0, err := TexFlowmap(opts)
	if err != nil {
		t.Fatalf("river angle 0: %v", err)
	}
	if rep0.MeanVX <= 0.5 || math.Abs(rep0.MeanVY) >= 0.05 {
		t.Fatalf("river angle=0 turb=0 expected MeanVX>0.5 and |MeanVY|<0.05, got MeanVX=%v MeanVY=%v", rep0.MeanVX, rep0.MeanVY)
	}

	opts.Angle = 90
	_, rep90, err := TexFlowmap(opts)
	if err != nil {
		t.Fatalf("river angle 90: %v", err)
	}
	if rep90.MeanVY <= 0.5 || math.Abs(rep90.MeanVX) >= 0.05 {
		t.Fatalf("river angle=90 turb=0 expected MeanVY>0.5 and |MeanVX|<0.05, got MeanVX=%v MeanVY=%v", rep90.MeanVX, rep90.MeanVY)
	}
}

func TestTexFlowmapFlipYAndEncodeSpeed(t *testing.T) {
	base := DefaultTexFlowmapOptions()
	base.Width = 64
	base.Height = 64
	base.Mode = "river"
	base.Angle = 60
	base.Turbulence = 0.25
	base.Seed = 7

	_, repNormal, err := TexFlowmap(base)
	if err != nil {
		t.Fatalf("normal: %v", err)
	}

	flipped := base
	flipped.FlipY = true
	_, repFlipped, err := TexFlowmap(flipped)
	if err != nil {
		t.Fatalf("flipped: %v", err)
	}
	if !repFlipped.FlipY {
		t.Fatalf("expected report.FlipY=true")
	}
	if math.Abs(repNormal.MeanVY+repFlipped.MeanVY) > 1e-5 {
		t.Fatalf("FlipY did not negate MeanVY cleanly: normal=%v flipped=%v", repNormal.MeanVY, repFlipped.MeanVY)
	}
	if math.Abs(repNormal.MeanVX-repFlipped.MeanVX) > 1e-5 {
		t.Fatalf("FlipY changed MeanVX: normal=%v flipped=%v", repNormal.MeanVX, repFlipped.MeanVX)
	}

	noSpeed := base
	noSpeed.EncodeSpeed = false
	imgNoSpeed, _, err := TexFlowmap(noSpeed)
	if err != nil {
		t.Fatalf("no speed: %v", err)
	}
	for i := 2; i < len(imgNoSpeed.Pix); i += 4 {
		if imgNoSpeed.Pix[i] != 128 {
			t.Fatalf("EncodeSpeed=false expected B==128 everywhere, got %d at byte %d", imgNoSpeed.Pix[i], i)
		}
	}
}

func TestTexFlowmapCurlSeamlessAndDeterministic(t *testing.T) {
	opts := DefaultTexFlowmapOptions()
	opts.Width = 128
	opts.Height = 128
	opts.Mode = "curl"
	opts.Scale = 4.0
	opts.Octaves = 3
	opts.Seed = 13

	img1, rep1, err := TexFlowmap(opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	img2, rep2, err := TexFlowmap(opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output across runs")
	}

	// Verify opposite edges match closely (seamless tileability).
	var hDiff, vDiff float64
	w, h := opts.Width, opts.Height
	for y := 0; y < h; y++ {
		oL := y*img1.Stride + 0*4
		oR := y*img1.Stride + (w-1)*4
		hDiff += math.Abs(float64(img1.Pix[oL])-float64(img1.Pix[oR])) +
			math.Abs(float64(img1.Pix[oL+1])-float64(img1.Pix[oR+1]))
	}
	hDiff /= float64(h * 2 * 255)

	for x := 0; x < w; x++ {
		oT := 0*img1.Stride + x*4
		oB := (h-1)*img1.Stride + x*4
		vDiff += math.Abs(float64(img1.Pix[oT])-float64(img1.Pix[oB])) +
			math.Abs(float64(img1.Pix[oT+1])-float64(img1.Pix[oB+1]))
	}
	vDiff /= float64(w * 2 * 255)

	if hDiff > 0.05 || vDiff > 0.05 {
		t.Fatalf("curl mode edges not seamlessly tileable: hDiff=%.4f vDiff=%.4f", hDiff, vDiff)
	}
}

func TestTexFlowmapFileAndInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "flow.png")

	opts := DefaultTexFlowmapOptions()
	opts.Width = 32
	opts.Height = 32
	opts.Mode = "radial"
	opts.Strength = -1.2

	rep, err := TexFlowmapFile(outPath, opts)
	if err != nil {
		t.Fatalf("TexFlowmapFile: %v", err)
	}
	if rep.Output != outPath {
		t.Fatalf("expected output=%q, got %q", outPath, rep.Output)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output file missing: %v", err)
	}

	if _, err := TexFlowmapFile("", opts); err == nil {
		t.Fatalf("expected error for empty output path")
	}

	badCases := []struct {
		name string
		mut  func(*TexFlowmapOptions)
	}{
		{"width too small", func(o *TexFlowmapOptions) { o.Width = 8 }},
		{"width too large", func(o *TexFlowmapOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexFlowmapOptions) { o.Height = 0 }},
		{"unknown mode", func(o *TexFlowmapOptions) { o.Mode = "tornado" }},
		{"non-positive scale", func(o *TexFlowmapOptions) { o.Scale = 0 }},
		{"nan scale", func(o *TexFlowmapOptions) { o.Scale = math.NaN() }},
		{"octaves too small", func(o *TexFlowmapOptions) { o.Octaves = 0 }},
		{"octaves too large", func(o *TexFlowmapOptions) { o.Octaves = 9 }},
		{"zero strength", func(o *TexFlowmapOptions) { o.Strength = 0 }},
		{"strength out of range", func(o *TexFlowmapOptions) { o.Strength = 5 }},
		{"inf angle", func(o *TexFlowmapOptions) { o.Angle = math.Inf(1) }},
		{"turbulence negative", func(o *TexFlowmapOptions) { o.Turbulence = -0.1 }},
		{"turbulence over 1", func(o *TexFlowmapOptions) { o.Turbulence = 1.5 }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultTexFlowmapOptions()
			tc.mut(&o)
			if _, _, err := TexFlowmap(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
