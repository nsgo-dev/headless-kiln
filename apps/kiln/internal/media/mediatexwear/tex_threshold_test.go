package mediatexwear

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func TestTexThresholdFixedAndSoftness(t *testing.T) {
	const w, h = 16, 4
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(math.Round(float64(x) / float64(w-1) * 255.0))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	// Hard binary cutoff (softness=0) must only emit 0 or 255.
	opts := DefaultTexThresholdOptions()
	opts.Method = TexThresholdMethodFixed
	opts.Cutoff = 0.5
	opts.Softness = 0.0

	out, rep, err := ApplyTexThreshold(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexThreshold fixed: %v", err)
	}
	if rep.Width != w || rep.Height != h || rep.Method != "fixed" || rep.Channel != "luma" || rep.Output != "mask" {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.ResolvedCutoff != 0.5 {
		t.Fatalf("ResolvedCutoff = %v, want 0.5", rep.ResolvedCutoff)
	}
	for y := range h {
		for x := range w {
			c := out.NRGBAAt(x, y)
			if c.R != c.G || c.G != c.B || c.A != 255 {
				t.Fatalf("pixel (%d,%d) not opaque grayscale: %+v", x, y, c)
			}
			if c.R != 0 && c.R != 255 {
				t.Fatalf("hard binary invariant violated at (%d,%d): got %d", x, y, c.R)
			}
		}
	}
	if out.NRGBAAt(0, 0).R != 0 || out.NRGBAAt(w-1, 0).R != 255 {
		t.Fatalf("expected left=0, right=255; got left=%d right=%d", out.NRGBAAt(0, 0).R, out.NRGBAAt(w-1, 0).R)
	}
	if rep.PassFraction != 0.5 || rep.MeanMask != 0.5 {
		t.Fatalf("expected PassFraction=0.5 MeanMask=0.5 on symmetric ramp, got pass=%v mean=%v", rep.PassFraction, rep.MeanMask)
	}

	// Soft feathering produces intermediate grayscale values near cutoff.
	opts.Softness = 0.3
	softOut, _, err := ApplyTexThreshold(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexThreshold soft: %v", err)
	}
	midVal := softOut.NRGBAAt(w/2, 0).R
	if midVal == 0 || midVal == 255 {
		t.Fatalf("expected intermediate feathered value near cutoff, got %d", midVal)
	}
}

func TestTexThresholdOtsuBimodal(t *testing.T) {
	const w, h = 40, 20
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Bimodal image: dark background ~40 (0.157) with slight noise, bright foreground ~210 (0.824).
	for y := range h {
		for x := range w {
			noise := (x*3+y*5)%7 - 3
			var base int
			if x < w/2 {
				base = 40 + noise
			} else {
				base = 210 + noise
			}
			v := uint8(base)
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	opts := DefaultTexThresholdOptions()
	opts.Method = TexThresholdMethodOtsu
	opts.Softness = 0.0

	out, rep, err := ApplyTexThreshold(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexThreshold otsu: %v", err)
	}
	lowPeak := 45.0 / 255.0
	highPeak := 205.0 / 255.0
	if rep.ResolvedCutoff <= lowPeak || rep.ResolvedCutoff >= highPeak {
		t.Fatalf("Otsu cutoff %.4f not strictly between bimodal peaks (%.4f, %.4f)", rep.ResolvedCutoff, lowPeak, highPeak)
	}
	if rep.PassFraction != 0.5 {
		t.Fatalf("Otsu PassFraction = %v, want 0.5", rep.PassFraction)
	}
	for y := range h {
		for x := range w {
			want := uint8(0)
			if x >= w/2 {
				want = 255
			}
			if got := out.NRGBAAt(x, y).R; got != want {
				t.Fatalf("pixel (%d,%d) = %d, want %d", x, y, got, want)
			}
		}
	}
}

func TestTexThresholdRange(t *testing.T) {
	const w, h = 10, 4
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Values: 0.05, 0.15, 0.25, 0.35, 0.45, 0.55, 0.65, 0.75, 0.85, 0.95
			v := uint8(math.Round((float64(x) + 0.5) / float64(w) * 255.0))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	opts := DefaultTexThresholdOptions()
	opts.Method = TexThresholdMethodRange
	opts.Low = 0.30
	opts.High = 0.70
	opts.Softness = 0.0

	out, rep, err := ApplyTexThreshold(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexThreshold range: %v", err)
	}
	if rep.ResolvedCutoff != 0.5 {
		t.Fatalf("range ResolvedCutoff = %v, want 0.5", rep.ResolvedCutoff)
	}
	// Columns 3,4,5,6 (0.35, 0.45, 0.55, 0.65) should pass; others reject.
	for x := range w {
		want := uint8(0)
		if x >= 3 && x <= 6 {
			want = 255
		}
		if got := out.NRGBAAt(x, 0).R; got != want {
			t.Fatalf("col %d: got %d, want %d", x, got, want)
		}
	}
	if rep.PassFraction != 0.4 {
		t.Fatalf("range PassFraction = %v, want 0.4", rep.PassFraction)
	}
}

func TestTexThresholdAdaptiveUnevenLighting(t *testing.T) {
	const w, h = 64, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Strong horizontal lighting ramp from 0.15 (left) to 0.75 (right),
	// with two bright vertical stripes (+0.20) at x=12..14 and x=50..52.
	for y := range h {
		for x := range w {
			bg := 0.15 + 0.60*float64(x)/float64(w-1)
			v := bg
			if (x >= 12 && x <= 14) || (x >= 50 && x <= 52) {
				v += 0.20
			}
			u := mediatexpack.QuantizeU8(mediatexpack.Clamp01(v))
			src.SetNRGBA(x, y, color.NRGBA{R: u, G: u, B: u, A: 255})
		}
	}

	opts := DefaultTexThresholdOptions()
	opts.Method = TexThresholdMethodAdaptive
	opts.Window = 15
	opts.Bias = 0.05
	opts.Softness = 0.0

	out, rep, err := ApplyTexThreshold(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexThreshold adaptive: %v", err)
	}
	if rep.Method != "adaptive" {
		t.Fatalf("Method = %q, want adaptive", rep.Method)
	}
	// Both stripes must pass despite living on very different illumination levels.
	if out.NRGBAAt(13, 16).R != 255 {
		t.Fatalf("left bright stripe at (13,16) should pass adaptive threshold")
	}
	if out.NRGBAAt(51, 16).R != 255 {
		t.Fatalf("right bright stripe at (51,16) should pass adaptive threshold")
	}
	// Background away from stripes must be rejected on both dark and bright sides.
	if out.NRGBAAt(4, 16).R != 0 {
		t.Fatalf("dark background at (4,16) should be rejected")
	}
	if out.NRGBAAt(60, 16).R != 0 {
		t.Fatalf("bright background at (60,16) should be rejected")
	}
}

func TestTexThresholdAllChannels(t *testing.T) {
	// 6x1 image where each pixel triggers a distinct channel profile.
	src := image.NewNRGBA(image.Rect(0, 0, 6, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 20})     // high red, high sat, low alpha
	src.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 255, B: 0, A: 20})     // high green, high luma, high sat
	src.SetNRGBA(2, 0, color.NRGBA{R: 0, G: 0, B: 255, A: 20})     // high blue, low luma, high sat
	src.SetNRGBA(3, 0, color.NRGBA{R: 20, G: 20, B: 20, A: 255})   // high alpha, low rgb, low sat
	src.SetNRGBA(4, 0, color.NRGBA{R: 220, G: 220, B: 220, A: 20}) // high luma, high rgb, zero sat
	src.SetNRGBA(5, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 0})        // all zero

	cases := []struct {
		channel string
		want    [6]uint8
	}{
		{TexThresholdChannelLuma, [6]uint8{0, 255, 0, 0, 255, 0}},
		{TexThresholdChannelRed, [6]uint8{255, 0, 0, 0, 255, 0}},
		{TexThresholdChannelGreen, [6]uint8{0, 255, 0, 0, 255, 0}},
		{TexThresholdChannelBlue, [6]uint8{0, 0, 255, 0, 255, 0}},
		{TexThresholdChannelAlpha, [6]uint8{0, 0, 0, 255, 0, 0}},
		{TexThresholdChannelSaturation, [6]uint8{255, 255, 255, 0, 0, 0}},
	}

	for _, tc := range cases {
		opts := DefaultTexThresholdOptions()
		opts.Channel = tc.channel
		opts.Cutoff = 0.5
		opts.Softness = 0.0
		out, rep, err := ApplyTexThreshold(src, opts)
		if err != nil {
			t.Fatalf("channel %s: %v", tc.channel, err)
		}
		if rep.Channel != tc.channel {
			t.Fatalf("report channel = %q, want %q", rep.Channel, tc.channel)
		}
		for x := range 6 {
			if got := out.NRGBAAt(x, 0).R; got != tc.want[x] {
				t.Fatalf("channel %s x=%d: got %d, want %d", tc.channel, x, got, tc.want[x])
			}
		}
	}
}

