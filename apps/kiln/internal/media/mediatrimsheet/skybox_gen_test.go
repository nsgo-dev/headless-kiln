package mediatrimsheet

import (
	"bytes"
	"image"
	"math"
	"testing"
)

func TestSkyboxAllPresets(t *testing.T) {
	for _, name := range SkyboxPresets() {
		t.Run(name, func(t *testing.T) {
			p, err := ParseSkyboxPreset(name)
			if err != nil {
				t.Fatalf("ParseSkyboxPreset(%q): %v", name, err)
			}
			opts := DefaultSkyboxOptions(p)
			opts.Format = SkyboxFormatBoth
			opts.FaceSize = 32

			res, err := GenerateSkybox(opts)
			if err != nil {
				t.Fatalf("GenerateSkybox(%q): %v", name, err)
			}
			if len(res.Faces) != 6 {
				t.Fatalf("expected 6 cubemap faces, got %d", len(res.Faces))
			}
			for _, face := range CubemapFaces() {
				img := res.Faces[face]
				if img == nil {
					t.Fatalf("missing face %s", face)
				}
				if b := img.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
					t.Fatalf("face %s bounds = %v, want 32x32", face, b)
				}
			}
			if res.Equirect == nil {
				t.Fatal("expected equirectangular image")
			}
			if b := res.Equirect.Bounds(); b.Dx() != 64 || b.Dy() != 32 {
				t.Fatalf("equirect bounds = %v, want 64x32 (2:1)", b)
			}
			if res.Metadata.SeamContinuity == nil {
				t.Fatal("expected seam continuity report")
			}
			if res.Metadata.SeamContinuity.EdgesChecked != 12 {
				t.Fatalf("EdgesChecked = %d, want 12", res.Metadata.SeamContinuity.EdgesChecked)
			}
			if !res.Metadata.SeamContinuity.Seamless {
				t.Fatalf("preset %q not seamless: %+v", name, res.Metadata.SeamContinuity)
			}
			if imageVariance(res.Equirect) <= 0 {
				t.Fatalf("preset %q produced flat uniform image", name)
			}
		})
	}
}

func TestCubemapDirectionExactEdgeContinuity(t *testing.T) {
	// Verify all 12 shared cubemap edges map to the exact same 3D unit vector.
	type edgeSpec struct {
		name string
		fA   CubemapFace
		uvA  func(t float64) (u, v float64)
		fB   CubemapFace
		uvB  func(t float64) (u, v float64)
	}
	edges := []edgeSpec{
		{"px_right_vs_nz_left", CubemapPX, func(t float64) (float64, float64) { return 1, t }, CubemapNZ, func(t float64) (float64, float64) { return -1, t }},
		{"nz_right_vs_nx_left", CubemapNZ, func(t float64) (float64, float64) { return 1, t }, CubemapNX, func(t float64) (float64, float64) { return -1, t }},
		{"nx_right_vs_pz_left", CubemapNX, func(t float64) (float64, float64) { return 1, t }, CubemapPZ, func(t float64) (float64, float64) { return -1, t }},
		{"pz_right_vs_px_left", CubemapPZ, func(t float64) (float64, float64) { return 1, t }, CubemapPX, func(t float64) (float64, float64) { return -1, t }},
		{"py_bottom_vs_pz_top", CubemapPY, func(t float64) (float64, float64) { return t, -1 }, CubemapPZ, func(t float64) (float64, float64) { return t, 1 }},
		{"py_top_vs_nz_top", CubemapPY, func(t float64) (float64, float64) { return t, 1 }, CubemapNZ, func(t float64) (float64, float64) { return -t, 1 }},
		{"py_right_vs_px_top", CubemapPY, func(t float64) (float64, float64) { return 1, -t }, CubemapPX, func(t float64) (float64, float64) { return -t, 1 }},
		{"py_left_vs_nx_top", CubemapPY, func(t float64) (float64, float64) { return -1, -t }, CubemapNX, func(t float64) (float64, float64) { return t, 1 }},
		{"ny_top_vs_pz_bottom", CubemapNY, func(t float64) (float64, float64) { return t, 1 }, CubemapPZ, func(t float64) (float64, float64) { return t, -1 }},
		{"ny_bottom_vs_nz_bottom", CubemapNY, func(t float64) (float64, float64) { return t, -1 }, CubemapNZ, func(t float64) (float64, float64) { return -t, -1 }},
		{"ny_right_vs_px_bottom", CubemapNY, func(t float64) (float64, float64) { return 1, -t }, CubemapPX, func(t float64) (float64, float64) { return t, -1 }},
		{"ny_left_vs_nx_bottom", CubemapNY, func(t float64) (float64, float64) { return -1, -t }, CubemapNX, func(t float64) (float64, float64) { return -t, -1 }},
	}

	samples := []float64{-1, -0.75, -0.25, 0, 0.25, 0.75, 1}
	for _, e := range edges {
		for _, s := range samples {
			uA, vA := e.uvA(s)
			uB, vB := e.uvB(s)
			ax, ay, az := CubemapDirection(e.fA, uA, vA)
			bx, by, bz := CubemapDirection(e.fB, uB, vB)
			if math.Abs(ax-bx) > 1e-12 || math.Abs(ay-by) > 1e-12 || math.Abs(az-bz) > 1e-12 {
				t.Fatalf("edge %s at t=%v: (%f,%f,%f) != (%f,%f,%f)", e.name, s, ax, ay, az, bx, by, bz)
			}
		}
	}
}

