package mediatexmagic

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexHologramAllStylesAndModes(t *testing.T) {
	styles := ListTexHologramStyles()
	if len(styles) != 5 {
		t.Fatalf("expected 5 hologram styles, got %d (%v)", len(styles), styles)
	}
	modes := ListTexHologramModes()
	if len(modes) != 3 {
		t.Fatalf("expected 3 hologram modes, got %d (%v)", len(modes), modes)
	}

	for _, s := range styles {
		st, err := ParseTexHologramStyle(s)
		if err != nil {
			t.Fatalf("ParseTexHologramStyle(%q): %v", s, err)
		}

		maps, rep, err := GenerateTexHologramSet(TexHologramOptions{
			Width:       96,
			Height:      96,
			Style:       st,
			Mode:        TexHologramRGBA,
			Density:     1.0,
			Glitch:      0.2,
			Phase:       0.15,
			Color:       "#00E5FF",
			AccentColor: "#FF3DF0",
			Seed:        42,
		})
		if err != nil {
			t.Fatalf("style %s: GenerateTexHologramSet error: %v", s, err)
		}
		if rep.Width != 96 || rep.Height != 96 || rep.Style != s || rep.Mode != string(TexHologramRGBA) {
			t.Fatalf("style %s: unexpected report header %+v", s, rep)
		}
		if rep.Coverage <= 0.02 || rep.Coverage >= 0.99 {
			t.Fatalf("style %s: expected balanced hologram coverage in (0.02, 0.99), got %.4f", s, rep.Coverage)
		}
		if rep.MeanLuminance <= 0.01 || rep.ContrastStdDev <= 0.01 {
			t.Fatalf("style %s: expected non-flat luminance and contrast, got luma=%.4f std=%.4f", s, rep.MeanLuminance, rep.ContrastStdDev)
		}

		// Verify RGBA has both transparent/low-alpha and bright glowing pixels.
		var minA uint8 = 255
		var maxA uint8 = 0
		for i := 3; i < len(maps.RGBA.Pix); i += 4 {
			a := maps.RGBA.Pix[i]
			if a < minA {
				minA = a
			}
			if a > maxA {
				maxA = a
			}
		}
		if minA > 64 || maxA < 180 {
			t.Fatalf("style %s: expected translucent/transparent background (minA<=64) and bright glow (maxA>=180), got minA=%d maxA=%d", s, minA, maxA)
		}

		// Verify Emissive is opaque (A=255) and has dark/black background pixels.
		var minEm uint8 = 255
		var maxEm uint8 = 0
		for i := 0; i < len(maps.Emissive.Pix); i += 4 {
			if maps.Emissive.Pix[i+3] != 255 {
				t.Fatalf("style %s: emissive must be opaque (A=255), got %d", s, maps.Emissive.Pix[i+3])
			}
			m := maps.Emissive.Pix[i]
			if maps.Emissive.Pix[i+1] > m {
				m = maps.Emissive.Pix[i+1]
			}
			if maps.Emissive.Pix[i+2] > m {
				m = maps.Emissive.Pix[i+2]
			}
			if m < minEm {
				minEm = m
			}
			if m > maxEm {
				maxEm = m
			}
		}
		if minEm > 64 || maxEm < 150 {
			t.Fatalf("style %s: unexpected emissive dynamic range min=%d max=%d", s, minEm, maxEm)
		}

		// Verify Alpha is grayscale (R=G=B=RGBA.A, A=255).
		for i := 0; i < len(maps.Alpha.Pix); i += 4 {
			a := maps.RGBA.Pix[i+3]
			if maps.Alpha.Pix[i] != a || maps.Alpha.Pix[i+1] != a || maps.Alpha.Pix[i+2] != a || maps.Alpha.Pix[i+3] != 255 {
				t.Fatalf("style %s: alpha map mismatch at byte %d: got (%d,%d,%d,%d) want (%d,%d,%d,255)",
					s, i, maps.Alpha.Pix[i], maps.Alpha.Pix[i+1], maps.Alpha.Pix[i+2], maps.Alpha.Pix[i+3], a, a, a)
			}
		}
	}

	// Verify GenerateTexHologram selects the requested mode map.
	for _, m := range modes {
		mode, err := ParseTexHologramMode(m)
		if err != nil {
			t.Fatalf("ParseTexHologramMode(%q): %v", m, err)
		}
		img, rep, err := GenerateTexHologram(TexHologramOptions{
			Width:  64,
			Height: 64,
			Style:  TexHologramShield,
			Mode:   mode,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("mode %s: %v", m, err)
		}
		if rep.Mode != m {
			t.Fatalf("mode %s: report mode %q", m, rep.Mode)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("mode %s: unexpected bounds %v", m, img.Bounds())
		}
	}
}

func TestTexHologramPhaseAnimationChangesFrames(t *testing.T) {
	for _, s := range ListTexHologramStyles() {
		st, _ := ParseTexHologramStyle(s)
		img0, _, err := GenerateTexHologram(TexHologramOptions{
			Width:  64,
			Height: 64,
			Style:  st,
			Mode:   TexHologramRGBA,
			Glitch: 0.0,
			Phase:  0.0,
			Seed:   11,
		})
		if err != nil {
			t.Fatalf("style %s phase 0: %v", s, err)
		}
		img1, _, err := GenerateTexHologram(TexHologramOptions{
			Width:  64,
			Height: 64,
			Style:  st,
			Mode:   TexHologramRGBA,
			Glitch: 0.0,
			Phase:  0.37,
			Seed:   11,
		})
		if err != nil {
			t.Fatalf("style %s phase 0.37: %v", s, err)
		}
		if bytes.Equal(img0.Pix, img1.Pix) {
			t.Fatalf("style %s: expected -phase change to animate hologram pixels", s)
		}
	}
}

func TestTexHologramGlitchToggleAndDeterminism(t *testing.T) {
	baseOpts := TexHologramOptions{
		Width:       64,
		Height:      64,
		Style:       TexHologramScanline,
		Mode:        TexHologramRGBA,
		Density:     1.2,
		Glitch:      0.0,
		Phase:       0.25,
		Color:       "#00E5FF",
		AccentColor: "#FF3DF0",
		Seed:        99,
	}
	clean, _, err := GenerateTexHologram(baseOpts)
	if err != nil {
		t.Fatalf("clean generate: %v", err)
	}

	glitchOpts := baseOpts
	glitchOpts.Glitch = 0.75
	glitched1, _, err := GenerateTexHologram(glitchOpts)
	if err != nil {
		t.Fatalf("glitch generate 1: %v", err)
	}
	glitched2, _, err := GenerateTexHologram(glitchOpts)
	if err != nil {
		t.Fatalf("glitch generate 2: %v", err)
	}

	if bytes.Equal(clean.Pix, glitched1.Pix) {
		t.Fatalf("expected glitch=0.75 to differ from glitch=0.0")
	}
	if !bytes.Equal(glitched1.Pix, glitched2.Pix) {
		t.Fatalf("expected identical inputs to produce deterministic byte-identical output")
	}
}

func TestTexHologramFilesMultiMap(t *testing.T) {
	dir := t.TempDir()
	outPrimary := filepath.Join(dir, "holo_rgba.png")
	outEmissive := filepath.Join(dir, "holo_emissive.png")
	outAlpha := filepath.Join(dir, "holo_alpha.png")

	rep, err := GenerateTexHologramFiles(TexHologramOutputPaths{
		Primary:  outPrimary,
		Emissive: outEmissive,
		Alpha:    outAlpha,
	}, TexHologramOptions{
		Width:       64,
		Height:      48,
		Style:       TexHologramWiregrid,
		Mode:        TexHologramRGBA,
		Density:     1.0,
		Glitch:      0.2,
		Phase:       0.1,
		Color:       "#0FF",
		AccentColor: "#F0F",
		Seed:        5,
	})
	if err != nil {
		t.Fatalf("GenerateTexHologramFiles: %v", err)
	}
	if rep.Output != outPrimary || rep.OutEmissive != outEmissive || rep.OutAlpha != outAlpha {
		t.Fatalf("unexpected report paths: %+v", rep)
	}
	if rep.Color != "#00FFFF" || rep.AccentColor != "#FF00FF" {
		t.Fatalf("expected normalized hex colors, got color=%s accent=%s", rep.Color, rep.AccentColor)
	}

	for _, p := range []string{outPrimary, outEmissive, outAlpha} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s: unexpected bounds %v", p, img.Bounds())
		}
	}
}

func TestTexHologramValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts TexHologramOptions
	}{
		{"bad width", TexHologramOptions{Width: -1, Height: 64}},
		{"too small width", TexHologramOptions{Width: 4, Height: 64}},
		{"bad height", TexHologramOptions{Width: 64, Height: 99999}},
		{"bad style", TexHologramOptions{Width: 64, Height: 64, Style: "invalid"}},
		{"bad mode", TexHologramOptions{Width: 64, Height: 64, Mode: "normal"}},
		{"low density", TexHologramOptions{Width: 64, Height: 64, Density: 0.05}},
		{"high density", TexHologramOptions{Width: 64, Height: 64, Density: 5.0}},
		{"nan density", TexHologramOptions{Width: 64, Height: 64, Density: math.NaN()}},
		{"negative glitch", TexHologramOptions{Width: 64, Height: 64, Glitch: -0.1}},
		{"high glitch", TexHologramOptions{Width: 64, Height: 64, Glitch: 1.5}},
		{"negative phase", TexHologramOptions{Width: 64, Height: 64, Phase: -0.2}},
		{"high phase", TexHologramOptions{Width: 64, Height: 64, Phase: 1.2}},
		{"bad color", TexHologramOptions{Width: 64, Height: 64, Color: "not-hex"}},
		{"bad accent", TexHologramOptions{Width: 64, Height: 64, AccentColor: "#12345"}},
	}
	for _, tc := range cases {
		if _, err := GenerateTexHologramFile(filepath.Join(t.TempDir(), "x.png"), tc.opts); err == nil {
			t.Fatalf("case %q: expected validation error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexHologramFiles(TexHologramOutputPaths{}, TexHologramOptions{Width: 64, Height: 64}); err == nil {
		t.Fatalf("expected error for empty primary output path")
	}
}
