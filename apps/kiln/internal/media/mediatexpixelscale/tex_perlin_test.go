package mediatexpixelscale

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexPerlinAllModesSeamless(t *testing.T) {
	modes := ListTexPerlinModes()
	if len(modes) != 5 {
		t.Fatalf("expected 5 modes, got %d: %v", len(modes), modes)
	}

	seen := make(map[string][]byte, len(modes))
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			opts := DefaultTexPerlinOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Seed = 42

			img, rep, err := TexPerlin(opts)
			if err != nil {
				t.Fatalf("TexPerlin(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Width != 128 || rep.Height != 128 || rep.Mode != mode || rep.Scale != opts.Scale || rep.Octaves != opts.Octaves || rep.Seed != 42 {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			if rep.MaxLuma <= rep.MinLuma {
				t.Fatalf("expected non-trivial contrast, got min=%.4f max=%.4f", rep.MinLuma, rep.MaxLuma)
			}
			if rep.SeamError >= 0.08 {
				t.Fatalf("expected seamless output (SeamError < 0.08), got %.4f", rep.SeamError)
			}
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("expected opaque alpha 255 at byte %d, got %d", i, img.Pix[i])
				}
			}
			for prevMode, prevPix := range seen {
				if bytes.Equal(prevPix, img.Pix) {
					t.Fatalf("mode %q produced identical pixels to mode %q", mode, prevMode)
				}
			}
			seen[mode] = append([]byte(nil), img.Pix...)
		})
	}
}

func TestTexPerlinRGBDecorrelated(t *testing.T) {
	opts := DefaultTexPerlinOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Mode = "rgb"
	opts.Seed = 7

	img, _, err := TexPerlin(opts)
	if err != nil {
		t.Fatalf("TexPerlin(rgb): %v", err)
	}

	diffRG, diffGB, diffRB := 0, 0, 0
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, b := img.Pix[i], img.Pix[i+1], img.Pix[i+2]
		if r != g {
			diffRG++
		}
		if g != b {
			diffGB++
		}
		if r != b {
			diffRB++
		}
	}
	total := 96 * 96
	if diffRG < total/2 || diffGB < total/2 || diffRB < total/2 {
		t.Fatalf("expected decorrelated RGB channels, got diffRG=%d diffGB=%d diffRB=%d out of %d", diffRG, diffGB, diffRB, total)
	}
}

func TestTexPerlinNormalizeAndInvert(t *testing.T) {
	opts := DefaultTexPerlinOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Mode = "perlin-fbm"
	opts.Normalize = true
	opts.Invert = false
	opts.Seed = 11

	normImg, normRep, err := TexPerlin(opts)
	if err != nil {
		t.Fatalf("TexPerlin normalize: %v", err)
	}
	if normRep.MinLuma > 1e-6 || normRep.MaxLuma < 1.0-1e-6 {
		t.Fatalf("expected Normalize=true to span [0, 1], got [%.6f, %.6f]", normRep.MinLuma, normRep.MaxLuma)
	}

	invOpts := opts
	invOpts.Invert = true
	invImg, invRep, err := TexPerlin(invOpts)
	if err != nil {
		t.Fatalf("TexPerlin invert: %v", err)
	}
	if math.Abs((normRep.MeanLuma+invRep.MeanLuma)-1.0) > 0.01 {
		t.Fatalf("expected inverted mean luma to complement normal mean luma: normal=%.4f inv=%.4f", normRep.MeanLuma, invRep.MeanLuma)
	}
	for i := 0; i < len(normImg.Pix); i += 4 {
		sum := int(normImg.Pix[i]) + int(invImg.Pix[i])
		if sum < 254 || sum > 256 {
			t.Fatalf("pixel %d not inverted: normal=%d inv=%d", i/4, normImg.Pix[i], invImg.Pix[i])
		}
	}
}

func TestTexPerlinDeterminismAndWarp(t *testing.T) {
	opts := DefaultTexPerlinOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Mode = "warped"
	opts.Warp = 0.8
	opts.Seed = 99

	imgA, repA, err := TexPerlin(opts)
	if err != nil {
		t.Fatalf("first TexPerlin: %v", err)
	}
	imgB, repB, err := TexPerlin(opts)
	if err != nil {
		t.Fatalf("second TexPerlin: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output for identical seed and options")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 100
	imgC, _, err := TexPerlin(optsDiffSeed)
	if err != nil {
		t.Fatalf("different seed TexPerlin: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seed to produce different output")
	}

	optsNoWarp := opts
	optsNoWarp.Warp = 0
	imgD, _, err := TexPerlin(optsNoWarp)
	if err != nil {
		t.Fatalf("zero warp TexPerlin: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgD.Pix) {
		t.Fatalf("expected Warp=0.8 to differ from Warp=0")
	}
}

func TestTexPerlinFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "perlin.png")

	opts := DefaultTexPerlinOptions()
	opts.Width = 80
	opts.Height = 64
	opts.Mode = "perlin-ridged"
	opts.Seed = 5

	rep, err := TexPerlinFile(outPath, opts)
	if err != nil {
		t.Fatalf("TexPerlinFile: %v", err)
	}
	if rep.Output != outPath || rep.Width != 80 || rep.Height != 64 || rep.Mode != "perlin-ridged" {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open png: %v", err)
	}
	defer f.Close()
	got, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if got.Bounds().Dx() != 80 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected decoded bounds: %v", got.Bounds())
	}
}

func TestTexPerlinInvalidOptions(t *testing.T) {
	base := DefaultTexPerlinOptions()

	cases := []struct {
		name   string
		mutate func(*TexPerlinOptions)
	}{
		{"width-low", func(o *TexPerlinOptions) { o.Width = 8 }},
		{"width-high", func(o *TexPerlinOptions) { o.Width = 4097 }},
		{"height-low", func(o *TexPerlinOptions) { o.Height = 15 }},
		{"height-high", func(o *TexPerlinOptions) { o.Height = 5000 }},
		{"mode-unknown", func(o *TexPerlinOptions) { o.Mode = "voronoi" }},
		{"scale-low", func(o *TexPerlinOptions) { o.Scale = 0 }},
		{"scale-high", func(o *TexPerlinOptions) { o.Scale = 129 }},
		{"octaves-low", func(o *TexPerlinOptions) { o.Octaves = 0 }},
		{"octaves-high", func(o *TexPerlinOptions) { o.Octaves = 9 }},
		{"persistence-zero", func(o *TexPerlinOptions) { o.Persistence = 0 }},
		{"persistence-neg", func(o *TexPerlinOptions) { o.Persistence = -0.2 }},
		{"persistence-high", func(o *TexPerlinOptions) { o.Persistence = 1.1 }},
		{"persistence-nan", func(o *TexPerlinOptions) { o.Persistence = math.NaN() }},
		{"lacunarity-low", func(o *TexPerlinOptions) { o.Lacunarity = 1 }},
		{"lacunarity-high", func(o *TexPerlinOptions) { o.Lacunarity = 5 }},
		{"warp-neg", func(o *TexPerlinOptions) { o.Warp = -0.1 }},
		{"warp-high", func(o *TexPerlinOptions) { o.Warp = 4.1 }},
		{"warp-inf", func(o *TexPerlinOptions) { o.Warp = math.Inf(1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mutate(&o)
			if _, _, err := TexPerlin(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := TexPerlinFile("", base); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