func TestSkyboxPixelSeamContinuityPXvsNZ(t *testing.T) {
	opts := DefaultSkyboxOptions(SkyboxPresetHazyDay)
	opts.Format = SkyboxFormatCubemap
	opts.FaceSize = 64
	res, err := GenerateSkybox(opts)
	if err != nil {
		t.Fatalf("GenerateSkybox: %v", err)
	}

	px := res.Faces[CubemapPX]
	nz := res.Faces[CubemapNZ]
	var totalDiff int
	for y := 0; y < 64; y++ {
		aOff := y*px.Stride + 63*4
		bOff := y*nz.Stride + 0*4
		for ch := 0; ch < 3; ch++ {
			d := int(px.Pix[aOff+ch]) - int(nz.Pix[bOff+ch])
			if d < 0 {
				d = -d
			}
			totalDiff += d
		}
	}
	meanDiff := float64(totalDiff) / float64(64*3)
	if meanDiff > 3.0 {
		t.Fatalf("px right edge vs nz left edge mean channel diff = %.2f, want <= 3.0", meanDiff)
	}
	if res.Metadata.SeamContinuity == nil || res.Metadata.SeamContinuity.MeanChannelDiff > 3.0 {
		t.Fatalf("overall cubemap seam continuity too high: %+v", res.Metadata.SeamContinuity)
	}
}

func TestSkyboxEquirectHorizontalWrapSeam(t *testing.T) {
	// Verify exact mathematical periodicity at u=0 and u=1.
	for _, v := range []float64{0.1, 0.25, 0.5, 0.75, 0.9} {
		ax, ay, az := EquirectDirection(0, v)
		bx, by, bz := EquirectDirection(1, v)
		if math.Abs(ax-bx) > 1e-12 || math.Abs(ay-by) > 1e-12 || math.Abs(az-bz) > 1e-12 {
			t.Fatalf("EquirectDirection(0,%v) != EquirectDirection(1,%v): (%f,%f,%f) vs (%f,%f,%f)", v, v, ax, ay, az, bx, by, bz)
		}
	}

	opts := DefaultSkyboxOptions(SkyboxPresetNebula)
	opts.Format = SkyboxFormatEquirect
	opts.FaceSize = 64
	opts.Stars = 0
	res, err := GenerateSkybox(opts)
	if err != nil {
		t.Fatalf("GenerateSkybox: %v", err)
	}
	img := res.Equirect
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w != 128 || h != 64 {
		t.Fatalf("equirect dimensions = %dx%d, want 128x64", w, h)
	}
	var wrapDiff, intDiff int
	for y := 0; y < h; y++ {
		leftOff := y * img.Stride
		nextOff := y*img.Stride + 4
		rightOff := y*img.Stride + (w-1)*4
		for ch := 0; ch < 3; ch++ {
			d := int(img.Pix[leftOff+ch]) - int(img.Pix[rightOff+ch])
			if d < 0 {
				d = -d
			}
			wrapDiff += d

			id := int(img.Pix[leftOff+ch]) - int(img.Pix[nextOff+ch])
			if id < 0 {
				id = -id
			}
			intDiff += id
		}
	}
	wrapMean := float64(wrapDiff) / float64(h*3)
	intMean := float64(intDiff) / float64(h*3)
	if wrapMean > math.Max(4.0, intMean*1.5+2.0) {
		t.Fatalf("equirect horizontal wrap mean diff = %.2f exceeds interior gradient %.2f", wrapMean, intMean)
	}
}

