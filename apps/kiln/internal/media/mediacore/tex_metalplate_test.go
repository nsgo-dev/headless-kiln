package mediacore

import (
	"bytes"
	"image"
	"math"
	"path/filepath"
	"testing"
)

func TestTexMetalPlateAllPatternsAndModes(t *testing.T) {
	patterns := []TexMetalPlatePattern{
		TexMetalPlateTreadplate,
		TexMetalPlateRiveted,
		TexMetalPlateSciFi,
		TexMetalPlateCorrugated,
		TexMetalPlateGrate,
	}
	modes := []TexMetalPlateMode{
		TexMetalPlateAlbedo,
		TexMetalPlateHeight,
		TexMetalPlateRoughness,
		TexMetalPlateMetallic,
	}

	albedoHashes := make(map[string]TexMetalPlatePattern)
	for _, pat := range patterns {
		for _, mode := range modes {
			opts := DefaultTexMetalPlateOptions()
			opts.Pattern = pat
			opts.Mode = mode
			opts.Width = 64
			opts.Height = 64
			opts.Rows = 3
			opts.Cols = 3
			opts.Seed = 42

			img, rep, err := GenerateTexMetalPlate(opts)
			if err != nil {
				t.Fatalf("pattern=%s mode=%s: %v", pat, mode, err)
			}
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("pattern=%s mode=%s: unexpected bounds %v", pat, mode, img.Bounds())
			}
			if rep.Pattern != string(pat) || rep.Mode != string(mode) {
				t.Fatalf("pattern=%s mode=%s: unexpected report %+v", pat, mode, rep)
			}

			// Verify non-flat output and grayscale invariant for scalar PBR channels.
			var minV, maxV uint8 = 255, 0
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					c := img.NRGBAAt(x, y)
					if c.A != 255 {
						t.Fatalf("pattern=%s mode=%s: expected opaque alpha at (%d,%d), got %d", pat, mode, x, y, c.A)
					}
					if mode != TexMetalPlateAlbedo && (c.R != c.G || c.G != c.B) {
						t.Fatalf("pattern=%s mode=%s: expected grayscale pixel, got %+v", pat, mode, c)
					}
					if c.R < minV {
						minV = c.R
					}
					if c.R > maxV {
						maxV = c.R
					}
				}
			}
			if maxV-minV < 15 {
				t.Fatalf("pattern=%s mode=%s: output lacks dynamic range (min=%d max=%d)", pat, mode, minV, maxV)
			}

			// Verify strict seamless wrap continuity across horizontal and vertical boundaries.
			// Compare opposite border edges (pixel 0 vs pixel W-1) which are 1 pixel apart on the torus.
			if rep.HorizSeamMAE > 0.14 || rep.VertSeamMAE > 0.14 {
				t.Fatalf("pattern=%s mode=%s: high seam MAE horiz=%.4f vert=%.4f", pat, mode, rep.HorizSeamMAE, rep.VertSeamMAE)
			}

			if mode == TexMetalPlateAlbedo {
				key := string(img.Pix)
				if prev, dup := albedoHashes[key]; dup {
					t.Fatalf("pattern %s produced identical albedo to %s", pat, prev)
				}
				albedoHashes[key] = pat
			}
		}
	}
}

