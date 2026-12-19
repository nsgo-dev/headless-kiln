package mediatexnormal2height

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexNeonModesAndPeakLuminance(t *testing.T) {
	modes := ListTexNeonModes()
	if len(modes) != 5 {
		t.Fatalf("expected 5 modes, got %v", modes)
	}

	seen := make(map[string][]byte, len(modes))
	for _, m := range modes {
		img, rep, err := GenerateTexNeon(TexNeonOptions{
			Width:  128,
			Height: 128,
			Mode:   TexNeonMode(m),
		})
		if err != nil {
			t.Fatalf("mode %s failed: %v", m, err)
		}
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Fatalf("mode %s: unexpected bounds %v", m, img.Bounds())
		}
		if rep.Mode != m {
			t.Fatalf("mode %s: report mode %q", m, rep.Mode)
		}
		if rep.PeakLuminance <= 0.9 {
			t.Fatalf("mode %s: expected hot tube core PeakLuminance > 0.9, got %.4f", m, rep.PeakLuminance)
		}
		if rep.TubeCoverage <= 0 || rep.TubeCoverage >= 0.95 {
			t.Fatalf("mode %s: unexpected TubeCoverage %.4f", m, rep.TubeCoverage)
		}
		if rep.MeanLuminance <= 0.02 {
			t.Fatalf("mode %s: expected positive MeanLuminance, got %.4f", m, rep.MeanLuminance)
		}
		// Opaque backing should have alpha=255 everywhere.
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] != 255 {
				t.Fatalf("mode %s: expected opaque pixel alpha=255 at byte %d, got %d", m, i, img.Pix[i])
			}
		}
		for prevMode, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("modes %s and %s produced identical images", prevMode, m)
			}
		}
		seen[m] = img.Pix
	}
}

func TestTexNeonPalettes(t *testing.T) {
	palettes := ListTexNeonPalettes()
	if len(palettes) != 5 {
		t.Fatalf("expected 5 palettes, got %v", palettes)
	}

	seen := make(map[string][]byte, len(palettes))
	for _, pal := range palettes {
		img, rep, err := GenerateTexNeon(TexNeonOptions{
			Width:   128,
			Height:  128,
			Mode:    TexNeonModeEmblem,
			Palette: TexNeonPalette(pal),
		})
		if err != nil {
			t.Fatalf("palette %s failed: %v", pal, err)
		}
		if rep.Palette != pal {
			t.Fatalf("palette %s: report palette %q", pal, rep.Palette)
		}
		if rep.PeakLuminance <= 0.9 {
			t.Fatalf("palette %s: expected PeakLuminance > 0.9, got %.4f", pal, rep.PeakLuminance)
		}
		for prevPal, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("palettes %s and %s produced identical images", prevPal, pal)
			}
		}
		seen[pal] = img.Pix
	}
}

func TestTexNeonGlowIncreasesMeanLuminance(t *testing.T) {
	_, lowRep, err := GenerateTexNeon(TexNeonOptions{
		Width:  128,
		Height: 128,
		Mode:   TexNeonModeFrame,
		Glow:   4.0,
	})
	if err != nil {
		t.Fatalf("low glow failed: %v", err)
	}

	_, highRep, err := GenerateTexNeon(TexNeonOptions{
		Width:  128,
		Height: 128,
		Mode:   TexNeonModeFrame,
		Glow:   36.0,
	})
	if err != nil {
		t.Fatalf("high glow failed: %v", err)
	}

	if highRep.MeanLuminance <= lowRep.MeanLuminance {
		t.Fatalf("expected higher glow to increase MeanLuminance: low=%.6f high=%.6f",
			lowRep.MeanLuminance, highRep.MeanLuminance)
	}
}

func TestTexNeonTransparentAlpha(t *testing.T) {
	img, rep, err := GenerateTexNeon(TexNeonOptions{
		Width:       160,
		Height:      160,
		Mode:        TexNeonModeArrow,
		Glow:        6.0,
		Transparent: true,
	})
	if err != nil {
		t.Fatalf("transparent neon failed: %v", err)
	}
	if !rep.Transparent {
		t.Fatalf("expected report Transparent=true")
	}
	if rep.PeakLuminance <= 0.9 {
		t.Fatalf("expected PeakLuminance > 0.9 in transparent mode, got %.4f", rep.PeakLuminance)
	}

	zeroAlpha := 0
	fullAlpha := 0
	for i := 3; i < len(img.Pix); i += 4 {
		switch img.Pix[i] {
		case 0:
			zeroAlpha++
		case 255:
			fullAlpha++
		}
	}
	if zeroAlpha == 0 {
		t.Fatalf("expected some fully transparent background pixels (alpha=0)")
	}
	if fullAlpha == 0 {
		t.Fatalf("expected some fully opaque tube core pixels (alpha=255)")
	}
}

