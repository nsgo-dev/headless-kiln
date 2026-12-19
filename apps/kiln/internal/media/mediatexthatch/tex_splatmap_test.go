package mediatexthatch

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func tsplmMakeVerticalRamp(w, h int) *image.Gray16 {
	img := image.NewGray16(image.Rect(0, 0, w, h))
	for y := range h {
		// y=0 is bottom (height 0), y=h-1 is top (height 1).
		t := float64(y) / float64(h-1)
		v := uint16(math.Round(t * 65535.0))
		for x := range w {
			img.SetGray16(x, y, color.Gray16{Y: v})
		}
	}
	return img
}

func tsplmAssertAllSums255(t *testing.T, img *image.NRGBA) {
	t.Helper()
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			sum := int(c.R) + int(c.G) + int(c.B) + int(c.A)
			if sum != 255 {
				t.Fatalf("pixel (%d,%d) RGBA=%v sums to %d, want 255", x, y, c, sum)
			}
		}
	}
}

func TestTexSplatmapVerticalRampBandsAndNormalization(t *testing.T) {
	src := tsplmMakeVerticalRamp(32, 100)
	opts := DefaultTexSplatmapOptions()
	opts.NoiseAmount = 0

	out, rep, err := TexSplatmap(src, opts)
	if err != nil {
		t.Fatalf("TexSplatmap: %v", err)
	}
	tsplmAssertAllSums255(t, out)

	if rep.Width != 32 || rep.Height != 100 {
		t.Fatalf("unexpected dimensions %dx%d", rep.Width, rep.Height)
	}

	// Bottom band (h ~ 0.05 <= SandMax - Blend/2): pure R (sand).
	cBottom := out.NRGBAAt(16, 5)
	if cBottom.R != 255 || cBottom.G != 0 || cBottom.B != 0 || cBottom.A != 0 {
		t.Fatalf("bottom band expected pure sand (255,0,0,0), got %+v", cBottom)
	}

	// Middle band (h ~ 0.50): pure G (grass).
	cMid := out.NRGBAAt(16, 50)
	if cMid.R != 0 || cMid.G != 255 || cMid.B != 0 || cMid.A != 0 {
		t.Fatalf("middle band expected pure grass (0,255,0,0), got %+v", cMid)
	}

	// Top band (h ~ 0.95 >= SnowMin + Blend/2): pure A (snow).
	cTop := out.NRGBAAt(16, 95)
	if cTop.R != 0 || cTop.G != 0 || cTop.B != 0 || cTop.A != 255 {
		t.Fatalf("top band expected pure snow (0,0,0,255), got %+v", cTop)
	}

	meanSum := rep.MeanWeights[0] + rep.MeanWeights[1] + rep.MeanWeights[2] + rep.MeanWeights[3]
	if math.Abs(meanSum-1.0) > 1e-4 {
		t.Fatalf("MeanWeights %v sum to %f, want ~1.0", rep.MeanWeights, meanSum)
	}
	if rep.MeanWeights[0] <= 0.15 || rep.MeanWeights[1] <= 0.35 || rep.MeanWeights[3] <= 0.15 {
		t.Fatalf("expected substantial sand/grass/snow coverage, got %v", rep.MeanWeights)
	}
}