func TestTexMetalPlateExactToroidalPeriodicity(t *testing.T) {
	// Evaluate the underlying shader at (u, v) and (u+1, v+1) across all 5 patterns, including odd rows/cols.
	for _, pat := range []TexMetalPlatePattern{
		TexMetalPlateTreadplate,
		TexMetalPlateRiveted,
		TexMetalPlateSciFi,
		TexMetalPlateCorrugated,
		TexMetalPlateGrate,
	} {
		opts := DefaultTexMetalPlateOptions()
		opts.Pattern = pat
		opts.Rows = 3
		opts.Cols = 5
		opts.Rust = 0.35
		opts.Scratches = 0.4
		opts.Seed = 7
		p, err := tmtpResolveParams(opts)
		if err != nil {
			t.Fatalf("resolve %s: %v", pat, err)
		}

		for _, uv := range [][2]float64{{0.0, 0.0}, {0.13, 0.77}, {0.999, 0.5}, {0.5, 0.999}} {
			s0 := tmtpEvalPattern(p, uv[0], uv[1])
			a0, h0, r0, m0, ru0 := tmtpShade(p, s0, uv[0], uv[1])

			s1 := tmtpEvalPattern(p, uv[0]+1.0, uv[1]+1.0)
			a1, h1, r1, m1, ru1 := tmtpShade(p, s1, uv[0]+1.0, uv[1]+1.0)

			if math.Abs(h0-h1) > 1e-9 || math.Abs(r0-r1) > 1e-9 || math.Abs(m0-m1) > 1e-9 || math.Abs(ru0-ru1) > 1e-9 ||
				math.Abs(a0[0]-a1[0]) > 1e-9 || math.Abs(a0[1]-a1[1]) > 1e-9 || math.Abs(a0[2]-a1[2]) > 1e-9 {
				t.Fatalf("pattern=%s not strictly periodic at %v", pat, uv)
			}
		}
	}
}

func TestTexMetalPlateDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexMetalPlateOptions()
	opts.Pattern = TexMetalPlateSciFi
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 99

	img1, _, err := GenerateTexMetalPlate(opts)
	if err != nil {
		t.Fatal(err)
	}
	img2, _, err := GenerateTexMetalPlate(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("expected byte-identical deterministic output for same seed")
	}

	opts.Seed = 100
	img3, _, err := GenerateTexMetalPlate(opts)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different output for different seed")
	}
}