func TestTexThresholdOutputsAndInvert(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 30, G: 40, B: 50, A: 255})    // dark
	src.SetNRGBA(1, 0, color.NRGBA{R: 210, G: 220, B: 230, A: 128}) // bright

	// Cutout mode preserves RGB and writes mask into alpha.
	opts := DefaultTexThresholdOptions()
	opts.Output = TexThresholdOutputCutout
	cut, _, err := ApplyTexThreshold(src, opts)
	if err != nil {
		t.Fatalf("cutout: %v", err)
	}
	if got := cut.NRGBAAt(0, 0); got != (color.NRGBA{R: 30, G: 40, B: 50, A: 0}) {
		t.Fatalf("cutout dark pixel = %+v, want {30 40 50 0}", got)
	}
	if got := cut.NRGBAAt(1, 0); got != (color.NRGBA{R: 210, G: 220, B: 230, A: 255}) {
		t.Fatalf("cutout bright pixel = %+v, want {210 220 230 255}", got)
	}

	// Duotone mode maps reject->bg, pass->fg.
	opts.Output = TexThresholdOutputDuotone
	opts.FgColor = "#102030"
	opts.BgColor = "#A0B0C0"
	duo, _, err := ApplyTexThreshold(src, opts)
	if err != nil {
		t.Fatalf("duotone: %v", err)
	}
	if got := duo.NRGBAAt(0, 0); got != (color.NRGBA{R: 0xA0, G: 0xB0, B: 0xC0, A: 255}) {
		t.Fatalf("duotone bg pixel = %+v", got)
	}
	if got := duo.NRGBAAt(1, 0); got != (color.NRGBA{R: 0x10, G: 0x20, B: 0x30, A: 255}) {
		t.Fatalf("duotone fg pixel = %+v", got)
	}

	// Invert swaps pass and reject.
	opts.Invert = true
	inv, _, err := ApplyTexThreshold(src, opts)
	if err != nil {
		t.Fatalf("duotone invert: %v", err)
	}
	if got := inv.NRGBAAt(0, 0); got != (color.NRGBA{R: 0x10, G: 0x20, B: 0x30, A: 255}) {
		t.Fatalf("inverted bg pixel = %+v", got)
	}
	if got := inv.NRGBAAt(1, 0); got != (color.NRGBA{R: 0xA0, G: 0xB0, B: 0xC0, A: 255}) {
		t.Fatalf("inverted fg pixel = %+v", got)
	}
}