func TestTexSplatmapSteepCliffSpikesRock(t *testing.T) {
	w, h := 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(100)
			if x >= w/2 {
				v = 230
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	opts := DefaultTexSplatmapOptions()
	opts.NoiseAmount = 0

	out, rep, err := TexSplatmap(src, opts)
	if err != nil {
		t.Fatalf("TexSplatmap: %v", err)
	}
	tsplmAssertAllSums255(t, out)

	// Flat regions away from the cliff have no rock weight.
	flatLeft := out.NRGBAAt(4, 16)
	flatRight := out.NRGBAAt(27, 16)
	if flatLeft.B != 0 || flatRight.B != 0 {
		t.Fatalf("expected zero rock on flat plateaus, got left=%+v right=%+v", flatLeft, flatRight)
	}

	// Pixels directly on the cliff edge spike to high B (rock) weight.
	cliffL := out.NRGBAAt(w/2-1, 16)
	cliffR := out.NRGBAAt(w/2, 16)
	if cliffL.B < 240 || cliffR.B < 240 {
		t.Fatalf("expected strong rock weight along cliff edge, got left=%+v right=%+v", cliffL, cliffR)
	}
	if rep.MeanWeights[2] <= 0 {
		t.Fatalf("expected positive mean rock weight, got %v", rep.MeanWeights)
	}
}

func TestTexSplatmapNoiseAndSeedDeterminism(t *testing.T) {
	src := tsplmMakeVerticalRamp(48, 64)

	optsA := DefaultTexSplatmapOptions()
	optsA.NoiseAmount = 0.12
	optsA.Seed = 42

	outA1, repA1, err := TexSplatmap(src, optsA)
	if err != nil {
		t.Fatalf("TexSplatmap A1: %v", err)
	}
	outA2, repA2, err := TexSplatmap(src, optsA)
	if err != nil {
		t.Fatalf("TexSplatmap A2: %v", err)
	}
	if !bytes.Equal(outA1.Pix, outA2.Pix) || repA1 != repA2 {
		t.Fatalf("expected deterministic output for identical inputs and seed")
	}

	// Compare with zero noise: boundary row near SandMax should vary horizontally with noise.
	optsNoNoise := DefaultTexSplatmapOptions()
	optsNoNoise.NoiseAmount = 0
	outNoNoise, _, err := TexSplatmap(src, optsNoNoise)
	if err != nil {
		t.Fatalf("TexSplatmap no-noise: %v", err)
	}
	if bytes.Equal(outA1.Pix, outNoNoise.Pix) {
		t.Fatalf("expected NoiseAmount > 0 to perturb transition boundaries")
	}

	// Different seed produces different noise breakup.
	optsB := optsA
	optsB.Seed = 99
	outB, _, err := TexSplatmap(src, optsB)
	if err != nil {
		t.Fatalf("TexSplatmap B: %v", err)
	}
	if bytes.Equal(outA1.Pix, outB.Pix) {
		t.Fatalf("expected different seeds to produce different splatmaps")
	}
	tsplmAssertAllSums255(t, outA1)
	tsplmAssertAllSums255(t, outB)
}

func TestTexSplatmapWrapMode(t *testing.T) {
	// A vertical ramp from 0 at y=0 to 1 at y=h-1 has a sharp height discontinuity
	// across the top/bottom seam only when Wrap=true.
	src := tsplmMakeVerticalRamp(32, 64)

	optsClamp := DefaultTexSplatmapOptions()
	optsClamp.NoiseAmount = 0
	optsClamp.Wrap = false
	outClamp, _, err := TexSplatmap(src, optsClamp)
	if err != nil {
		t.Fatalf("TexSplatmap clamp: %v", err)
	}

	optsWrap := optsClamp
	optsWrap.Wrap = true
	outWrap, _, err := TexSplatmap(src, optsWrap)
	if err != nil {
		t.Fatalf("TexSplatmap wrap: %v", err)
	}

	if outClamp.NRGBAAt(16, 0).B != 0 {
		t.Fatalf("expected no edge cliff with Wrap=false, got %+v", outClamp.NRGBAAt(16, 0))
	}
	if outWrap.NRGBAAt(16, 0).B < 200 {
		t.Fatalf("expected wrap seam cliff rock with Wrap=true, got %+v", outWrap.NRGBAAt(16, 0))
	}
}

func TestTexSplatmapFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "height16.png")
	outPath := filepath.Join(dir, "sub", "splatmap.png")

	f, err := os.Create(inPath)
	if err != nil {
		t.Fatalf("create input: %v", err)
	}
	if err := png.Encode(f, tsplmMakeVerticalRamp(24, 32)); err != nil {
		f.Close()
		t.Fatalf("encode input: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close input: %v", err)
	}

	rep, err := TexSplatmapFile(inPath, outPath, DefaultTexSplatmapOptions())
	if err != nil {
		t.Fatalf("TexSplatmapFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 24 || rep.Height != 32 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	of, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer of.Close()
	decoded, err := png.Decode(of)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	tsplmAssertAllSums255(t, mediatexpack.InternalToNRGBA(decoded))
}

func TestTexSplatmapValidationErrors(t *testing.T) {
	src := tsplmMakeVerticalRamp(8, 8)

	if _, _, err := TexSplatmap(nil, DefaultTexSplatmapOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexSplatmap(image.NewGray(image.Rect(0, 0, 0, 0)), DefaultTexSplatmapOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []struct {
		name   string
		mutate func(*TexSplatmapOptions)
	}{
		{"sandMax>snowMin", func(o *TexSplatmapOptions) { o.SandMax = 0.8; o.SnowMin = 0.2 }},
		{"sandMax<0", func(o *TexSplatmapOptions) { o.SandMax = -0.1 }},
		{"snowMin>1", func(o *TexSplatmapOptions) { o.SnowMin = 1.1 }},
		{"rockSlope<0", func(o *TexSplatmapOptions) { o.RockSlope = -0.1 }},
		{"rockSlope>1", func(o *TexSplatmapOptions) { o.RockSlope = 1.1 }},
		{"heightScale=0", func(o *TexSplatmapOptions) { o.HeightScale = 0 }},
		{"heightScale<0", func(o *TexSplatmapOptions) { o.HeightScale = -4 }},
		{"blend=0", func(o *TexSplatmapOptions) { o.Blend = 0 }},
		{"blend>0.5", func(o *TexSplatmapOptions) { o.Blend = 0.6 }},
		{"noise<0", func(o *TexSplatmapOptions) { o.NoiseAmount = -0.01 }},
		{"noise>0.5", func(o *TexSplatmapOptions) { o.NoiseAmount = 0.6 }},
	}

	for _, tc := range badOpts {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexSplatmapOptions()
			tc.mutate(&opts)
			if _, _, err := TexSplatmap(src, opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := TexSplatmapFile("", "out.png", DefaultTexSplatmapOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexSplatmapFile("in.png", "", DefaultTexSplatmapOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexSplatmapFile("in.png", "out.jpg", DefaultTexSplatmapOptions()); err == nil {
		t.Fatalf("expected error for non-png outPath")
	}
}
