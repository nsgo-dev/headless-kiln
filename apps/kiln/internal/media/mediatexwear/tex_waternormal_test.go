package mediatexwear

import (
	"bytes"
	"image"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func TestTexWaterNormalPresets(t *testing.T) {
	presets := []string{"ocean", "pond", "rain", "river"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultTexWaterNormalOptions()
			opts.Size = 128
			opts.Preset = preset

			img, rep, err := TexWaterNormal(opts)
			if err != nil {
				t.Fatalf("TexWaterNormal(%s): %v", preset, err)
			}
			if img.Bounds().Dx() != opts.Size || img.Bounds().Dy() != opts.Size {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Preset != preset || rep.Size != opts.Size || rep.Waves != opts.Waves {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			if rep.AvgZ <= 0.5 || rep.AvgZ >= 1.0 {
				t.Fatalf("preset %s: expected AvgZ in (0.5, 1.0), got %.6f", preset, rep.AvgZ)
			}
			if rep.MaxSlope <= 0.0 {
				t.Fatalf("preset %s: expected MaxSlope > 0, got %.6f", preset, rep.MaxSlope)
			}
			if rep.SeamError >= 0.05 {
				t.Fatalf("preset %s: expected SeamError < 0.05, got %.6f", preset, rep.SeamError)
			}

			// Verify unit-length normals and opaque alpha across the map.
			for y := 0; y < opts.Size; y += 3 {
				for x := 0; x < opts.Size; x += 3 {
					px := img.NRGBAAt(x, y)
					if px.A != 255 {
						t.Fatalf("pixel (%d,%d) alpha=%d, want 255", x, y, px.A)
					}
					nx := float64(px.R)/255.0*2.0 - 1.0
					ny := float64(px.G)/255.0*2.0 - 1.0
					nz := float64(px.B)/255.0*2.0 - 1.0
					length := math.Sqrt(nx*nx + ny*ny + nz*nz)
					if math.Abs(length-1.0) > 0.03 {
						t.Fatalf("pixel (%d,%d) non-unit normal len=%.4f (%+v)", x, y, length, px)
					}
					if nz <= 0.0 {
						t.Fatalf("pixel (%d,%d) non-positive Z=%.4f", x, y, nz)
					}
				}
			}
		})
	}
}

func TestTexWaterNormalPhaseLoopWrap(t *testing.T) {
	for _, preset := range []string{"ocean", "pond", "rain", "river"} {
		t.Run(preset, func(t *testing.T) {
			opts0 := DefaultTexWaterNormalOptions()
			opts0.Size = 64
			opts0.Preset = preset
			opts0.Phase = 0.0

			img0, _, err := TexWaterNormal(opts0)
			if err != nil {
				t.Fatalf("phase 0.0: %v", err)
			}

			opts1 := opts0
			opts1.Phase = 1.0
			img1, rep1, err := TexWaterNormal(opts1)
			if err != nil {
				t.Fatalf("phase 1.0: %v", err)
			}
			if rep1.Phase != 0.0 {
				t.Fatalf("expected wrapped phase 0.0, got %v", rep1.Phase)
			}
			if !bytes.Equal(img0.Pix, img1.Pix) {
				t.Fatalf("preset %s: phase 0.0 and phase 1.0 pixels differ", preset)
			}

			optsQ := opts0
			optsQ.Phase = 0.25
			imgQ, _, err := TexWaterNormal(optsQ)
			if err != nil {
				t.Fatalf("phase 0.25: %v", err)
			}
			if bytes.Equal(img0.Pix, imgQ.Pix) {
				t.Fatalf("preset %s: phase 0.25 should differ from phase 0.0", preset)
			}
		})
	}
}

func TestTexWaterNormalFlipYAndStrength(t *testing.T) {
	base := DefaultTexWaterNormalOptions()
	base.Size = 64
	base.Preset = "ocean"
	base.Strength = 1.0

	imgBase, repBase, err := TexWaterNormal(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	flipped := base
	flipped.FlipY = true
	imgFlip, repFlip, err := TexWaterNormal(flipped)
	if err != nil {
		t.Fatalf("flipY: %v", err)
	}
	if !repFlip.FlipY {
		t.Fatalf("expected FlipY=true in report")
	}
	for y := range base.Size {
		for x := range base.Size {
			a := imgBase.NRGBAAt(x, y)
			b := imgFlip.NRGBAAt(x, y)
			if a.R != b.R || a.B != b.B || a.A != b.A {
				t.Fatalf("FlipY changed R/B/A at (%d,%d): %+v vs %+v", x, y, a, b)
			}
			sumG := int(a.G) + int(b.G)
			if sumG < 254 || sumG > 256 {
				t.Fatalf("FlipY G not mirrored around 128 at (%d,%d): %d + %d = %d", x, y, a.G, b.G, sumG)
			}
		}
	}

	strong := base
	strong.Strength = 2.5
	_, repStrong, err := TexWaterNormal(strong)
	if err != nil {
		t.Fatalf("strong: %v", err)
	}
	if repStrong.AvgZ >= repBase.AvgZ {
		t.Fatalf("expected higher strength to decrease AvgZ: %.6f >= %.6f", repStrong.AvgZ, repBase.AvgZ)
	}
	if repStrong.MaxSlope <= repBase.MaxSlope {
		t.Fatalf("expected higher strength to increase MaxSlope: %.6f <= %.6f", repStrong.MaxSlope, repBase.MaxSlope)
	}
}

func TestTexWaterNormalDeterminismAndFileRoundTrip(t *testing.T) {
	opts := DefaultTexWaterNormalOptions()
	opts.Size = 64
	opts.Preset = "river"
	opts.Seed = 42

	imgA, repA, err := TexWaterNormal(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := TexWaterNormal(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("non-deterministic output for identical options")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := TexWaterNormal(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("different seeds produced identical pixels")
	}

	outPath := filepath.Join(t.TempDir(), "water_normal.png")
	repFile, err := TexWaterNormalFile(outPath, opts)
	if err != nil {
		t.Fatalf("TexWaterNormalFile: %v", err)
	}
	if repFile.Output != outPath {
		t.Fatalf("expected Output=%q, got %q", outPath, repFile.Output)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	got := mediatexpack.InternalToNRGBA(decoded)
	if !bytes.Equal(got.Pix, imgA.Pix) {
		t.Fatalf("file round-trip pixels differ from in-memory image")
	}
}

func TestTexWaterNormalInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexWaterNormalOptions)
	}{
		{"size too small", func(o *TexWaterNormalOptions) { o.Size = 16 }},
		{"size too large", func(o *TexWaterNormalOptions) { o.Size = 4096 }},
		{"unknown preset", func(o *TexWaterNormalOptions) { o.Preset = "lava" }},
		{"waves too small", func(o *TexWaterNormalOptions) { o.Waves = 1 }},
		{"waves too large", func(o *TexWaterNormalOptions) { o.Waves = 64 }},
		{"zero strength", func(o *TexWaterNormalOptions) { o.Strength = 0 }},
		{"negative strength", func(o *TexWaterNormalOptions) { o.Strength = -1.0 }},
		{"nan strength", func(o *TexWaterNormalOptions) { o.Strength = math.NaN() }},
		{"inf wind angle", func(o *TexWaterNormalOptions) { o.WindAngle = math.Inf(1) }},
		{"nan phase", func(o *TexWaterNormalOptions) { o.Phase = math.NaN() }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexWaterNormalOptions()
			tc.mutate(&opts)
			if _, _, err := TexWaterNormal(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := TexWaterNormalFile("", DefaultTexWaterNormalOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := TexWaterNormalFile(filepath.Join(t.TempDir(), "out.bmp"), DefaultTexWaterNormalOptions()); err == nil {
		t.Fatalf("expected error for unsupported extension")
	}
}