func TestTexThresholdDeterminism(t *testing.T) {
	const w, h = 24, 24
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 11) % 256),
				G: uint8((y * 13) % 256),
				B: uint8(((x + y) * 7) % 256),
				A: 255,
			})
		}
	}

	for _, method := range []string{
		TexThresholdMethodFixed,
		TexThresholdMethodOtsu,
		TexThresholdMethodRange,
		TexThresholdMethodAdaptive,
	} {
		opts := DefaultTexThresholdOptions()
		opts.Method = method
		opts.Softness = 0.1
		a, repA, err := ApplyTexThreshold(src, opts)
		if err != nil {
			t.Fatalf("%s run 1: %v", method, err)
		}
		b, repB, err := ApplyTexThreshold(src, opts)
		if err != nil {
			t.Fatalf("%s run 2: %v", method, err)
		}
		if !bytes.Equal(a.Pix, b.Pix) || repA != repB {
			t.Fatalf("%s output not deterministic", method)
		}
	}
}

func TestTexThresholdInvalidOptions(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))

	if _, _, err := ApplyTexThreshold(nil, DefaultTexThresholdOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := ApplyTexThreshold(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexThresholdOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	cases := []struct {
		name string
		mut  func(*TexThresholdOptions)
	}{
		{"bad method", func(o *TexThresholdOptions) { o.Method = "bogus" }},
		{"bad channel", func(o *TexThresholdOptions) { o.Channel = "cyan" }},
		{"bad output", func(o *TexThresholdOptions) { o.Output = "rgba" }},
		{"cutoff < 0", func(o *TexThresholdOptions) { o.Cutoff = -0.1 }},
		{"cutoff > 1", func(o *TexThresholdOptions) { o.Cutoff = 1.1 }},
		{"low >= high", func(o *TexThresholdOptions) { o.Low = 0.6; o.High = 0.6 }},
		{"low < 0", func(o *TexThresholdOptions) { o.Low = -0.1; o.High = 0.5 }},
		{"high > 1", func(o *TexThresholdOptions) { o.Low = 0.2; o.High = 1.2 }},
		{"softness < 0", func(o *TexThresholdOptions) { o.Softness = -0.01 }},
		{"softness > 0.5", func(o *TexThresholdOptions) { o.Softness = 0.6 }},
		{"window even", func(o *TexThresholdOptions) { o.Window = 14 }},
		{"window too small", func(o *TexThresholdOptions) { o.Window = 1 }},
		{"window too large", func(o *TexThresholdOptions) { o.Window = 129 }},
		{"bias < -0.5", func(o *TexThresholdOptions) { o.Bias = -0.6 }},
		{"bias > 0.5", func(o *TexThresholdOptions) { o.Bias = 0.6 }},
		{"bad fg hex", func(o *TexThresholdOptions) { o.FgColor = "FFFFFF" }},
		{"bad bg hex", func(o *TexThresholdOptions) { o.BgColor = "#GGGGGG" }},
	}

	for _, tc := range cases {
		opts := DefaultTexThresholdOptions()
		tc.mut(&opts)
		if _, _, err := ApplyTexThreshold(img, opts); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}
}

func TestTexThresholdFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			v := uint8(30)
			if x >= 4 {
				v = 220
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexThresholdOptions()
	opts.Method = TexThresholdMethodOtsu
	rep, err := TexThresholdFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexThresholdFile: %v", err)
	}
	if rep.Input != inPath || rep.OutputPath != outPath || rep.PassFraction != 0.5 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}
