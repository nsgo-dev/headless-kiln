package mediatrimsheet

import (
	"bytes"
	"image"
	"math"
	"testing"
)

func TestNoiseAllTypes8And16Bit(t *testing.T) {
	types := NoiseTypes()
	if len(types) != 15 {
		t.Fatalf("expected 15 noise types, got %d", len(types))
	}

	for _, name := range types {
		nt := NoiseType(name)
		t.Run(name, func(t *testing.T) {
			for _, bitDepth := range []int{8, 16} {
				res, err := GenerateNoise(NoiseOptions{
					Type:     nt,
					Width:    32,
					Height:   32,
					Scale:    4,
					Octaves:  4,
					Seed:     1,
					BitDepth: bitDepth,
				})
				if err != nil {
					t.Fatalf("GenerateNoise(%s, %d-bit) failed: %v", name, bitDepth, err)
				}
				if res.Width != 32 || res.Height != 32 || res.BitDepth != bitDepth {
					t.Fatalf("unexpected metadata: %+v", res)
				}
				if res.Image.Bounds().Dx() != 32 || res.Image.Bounds().Dy() != 32 {
					t.Fatalf("unexpected bounds %v", res.Image.Bounds())
				}

				if nt == NoiseCurl || nt == NoiseVoronoiColor {
					if res.Channels != 4 {
						t.Fatalf("%s expected 4 channels, got %d", name, res.Channels)
					}
					if bitDepth == 8 {
						img, ok := res.Image.(*image.NRGBA)
						if !ok {
							t.Fatalf("%s 8-bit expected *image.NRGBA, got %T", name, res.Image)
						}
						assertNonConstantBytes(t, name+"-8bit", img.Pix)
					} else {
						img, ok := res.Image.(*image.NRGBA64)
						if !ok {
							t.Fatalf("%s 16-bit expected *image.NRGBA64, got %T", name, res.Image)
						}
						assertNonConstantBytes(t, name+"-16bit", img.Pix)
					}
				} else {
					if res.Channels != 1 {
						t.Fatalf("%s expected 1 channel, got %d", name, res.Channels)
					}
					if bitDepth == 8 {
						img, ok := res.Image.(*image.Gray)
						if !ok {
							t.Fatalf("%s 8-bit expected *image.Gray, got %T", name, res.Image)
						}
						assertNonConstantBytes(t, name+"-8bit", img.Pix)
					} else {
						img, ok := res.Image.(*image.Gray16)
						if !ok {
							t.Fatalf("%s 16-bit expected *image.Gray16, got %T", name, res.Image)
						}
						assertNonConstantBytes(t, name+"-16bit", img.Pix)
					}
				}
			}
		})
	}
}

func assertNonConstantBytes(t *testing.T, label string, pix []byte) {
	t.Helper()
	if len(pix) == 0 {
		t.Fatalf("%s: empty pixel buffer", label)
	}
	first := pix[0]
	for _, b := range pix[1:] {
		if b != first {
			return
		}
	}
	t.Fatalf("%s: produced constant pixel buffer (%d)", label, first)
}

func TestNoiseSeamlessTileability(t *testing.T) {
	const seed = uint64(0x123456789abcdef0)
	sampleCoords := []float64{0.07, 0.23, 0.51, 0.78, 0.93}
	grid := noiseField{scale: 4, octaves: 4, lacunarity: DefaultNoiseLacunarity, gain: DefaultNoiseGain}

	for _, name := range NoiseTypes() {
		nt := NoiseType(name)
		if nt == NoiseBlueNoise || nt == NoiseCurl || nt == NoiseVoronoiColor {
			continue
		}
		t.Run(name, func(t *testing.T) {
			for _, coord := range sampleCoords {
				u0 := evalNoiseSample(nt, 0.0, coord, grid, seed)
				u1 := evalNoiseSample(nt, 1.0, coord, grid, seed)
				if math.Abs(u0-u1) > 1e-9 {
					t.Fatalf("%s not seamless in U at v=%.2f: f(0)=%v vs f(1)=%v", name, coord, u0, u1)
				}
				v0 := evalNoiseSample(nt, coord, 0.0, grid, seed)
				v1 := evalNoiseSample(nt, coord, 1.0, grid, seed)
				if math.Abs(v0-v1) > 1e-9 {
					t.Fatalf("%s not seamless in V at u=%.2f: f(0)=%v vs f(1)=%v", name, coord, v0, v1)
				}
			}
		})
	}
}

