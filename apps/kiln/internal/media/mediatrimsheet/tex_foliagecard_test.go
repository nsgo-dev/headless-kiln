package mediatrimsheet

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestTexFoliageCardAllKindsAndCoverage(t *testing.T) {
	for _, kindName := range ListTexFoliageCardKinds() {
		t.Run(kindName, func(t *testing.T) {
			kind, err := ParseTexFoliageCardKind(kindName)
			if err != nil {
				t.Fatalf("ParseTexFoliageCardKind(%q): %v", kindName, err)
			}
			maps, report, err := GenerateTexFoliageCard(TexFoliageCardOptions{
				Width:   96,
				Height:  96,
				Kind:    kind,
				Mode:    TexFoliageCardModeAlbedo,
				Density: 1.0,
				Dilate:  4,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("GenerateTexFoliageCard(%s): %v", kindName, err)
			}
			if report.Width != 96 || report.Height != 96 || report.Kind != kindName || report.Mode != "albedo" {
				t.Fatalf("unexpected report: %+v", report)
			}
			if report.ElementsDrawn <= 0 {
				t.Fatalf("expected ElementsDrawn > 0, got %d", report.ElementsDrawn)
			}
			if report.AlphaCoverage <= 0.05 || report.AlphaCoverage >= 0.95 {
				t.Fatalf("kind %s alpha coverage %.4f out of expected range (0.05, 0.95)", kindName, report.AlphaCoverage)
			}
			if report.MeanAlpha <= 0.05 || report.MeanAlpha >= 0.95 {
				t.Fatalf("kind %s mean alpha %.4f out of expected range (0.05, 0.95)", kindName, report.MeanAlpha)
			}

			// Verify albedo has both fully transparent and opaque pixels.
			var transparent, opaque int
			for i := 0; i < len(maps.Albedo.Pix); i += 4 {
				a := maps.Albedo.Pix[i+3]
				if a == 0 {
					transparent++
				} else if a >= 250 {
					opaque++
				}
			}
			if transparent == 0 || opaque == 0 {
				t.Fatalf("kind %s: expected both transparent (%d) and opaque (%d) pixels", kindName, transparent, opaque)
			}

			// Grass tuft should spring from the bottom edge (y = H-1).
			if kind == TexFoliageCardGrass {
				bottomOpaque := 0
				y := maps.Albedo.Bounds().Dy() - 1
				for x := 0; x < maps.Albedo.Bounds().Dx(); x++ {
					if maps.Albedo.NRGBAAt(x, y).A >= 128 {
						bottomOpaque++
					}
				}
				if bottomOpaque == 0 {
					t.Fatalf("grass kind expected opaque blades along bottom edge y=%d", y)
				}
			}
		})
	}
}

func TestTexFoliageCardAllModes(t *testing.T) {
	for _, modeName := range ListTexFoliageCardModes() {
		t.Run(modeName, func(t *testing.T) {
			mode, err := ParseTexFoliageCardMode(modeName)
			if err != nil {
				t.Fatalf("ParseTexFoliageCardMode(%q): %v", modeName, err)
			}
			maps, report, err := GenerateTexFoliageCard(TexFoliageCardOptions{
				Width:   80,
				Height:  80,
				Kind:    TexFoliageCardBranch,
				Mode:    mode,
				Density: 1.0,
				Dilate:  2,
				Seed:    11,
			})
			if err != nil {
				t.Fatalf("GenerateTexFoliageCard mode=%s: %v", modeName, err)
			}
			if report.Mode != modeName {
				t.Fatalf("report.Mode = %q, want %q", report.Mode, modeName)
			}
			img := maps.Primary
			if img == nil || img.Bounds().Dx() != 80 || img.Bounds().Dy() != 80 {
				t.Fatalf("unexpected primary image: %v", img)
			}

			switch mode {
			case TexFoliageCardModeMask:
				var zeros, whites int
				for i := 0; i < len(img.Pix); i += 4 {
					r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
					if r != g || g != b || a != 255 {
						t.Fatalf("mask pixel (%d,%d,%d,%d) is not opaque grayscale", r, g, b, a)
					}
					if r == 0 {
						zeros++
					}
					if r >= 250 {
						whites++
					}
				}
				if zeros == 0 || whites == 0 {
					t.Fatalf("mask expected both 0 (%d) and ~255 (%d) pixels", zeros, whites)
				}

			case TexFoliageCardModeNormal:
				var flatBg, tilted int
				for i := 0; i < len(img.Pix); i += 4 {
					r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
					if a != 255 {
						t.Fatalf("normal map pixel alpha=%d, want 255", a)
					}
					if r == 128 && g == 128 && b == 255 {
						flatBg++
					} else if r != 128 || g != 128 {
						tilted++
					}
				}
				if flatBg == 0 || tilted == 0 {
					t.Fatalf("normal map expected flat background (%d) and non-flat relief (%d)", flatBg, tilted)
				}

			case TexFoliageCardModeTranslucency:
				var dark, bright int
				for i := 0; i < len(img.Pix); i += 4 {
					r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
					if r != g || g != b || a != 255 {
						t.Fatalf("translucency pixel (%d,%d,%d,%d) is not opaque grayscale", r, g, b, a)
					}
					if r == 0 {
						dark++
					}
					if r >= 120 {
						bright++
					}
				}
				if dark == 0 || bright == 0 {
					t.Fatalf("translucency expected both dark (%d) and bright (%d) pixels", dark, bright)
				}
			}
		})
	}
}

func TestTexFoliageCardDilatePreservesAlphaAndBleedsRGB(t *testing.T) {
	baseOpts := TexFoliageCardOptions{
		Width:   96,
		Height:  96,
		Kind:    TexFoliageCardFern,
		Mode:    TexFoliageCardModeAlbedo,
		Density: 1.0,
		Dilate:  0,
		Seed:    42,
	}
	noDilate, _, err := GenerateTexFoliageCard(baseOpts)
	if err != nil {
		t.Fatalf("dilate=0 failed: %v", err)
	}

	dilOpts := baseOpts
	dilOpts.Dilate = 5
	withDilate, _, err := GenerateTexFoliageCard(dilOpts)
	if err != nil {
		t.Fatalf("dilate=5 failed: %v", err)
	}

	bledCount := 0
	for i := 0; i < len(noDilate.Albedo.Pix); i += 4 {
		a0 := noDilate.Albedo.Pix[i+3]
		a1 := withDilate.Albedo.Pix[i+3]
		if a0 != a1 {
			t.Fatalf("dilation altered alpha at byte %d: %d -> %d", i, a0, a1)
		}
		if a0 > 0 {
			if noDilate.Albedo.Pix[i] != withDilate.Albedo.Pix[i] ||
				noDilate.Albedo.Pix[i+1] != withDilate.Albedo.Pix[i+1] ||
				noDilate.Albedo.Pix[i+2] != withDilate.Albedo.Pix[i+2] {
				t.Fatalf("dilation altered visible pixel RGB at byte %d", i)
			}
		} else {
			// Transparent pixel: noDilate should be black (0,0,0), withDilate should have bled color near edges.
			if withDilate.Albedo.Pix[i] > 0 || withDilate.Albedo.Pix[i+1] > 0 || withDilate.Albedo.Pix[i+2] > 0 {
				bledCount++
			}
		}
	}
	if bledCount == 0 {
		t.Fatalf("expected dilate=5 to bleed RGB into transparent pixels adjacent to foliage")
	}
}

func TestTexFoliageCardDeterminism(t *testing.T) {
	opts := TexFoliageCardOptions{
		Width:     64,
		Height:    64,
		Kind:      TexFoliageCardVine,
		Mode:      TexFoliageCardModeAlbedo,
		Density:   1.2,
		Dilate:    3,
		Color1:    "#234b1e",
		Color2:    "#84bd42",
		StemColor: "#4f3a21",
		Seed:      123,
	}
	m1, r1, err := GenerateTexFoliageCard(opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	m2, r2, err := GenerateTexFoliageCard(opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if r1 != r2 {
		t.Fatalf("reports differ: %+v vs %+v", r1, r2)
	}
	if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) ||
		!bytes.Equal(m1.Mask.Pix, m2.Mask.Pix) ||
		!bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) ||
		!bytes.Equal(m1.Translucency.Pix, m2.Translucency.Pix) {
		t.Fatalf("identical seed produced non-deterministic pixels")
	}

	opts.Seed = 124
	m3, _, err := GenerateTexFoliageCard(opts)
	if err != nil {
		t.Fatalf("run 3: %v", err)
	}
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatalf("different seeds produced identical albedo")
	}
}