func TestTexNeonHexColorOverridesAndScanlines(t *testing.T) {
	baseImg, baseRep, err := GenerateTexNeon(TexNeonOptions{
		Width:  128,
		Height: 128,
		Mode:   TexNeonModeSynthwave,
	})
	if err != nil {
		t.Fatalf("base failed: %v", err)
	}

	overrideImg, overrideRep, err := GenerateTexNeon(TexNeonOptions{
		Width:          128,
		Height:         128,
		Mode:           TexNeonModeSynthwave,
		PrimaryColor:   "#FF0033",
		SecondaryColor: "#00FF99",
	})
	if err != nil {
		t.Fatalf("override failed: %v", err)
	}
	if bytes.Equal(baseImg.Pix, overrideImg.Pix) {
		t.Fatalf("expected hex color overrides to change output pixels")
	}
	if overrideRep.PeakLuminance <= 0.9 {
		t.Fatalf("expected override PeakLuminance > 0.9, got %.4f", overrideRep.PeakLuminance)
	}

	_, scanRep, err := GenerateTexNeon(TexNeonOptions{
		Width:     128,
		Height:    128,
		Mode:      TexNeonModeSynthwave,
		Scanlines: 0.85,
	})
	if err != nil {
		t.Fatalf("scanlines failed: %v", err)
	}
	if scanRep.MeanLuminance >= baseRep.MeanLuminance {
		t.Fatalf("expected scanlines to reduce MeanLuminance: base=%.6f scan=%.6f",
			baseRep.MeanLuminance, scanRep.MeanLuminance)
	}
	if scanRep.PeakLuminance <= 0.9 {
		t.Fatalf("expected scanlines PeakLuminance > 0.9, got %.4f", scanRep.PeakLuminance)
	}
}

func TestTexNeonDeterminismAndSeed(t *testing.T) {
	opts := TexNeonOptions{
		Width:  128,
		Height: 128,
		Mode:   TexNeonModeBars,
		Seed:   42,
	}
	imgA, repA, err := GenerateTexNeon(opts)
	if err != nil {
		t.Fatalf("run A failed: %v", err)
	}
	imgB, repB, err := GenerateTexNeon(opts)
	if err != nil {
		t.Fatalf("run B failed: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output for identical seed")
	}

	opts.Seed = 99
	imgC, _, err := GenerateTexNeon(opts)
	if err != nil {
		t.Fatalf("run C failed: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seed to vary bars segment layout")
	}
}

func TestTexNeonInvalidOptionsAndFileOutput(t *testing.T) {
	badCases := []TexNeonOptions{
		{Mode: "nope"},
		{Palette: "nope"},
		{Width: 32, Height: 128},
		{Width: 5000, Height: 128},
		{Width: 128, Height: 32},
		{Width: 128, Height: 5000},
		{TubeWidth: 0.5},
		{TubeWidth: 30.0},
		{TubeWidth: math.NaN()},
		{Glow: 1.0},
		{Glow: 100.0},
		{Glow: math.Inf(1)},
		{Scanlines: -0.1},
		{Scanlines: 1.5},
		{PrimaryColor: "FF2A85"},
		{PrimaryColor: "#GGGGGG"},
		{SecondaryColor: "#12345"},
	}
	for i, tc := range badCases {
		if _, _, err := GenerateTexNeon(tc); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, tc)
		}
	}

	outPath := filepath.Join(t.TempDir(), "sub", "neon.png")
	rep, err := GenerateTexNeonFile(outPath, TexNeonOptions{
		Width:  96,
		Height: 96,
		Mode:   TexNeonModeFrame,
	})
	if err != nil {
		t.Fatalf("GenerateTexNeonFile failed: %v", err)
	}
	if rep.Output != outPath {
		t.Fatalf("expected output path %q, got %q", outPath, rep.Output)
	}
	if _, err := GenerateTexNeonFile("", TexNeonOptions{}); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
