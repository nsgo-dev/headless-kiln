package mediaexr

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexBrickWallAllBondsAndSeamless(t *testing.T) {
	bonds := ListTexBrickWallBonds()
	if len(bonds) != 6 {
		t.Fatalf("expected 6 bonds, got %d: %v", len(bonds), bonds)
	}

	seenHashes := make(map[string]string)
	for _, bName := range bonds {
		bond, err := ParseTexBrickWallBond(bName)
		if err != nil {
			t.Fatalf("ParseTexBrickWallBond(%q): %v", bName, err)
		}

		opts := DefaultTexBrickWallOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Bond = bond
		opts.Mode = TexBrickWallAlbedo
		opts.Seed = 42

		img, report, err := GenerateTexBrickWall(opts)
		if err != nil {
			t.Fatalf("GenerateTexBrickWall(%s): %v", bond, err)
		}
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Fatalf("%s: unexpected bounds %v", bond, img.Bounds())
		}
		if report.Bond != string(bond) || report.Mode != string(TexBrickWallAlbedo) {
			t.Fatalf("%s: unexpected report bond/mode: %+v", bond, report)
		}
		if report.MortarFraction <= 0.01 || report.MortarFraction >= 0.85 {
			t.Fatalf("%s: unexpected mortarFraction %.4f", bond, report.MortarFraction)
		}
		if report.HorizSeamMAE > 0.12 || report.VertSeamMAE > 0.12 {
			t.Fatalf("%s: seam MAE too high (horiz=%.4f, vert=%.4f)", bond, report.HorizSeamMAE, report.VertSeamMAE)
		}

		// Verify strict mathematical 2D periodicity across unit torus wrap boundaries.
		p, err := tbkwValidateParams(opts)
		if err != nil {
			t.Fatalf("%s: validate: %v", bond, err)
		}
		for i := 0; i < 32; i++ {
			tVal := (float64(i) + 0.37) / 32.0
			sL := tbkwEvalSample(p, 0.001, tVal)
			sR := tbkwEvalSample(p, 1.001, tVal)
			if math.Abs(sL.height-sR.height) > 1e-12 || math.Abs(sL.mask-sR.mask) > 1e-12 || math.Abs(sL.roughness-sR.roughness) > 1e-12 {
				t.Fatalf("%s: horizontal periodicity mismatch at v=%.4f: %+v vs %+v", bond, tVal, sL, sR)
			}
			sT := tbkwEvalSample(p, tVal, 0.001)
			sB := tbkwEvalSample(p, tVal, 1.001)
			if math.Abs(sT.height-sB.height) > 1e-12 || math.Abs(sT.mask-sB.mask) > 1e-12 || math.Abs(sT.roughness-sB.roughness) > 1e-12 {
				t.Fatalf("%s: vertical periodicity mismatch at u=%.4f: %+v vs %+v", bond, tVal, sT, sB)
			}
		}

		sig := string(img.Pix)
		if prev, dup := seenHashes[sig]; dup {
			t.Fatalf("bond %s produced identical pixels to %s", bond, prev)
		}
		seenHashes[sig] = string(bond)
	}
}

