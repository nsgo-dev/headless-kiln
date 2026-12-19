package mediatexthatch

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tswrTestPatternImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8((x * 255) / max(1, w-1))
			g := uint8((y * 255) / max(1, h-1))
			b := uint8((((x/6 + y/6) % 2) * 200) + 30)
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func TestTexSwirlModes(t *testing.T) {
	src := tswrTestPatternImage(64, 48)
	modes := []string{
		TexSwirlModeSwirl,
		TexSwirlModeBulge,
		TexSwirlModeRipple,
		TexSwirlModeBarrel,
	}

	outs := make(map[string]*image.NRGBA, len(modes))
	for _, mode := range modes {
		opts := DefaultTexSwirlOptions()
		opts.Mode = mode
		opts.Angle = 220
		opts.Strength = 0.75
		opts.Radius = 0.5
		opts.Frequency = 5.0

		out, rep, err := ApplyTexSwirl(src, opts)
		if err != nil {
			t.Fatalf("mode %q: unexpected error: %v", mode, err)
		}
		if rep.Width != 64 || rep.Height != 48 || rep.Mode != mode {
			t.Fatalf("mode %q: unexpected report %+v", mode, rep)
		}
		if rep.MaxDisplacementPx <= 0 || rep.MeanDelta <= 0 {
			t.Fatalf("mode %q: expected positive displacement and delta, got disp=%v delta=%v",
				mode, rep.MaxDisplacementPx, rep.MeanDelta)
		}
		if bytes.Equal(src.Pix, out.Pix) {
			t.Fatalf("mode %q: expected output to differ from input", mode)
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

	// Negative strength: pinch (bulge) and pincushion (barrel) differ from positive strength.
	for _, mode := range []string{TexSwirlModeBulge, TexSwirlModeBarrel} {
		opts := DefaultTexSwirlOptions()
		opts.Mode = mode
		opts.Strength = -0.75
		outNeg, repNeg, err := ApplyTexSwirl(src, opts)
		if err != nil {
			t.Fatalf("mode %q negative strength: %v", mode, err)
		}
		if repNeg.MaxDisplacementPx <= 0 || repNeg.MeanDelta <= 0 {
			t.Fatalf("mode %q negative strength: expected positive metrics, got %+v", mode, repNeg)
		}
		if bytes.Equal(outNeg.Pix, outs[mode].Pix) {
			t.Fatalf("mode %q: expected negative strength to differ from positive strength", mode)
		}
	}
}

func TestTexSwirlIdentity(t *testing.T) {
	src := tswrTestPatternImage(32, 32)

	t.Run("angle_zero_swirl", func(t *testing.T) {
		opts := DefaultTexSwirlOptions()
		opts.Mode = TexSwirlModeSwirl
		opts.Angle = 0
		out, rep, err := ApplyTexSwirl(src, opts)
		if err != nil {
			t.Fatalf("swirl angle=0: %v", err)
		}
		if !bytes.Equal(src.Pix, out.Pix) {
			t.Fatal("expected swirl angle=0 to be bit-exact identical to input")
		}
		if rep.MaxDisplacementPx != 0 || rep.MeanDelta != 0 {
			t.Fatalf("expected zero metrics, got %+v", rep)
		}
	})

	for _, mode := range []string{TexSwirlModeBulge, TexSwirlModeRipple, TexSwirlModeBarrel} {
		t.Run("strength_zero_"+mode, func(t *testing.T) {
			opts := DefaultTexSwirlOptions()
			opts.Mode = mode
			opts.Strength = 0
			out, rep, err := ApplyTexSwirl(src, opts)
			if err != nil {
				t.Fatalf("%s strength=0: %v", mode, err)
			}
			if !bytes.Equal(src.Pix, out.Pix) {
				t.Fatalf("expected %s strength=0 to be bit-exact identical to input", mode)
			}
			if rep.MaxDisplacementPx != 0 || rep.MeanDelta != 0 {
				t.Fatalf("expected zero metrics, got %+v", rep)
			}
		})
	}

	t.Run("mix_zero", func(t *testing.T) {
		opts := DefaultTexSwirlOptions()
		opts.Mode = TexSwirlModeSwirl
		opts.Angle = 360
		opts.Mix = 0
		out, rep, err := ApplyTexSwirl(src, opts)
		if err != nil {
			t.Fatalf("mix=0: %v", err)
		}
		if !bytes.Equal(src.Pix, out.Pix) {
			t.Fatal("expected mix=0 to be bit-exact identical to input")
		}
		if rep.MaxDisplacementPx != 0 || rep.MeanDelta != 0 {
			t.Fatalf("expected zero metrics, got %+v", rep)
		}
	})
}

func TestTexSwirlEdgeModes(t *testing.T) {
	src := tswrTestPatternImage(48, 48)

	run := func(edge string) *image.NRGBA {
		opts := DefaultTexSwirlOptions()
		opts.Mode = TexSwirlModeBarrel
		opts.Strength = 1.2
		opts.Edge = edge
		out, _, err := ApplyTexSwirl(src, opts)
		if err != nil {
			t.Fatalf("edge %q: %v", edge, err)
		}
		return out
	}

	outClamp := run(TexSwirlEdgeClamp)
	outWrap := run(TexSwirlEdgeWrap)
	outTrans := run(TexSwirlEdgeTransparent)

	// Corner (0,0) in positive barrel distortion samples well outside [0, w-1] x [0, h-1].
	if outTrans.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("expected transparent edge corner alpha=0, got %d", outTrans.NRGBAAt(0, 0).A)
	}
	if outClamp.NRGBAAt(0, 0).A != 255 {
		t.Fatalf("expected clamp edge corner alpha=255, got %d", outClamp.NRGBAAt(0, 0).A)
	}
	if outWrap.NRGBAAt(0, 0).A != 255 {
		t.Fatalf("expected wrap edge corner alpha=255, got %d", outWrap.NRGBAAt(0, 0).A)
	}
	if bytes.Equal(outClamp.Pix, outWrap.Pix) {
		t.Fatal("expected clamp and wrap edge modes to produce distinct pixels")
	}
	if bytes.Equal(outClamp.Pix, outTrans.Pix) || bytes.Equal(outWrap.Pix, outTrans.Pix) {
		t.Fatal("expected transparent edge mode to differ from clamp and wrap")
	}
}

func TestTexSwirlRipplePeriodicPhase(t *testing.T) {
	src := tswrTestPatternImage(48, 48)

	opts0 := DefaultTexSwirlOptions()
	opts0.Mode = TexSwirlModeRipple
	opts0.Strength = 0.8
	opts0.Frequency = 4.0
	opts0.Phase = 0.0

	opts1 := opts0
	opts1.Phase = 1.0

	optsQuarter := opts0
	optsQuarter.Phase = 0.25

	out0, rep0, err := ApplyTexSwirl(src, opts0)
	if err != nil {
		t.Fatalf("phase 0: %v", err)
	}
	out1, rep1, err := ApplyTexSwirl(src, opts1)
	if err != nil {
		t.Fatalf("phase 1: %v", err)
	}
	outQ, _, err := ApplyTexSwirl(src, optsQuarter)
	if err != nil {
		t.Fatalf("phase 0.25: %v", err)
	}

	if !bytes.Equal(out0.Pix, out1.Pix) || rep0 != rep1 {
		t.Fatal("expected ripple phase 0 and phase 1 to produce bit-exact identical output")
	}
	if bytes.Equal(out0.Pix, outQ.Pix) {
		t.Fatal("expected ripple phase 0 and phase 0.25 to produce distinct output")
	}
}

func TestTexSwirlDeterminism(t *testing.T) {
	src := tswrTestPatternImage(40, 40)
	for _, mode := range []string{TexSwirlModeSwirl, TexSwirlModeBulge, TexSwirlModeRipple, TexSwirlModeBarrel} {
		opts := DefaultTexSwirlOptions()
		opts.Mode = mode
		opts.Angle = 150
		opts.Strength = 0.6
		opts.Edge = TexSwirlEdgeWrap

		outA, repA, err := ApplyTexSwirl(src, opts)
		if err != nil {
			t.Fatalf("mode %q run A: %v", mode, err)
		}
		outB, repB, err := ApplyTexSwirl(src, opts)
		if err != nil {
			t.Fatalf("mode %q run B: %v", mode, err)
		}
		if !bytes.Equal(outA.Pix, outB.Pix) || repA != repB {
			t.Fatalf("mode %q: non-deterministic output across identical runs", mode)
		}
	}
}

func TestTexSwirlZeroValueOptionsApplyDefaults(t *testing.T) {
	src := tswrTestPatternImage(32, 32)
	out, rep, err := ApplyTexSwirl(src, TexSwirlOptions{})
	if err != nil {
		t.Fatalf("zero-value options: %v", err)
	}
	if rep.Mode != TexSwirlModeSwirl || rep.Angle != tswrDefaultAngle || rep.Radius != tswrDefaultRadius {
		t.Fatalf("unexpected default report: %+v", rep)
	}
	if bytes.Equal(src.Pix, out.Pix) {
		t.Fatal("expected zero-value options to apply default swirl warp")
	}
}

func TestTexSwirlInvalidOptions(t *testing.T) {
	src := tswrTestPatternImage(16, 16)

	if _, _, err := ApplyTexSwirl(nil, DefaultTexSwirlOptions()); err == nil {
		t.Fatal("expected error for nil image")
	}
	if _, _, err := ApplyTexSwirl(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexSwirlOptions()); err == nil {
		t.Fatal("expected error for empty image")
	}

	bad := []func(*TexSwirlOptions){
		func(o *TexSwirlOptions) { o.Mode = "twirl" },
		func(o *TexSwirlOptions) { o.Angle = -1500 },
		func(o *TexSwirlOptions) { o.Angle = 1500 },
		func(o *TexSwirlOptions) { o.Angle = math.NaN() },
		func(o *TexSwirlOptions) { o.Strength = -2.5 },
		func(o *TexSwirlOptions) { o.Strength = 2.5 },
		func(o *TexSwirlOptions) { o.Strength = math.Inf(1) },
		func(o *TexSwirlOptions) { o.Radius = 0.01 },
		func(o *TexSwirlOptions) { o.Radius = 2.5 },
		func(o *TexSwirlOptions) { o.Frequency = 0.2 },
		func(o *TexSwirlOptions) { o.Frequency = 65.0 },
		func(o *TexSwirlOptions) { o.Phase = math.NaN() },
		func(o *TexSwirlOptions) { o.CenterX = math.Inf(-1) },
		func(o *TexSwirlOptions) { o.CenterY = math.NaN() },
		func(o *TexSwirlOptions) { o.Edge = "mirror" },
		func(o *TexSwirlOptions) { o.Mix = -0.1 },
		func(o *TexSwirlOptions) { o.Mix = 1.1 },
	}
	for i, mutate := range bad {
		opts := DefaultTexSwirlOptions()
		mutate(&opts)
		if _, _, err := ApplyTexSwirl(src, opts); err == nil {
			t.Fatalf("case %d: expected error for invalid options %+v", i, opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}
	if _, err := ApplyTexSwirlFile("", filepath.Join(dir, "out.png"), DefaultTexSwirlOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := ApplyTexSwirlFile(inPath, "", DefaultTexSwirlOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
	if _, err := ApplyTexSwirlFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexSwirlOptions()); err == nil {
		t.Fatal("expected error for non-png output extension")
	}
}

func TestTexSwirlFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "src.png")
	outPath := filepath.Join(dir, "nested", "swirl.png")
	src := tswrTestPatternImage(32, 32)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write src: %v", err)
	}

	opts := DefaultTexSwirlOptions()
	opts.Mode = TexSwirlModeBulge
	opts.Strength = 0.9
	rep, err := ApplyTexSwirlFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ApplyTexSwirlFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 32 || rep.Height != 32 || rep.Mode != TexSwirlModeBulge {
		t.Fatalf("unexpected report: %+v", rep)
	}
}