func TestNoiseBlueNoiseHistogramAndSpectrum(t *testing.T) {
	tile, T := generateBlueNoiseTile(32, 42)
	if T != 32 || len(tile) != 1024 {
		t.Fatalf("unexpected blue-noise tile size %d (len %d)", T, len(tile))
	}

	// Verify flat uniform histogram: every rank bin [0..N-1] appears once.
	seen := make([]bool, len(tile))
	sum := 0.0
	for _, v := range tile {
		idx := int(math.Floor(v * float64(len(tile))))
		if idx < 0 || idx >= len(tile) {
			t.Fatalf("blue-noise value out of range: %v", v)
		}
		if seen[idx] {
			t.Fatalf("duplicate blue-noise rank %d", idx)
		}
		seen[idx] = true
		sum += v
	}
	mean := sum / float64(len(tile))
	if math.Abs(mean-0.5) > 1e-6 {
		t.Fatalf("blue-noise mean = %v, want 0.5", mean)
	}

	// Verify blue-noise property: local 2x2 neighborhood averages have much lower variance
	// than white noise (which has variance 1/(12*4) = 0.02083).
	var blockVar float64
	for y := range T {
		for x := range T {
			avg := 0.25 * (tile[y*T+x] +
				tile[y*T+((x+1)%T)] +
				tile[((y+1)%T)*T+x] +
				tile[((y+1)%T)*T+((x+1)%T)])
			d := avg - 0.5
			blockVar += d * d
		}
	}
	blockVar /= float64(len(tile))
	if blockVar >= 0.012 {
		t.Fatalf("blue-noise 2x2 local variance too high (%f); expected strong low-frequency suppression", blockVar)
	}
}

func TestNoiseDeterminismAndModifiers(t *testing.T) {
	opts := NoiseOptions{
		Type:     NoiseFBM,
		Width:    32,
		Height:   32,
		Scale:    4,
		Octaves:  4,
		Seed:     1337,
		Contrast: 1.0,
		BitDepth: 8,
	}
	a, err := GenerateNoise(opts)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	b, err := GenerateNoise(opts)
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	ga := a.Image.(*image.Gray)
	gb := b.Image.(*image.Gray)
	if !bytes.Equal(ga.Pix, gb.Pix) {
		t.Fatalf("noise generation is not deterministic")
	}

	// Different seed must produce different output.
	optsSeed := opts
	optsSeed.Seed = 9999
	c, err := GenerateNoise(optsSeed)
	if err != nil {
		t.Fatalf("seed generate: %v", err)
	}
	if bytes.Equal(ga.Pix, c.Image.(*image.Gray).Pix) {
		t.Fatalf("different seeds produced identical fbm noise")
	}

	// Invert must flip each pixel: p + inv(p) == 255 (within 1 due to rounding).
	optsInv := opts
	optsInv.Invert = true
	inv, err := GenerateNoise(optsInv)
	if err != nil {
		t.Fatalf("invert generate: %v", err)
	}
	gi := inv.Image.(*image.Gray)
	for i := range ga.Pix {
		sum := int(ga.Pix[i]) + int(gi.Pix[i])
		if sum < 254 || sum > 256 {
			t.Fatalf("invert mismatch at pixel %d: %d + %d = %d", i, ga.Pix[i], gi.Pix[i], sum)
		}
	}

	// Higher contrast must increase variance.
	optsHi := opts
	optsHi.Contrast = 2.0
	hi, err := GenerateNoise(optsHi)
	if err != nil {
		t.Fatalf("contrast generate: %v", err)
	}
	if grayVariance(hi.Image.(*image.Gray)) <= grayVariance(ga) {
		t.Fatalf("contrast=2.0 did not increase pixel variance")
	}
}

func grayVariance(img *image.Gray) float64 {
	var sum float64
	for _, b := range img.Pix {
		sum += float64(b)
	}
	mean := sum / float64(len(img.Pix))
	var v float64
	for _, b := range img.Pix {
		d := float64(b) - mean
		v += d * d
	}
	return v / float64(len(img.Pix))
}

