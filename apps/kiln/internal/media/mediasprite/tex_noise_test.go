package mediasprite

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexNoiseParseAndList(t *testing.T) {
	types := ListTexNoiseTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 gen tex noise types, got %d (%v)", len(types), types)
	}
	for _, name := range types {
		got, err := ParseTexNoiseType("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexNoiseType(%q) failed: %v", name, err)
		}
		if string(got) != name {
			t.Fatalf("ParseTexNoiseType(%q) = %q, want %q", name, got, name)
		}
	}
	if _, err := ParseTexNoiseType("not-a-noise"); err == nil {
		t.Fatalf("expected error for invalid gen tex noise type")
	}
}

func TestTexNoiseAllTypesAndSeamlessness(t *testing.T) {
	for _, name := range ListTexNoiseTypes() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexNoiseOptions()
			opts.Type = TexNoiseType(name)
			opts.Width = 128
			opts.Height = 128
			opts.Scale = 4
			opts.Octaves = 4
			opts.Seed = 7

			img, rep, err := GenerateTexNoise(opts)
			if err != nil {
				t.Fatalf("GenerateTexNoise(%s) failed: %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Type != name || rep.Width != 128 || rep.Height != 128 || rep.Scale != 4 || rep.Octaves != 4 || rep.Seed != 7 {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			if rep.MeanLuma <= 0.01 || rep.MeanLuma >= 0.99 {
				t.Fatalf("expected non-degenerate MeanLuma for %s, got %.4f", name, rep.MeanLuma)
			}

			// Verify pixels are not constant and alpha is opaque.
			minR, maxR := uint8(255), uint8(0)
			for i := 0; i < len(img.Pix); i += 4 {
				r := img.Pix[i]
				if r < minR {
					minR = r
				}
				if r > maxR {
					maxR = r
				}
				if img.Pix[i+3] != 255 {
					t.Fatalf("expected opaque alpha 255, got %d", img.Pix[i+3])
				}
			}
			if maxR-minR < 20 {
				t.Fatalf("expected visible dynamic range for %s, got [%d, %d]", name, minR, maxR)
			}

			// Strictly periodic noise must have low wrap seam MAE across both borders.
			maxAllowedMAE := 0.08
			if rep.HorizSeamMAE > maxAllowedMAE || rep.VertSeamMAE > maxAllowedMAE {
				t.Fatalf("%s seam MAE too high: horiz=%.4f vert=%.4f (max %.4f)", name, rep.HorizSeamMAE, rep.VertSeamMAE, maxAllowedMAE)
			}

			// Verify exact mathematical periodicity f(u+1, v) == f(u, v) and f(u, v+1) == f(u, v).
			if TexNoiseType(name) == TexNoiseVoronoiColor {
				vr0 := tnoiVoronoi2D(0.13, 0.71, 4, 4, 7)
				vrU := tnoiVoronoi2D(1.13, 0.71, 4, 4, 7)
				vrV := tnoiVoronoi2D(0.13, 1.71, 4, 4, 7)
				if vr0.cx != vrU.cx || vr0.cy != vrU.cy || vr0.cx != vrV.cx || vr0.cy != vrV.cy {
					t.Fatalf("voronoi-color not strictly periodic: %+v vs %+v vs %+v", vr0, vrU, vrV)
				}
			} else {
				v0 := tnoiEvalScalar(TexNoiseType(name), 0.13, 0.71, 4, 4, 2, 0.5, 7)
				vU := tnoiEvalScalar(TexNoiseType(name), 1.13, 0.71, 4, 4, 2, 0.5, 7)
				vV := tnoiEvalScalar(TexNoiseType(name), 0.13, 1.71, 4, 4, 2, 0.5, 7)
				if math.Abs(v0-vU) > 1e-12 || math.Abs(v0-vV) > 1e-12 {
					t.Fatalf("%s not strictly periodic: f=%.12f f(u+1)=%.12f f(v+1)=%.12f", name, v0, vU, vV)
				}
			}
		})
	}
}