func TestSkyboxStarfieldNonUniformity(t *testing.T) {
	opts := DefaultSkyboxOptions(SkyboxPresetNightStars)
	opts.Format = SkyboxFormatEquirect
	opts.FaceSize = 96
	opts.Clouds = 0
	opts.Stars = 1.0
	withStars, err := GenerateSkybox(opts)
	if err != nil {
		t.Fatalf("GenerateSkybox(stars=1): %v", err)
	}

	opts.Stars = 0.0
	noStars, err := GenerateSkybox(opts)
	if err != nil {
		t.Fatalf("GenerateSkybox(stars=0): %v", err)
	}

	brightStarPixels := 0
	maxDelta := 0
	for i := 0; i < len(withStars.Equirect.Pix); i += 4 {
		r1, g1, b1 := int(withStars.Equirect.Pix[i]), int(withStars.Equirect.Pix[i+1]), int(withStars.Equirect.Pix[i+2])
		r0, g0, b0 := int(noStars.Equirect.Pix[i]), int(noStars.Equirect.Pix[i+1]), int(noStars.Equirect.Pix[i+2])
		lum1 := (r1 + g1 + b1) / 3
		lum0 := (r0 + g0 + b0) / 3
		delta := lum1 - lum0
		if delta > maxDelta {
			maxDelta = delta
		}
		if delta >= 40 {
			brightStarPixels++
		}
	}
	if brightStarPixels == 0 {
		t.Fatalf("expected crisp bright star pixels when stars=1.0, got 0 (maxDelta=%d)", maxDelta)
	}
	if brightStarPixels > len(withStars.Equirect.Pix)/8 {
		t.Fatalf("starfield should be sparse and non-uniform, got %d bright pixels", brightStarPixels)
	}
}

func TestSkyboxDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultSkyboxOptions(SkyboxPresetDusk)
	opts.Format = SkyboxFormatBoth
	opts.FaceSize = 32
	opts.Seed = 42

	a, err := GenerateSkybox(opts)
	if err != nil {
		t.Fatalf("first GenerateSkybox: %v", err)
	}
	b, err := GenerateSkybox(opts)
	if err != nil {
		t.Fatalf("second GenerateSkybox: %v", err)
	}
	if !bytes.Equal(a.Equirect.Pix, b.Equirect.Pix) {
		t.Fatal("equirect output is not deterministic for identical seed")
	}
	for _, face := range CubemapFaces() {
		if !bytes.Equal(a.Faces[face].Pix, b.Faces[face].Pix) {
			t.Fatalf("cubemap face %s is not deterministic for identical seed", face)
		}
	}

	opts.Seed = 99
	c, err := GenerateSkybox(opts)
	if err != nil {
		t.Fatalf("third GenerateSkybox: %v", err)
	}
	if bytes.Equal(a.Equirect.Pix, c.Equirect.Pix) {
		t.Fatal("expected different seed to produce different cloud/noise pattern")
	}
}

func TestSkyboxValidation(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*SkyboxOptions)
	}{
		{"bad-preset", func(o *SkyboxOptions) { o.Preset = "mars" }},
		{"bad-format", func(o *SkyboxOptions) { o.Format = "dds" }},
		{"face-size-small", func(o *SkyboxOptions) { o.FaceSize = 8 }},
		{"face-size-large", func(o *SkyboxOptions) { o.FaceSize = 8192 }},
		{"width-neg", func(o *SkyboxOptions) { o.Width = -1 }},
		{"elevation-low", func(o *SkyboxOptions) { o.SunElevation = -95 }},
		{"elevation-high", func(o *SkyboxOptions) { o.SunElevation = 95 }},
		{"clouds-neg", func(o *SkyboxOptions) { o.Clouds = -0.1 }},
		{"clouds-high", func(o *SkyboxOptions) { o.Clouds = 1.5 }},
		{"stars-neg", func(o *SkyboxOptions) { o.Stars = -0.2 }},
		{"stars-high", func(o *SkyboxOptions) { o.Stars = 2.0 }},
		{"azimuth-nan", func(o *SkyboxOptions) { o.SunAzimuth = math.NaN() }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultSkyboxOptions(SkyboxPresetHazyDay)
			opts.FaceSize = 32
			tc.mod(&opts)
			if _, err := GenerateSkybox(opts); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}

func imageVariance(img *image.NRGBA) float64 {
	if len(img.Pix) == 0 {
		return 0
	}
	n := float64(len(img.Pix) / 4)
	var sum, sumSq float64
	for i := 0; i < len(img.Pix); i += 4 {
		lum := 0.299*float64(img.Pix[i]) + 0.587*float64(img.Pix[i+1]) + 0.114*float64(img.Pix[i+2])
		sum += lum
		sumSq += lum * lum
	}
	mean := sum / n
	return sumSq/n - mean*mean
}