func TestTexFoliageCardMultiMapFileOutput(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "pine_albedo.png")
	outMask := filepath.Join(dir, "pine_mask.png")
	outNormal := filepath.Join(dir, "pine_normal.png")
	outTrans := filepath.Join(dir, "pine_trans.png")

	report, err := GenerateTexFoliageCardFile(outAlbedo, TexFoliageCardOptions{
		Width:           64,
		Height:          64,
		Kind:            TexFoliageCardPine,
		Mode:            TexFoliageCardModeAlbedo,
		Density:         1.0,
		Dilate:          4,
		Seed:            9,
		OutMask:         outMask,
		OutNormal:       outNormal,
		OutTranslucency: outTrans,
	})
	if err != nil {
		t.Fatalf("GenerateTexFoliageCardFile: %v", err)
	}
	if report.Output != outAlbedo || report.OutMask != outMask || report.OutNormal != outNormal || report.OutTranslucency != outTrans {
		t.Fatalf("unexpected report paths: %+v", report)
	}

	for _, p := range []string{outAlbedo, outMask, outNormal, outTrans} {
		img := tfgcTestReadPNG(t, p)
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s: unexpected bounds %v", p, img.Bounds())
		}
	}
}

func TestTexFoliageCardValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts TexFoliageCardOptions
	}{
		{"width-small", TexFoliageCardOptions{Width: 4, Height: 64}},
		{"width-large", TexFoliageCardOptions{Width: 8192, Height: 64}},
		{"height-small", TexFoliageCardOptions{Width: 64, Height: 4}},
		{"bad-kind", TexFoliageCardOptions{Width: 64, Height: 64, Kind: "cactus"}},
		{"bad-mode", TexFoliageCardOptions{Width: 64, Height: 64, Mode: "metallic"}},
		{"density-low", TexFoliageCardOptions{Width: 64, Height: 64, Density: 0.05}},
		{"density-high", TexFoliageCardOptions{Width: 64, Height: 64, Density: 5.0}},
		{"dilate-neg", TexFoliageCardOptions{Width: 64, Height: 64, Dilate: -1}},
		{"dilate-high", TexFoliageCardOptions{Width: 64, Height: 64, Dilate: 32}},
		{"bad-color1", TexFoliageCardOptions{Width: 64, Height: 64, Color1: "not-hex"}},
		{"bad-color2", TexFoliageCardOptions{Width: 64, Height: 64, Color2: "#12"}},
		{"bad-stem", TexFoliageCardOptions{Width: 64, Height: 64, StemColor: "#zzzzzz"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := GenerateTexFoliageCard(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := GenerateTexFoliageCardFile("", TexFoliageCardOptions{Width: 64, Height: 64}); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tfgcTestReadPNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return img
}
