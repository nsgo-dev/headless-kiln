package mediasprite

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func makeSyntheticTerrainHeightmap(w, h int) *image.Gray16 {
	img := image.NewGray16(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		ny := float64(y) / float64(h-1)
		for x := 0; x < w; x++ {
			nx := float64(x) / float64(w-1)
			// Peak at (0.75, 0.25), concave basin at (0.25, 0.75), steep cliff along diagonal.
			dxPeak := nx - 0.75
			dyPeak := ny - 0.25
			peak := math.Exp(-(dxPeak*dxPeak+dyPeak*dyPeak)*10.0) * 0.95
			dxVal := nx - 0.25
			dyVal := ny - 0.75
			valley := -math.Exp(-(dxVal*dxVal+dyVal*dyVal)*14.0) * 0.25
			cliff := 0.35 * splatSmoothstep(0.42, 0.52, nx)
			elev := mediatexpack.Clamp01(0.18 + peak + valley + cliff)
			img.SetGray16(x, y, color.Gray16{Y: uint16(math.Round(elev * 65535.0))})
		}
	}
	return img
}

func TestNormalizeSplatRGBAExactSum255(t *testing.T) {
	cases := [][4]float64{
		{1, 0, 0, 0},
		{0, 1, 0, 0},
		{0, 0, 1, 0},
		{0, 0, 0, 1},
		{0.25, 0.25, 0.25, 0.25},
		{1, 1, 1, 0},
		{0.333333, 0.333333, 0.333333, 0.000001},
		{0.1, 0.2, 0.3, 0.4},
		{0.001, 0.002, 0.003, 0.994},
		{0, 0, 0, 0},
		{-1, 2, math.NaN(), 3},
	}
	for i, w := range cases {
		c := NormalizeSplatRGBA(w)
		sum := int(c.R) + int(c.G) + int(c.B) + int(c.A)
		if sum != 255 {
			t.Fatalf("case %d (%v): R+G+B+A = %d (%v), want 255", i, w, sum, c)
		}
	}
}

func TestHeightLerpSharpVsLinearContrast(t *testing.T) {
	// Stone (layer 1) has lower splat weight (0.40) than mud (layer 0, 0.60),
	// but much higher micro-height (0.95 vs 0.15).
	weights := [4]float64{0.60, 0.40, 0.0, 0.0}
	heights := [4]float64{0.15, 0.95, 0.0, 0.0}
	biases := [4]float64{0.0, 0.0, 0.0, 0.0}

	sharp := HeightLerpWeights(weights, heights, biases, 0.05)
	if sharp[1] < 0.99 || sharp[0] > 0.01 {
		t.Fatalf("sharp contrast=0.05 should let stone dominate mud: got %v", sharp)
	}
	if sharp[2] != 0 || sharp[3] != 0 {
		t.Fatalf("zero-weight channels must stay 0: got %v", sharp)
	}

	soft := HeightLerpWeights(weights, heights, biases, 1.0)
	if soft[0] <= 0.10 || soft[1] >= 0.95 {
		t.Fatalf("soft contrast=1.0 should blend both layers smoothly: got %v", soft)
	}

	// With equal heights and contrast=1.0, height-lerp reduces to exact linear weights.
	eqHeights := [4]float64{0.5, 0.5, 0.5, 0.5}
	lin := HeightLerpWeights([4]float64{0.7, 0.2, 0.1, 0.0}, eqHeights, biases, 1.0)
	if math.Abs(lin[0]-0.7) > 1e-6 || math.Abs(lin[1]-0.2) > 1e-6 || math.Abs(lin[2]-0.1) > 1e-6 {
		t.Fatalf("equal-height contrast=1.0 should match linear weights, got %v", lin)
	}
}

func TestReorientNormal(t *testing.T) {
	// Identity with flat base (0,0,1).
	detail := normalizeVec3([3]float64{0.3, -0.4, 0.86})
	id := ReorientNormal([3]float64{0, 0, 1}, detail)
	for i := 0; i < 3; i++ {
		if math.Abs(id[i]-detail[i]) > 1e-6 {
			t.Fatalf("RNM((0,0,1), detail) = %v, want %v", id, detail)
		}
	}

	// Sloped base + sloped detail produces unit vector with positive Z and larger X tilt.
	base := normalizeVec3([3]float64{0.4, 0.0, 0.9165})
	d2 := normalizeVec3([3]float64{0.3, 0.2, 0.9327})
	out := ReorientNormal(base, d2)
	length := math.Sqrt(out[0]*out[0] + out[1]*out[1] + out[2]*out[2])
	if math.Abs(length-1.0) > 1e-6 {
		t.Fatalf("RNM output not unit length: %v (len=%v)", out, length)
	}
	if out[2] <= 0 {
		t.Fatalf("RNM output must have positive Z: %v", out)
	}
	if out[0] <= base[0] {
		t.Fatalf("RNM with matching +X slopes should increase X tilt: base=%v out=%v", base, out)
	}
}