func TestTexBrickWallAllModes(t *testing.T) {
	opts := DefaultTexBrickWallOptions()
	opts.Width = 128
	opts.Height = 128
	opts.Bond = TexBrickWallFlemish
	opts.Seed = 7

	maps, _, err := GenerateTexBrickWallSet(opts)
	if err != nil {
		t.Fatalf("GenerateTexBrickWallSet: %v", err)
	}

	// Verify grayscale channels for height, roughness, and mask.
	for name, img := range map[string]*struct {
		mode TexBrickWallMode
	}{
		"height":    {TexBrickWallHeight},
		"roughness": {TexBrickWallRoughness},
		"mask":      {TexBrickWallMask},
	} {
		o := opts
		o.Mode = img.mode
		out, rep, err := GenerateTexBrickWall(o)
		if err != nil {
			t.Fatalf("mode %s: %v", name, err)
		}
		if rep.Mode != name {
			t.Fatalf("mode %s: report mode=%q", name, rep.Mode)
		}
		var minV, maxV uint8 = 255, 0
		for i := 0; i < len(out.Pix); i += 4 {
			r, g, b, a := out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3]
			if r != g || g != b || a != 255 {
				t.Fatalf("mode %s: expected opaque grayscale pixel, got (%d,%d,%d,%d)", name, r, g, b, a)
			}
			if r < minV {
				minV = r
			}
			if r > maxV {
				maxV = r
			}
		}
		if maxV-minV < 40 {
			t.Fatalf("mode %s: insufficient dynamic range [%d..%d]", name, minV, maxV)
		}
	}

	// Verify mortar is rougher and lower than brick faces.
	var brickH, mortarH, brickR, mortarR float64
	var brickN, mortarN float64
	for i := 0; i < len(maps.Mask.Pix); i += 4 {
		m := maps.Mask.Pix[i]
		h := float64(maps.Height.Pix[i]) / 255.0
		r := float64(maps.Roughness.Pix[i]) / 255.0
		if m >= 245 {
			brickH += h
			brickR += r
			brickN++
		} else if m <= 10 {
			mortarH += h
			mortarR += r
			mortarN++
		}
	}
	if brickN == 0 || mortarN == 0 {
		t.Fatalf("expected both brick (%.0f) and mortar (%.0f) pixels", brickN, mortarN)
	}
	if brickH/brickN <= mortarH/mortarN+0.25 {
		t.Fatalf("expected bricks higher than mortar: brick=%.3f mortar=%.3f", brickH/brickN, mortarH/mortarN)
	}
	if mortarR/mortarN <= brickR/brickN+0.10 {
		t.Fatalf("expected mortar rougher than bricks: mortar=%.3f brick=%.3f", mortarR/mortarN, brickR/brickN)
	}
}

func TestTexBrickWallDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexBrickWallOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Bond = TexBrickWallAshlar
	opts.Seed = 123

	img1, _, err := GenerateTexBrickWall(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, _, err := GenerateTexBrickWall(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("expected deterministic output for identical seed")
	}

	opts.Seed = 999
	img3, _, err := GenerateTexBrickWall(opts)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different output for different seed")
	}
}

func TestTexBrickWallMultiMapFiles(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "brick_albedo.png")
	outHeight := filepath.Join(dir, "brick_height.png")
	outRough := filepath.Join(dir, "brick_roughness.png")
	outMask := filepath.Join(dir, "brick_mask.png")

	opts := DefaultTexBrickWallOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Bond = TexBrickWallHerringbone
	opts.OutHeight = outHeight
	opts.OutRoughness = outRough
	opts.OutMask = outMask

	rep, err := GenerateTexBrickWallFiles(outAlbedo, opts)
	if err != nil {
		t.Fatalf("GenerateTexBrickWallFiles: %v", err)
	}
	if rep.Output != outAlbedo || rep.OutHeight != outHeight || rep.OutRoughness != outRough || rep.OutMask != outMask {
		t.Fatalf("unexpected report paths: %+v", rep)
	}

	for _, p := range []string{outAlbedo, outHeight, outRough, outMask} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if cfg.Width != 64 || cfg.Height != 64 {
			t.Fatalf("%s: unexpected size %dx%d", p, cfg.Width, cfg.Height)
		}
	}
}

func TestTexBrickWallValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*TexBrickWallOptions)
	}{
		{"zero_width", func(o *TexBrickWallOptions) { o.Width = 0 }},
		{"neg_height", func(o *TexBrickWallOptions) { o.Height = -8 }},
		{"bad_bond", func(o *TexBrickWallOptions) { o.Bond = "hexagonal" }},
		{"bad_mode", func(o *TexBrickWallOptions) { o.Mode = "specular" }},
		{"bad_mortar", func(o *TexBrickWallOptions) { o.Mortar = 0.5 }},
		{"bad_bevel", func(o *TexBrickWallOptions) { o.Bevel = 0.4 }},
		{"bad_wear", func(o *TexBrickWallOptions) { o.Wear = 1.5 }},
		{"bad_offset", func(o *TexBrickWallOptions) { o.Offset = -0.1 }},
		{"bad_color1", func(o *TexBrickWallOptions) { o.Color1 = "not-a-color" }},
		{"bad_color2", func(o *TexBrickWallOptions) { o.Color2 = "#12345" }},
		{"bad_mortar_color", func(o *TexBrickWallOptions) { o.MortarColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexBrickWallOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mut(&opts)
			if _, _, err := GenerateTexBrickWall(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
