package mediatexheight2normal

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tgltTestPatternImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8((x * 255) / max(1, w-1))
			g := uint8((y * 255) / max(1, h-1))
			b := uint8((((x ^ y) * 5) + 40) % 256)
			if (x/8+y/8)%2 == 0 {
				r = uint8(min(255, int(r)+40))
				b = uint8(max(0, int(b)-30))
			}
			a := uint8(255)
			if x < 4 && y < 4 {
				a = 96
			} else if x >= w-4 && y >= h-4 {
				a = 0
			}
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func TestTexGlitchModes(t *testing.T) {
	src := tgltTestPatternImage(64, 48)
	modes := []string{
		TexGlitchModeCyber,
		TexGlitchModeVHS,
		TexGlitchModeDatamosh,
		TexGlitchModeCRT,
	}

	outs := make(map[string]*image.NRGBA, len(modes))
	for _, mode := range modes {
		opts := DefaultTexGlitchOptions()
		opts.Mode = mode
		opts.Intensity = 0.7
		opts.Seed = 42

		out, rep, err := ApplyTexGlitch(src, opts)
		if err != nil {
			t.Fatalf("mode %q: unexpected error: %v", mode, err)
		}
		if rep.Width != 64 || rep.Height != 48 || rep.Mode != mode || rep.Intensity != 0.7 {
			t.Fatalf("mode %q: unexpected report %+v", mode, rep)
		}
		if rep.MeanDelta <= 0 || rep.MaxDelta <= 0 {
			t.Fatalf("mode %q: expected non-zero delta, got mean=%v max=%v", mode, rep.MeanDelta, rep.MaxDelta)
		}
		if mode != TexGlitchModeCRT && rep.SlicesApplied == 0 {
			t.Fatalf("mode %q: expected slicesApplied > 0, got 0", mode)
		}
		if mode == TexGlitchModeCRT && rep.SlicesApplied != 0 {
			t.Fatalf("mode %q: expected slicesApplied == 0, got %d", mode, rep.SlicesApplied)
		}
		outs[mode] = out
	}

	for i := range modes {
		for j := i + 1; j < len(modes); j++ {
			a, b := modes[i], modes[j]
			if bytes.Equal(outs[a].Pix, outs[b].Pix) {
				t.Fatalf("expected modes %q and %q to produce distinct pixels", a, b)
			}
		}
	}
}

func TestTexGlitchIdentity(t *testing.T) {
	src := tgltTestPatternImage(32, 32)

	t.Run("intensity_zero", func(t *testing.T) {
		opts := DefaultTexGlitchOptions()
		opts.Intensity = 0
		out, rep, err := ApplyTexGlitch(src, opts)
		if err != nil {
			t.Fatalf("intensity=0: %v", err)
		}
		if !bytes.Equal(src.Pix, out.Pix) {
			t.Fatal("expected intensity=0 output to be bit-exact identical to input")
		}
		if rep.SlicesApplied != 0 || rep.MeanDelta != 0 || rep.MaxDelta != 0 {
			t.Fatalf("expected zero report deltas/slices, got %+v", rep)
		}
	})

	t.Run("mix_zero", func(t *testing.T) {
		opts := DefaultTexGlitchOptions()
		opts.Mix = 0
		out, rep, err := ApplyTexGlitch(src, opts)
		if err != nil {
			t.Fatalf("mix=0: %v", err)
		}
		if !bytes.Equal(src.Pix, out.Pix) {
			t.Fatal("expected mix=0 output to be bit-exact identical to input")
		}
		if rep.SlicesApplied != 0 || rep.MeanDelta != 0 || rep.MaxDelta != 0 {
			t.Fatalf("expected zero report deltas/slices, got %+v", rep)
		}
	})
}

func TestTexGlitchDeterminismAndSeedVariation(t *testing.T) {
	src := tgltTestPatternImage(48, 48)
	for _, mode := range []string{TexGlitchModeCyber, TexGlitchModeVHS, TexGlitchModeDatamosh, TexGlitchModeCRT} {
		opts1 := DefaultTexGlitchOptions()
		opts1.Mode = mode
		opts1.Seed = 101

		outA, repA, err := ApplyTexGlitch(src, opts1)
		if err != nil {
			t.Fatalf("mode %q run A: %v", mode, err)
		}
		outB, repB, err := ApplyTexGlitch(src, opts1)
		if err != nil {
			t.Fatalf("mode %q run B: %v", mode, err)
		}
		if !bytes.Equal(outA.Pix, outB.Pix) || repA != repB {
			t.Fatalf("mode %q: non-deterministic output across identical runs", mode)
		}

		opts2 := opts1
		opts2.Seed = 202
		outC, _, err := ApplyTexGlitch(src, opts2)
		if err != nil {
			t.Fatalf("mode %q seed 202: %v", mode, err)
		}
		if bytes.Equal(outA.Pix, outC.Pix) {
			t.Fatalf("mode %q: expected different seeds to produce different pixels", mode)
		}
	}
}