func TestGenerateSplatmapAllBiomesAndNormalization(t *testing.T) {
	hm := makeSyntheticTerrainHeightmap(48, 48)
	for _, bName := range SplatBiomes() {
		biome, err := ParseSplatBiome(bName)
		if err != nil {
			t.Fatalf("ParseSplatBiome(%q): %v", bName, err)
		}
		res, err := GenerateSplatmap(SplatGenerateOptions{
			Heightmap:   hm,
			Biome:       biome,
			Noise:       0.15,
			Contrast:    0.2,
			HeightScale: 16.0,
			Seed:        42,
		})
		if err != nil {
			t.Fatalf("GenerateSplatmap(%s): %v", biome, err)
		}
		if res.Width != 48 || res.Height != 48 {
			t.Fatalf("%s: got %dx%d, want 48x48", biome, res.Width, res.Height)
		}
		// Every pixel must satisfy R+G+B+A == 255.
		for y := 0; y < res.Height; y++ {
			for x := 0; x < res.Width; x++ {
				c := res.Splatmap.NRGBAAt(x, y)
				sum := int(c.R) + int(c.G) + int(c.B) + int(c.A)
				if sum != 255 {
					t.Fatalf("%s pixel (%d,%d): R+G+B+A = %d (%v), want 255", biome, x, y, sum, c)
				}
			}
		}
		covSum := res.Coverage[0] + res.Coverage[1] + res.Coverage[2] + res.Coverage[3]
		if math.Abs(covSum-100.0) > 0.1 {
			t.Fatalf("%s: coverage sum = %.2f%%, want ~100%%", biome, covSum)
		}
		if res.MeanAltitude <= 0 || res.MeanAltitude >= 1 {
			t.Fatalf("%s: unexpected mean altitude %v", biome, res.MeanAltitude)
		}
		if res.MeanSlope <= 0 {
			t.Fatalf("%s: expected non-zero mean slope, got %v", biome, res.MeanSlope)
		}
	}
}

func TestBakeSplatPBRAllBiomesAndDeterminism(t *testing.T) {
	hm := makeSyntheticTerrainHeightmap(32, 32)
	for _, bName := range SplatBiomes() {
		biome, _ := ParseSplatBiome(bName)
		genRes, err := GenerateSplatmap(SplatGenerateOptions{
			Heightmap: hm,
			Biome:     biome,
			Noise:     0.15,
			Contrast:  0.25,
			Seed:      7,
		})
		if err != nil {
			t.Fatalf("GenerateSplatmap(%s): %v", biome, err)
		}

		bakeOpts := SplatBakeOptions{
			Splatmap:  genRes.Splatmap,
			Heightmap: hm,
			Biome:     biome,
			Contrast:  0.15,
			Tiling:    3.0,
			LayerSize: 32,
			Seed:      7,
		}
		r1, err := BakeSplatPBR(bakeOpts)
		if err != nil {
			t.Fatalf("BakeSplatPBR(%s): %v", biome, err)
		}
		r2, err := BakeSplatPBR(bakeOpts)
		if err != nil {
			t.Fatalf("BakeSplatPBR(%s) second run: %v", biome, err)
		}

		if !bytes.Equal(r1.Albedo.Pix, r2.Albedo.Pix) ||
			!bytes.Equal(r1.Normal.Pix, r2.Normal.Pix) ||
			!bytes.Equal(r1.ORM.Pix, r2.ORM.Pix) {
			t.Fatalf("%s: non-deterministic bake output across identical runs", biome)
		}
		if r1.Stats.MeanNormalZ <= 0.5 {
			t.Fatalf("%s: expected upward-facing mean normal Z > 0.5, got %v", biome, r1.Stats.MeanNormalZ)
		}
		covSum := r1.Coverage[0] + r1.Coverage[1] + r1.Coverage[2] + r1.Coverage[3]
		if math.Abs(covSum-100.0) > 0.1 {
			t.Fatalf("%s: baked coverage sum = %.2f%%, want ~100%%", biome, covSum)
		}
	}
}

