package mediatrimsheet

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexFlowParseAndList(t *testing.T) {
	modes := ListTexFlowModes()
	if len(modes) != 6 {
		t.Fatalf("expected 6 gen tex flow modes, got %d (%v)", len(modes), modes)
	}
	for _, name := range modes {
		got, err := ParseTexFlowMode("  " + name + " ")
		if err != nil || string(got) != name {
			t.Fatalf("ParseTexFlowMode(%q) = %q, %v", name, got, err)
		}
	}
	if _, err := ParseTexFlowMode("tornado"); err == nil {
		t.Fatalf("expected error for invalid flow mode")
	}
}

func TestTexFlowAllModesAndSeamlessness(t *testing.T) {
	for _, modeName := range ListTexFlowModes() {
		t.Run(modeName, func(t *testing.T) {
			opts := DefaultTexFlowOptions()
			opts.Mode = TexFlowMode(modeName)
			opts.Width = 128
			opts.Height = 128
			opts.Scale = 4
			opts.Octaves = 3
			opts.Strength = 1.0
			opts.Turbulence = 0.35
			opts.Seed = 7

			img, rep, err := GenerateTexFlow(opts)
			if err != nil {
				t.Fatalf("GenerateTexFlow(%s) failed: %v", modeName, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Mode != modeName || rep.Width != 128 || rep.Height != 128 || rep.Scale != 4 {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			if rep.MeanSpeed <= 0.05 || rep.MaxSpeed <= 0.2 || rep.MaxSpeed > 1.0+1e-9 {
				t.Fatalf("%s unexpected speed range: mean=%.4f max=%.4f", modeName, rep.MeanSpeed, rep.MaxSpeed)
			}

			for i := 0; i < len(img.Pix); i += 4 {
				if img.Pix[i+3] != 255 {
					t.Fatalf("expected opaque alpha 255, got %d", img.Pix[i+3])
				}
			}

			// Verify exact mathematical 2D toroidal periodicity v(u+1, v) == v(u, v) and v(u, v+1) == v(u, v).
			for _, u := range []float64{0.003, 0.17, 0.5, 0.83, 0.997} {
				for _, v := range []float64{0.004, 0.23, 0.5, 0.79, 0.996} {
					vx0, vy0 := tflwEval(opts, u, v)
					vxU, vyU := tflwEval(opts, u+1.0, v)
					vxV, vyV := tflwEval(opts, u, v+1.0)
					if math.Abs(vx0-vxU) > 1e-12 || math.Abs(vy0-vyU) > 1e-12 ||
						math.Abs(vx0-vxV) > 1e-12 || math.Abs(vy0-vyV) > 1e-12 {
						t.Fatalf("%s not strictly periodic at (%.3f,%.3f): (%.12f,%.12f) vs u+1(%.12f,%.12f) v+1(%.12f,%.12f)",
							modeName, u, v, vx0, vy0, vxU, vyU, vxV, vyV)
					}
				}
			}

			if rep.SeamMAE > 0.08 {
				t.Fatalf("%s SeamMAE too high: %.4f (horiz=%.4f vert=%.4f)", modeName, rep.SeamMAE, rep.HorizSeamMAE, rep.VertSeamMAE)
			}
		})
	}
}

func TestTexFlowCurlNearDivergenceFree(t *testing.T) {
	curlOpts := DefaultTexFlowOptions()
	curlOpts.Mode = TexFlowCurl
	curlOpts.Width = 128
	curlOpts.Height = 128
	curlOpts.Scale = 4
	curlOpts.Octaves = 3
	curlOpts.Strength = 0.8
	curlOpts.Seed = 42

	_, curlRep, err := GenerateTexFlow(curlOpts)
	if err != nil {
		t.Fatalf("GenerateTexFlow(curl): %v", err)
	}

	radialOpts := DefaultTexFlowOptions()
	radialOpts.Mode = TexFlowRadial
	radialOpts.Width = 128
	radialOpts.Height = 128
	radialOpts.Turbulence = 0
	radialOpts.Strength = 0.8

	_, radialRep, err := GenerateTexFlow(radialOpts)
	if err != nil {
		t.Fatalf("GenerateTexFlow(radial): %v", err)
	}

	if curlRep.MeanDivergence >= 0.15 {
		t.Fatalf("expected curl MeanDivergence < 0.15, got %.6f", curlRep.MeanDivergence)
	}
	if radialRep.MeanDivergence <= curlRep.MeanDivergence*10.0 {
		t.Fatalf("expected radial divergence (%.4f) >> curl divergence (%.6f)", radialRep.MeanDivergence, curlRep.MeanDivergence)
	}
}

func TestTexFlowRiverAngleAndChannels(t *testing.T) {
	opts := DefaultTexFlowOptions()
	opts.Mode = TexFlowRiver
	opts.Width = 32
	opts.Height = 32
	opts.Angle = 0
	opts.Turbulence = 0
	opts.Strength = 1.0
	opts.BlueSpeed = true

	img, _, err := GenerateTexFlow(opts)
	if err != nil {
		t.Fatalf("GenerateTexFlow(river 0 deg): %v", err)
	}
	// Angle 0 -> vx=+1 (R=255), vy=0 (G=128), speed=1 (B=255).
	if img.Pix[0] != 255 || img.Pix[1] != 128 || img.Pix[2] != 255 {
		t.Fatalf("expected (255,128,255) for 0-deg river, got (%d,%d,%d)", img.Pix[0], img.Pix[1], img.Pix[2])
	}

	opts.Angle = 90
	img90, _, err := GenerateTexFlow(opts)
	if err != nil {
		t.Fatalf("GenerateTexFlow(river 90 deg): %v", err)
	}
	// Angle 90 -> vx=0 (R=128), vy=+1 (G=255), speed=1 (B=255).
	if img90.Pix[0] != 128 || img90.Pix[1] != 255 || img90.Pix[2] != 255 {
		t.Fatalf("expected (128,255,255) for 90-deg river, got (%d,%d,%d)", img90.Pix[0], img90.Pix[1], img90.Pix[2])
	}

	// FlipY negates vy -> G=0.
	opts.FlipY = true
	img90Flip, _, err := GenerateTexFlow(opts)
	if err != nil {
		t.Fatalf("GenerateTexFlow(river 90 deg flip-y): %v", err)
	}
	if img90Flip.Pix[0] != 128 || img90Flip.Pix[1] != 0 || img90Flip.Pix[2] != 255 {
		t.Fatalf("expected (128,0,255) for 90-deg river with flip-y, got (%d,%d,%d)", img90Flip.Pix[0], img90Flip.Pix[1], img90Flip.Pix[2])
	}

	// BlueSpeed=false sets B=128 everywhere.
	opts.BlueSpeed = false
	imgNoBlue, _, err := GenerateTexFlow(opts)
	if err != nil {
		t.Fatalf("GenerateTexFlow(blue-speed=false): %v", err)
	}
	for i := 0; i < len(imgNoBlue.Pix); i += 4 {
		if imgNoBlue.Pix[i+2] != 128 {
			t.Fatalf("expected B=128 when BlueSpeed=false, got %d at pixel %d", imgNoBlue.Pix[i+2], i/4)
		}
	}
}

func TestTexFlowDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexFlowOptions()
	opts.Mode = TexFlowCurl
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 123

	img1, rep1, err := GenerateTexFlow(opts)
	if err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	img2, rep2, err := GenerateTexFlow(opts)
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("expected byte-identical deterministic output")
	}
	if rep1 != rep2 {
		t.Fatalf("expected identical reports: %+v vs %+v", rep1, rep2)
	}

	opts.Seed = 456
	img3, _, err := GenerateTexFlow(opts)
	if err != nil {
		t.Fatalf("different seed run failed: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce different output")
	}
}

func TestTexFlowValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexFlowOptions)
	}{
		{"bad-mode", func(o *TexFlowOptions) { o.Mode = "bogus" }},
		{"width-low", func(o *TexFlowOptions) { o.Width = 8 }},
		{"width-high", func(o *TexFlowOptions) { o.Width = 4097 }},
		{"height-low", func(o *TexFlowOptions) { o.Height = 4 }},
		{"height-high", func(o *TexFlowOptions) { o.Height = 4097 }},
		{"scale-low", func(o *TexFlowOptions) { o.Scale = -1 }},
		{"scale-high", func(o *TexFlowOptions) { o.Scale = 128 }},
		{"octaves-low", func(o *TexFlowOptions) { o.Octaves = -1 }},
		{"octaves-high", func(o *TexFlowOptions) { o.Octaves = 9 }},
		{"strength-low", func(o *TexFlowOptions) { o.Strength = -17 }},
		{"strength-high", func(o *TexFlowOptions) { o.Strength = 32 }},
		{"strength-nan", func(o *TexFlowOptions) { o.Strength = math.NaN() }},
		{"turbulence-neg", func(o *TexFlowOptions) { o.Turbulence = -0.1 }},
		{"turbulence-high", func(o *TexFlowOptions) { o.Turbulence = 12 }},
		{"angle-inf", func(o *TexFlowOptions) { o.Angle = math.Inf(1) }},
		{"spiral-low", func(o *TexFlowOptions) { o.Spiral = -1.5 }},
		{"spiral-high", func(o *TexFlowOptions) { o.Spiral = 1.5 }},
		{"center-x-low", func(o *TexFlowOptions) { o.CenterX = -0.1 }},
		{"center-y-high", func(o *TexFlowOptions) { o.CenterY = 1.2 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexFlowOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexFlow(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestTexFlowFileRoundtrip(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "flow.png")

	opts := DefaultTexFlowOptions()
	opts.Mode = TexFlowVortex
	opts.Width = 64
	opts.Height = 48
	opts.Spiral = 0.25

	rep, err := GenerateTexFlowFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexFlowFile failed: %v", err)
	}
	if rep.Output != outPath {
		t.Fatalf("unexpected report output: %q", rep.Output)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output png: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode output png: %v", err)
	}
	if decoded.Bounds().Dx() != 64 || decoded.Bounds().Dy() != 48 {
		t.Fatalf("unexpected decoded bounds: %v", decoded.Bounds())
	}

	if _, err := GenerateTexFlowFile("  ", opts); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