func TestTexNoiseColorTintInvertSeedAndDeterminism(t *testing.T) {
	base := TexNoiseOptions{
		Type:       TexNoiseFBM,
		Width:      64,
		Height:     64,
		Scale:      4,
		Octaves:    4,
		Lacunarity: 2,
		Gain:       0.5,
		Contrast:   1.2,
		Seed:       42,
	}

	// Determinism: two calls produce byte-identical output.
	img1, rep1, err := GenerateTexNoise(base)
	if err != nil {
		t.Fatalf("GenerateTexNoise(1): %v", err)
	}
	img2, rep2, err := GenerateTexNoise(base)
	if err != nil {
		t.Fatalf("GenerateTexNoise(2): %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output across identical runs")
	}

	// Invert flips every grayscale channel around 255.
	invOpts := base
	invOpts.Invert = true
	imgInv, _, err := GenerateTexNoise(invOpts)
	if err != nil {
		t.Fatalf("GenerateTexNoise(invert): %v", err)
	}
	for i := 0; i < len(img1.Pix); i += 4 {
		sum := int(img1.Pix[i]) + int(imgInv.Pix[i])
		if sum < 254 || sum > 256 {
			t.Fatalf("pixel %d invert mismatch: %d + %d = %d", i/4, img1.Pix[i], imgInv.Pix[i], sum)
		}
	}

	// Seed variation changes pixel data.
	seedOpts := base
	seedOpts.Seed = 99
	imgSeed, _, err := GenerateTexNoise(seedOpts)
	if err != nil {
		t.Fatalf("GenerateTexNoise(seed): %v", err)
	}
	if bytes.Equal(img1.Pix, imgSeed.Pix) {
		t.Fatalf("expected different seed to change noise pixels")
	}

	// Color tinting maps scalar noise between ColorA (#ff0000) and ColorB (#0000ff).
	tintOpts := base
	tintOpts.ColorA = "#ff0000"
	tintOpts.ColorB = "#0000ff"
	imgTint, _, err := GenerateTexNoise(tintOpts)
	if err != nil {
		t.Fatalf("GenerateTexNoise(tint): %v", err)
	}
	for i := 0; i < len(imgTint.Pix); i += 4 {
		r, g, b := int(imgTint.Pix[i]), int(imgTint.Pix[i+1]), int(imgTint.Pix[i+2])
		if g != 0 {
			t.Fatalf("expected G=0 for #ff0000..#0000ff ramp, got %d", g)
		}
		if r+b < 254 || r+b > 256 {
			t.Fatalf("expected R+B≈255 for #ff0000..#0000ff ramp, got R=%d B=%d", r, b)
		}
	}
}

func TestTexNoiseFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "noise.png")
	opts := DefaultTexNoiseOptions()
	opts.Type = TexNoiseVoronoiEdge
	opts.Width = 64
	opts.Height = 48
	opts.Scale = 3
	opts.Seed = 11

	expectedImg, _, err := GenerateTexNoise(opts)
	if err != nil {
		t.Fatalf("GenerateTexNoise: %v", err)
	}
	rep, err := GenerateTexNoiseFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexNoiseFile: %v", err)
	}
	if rep.Output != outPath || rep.Width != 64 || rep.Height != 48 || rep.Type != string(TexNoiseVoronoiEdge) {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open written png: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if decoded.Bounds().Dx() != 64 || decoded.Bounds().Dy() != 48 {
		t.Fatalf("decoded bounds mismatch: %v", decoded.Bounds())
	}
	for y := range 48 {
		for x := range 64 {
			er, eg, eb, ea := expectedImg.At(x, y).RGBA()
			gr, gg, gb, ga := decoded.At(x, y).RGBA()
			if er != gr || eg != gg || eb != gb || ea != ga {
				t.Fatalf("pixel (%d,%d) round-trip mismatch", x, y)
			}
		}
	}
}

func TestTexNoiseValidationErrors(t *testing.T) {
	badCases := []TexNoiseOptions{
		{Type: "bogus"},
		{Width: 8},
		{Width: 4096},
		{Height: 8},
		{Height: 4096},
		{Scale: -1},
		{Scale: 100},
		{Octaves: -1},
		{Octaves: 12},
		{Lacunarity: 1},
		{Lacunarity: 5},
		{Gain: 0.05},
		{Gain: 0.95},
		{Gain: math.NaN()},
		{Contrast: 0.05},
		{Contrast: 5.0},
		{ColorA: "nothex"},
		{ColorB: "#12345"},
	}
	for i, opts := range badCases {
		if _, _, err := GenerateTexNoise(opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}
	if _, err := GenerateTexNoiseFile("", DefaultTexNoiseOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