func TestBakeSplatPBRContrastSharpness(t *testing.T) {
	// 50/50 horizontal gradient splatmap between layer 0 (low height) and layer 1 (high height).
	splat := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			w0 := 0.5
			w1 := 0.5
			splat.SetNRGBA(x, y, NormalizeSplatRGBA([4]float64{w0, w1, 0, 0}))
		}
	}

	// Custom layers: layer 0 red/low-height, layer 1 blue/high-height.
	makeSolid := func(c color.NRGBA) *image.NRGBA {
		im := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				im.SetNRGBA(x, y, c)
			}
		}
		return im
	}
	var layers [4]SplatMaterialLayer
	layers[0] = SplatMaterialLayer{
		Name:   "mud",
		Albedo: makeSolid(color.NRGBA{R: 120, G: 80, B: 40, A: 255}),
		Height: makeSolid(color.NRGBA{R: 40, G: 40, B: 40, A: 255}),
	}
	layers[1] = SplatMaterialLayer{
		Name:   "stone",
		Albedo: makeSolid(color.NRGBA{R: 180, G: 180, B: 200, A: 255}),
		Height: makeSolid(color.NRGBA{R: 235, G: 235, B: 235, A: 255}),
	}

	sharpRes, err := BakeSplatPBR(SplatBakeOptions{
		Splatmap:  splat,
		Layers:    layers[:],
		Contrast:  0.05,
		LayerSize: 16,
	})
	if err != nil {
		t.Fatalf("sharp bake: %v", err)
	}
	softRes, err := BakeSplatPBR(SplatBakeOptions{
		Splatmap:  splat,
		Layers:    layers[:],
		Contrast:  1.0,
		LayerSize: 16,
	})
	if err != nil {
		t.Fatalf("soft bake: %v", err)
	}

	if sharpRes.Stats.SharpPixelsPct <= softRes.Stats.SharpPixelsPct {
		t.Fatalf("expected sharp contrast to have higher SharpPixelsPct (sharp=%.2f%%, soft=%.2f%%)",
			sharpRes.Stats.SharpPixelsPct, softRes.Stats.SharpPixelsPct)
	}
	if sharpRes.Coverage[1] < 99.0 {
		t.Fatalf("expected high-height stone to dominate at contrast=0.05, got %.2f%%", sharpRes.Coverage[1])
	}
	if softRes.Coverage[0] <= 10.0 {
		t.Fatalf("expected low-height mud to contribute at contrast=1.0, got %.2f%%", softRes.Coverage[0])
	}
}

func TestParseSplatLayerRules(t *testing.T) {
	base := BiomeLayerRules(SplatBiomeAlpine)
	rules, err := ParseSplatLayerRules("grass=0.0-0.5:0.0-0.3:0.2:1.5,cliff=0.0-1.0:0.3-1.0:-0.5:2.0", base[:])
	if err != nil {
		t.Fatalf("ParseSplatLayerRules: %v", err)
	}
	if rules[0].Name != "grass" || rules[0].MaxAltitude != 0.5 || rules[0].ConcavityBias != 0.2 || rules[0].Weight != 1.5 {
		t.Fatalf("unexpected rule 0: %+v", rules[0])
	}
	if rules[1].Name != "cliff" || rules[1].MinSlope != 0.3 || rules[1].ConcavityBias != -0.5 || rules[1].Weight != 2.0 {
		t.Fatalf("unexpected rule 1: %+v", rules[1])
	}
	if rules[2].Name != base[2].Name {
		t.Fatalf("unspecified rule 2 should keep base: got %+v", rules[2])
	}
	if _, err := ParseSplatLayerRules("0.8-0.2:0-1", base[:]); err == nil {
		t.Fatalf("expected error for inverted altitude range")
	}
}

// TestGenerateSplatmapHeightScaleZ: HeightScaleZ scales slopes between rows only, so a ramp along rows has the slope of HeightScale = HeightScaleZ whatever HeightScale is.
func TestGenerateSplatmapHeightScaleZ(t *testing.T) {
	ramp := image.NewGray16(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			ramp.SetGray16(x, y, color.Gray16{Y: uint16(y * 8000)})
		}
	}
	slope := func(scale, scaleZ float64) float64 {
		t.Helper()
		res, err := GenerateSplatmap(SplatGenerateOptions{Heightmap: ramp, HeightScale: scale, HeightScaleZ: scaleZ})
		if err != nil {
			t.Fatal(err)
		}
		return res.MeanSlope
	}
	if got, want := slope(16, 4), slope(4, 0); got != want {
		t.Fatalf("mean slope with HeightScaleZ 4 = %v, want %v", got, want)
	}
	if a, b := slope(16, 4), slope(16, 0); a >= b {
		t.Fatalf("HeightScaleZ 4 did not lower the slope: %v vs %v", a, b)
	}
	if _, err := GenerateSplatmap(SplatGenerateOptions{Heightmap: ramp, HeightScaleZ: -1}); err == nil {
		t.Fatal("negative HeightScaleZ accepted")
	}
}