func TestTexGlitchAlphaPreservation(t *testing.T) {
	src := tgltTestPatternImage(40, 40)
	for _, mode := range []string{TexGlitchModeCyber, TexGlitchModeVHS, TexGlitchModeDatamosh, TexGlitchModeCRT} {
		opts := DefaultTexGlitchOptions()
		opts.Mode = mode
		opts.Intensity = 0.85
		out, _, err := ApplyTexGlitch(src, opts)
		if err != nil {
			t.Fatalf("mode %q: %v", mode, err)
		}
		for y := range 40 {
			for x := range 40 {
				wantA := src.NRGBAAt(x, y).A
				gotA := out.NRGBAAt(x, y).A
				if gotA != wantA {
					t.Fatalf("mode %q: alpha mismatch at (%d,%d): got %d want %d", mode, x, y, gotA, wantA)
				}
			}
		}
	}
}

func TestTexGlitchZeroValueOptionsApplyDefaults(t *testing.T) {
	src := tgltTestPatternImage(32, 32)
	out, rep, err := ApplyTexGlitch(src, TexGlitchOptions{})
	if err != nil {
		t.Fatalf("zero-value options: %v", err)
	}
	if rep.Mode != TexGlitchModeCyber || rep.Intensity != tgltDefaultIntensity || rep.SlicesApplied != tgltDefaultSlices {
		t.Fatalf("unexpected default report: %+v", rep)
	}
	if bytes.Equal(src.Pix, out.Pix) {
		t.Fatal("expected zero-value options to apply default cyber glitch")
	}
}

func TestTexGlitchInvalidOptions(t *testing.T) {
	src := tgltTestPatternImage(16, 16)

	if _, _, err := ApplyTexGlitch(nil, DefaultTexGlitchOptions()); err == nil {
		t.Fatal("expected error for nil image")
	}
	if _, _, err := ApplyTexGlitch(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexGlitchOptions()); err == nil {
		t.Fatal("expected error for empty image")
	}

	bad := []func(*TexGlitchOptions){
		func(o *TexGlitchOptions) { o.Mode = "unknown" },
		func(o *TexGlitchOptions) { o.Intensity = -0.1 },
		func(o *TexGlitchOptions) { o.Intensity = 1.1 },
		func(o *TexGlitchOptions) { o.Intensity = math.NaN() },
		func(o *TexGlitchOptions) { o.Slices = -1 },
		func(o *TexGlitchOptions) { o.Slices = 129 },
		func(o *TexGlitchOptions) { o.ShiftPx = -1 },
		func(o *TexGlitchOptions) { o.ShiftPx = 300 },
		func(o *TexGlitchOptions) { o.ShiftPx = math.Inf(1) },
		func(o *TexGlitchOptions) { o.RGBSplit = -0.5 },
		func(o *TexGlitchOptions) { o.RGBSplit = 65 },
		func(o *TexGlitchOptions) { o.Scanlines = -0.1 },
		func(o *TexGlitchOptions) { o.Scanlines = 1.5 },
		func(o *TexGlitchOptions) { o.Noise = -0.1 },
		func(o *TexGlitchOptions) { o.Noise = 1.2 },
		func(o *TexGlitchOptions) { o.Mix = -0.1 },
		func(o *TexGlitchOptions) { o.Mix = 1.1 },
	}
	for i, mutate := range bad {
		opts := DefaultTexGlitchOptions()
		mutate(&opts)
		if _, _, err := ApplyTexGlitch(src, opts); err == nil {
			t.Fatalf("case %d: expected error for invalid options %+v", i, opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}
	if _, err := ApplyTexGlitchFile("", filepath.Join(dir, "out.png"), DefaultTexGlitchOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := ApplyTexGlitchFile(inPath, "", DefaultTexGlitchOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
	if _, err := ApplyTexGlitchFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexGlitchOptions()); err == nil {
		t.Fatal("expected error for non-png output extension")
	}
}

func TestTexGlitchFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "src.png")
	outPath := filepath.Join(dir, "nested", "glitch.png")
	src := tgltTestPatternImage(32, 32)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write src: %v", err)
	}

	opts := DefaultTexGlitchOptions()
	opts.Mode = TexGlitchModeVHS
	opts.Seed = 7
	rep, err := ApplyTexGlitchFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ApplyTexGlitchFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 32 || rep.Height != 32 || rep.Mode != TexGlitchModeVHS {
		t.Fatalf("unexpected report: %+v", rep)
	}
}
