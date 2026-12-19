package mediatrimsheet

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestTexFoliageTypesAndCoverage(t *testing.T) {
	types := ListTexFoliageTypes()
	if len(types) != 5 {
		t.Fatalf("expected 5 foliage types, got %d: %v", len(types), types)
	}

	for _, name := range types {
		t.Run(name, func(t *testing.T) {
			ft, err := ParseTexFoliageType(name)
			if err != nil {
				t.Fatalf("ParseTexFoliageType(%q): %v", name, err)
			}
			opts := DefaultTexFoliageOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Type = ft

			img, rep, err := GenerateTexFoliage(opts)
			if err != nil {
				t.Fatalf("GenerateTexFoliage(%s): %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Width != 128 || rep.Height != 128 || rep.Type != name || rep.Season != string(DefaultTexFoliageSeason) || rep.AlphaMask {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.LeavesDrawn <= 0 {
				t.Fatalf("type %s: expected LeavesDrawn > 0, got %d", name, rep.LeavesDrawn)
			}
			if rep.OpaqueFraction <= 0.05 || rep.OpaqueFraction >= 0.95 {
				t.Fatalf("type %s: expected 0.05 < OpaqueFraction < 0.95, got %.4f", name, rep.OpaqueFraction)
			}

			// Verify image has both fully transparent and opaque pixels.
			hasTransparent := false
			hasOpaque := false
			for y := range 128 {
				for x := range 128 {
					a := img.NRGBAAt(x, y).A
					if a == 0 {
						hasTransparent = true
					}
					if a >= 250 {
						hasOpaque = true
					}
				}
			}
			if !hasTransparent || !hasOpaque {
				t.Fatalf("type %s: expected both transparent and opaque regions (transparent=%t, opaque=%t)", name, hasTransparent, hasOpaque)
			}
		})
	}
}

func TestTexFoliageSeasons(t *testing.T) {
	seasons := ListTexFoliageSeasons()
	if len(seasons) != 5 {
		t.Fatalf("expected 5 foliage seasons, got %d: %v", len(seasons), seasons)
	}

	seen := make(map[string][]byte, len(seasons))
	for _, name := range seasons {
		t.Run(name, func(t *testing.T) {
			s, err := ParseTexFoliageSeason(name)
			if err != nil {
				t.Fatalf("ParseTexFoliageSeason(%q): %v", name, err)
			}
			opts := DefaultTexFoliageOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Type = TexFoliageTypeBranch
			opts.Season = s

			img, rep, err := GenerateTexFoliage(opts)
			if err != nil {
				t.Fatalf("GenerateTexFoliage(%s): %v", name, err)
			}
			if rep.Season != name {
				t.Fatalf("expected season %q, got %q", name, rep.Season)
			}
			if rep.OpaqueFraction <= 0.05 || rep.OpaqueFraction >= 0.95 {
				t.Fatalf("season %s: unexpected OpaqueFraction %.4f", name, rep.OpaqueFraction)
			}
			for prevName, prevPix := range seen {
				if bytes.Equal(img.Pix, prevPix) {
					t.Fatalf("season %s produced identical pixels to %s", name, prevName)
				}
			}
			seen[name] = append([]byte(nil), img.Pix...)
		})
	}
}

func TestTexFoliageAlphaMask(t *testing.T) {
	opts := DefaultTexFoliageOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Type = TexFoliageTypeFern
	opts.AlphaMask = true

	img, rep, err := GenerateTexFoliage(opts)
	if err != nil {
		t.Fatalf("GenerateTexFoliage(alphaMask): %v", err)
	}
	if !rep.AlphaMask {
		t.Fatalf("expected report.AlphaMask == true")
	}
	if rep.OpaqueFraction <= 0.05 || rep.OpaqueFraction >= 0.95 {
		t.Fatalf("unexpected OpaqueFraction %.4f", rep.OpaqueFraction)
	}

	hasBlack := false
	hasWhite := false
	for y := range 96 {
		for x := range 96 {
			c := img.NRGBAAt(x, y)
			if c.A != 255 {
				t.Fatalf("alpha mask pixel (%d,%d) has A=%d, want 255", x, y, c.A)
			}
			if c.R != c.G || c.G != c.B {
				t.Fatalf("alpha mask pixel (%d,%d) not grayscale: %+v", x, y, c)
			}
			if c.R == 0 {
				hasBlack = true
			}
			if c.R >= 250 {
				hasWhite = true
			}
		}
	}
	if !hasBlack || !hasWhite {
		t.Fatalf("expected alpha mask to contain both black (0) and white (>=250) pixels (black=%t, white=%t)", hasBlack, hasWhite)
	}
}

func TestTexFoliageDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexFoliageOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Type = TexFoliageTypeIvy
	opts.Season = TexFoliageSeasonAutumn
	opts.Density = 16
	opts.Seed = 42

	img1, rep1, err := GenerateTexFoliage(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexFoliage(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("expected bit-identical pixels for identical options and seed")
	}
	if rep1 != rep2 {
		t.Fatalf("expected identical reports: %+v vs %+v", rep1, rep2)
	}

	optsDiff := opts
	optsDiff.Seed = 1337
	img3, _, err := GenerateTexFoliage(optsDiff)
	if err != nil {
		t.Fatalf("diff seed run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different pixels for different seed")
	}
}

func TestTexFoliageFileOutput(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "nested", "foliage.png")
	opts := DefaultTexFoliageOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Type = TexFoliageTypePalm
	opts.Season = TexFoliageSeasonAlien

	rep, err := GenerateTexFoliageFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexFoliageFile: %v", err)
	}
	if rep.Output != outPath || rep.Width != 64 || rep.Height != 64 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}

func TestTexFoliageValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexFoliageOptions)
	}{
		{"width too small", func(o *TexFoliageOptions) { o.Width = 32 }},
		{"width too large", func(o *TexFoliageOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexFoliageOptions) { o.Height = 16 }},
		{"height too large", func(o *TexFoliageOptions) { o.Height = 5000 }},
		{"unknown type", func(o *TexFoliageOptions) { o.Type = "cactus" }},
		{"unknown season", func(o *TexFoliageOptions) { o.Season = "monsoon" }},
		{"density too small", func(o *TexFoliageOptions) { o.Density = 2 }},
		{"density too large", func(o *TexFoliageOptions) { o.Density = 256 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexFoliageOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexFoliage(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexFoliageFile("", DefaultTexFoliageOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
