package mediatexdelight

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexDecalTypesAndZeroBorder(t *testing.T) {
	types := ListTexDecalTypes()
	if len(types) != 5 {
		t.Fatalf("expected 5 decal types, got %d: %v", len(types), types)
	}

	for _, name := range types {
		t.Run(name, func(t *testing.T) {
			dt, err := ParseTexDecalType(name)
			if err != nil {
				t.Fatalf("ParseTexDecalType(%q): %v", name, err)
			}
			opts := DefaultTexDecalOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Type = dt

			img, rep, err := GenerateTexDecal(opts)
			if err != nil {
				t.Fatalf("GenerateTexDecal(%s): %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Width != 128 || rep.Height != 128 || rep.Type != name || rep.Radius != opts.Radius {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.BorderMaxAlpha != 0 {
				t.Fatalf("type %s: expected BorderMaxAlpha == 0, got %v", name, rep.BorderMaxAlpha)
			}
			if rep.OpaqueFraction <= 0 || rep.OpaqueFraction >= 1 {
				t.Fatalf("type %s: unexpected OpaqueFraction %v", name, rep.OpaqueFraction)
			}
			if rep.MeanAlpha <= 0 || rep.MeanAlpha >= 1 {
				t.Fatalf("type %s: unexpected MeanAlpha %v", name, rep.MeanAlpha)
			}

			// Verify every 1px border pixel is strictly transparent black.
			w, h := 128, 128
			for x := range w {
				for _, y := range []int{0, h - 1} {
					c := img.NRGBAAt(x, y)
					if c.A != 0 || c.R != 0 || c.G != 0 || c.B != 0 {
						t.Fatalf("type %s border (%d,%d) = %+v, want {0 0 0 0}", name, x, y, c)
					}
				}
			}
			for y := range h {
				for _, x := range []int{0, w - 1} {
					c := img.NRGBAAt(x, y)
					if c.A != 0 || c.R != 0 || c.G != 0 || c.B != 0 {
						t.Fatalf("type %s border (%d,%d) = %+v, want {0 0 0 0}", name, x, y, c)
					}
				}
			}

			// Verify interior reaches strong opacity.
			var maxA uint8
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] > maxA {
					maxA = img.Pix[i]
				}
			}
			if maxA < 180 {
				t.Fatalf("type %s: expected strong interior alpha >= 180, got %d", name, maxA)
			}
		})
	}
}

func TestTexDecalNonSquareMaxRadiusZeroBorder(t *testing.T) {
	for _, name := range ListTexDecalTypes() {
		dt, _ := ParseTexDecalType(name)
		opts := DefaultTexDecalOptions()
		opts.Width = 128
		opts.Height = 64
		opts.Type = dt
		opts.Radius = MaxTexDecalRadius
		opts.Intensity = MaxTexDecalIntensity

		_, rep, err := GenerateTexDecal(opts)
		if err != nil {
			t.Fatalf("GenerateTexDecal(%s): %v", name, err)
		}
		if rep.BorderMaxAlpha != 0 {
			t.Fatalf("type %s non-square max radius: expected BorderMaxAlpha == 0, got %v", name, rep.BorderMaxAlpha)
		}
	}
}

func TestTexDecalCustomColor(t *testing.T) {
	opts := DefaultTexDecalOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Type = TexDecalSplatter
	opts.Color = "#22C55E"

	img, _, err := GenerateTexDecal(opts)
	if err != nil {
		t.Fatalf("GenerateTexDecal: %v", err)
	}

	center := img.NRGBAAt(48, 48)
	if center.A < 180 {
		t.Fatalf("expected opaque center, got %+v", center)
	}
	if center.G <= center.R || center.G <= center.B {
		t.Fatalf("expected green-dominant center for #22C55E, got %+v", center)
	}
}

func TestTexDecalDeterminismAndSeedVariation(t *testing.T) {
	for _, name := range ListTexDecalTypes() {
		dt, _ := ParseTexDecalType(name)
		optsA := DefaultTexDecalOptions()
		optsA.Width = 64
		optsA.Height = 64
		optsA.Type = dt
		optsA.Seed = 42

		img1, rep1, err := GenerateTexDecal(optsA)
		if err != nil {
			t.Fatalf("GenerateTexDecal(%s) #1: %v", name, err)
		}
		img2, rep2, err := GenerateTexDecal(optsA)
		if err != nil {
			t.Fatalf("GenerateTexDecal(%s) #2: %v", name, err)
		}
		if !bytes.Equal(img1.Pix, img2.Pix) {
			t.Fatalf("type %s: output is not deterministic for same seed", name)
		}
		if rep1 != rep2 {
			t.Fatalf("type %s: report mismatch %+v vs %+v", name, rep1, rep2)
		}

		optsB := optsA
		optsB.Seed = 999
		img3, _, err := GenerateTexDecal(optsB)
		if err != nil {
			t.Fatalf("GenerateTexDecal(%s) #3: %v", name, err)
		}
		if bytes.Equal(img1.Pix, img3.Pix) {
			t.Fatalf("type %s: different seeds produced identical pixels", name)
		}
	}
}

func TestTexDecalFileOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "nested", "glass.png")
	opts := DefaultTexDecalOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Type = TexDecalGlassCrack

	rep, err := GenerateTexDecalFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexDecalFile: %v", err)
	}
	if rep.Output != outPath || rep.BorderMaxAlpha != 0 || rep.OpaqueFraction <= 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestTexDecalInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts TexDecalOptions
	}{
		{"bad type", TexDecalOptions{Type: "lava"}},
		{"small width", TexDecalOptions{Width: 16}},
		{"large width", TexDecalOptions{Width: 5000}},
		{"small height", TexDecalOptions{Height: 8}},
		{"large height", TexDecalOptions{Height: 8192}},
		{"small radius", TexDecalOptions{Radius: 0.05}},
		{"large radius", TexDecalOptions{Radius: 0.99}},
		{"nan radius", TexDecalOptions{Radius: math.NaN()}},
		{"small intensity", TexDecalOptions{Intensity: 0.05}},
		{"large intensity", TexDecalOptions{Intensity: 1.2}},
		{"inf intensity", TexDecalOptions{Intensity: math.Inf(1)}},
		{"small detail", TexDecalOptions{Detail: 1}},
		{"large detail", TexDecalOptions{Detail: 100}},
		{"bad color", TexDecalOptions{Color: "not-a-color"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := GenerateTexDecal(tc.opts); err == nil {
				t.Fatalf("expected error for %s (%+v)", tc.name, tc.opts)
			}
		})
	}

	if _, err := GenerateTexDecalFile("", DefaultTexDecalOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