func TestNoisePackRGBA8And16Bit(t *testing.T) {
	pack, err := ParsePackRGBA("fbm,voronoi,ridged,curl")
	if err != nil {
		t.Fatalf("ParsePackRGBA: %v", err)
	}

	res8, err := GenerateNoise(NoiseOptions{
		PackRGBA: pack,
		Width:    32,
		Height:   32,
		Scale:    4,
		Octaves:  4,
		Seed:     7,
		BitDepth: 8,
	})
	if err != nil {
		t.Fatalf("GenerateNoise pack 8-bit: %v", err)
	}
	if res8.Channels != 4 {
		t.Fatalf("expected 4 channels, got %d", res8.Channels)
	}
	img8, ok := res8.Image.(*image.NRGBA)
	if !ok {
		t.Fatalf("expected *image.NRGBA, got %T", res8.Image)
	}

	// Verify all 4 channels have distinct, non-constant content.
	var chBytes [4][]byte
	for ch := range 4 {
		chBytes[ch] = make([]byte, 32*32)
		for i := range 32 * 32 {
			chBytes[ch][i] = img8.Pix[i*4+ch]
		}
		assertNonConstantBytes(t, string(pack[ch]), chBytes[ch])
	}
	for i := range 4 {
		for j := i + 1; j < 4; j++ {
			if bytes.Equal(chBytes[i], chBytes[j]) {
				t.Fatalf("packed channels %d (%s) and %d (%s) are identical", i, pack[i], j, pack[j])
			}
		}
	}

	res16, err := GenerateNoise(NoiseOptions{
		PackRGBA: pack,
		Width:    32,
		Height:   32,
		Scale:    4,
		Octaves:  4,
		Seed:     7,
		BitDepth: 16,
	})
	if err != nil {
		t.Fatalf("GenerateNoise pack 16-bit: %v", err)
	}
	img16, ok := res16.Image.(*image.NRGBA64)
	if !ok {
		t.Fatalf("expected *image.NRGBA64, got %T", res16.Image)
	}
	assertNonConstantBytes(t, "pack-16bit", img16.Pix)
}

func TestNoiseValidation(t *testing.T) {
	if _, err := ParseNoiseType("invalid-noise"); err == nil {
		t.Fatalf("expected error for invalid noise type")
	}
	if _, err := ParsePackRGBA("fbm,voronoi,ridged"); err == nil {
		t.Fatalf("expected error for 3-channel pack-rgba")
	}
	if _, err := ParsePackRGBA("fbm,voronoi,ridged,nope"); err == nil {
		t.Fatalf("expected error for invalid channel in pack-rgba")
	}
	if _, err := GenerateNoise(NoiseOptions{Width: 4}); err == nil {
		t.Fatalf("expected error for too-small size")
	}
	if _, err := GenerateNoise(NoiseOptions{Scale: 999}); err == nil {
		t.Fatalf("expected error for out-of-range scale")
	}
	if _, err := GenerateNoise(NoiseOptions{Octaves: 9}); err == nil {
		t.Fatalf("expected error for out-of-range octaves")
	}
	if _, err := GenerateNoise(NoiseOptions{BitDepth: 12}); err == nil {
		t.Fatalf("expected error for invalid bit-depth")
	}
	if _, err := GenerateNoise(NoiseOptions{Contrast: -1.0}); err == nil {
		t.Fatalf("expected error for negative contrast")
	}
}

// TestNoiseOctaves holds gain and lacunarity to the multi-octave patterns, their defaults to the picture without them, and both to leave a pattern of one octave alone.
func TestNoiseOctaves(t *testing.T) {
	pix := func(o NoiseOptions) []byte {
		o.Width, o.Height, o.Scale = 32, 16, 3
		res, err := GenerateNoise(o)
		if err != nil {
			t.Fatalf("%+v: %v", o, err)
		}
		switch img := res.Image.(type) {
		case *image.Gray:
			return img.Pix
		case *image.NRGBA:
			return img.Pix
		}
		t.Fatalf("%+v: %T", o, res.Image)
		return nil
	}
	for _, nt := range []NoiseType{NoiseFBM, NoiseRidged, NoiseWorleyFBM, NoiseCurl, NoiseMarble, NoiseWoodRings} {
		plain := pix(NoiseOptions{Type: nt})
		if !bytes.Equal(plain, pix(NoiseOptions{Type: nt, Gain: DefaultNoiseGain, Lacunarity: DefaultNoiseLacunarity})) {
			t.Errorf("%s: the default gain and lacunarity change the picture", nt)
		}
		if bytes.Equal(plain, pix(NoiseOptions{Type: nt, Gain: 0.8})) || bytes.Equal(plain, pix(NoiseOptions{Type: nt, Lacunarity: 3})) {
			t.Errorf("%s: gain or lacunarity changes nothing", nt)
		}
	}
	if !bytes.Equal(pix(NoiseOptions{Type: NoiseVoronoi}), pix(NoiseOptions{Type: NoiseVoronoi, Gain: 0.8, Lacunarity: 3})) {
		t.Error("voronoi has one octave, yet gain or lacunarity changes it")
	}
}
