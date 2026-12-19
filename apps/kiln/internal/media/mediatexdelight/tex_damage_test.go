package mediatexdelight

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexDamageAllStylesAndZeroBorders(t *testing.T) {
	for _, style := range ListTexDamageStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultTexDamageOptions()
			opts.Size = 128
			opts.Style = style
			opts.Seed = 42

			img, rep, err := TexDamage(opts)
			if err != nil {
				t.Fatalf("TexDamage(%s): %v", style, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Size != 128 || rep.Style != style || rep.Seed != 42 {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			if rep.Coverage <= 0.01 {
				t.Fatalf("style %s coverage too low: %.4f", style, rep.Coverage)
			}
			if rep.PeakAlpha <= 180 {
				t.Fatalf("style %s peakAlpha too low: %d", style, rep.PeakAlpha)
			}

			// Verify all 4 outer corners and entire 1px outer border are strictly alpha == 0.
			last := opts.Size - 1
			corners := [][2]int{{0, 0}, {last, 0}, {0, last}, {last, last}}
			for _, c := range corners {
				if a := img.NRGBAAt(c[0], c[1]).A; a != 0 {
					t.Fatalf("style %s corner (%d,%d) alpha=%d, want 0", style, c[0], c[1], a)
				}
			}
			for i := range opts.Size {
				if a := img.NRGBAAt(i, 0).A; a != 0 {
					t.Fatalf("style %s top border (%d,0) alpha=%d, want 0", style, i, a)
				}
				if a := img.NRGBAAt(i, last).A; a != 0 {
					t.Fatalf("style %s bottom border (%d,%d) alpha=%d, want 0", style, i, last, a)
				}
				if a := img.NRGBAAt(0, i).A; a != 0 {
					t.Fatalf("style %s left border (0,%d) alpha=%d, want 0", style, i, a)
				}
				if a := img.NRGBAAt(last, i).A; a != 0 {
					t.Fatalf("style %s right border (%d,%d) alpha=%d, want 0", style, last, i, a)
				}
			}
		})
	}
}

func TestTexDamageColorOverride(t *testing.T) {
	optsDefault := DefaultTexDamageOptions()
	optsDefault.Size = 96
	optsDefault.Style = TexDamageStyleSplatter
	optsDefault.Seed = 7

	imgDef, _, err := TexDamage(optsDefault)
	if err != nil {
		t.Fatalf("default splatter: %v", err)
	}

	optsGreen := optsDefault
	optsGreen.Color = "#33cc44"
	imgGreen, _, err := TexDamage(optsGreen)
	if err != nil {
		t.Fatalf("green splatter: %v", err)
	}

	var defR, defG, defB, defW float64
	var grnR, grnG, grnB, grnW float64
	for y := range 96 {
		for x := range 96 {
			cd := imgDef.NRGBAAt(x, y)
			if cd.A > 64 {
				w := float64(cd.A) / 255.0
				defR += float64(cd.R) * w
				defG += float64(cd.G) * w
				defB += float64(cd.B) * w
				defW += w
			}
			cg := imgGreen.NRGBAAt(x, y)
			if cg.A > 64 {
				w := float64(cg.A) / 255.0
				grnR += float64(cg.R) * w
				grnG += float64(cg.G) * w
				grnB += float64(cg.B) * w
				grnW += w
			}
		}
	}
	if defW == 0 || grnW == 0 {
		t.Fatalf("expected non-empty decals, weights def=%.1f grn=%.1f", defW, grnW)
	}
	// Default splatter is red-dominant; #33cc44 override must be green-dominant.
	if defR/defW <= defG/defW {
		t.Fatalf("expected default splatter to be red-dominant, got R=%.1f G=%.1f B=%.1f", defR/defW, defG/defW, defB/defW)
	}
	if grnG/grnW <= grnR/grnW || grnG/grnW <= grnB/grnW {
		t.Fatalf("expected #33cc44 override to be green-dominant, got R=%.1f G=%.1f B=%.1f", grnR/grnW, grnG/grnW, grnB/grnW)
	}
}

func TestTexDamageSeedVariationAndDeterminism(t *testing.T) {
	opts1 := DefaultTexDamageOptions()
	opts1.Size = 96
	opts1.Style = TexDamageStyleBullet
	opts1.Seed = 11

	imgA, repA, err := TexDamage(opts1)
	if err != nil {
		t.Fatalf("TexDamage run A: %v", err)
	}
	imgB, repB, err := TexDamage(opts1)
	if err != nil {
		t.Fatalf("TexDamage run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output for identical seed/options")
	}

	opts2 := opts1
	opts2.Seed = 99
	imgC, _, err := TexDamage(opts2)
	if err != nil {
		t.Fatalf("TexDamage seed 99: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different organic shapes")
	}
}

func TestTexDamageFileRoundTrip(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "nested", "scorch.png")
	opts := DefaultTexDamageOptions()
	opts.Size = 64
	opts.Style = TexDamageStyleScorch
	opts.Seed = 5

	rep, err := TexDamageFile(outPath, opts)
	if err != nil {
		t.Fatalf("TexDamageFile: %v", err)
	}
	if rep.Output != outPath {
		t.Fatalf("unexpected report output: %q", rep.Output)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	if decoded.Bounds().Dx() != 64 || decoded.Bounds().Dy() != 64 {
		t.Fatalf("unexpected decoded bounds: %v", decoded.Bounds())
	}
}

func TestTexDamageInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexDamageOptions)
	}{
		{"size too small", func(o *TexDamageOptions) { o.Size = 16 }},
		{"size too large", func(o *TexDamageOptions) { o.Size = 4096 }},
		{"unknown style", func(o *TexDamageOptions) { o.Style = "laser" }},
		{"intensity negative", func(o *TexDamageOptions) { o.Intensity = -0.2 }},
		{"intensity too high", func(o *TexDamageOptions) { o.Intensity = 2.5 }},
		{"intensity nan", func(o *TexDamageOptions) { o.Intensity = math.NaN() }},
		{"radius too small", func(o *TexDamageOptions) { o.Radius = 0.05 }},
		{"radius too large", func(o *TexDamageOptions) { o.Radius = 0.99 }},
		{"radius inf", func(o *TexDamageOptions) { o.Radius = math.Inf(1) }},
		{"bad color format", func(o *TexDamageOptions) { o.Color = "33cc44" }},
		{"bad color hex", func(o *TexDamageOptions) { o.Color = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexDamageOptions()
			tc.mod(&opts)
			if _, _, err := TexDamage(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := TexDamageFile("   ", DefaultTexDamageOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
