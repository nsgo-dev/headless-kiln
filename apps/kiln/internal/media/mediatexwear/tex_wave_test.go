package mediatexwear

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexWaveParseAndList(t *testing.T) {
	types := ListTexWaveTypes()
	if len(types) != 2 {
		t.Fatalf("expected 2 gen tex wave types, got %d (%v)", len(types), types)
	}
	for _, name := range types {
		got, err := ParseTexWaveType("  " + name + " ")
		if err != nil || string(got) != name {
			t.Fatalf("ParseTexWaveType(%q) = %q, %v", name, got, err)
		}
	}
	if _, err := ParseTexWaveType("spiral"); err == nil {
		t.Fatalf("expected error for invalid wave type")
	}

	dirs := ListTexWaveDirections()
	if len(dirs) != 3 {
		t.Fatalf("expected 3 gen tex wave directions, got %d (%v)", len(dirs), dirs)
	}
	for _, name := range dirs {
		got, err := ParseTexWaveDirection(" " + name + " ")
		if err != nil || string(got) != name {
			t.Fatalf("ParseTexWaveDirection(%q) = %q, %v", name, got, err)
		}
	}
	if _, err := ParseTexWaveDirection("z"); err == nil {
		t.Fatalf("expected error for invalid wave direction")
	}

	profiles := ListTexWaveProfiles()
	if len(profiles) != 3 {
		t.Fatalf("expected 3 gen tex wave profiles, got %d (%v)", len(profiles), profiles)
	}
	for _, name := range profiles {
		got, err := ParseTexWaveProfile(" " + name + " ")
		if err != nil || string(got) != name {
			t.Fatalf("ParseTexWaveProfile(%q) = %q, %v", name, got, err)
		}
	}
	if _, err := ParseTexWaveProfile("square"); err == nil {
		t.Fatalf("expected error for invalid wave profile")
	}
}

func TestTexWaveAllModesAndSeamlessness(t *testing.T) {
	for _, wt := range ListTexWaveTypes() {
		for _, dir := range ListTexWaveDirections() {
			for _, prof := range ListTexWaveProfiles() {
				name := wt + "_" + dir + "_" + prof
				t.Run(name, func(t *testing.T) {
					opts := DefaultTexWaveOptions()
					opts.Type = TexWaveType(wt)
					opts.Direction = TexWaveDirection(dir)
					opts.Profile = TexWaveProfile(prof)
					opts.Width = 128
					opts.Height = 128
					opts.Scale = 4
					opts.Distortion = 3.0
					opts.Detail = 3
					opts.DetailScale = 2
					opts.DetailRoughness = 0.5
					opts.Seed = 7

					img, rep, err := GenerateTexWave(opts)
					if err != nil {
						t.Fatalf("GenerateTexWave(%s) failed: %v", name, err)
					}
					if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
						t.Fatalf("unexpected bounds: %v", img.Bounds())
					}
					if rep.Type != wt || rep.Direction != dir || rep.Profile != prof || rep.Width != 128 || rep.Height != 128 {
						t.Fatalf("unexpected report metadata: %+v", rep)
					}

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
					if maxR-minR < 100 {
						t.Fatalf("expected strong wave contrast for %s, got [%d, %d]", name, minR, maxR)
					}

					// Verify exact mathematical 2D toroidal periodicity f(u+1, v) == f(u, v) and f(u, v+1) == f(u, v).
					for _, u := range []float64{0.003, 0.17, 0.5, 0.83, 0.997} {
						for _, v := range []float64{0.004, 0.23, 0.5, 0.79, 0.996} {
							v0 := twavEval(opts.Type, opts.Direction, opts.Profile, u, v, opts.Scale, opts.Distortion, opts.Detail, opts.DetailScale, opts.DetailRoughness, opts.Phase, opts.Seed)
							vU := twavEval(opts.Type, opts.Direction, opts.Profile, u+1.0, v, opts.Scale, opts.Distortion, opts.Detail, opts.DetailScale, opts.DetailRoughness, opts.Phase, opts.Seed)
							vV := twavEval(opts.Type, opts.Direction, opts.Profile, u, v+1.0, opts.Scale, opts.Distortion, opts.Detail, opts.DetailScale, opts.DetailRoughness, opts.Phase, opts.Seed)
							if math.Abs(v0-vU) > 1e-12 || math.Abs(v0-vV) > 1e-12 {
								t.Fatalf("%s not strictly periodic at (%.3f,%.3f): f=%.12f f(u+1)=%.12f f(v+1)=%.12f", name, u, v, v0, vU, vV)
							}
						}
					}

					// Seam MAE across both borders must remain low for smooth periodic waves.
					maxAllowedMAE := 0.14
					if rep.SeamMAE > maxAllowedMAE {
						t.Fatalf("%s SeamMAE too high: %.4f (horiz=%.4f vert=%.4f, max %.4f)", name, rep.SeamMAE, rep.HorizSeamMAE, rep.VertSeamMAE, maxAllowedMAE)
					}
				})
			}
		}
	}
}