func TestTexMetalPlateRustAndRivetsToggles(t *testing.T) {
	// Rust = 0 vs Rust = 0.75: check RustFraction, Roughness increase, and Metallic decrease.
	cleanOpts := DefaultTexMetalPlateOptions()
	cleanOpts.Pattern = TexMetalPlateRiveted
	cleanOpts.Width = 64
	cleanOpts.Height = 64
	cleanOpts.Rust = 0.0
	cleanOpts.RustSet = true

	rustyOpts := cleanOpts
	rustyOpts.Rust = 0.75

	cleanSet, cleanRep, err := GenerateTexMetalPlateSet(cleanOpts, false, true, true)
	if err != nil {
		t.Fatal(err)
	}
	rustySet, rustyRep, err := GenerateTexMetalPlateSet(rustyOpts, false, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if cleanRep.RustFraction != 0 {
		t.Fatalf("expected 0 rustFraction when rust=0, got %f", cleanRep.RustFraction)
	}
	if rustyRep.RustFraction <= 0.15 {
		t.Fatalf("expected significant rustFraction when rust=0.75, got %f", rustyRep.RustFraction)
	}
	if tmtpTestMeanChannel(rustySet.Roughness) <= tmtpTestMeanChannel(cleanSet.Roughness) {
		t.Fatalf("expected rust to increase mean roughness")
	}
	if tmtpTestMeanChannel(rustySet.Metallic) >= tmtpTestMeanChannel(cleanSet.Metallic) {
		t.Fatalf("expected rust to decrease mean metallic")
	}

	// Rivets toggle on riveted pattern: disabling rivets must change the heightmap.
	noRivets := cleanOpts
	noRivets.Mode = TexMetalPlateHeight
	noRivets.Rivets = false
	noRivets.RivetsSet = true

	withRivets := noRivets
	withRivets.Rivets = true

	hNo, repNo, err := GenerateTexMetalPlate(noRivets)
	if err != nil {
		t.Fatal(err)
	}
	hYes, repYes, err := GenerateTexMetalPlate(withRivets)
	if err != nil {
		t.Fatal(err)
	}
	if repNo.Rivets || !repYes.Rivets {
		t.Fatalf("unexpected rivet flags in reports: no=%v yes=%v", repNo.Rivets, repYes.Rivets)
	}
	if bytes.Equal(hNo.Pix, hYes.Pix) {
		t.Fatalf("expected -rivets toggle to alter riveted heightmap")
	}
}

func TestTexMetalPlateMultiMapConsistencyAndFileWrite(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "plate_albedo.png")
	heightPath := filepath.Join(dir, "plate_height.png")
	roughPath := filepath.Join(dir, "plate_rough.png")
	metalPath := filepath.Join(dir, "plate_metal.png")

	opts := DefaultTexMetalPlateOptions()
	opts.Pattern = TexMetalPlateTreadplate
	opts.Mode = TexMetalPlateAlbedo
	opts.Width = 48
	opts.Height = 48
	opts.Seed = 17

	set, _, err := GenerateTexMetalPlateSet(opts, true, true, true)
	if err != nil {
		t.Fatal(err)
	}

	// Compare auxiliary maps against single-mode calls.
	for _, tc := range []struct {
		mode TexMetalPlateMode
		got  *image.NRGBA
	}{
		{TexMetalPlateHeight, set.Height},
		{TexMetalPlateRoughness, set.Roughness},
		{TexMetalPlateMetallic, set.Metallic},
	} {
		o := opts
		o.Mode = tc.mode
		single, _, err := GenerateTexMetalPlate(o)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(tc.got.Pix, single.Pix) {
			t.Fatalf("multi-map %s differs from single-mode %s", tc.mode, tc.mode)
		}
	}

	rep, err := GenerateTexMetalPlateFile(albedoPath, opts, TexMetalPlateAuxPaths{
		Height:    heightPath,
		Roughness: roughPath,
		Metallic:  metalPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Output != albedoPath || rep.HeightOutput != heightPath || rep.RoughnessOutput != roughPath || rep.MetallicOutput != metalPath {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}

func TestTexMetalPlateValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexMetalPlateOptions)
	}{
		{"bad pattern", func(o *TexMetalPlateOptions) { o.Pattern = "wood" }},
		{"bad mode", func(o *TexMetalPlateOptions) { o.Mode = "specular" }},
		{"negative width", func(o *TexMetalPlateOptions) { o.Width = -1 }},
		{"huge height", func(o *TexMetalPlateOptions) { o.Height = MaxTexMetalPlateDim + 1 }},
		{"negative rows", func(o *TexMetalPlateOptions) { o.Rows = -2 }},
		{"huge cols", func(o *TexMetalPlateOptions) { o.Cols = MaxTexMetalPlateGrid + 1 }},
		{"negative seam", func(o *TexMetalPlateOptions) { o.Seam = -0.01; o.SeamSet = true }},
		{"huge seam", func(o *TexMetalPlateOptions) { o.Seam = 0.5; o.SeamSet = true }},
		{"negative rust", func(o *TexMetalPlateOptions) { o.Rust = -0.1; o.RustSet = true }},
		{"rust over 1", func(o *TexMetalPlateOptions) { o.Rust = 1.2; o.RustSet = true }},
		{"scratches over 1", func(o *TexMetalPlateOptions) { o.Scratches = 1.5; o.ScratchSet = true }},
		{"bad base color", func(o *TexMetalPlateOptions) { o.BaseColor = "not-a-hex" }},
		{"bad rust color", func(o *TexMetalPlateOptions) { o.RustColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultTexMetalPlateOptions()
			o.Width = 32
			o.Height = 32
			tc.edit(&o)
			if _, _, err := GenerateTexMetalPlate(o); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexMetalPlateFile("", DefaultTexMetalPlateOptions(), TexMetalPlateAuxPaths{}); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tmtpTestMeanChannel(img *image.NRGBA) float64 {
	b := img.Bounds()
	var sum float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			sum += float64(img.NRGBAAt(x, y).R)
		}
	}
	return sum / float64(b.Dx()*b.Dy())
}