func TestTexWaveDistortionPhaseTintInvertAndDeterminism(t *testing.T) {
	base := DefaultTexWaveOptions()
	base.Type = TexWaveBands
	base.Direction = TexWaveDirDiagonal
	base.Profile = TexWaveProfileSin
	base.Width = 64
	base.Height = 64
	base.Scale = 4
	base.Distortion = 4.0
	base.Detail = 4
	base.DetailScale = 2
	base.DetailRoughness = 0.5
	base.Seed = 42

	img1, rep1, err := GenerateTexWave(base)
	if err != nil {
		t.Fatalf("GenerateTexWave(1): %v", err)
	}
	img2, rep2, err := GenerateTexWave(base)
	if err != nil {
		t.Fatalf("GenerateTexWave(2): %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-deterministic output across identical runs")
	}

	// Zero distortion produces clean undistorted waves distinct from distorted output.
	cleanOpts := base
	cleanOpts.Distortion = 0.0
	imgClean, repClean, err := GenerateTexWave(cleanOpts)
	if err != nil {
		t.Fatalf("GenerateTexWave(clean): %v", err)
	}
	if repClean.Distortion != 0.0 {
		t.Fatalf("expected report.Distortion == 0, got %v", repClean.Distortion)
	}
	if bytes.Equal(img1.Pix, imgClean.Pix) {
		t.Fatalf("expected distortion=0 to differ from distortion=4")
	}

	// Phase offset shifts the wave pattern.
	phaseOpts := base
	phaseOpts.Phase = math.Pi
	imgPhase, _, err := GenerateTexWave(phaseOpts)
	if err != nil {
		t.Fatalf("GenerateTexWave(phase): %v", err)
	}
	if bytes.Equal(img1.Pix, imgPhase.Pix) {
		t.Fatalf("expected non-zero phase offset to change wave pixels")
	}

	// Invert flips every grayscale channel around 255.
	invOpts := base
	invOpts.Invert = true
	imgInv, _, err := GenerateTexWave(invOpts)
	if err != nil {
		t.Fatalf("GenerateTexWave(invert): %v", err)
	}
	for i := 0; i < len(img1.Pix); i += 4 {
		sum := int(img1.Pix[i]) + int(imgInv.Pix[i])
		if sum < 254 || sum > 256 {
			t.Fatalf("pixel %d invert mismatch: %d + %d = %d", i/4, img1.Pix[i], imgInv.Pix[i], sum)
		}
	}

	// Different seed changes distorted wave output.
	seedOpts := base
	seedOpts.Seed = 99
	imgSeed, _, err := GenerateTexWave(seedOpts)
	if err != nil {
		t.Fatalf("GenerateTexWave(seed): %v", err)
	}
	if bytes.Equal(img1.Pix, imgSeed.Pix) {
		t.Fatalf("expected different seed to change distorted wave pixels")
	}

	// Color tinting maps wave scalar between ColorA (#ff0000) and ColorB (#0000ff).
	tintOpts := base
	tintOpts.ColorA = "#ff0000"
	tintOpts.ColorB = "#0000ff"
	imgTint, _, err := GenerateTexWave(tintOpts)
	if err != nil {
		t.Fatalf("GenerateTexWave(tint): %v", err)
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

func TestTexWaveFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "wave.png")
	opts := DefaultTexWaveOptions()
	opts.Type = TexWaveRings
	opts.Direction = TexWaveDirDiagonal
	opts.Profile = TexWaveProfileTriangle
	opts.Width = 64
	opts.Height = 48
	opts.Scale = 5
	opts.Seed = 11

	expectedImg, _, err := GenerateTexWave(opts)
	if err != nil {
		t.Fatalf("GenerateTexWave: %v", err)
	}
	rep, err := GenerateTexWaveFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexWaveFile: %v", err)
	}
	if rep.Output != outPath || rep.Width != 64 || rep.Height != 48 || rep.Type != string(TexWaveRings) {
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

func TestTexWaveValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexWaveOptions)
	}{
		{"bad type", func(o *TexWaveOptions) { o.Type = "spiral" }},
		{"bad direction", func(o *TexWaveOptions) { o.Direction = "z" }},
		{"bad profile", func(o *TexWaveOptions) { o.Profile = "square" }},
		{"width too small", func(o *TexWaveOptions) { o.Width = 8 }},
		{"width too large", func(o *TexWaveOptions) { o.Width = 4096 }},
		{"height too small", func(o *TexWaveOptions) { o.Height = 8 }},
		{"height too large", func(o *TexWaveOptions) { o.Height = 4096 }},
		{"scale negative", func(o *TexWaveOptions) { o.Scale = -1 }},
		{"scale too large", func(o *TexWaveOptions) { o.Scale = 100 }},
		{"distortion negative", func(o *TexWaveOptions) { o.Distortion = -0.1 }},
		{"distortion too large", func(o *TexWaveOptions) { o.Distortion = 50.0 }},
		{"distortion NaN", func(o *TexWaveOptions) { o.Distortion = math.NaN() }},
		{"detail negative", func(o *TexWaveOptions) { o.Detail = -1 }},
		{"detail too large", func(o *TexWaveOptions) { o.Detail = 12 }},
		{"detail-scale negative", func(o *TexWaveOptions) { o.DetailScale = -1 }},
		{"detail-scale too large", func(o *TexWaveOptions) { o.DetailScale = 32 }},
		{"detail-roughness negative", func(o *TexWaveOptions) { o.DetailRoughness = -0.1 }},
		{"detail-roughness too large", func(o *TexWaveOptions) { o.DetailRoughness = 1.5 }},
		{"phase NaN", func(o *TexWaveOptions) { o.Phase = math.NaN() }},
		{"phase Inf", func(o *TexWaveOptions) { o.Phase = math.Inf(1) }},
		{"bad color-a", func(o *TexWaveOptions) { o.ColorA = "nothex" }},
		{"bad color-b", func(o *TexWaveOptions) { o.ColorB = "#12345" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexWaveOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexWave(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
	if _, err := GenerateTexWaveFile("", DefaultTexWaveOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
