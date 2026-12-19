package mediatexwear

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestTexWearStandaloneStylesAndMonotonicAmount(t *testing.T) {
	styles := []string{
		TexWearStyleChips,
		TexWearStyleScuffs,
		TexWearStyleScratches,
		TexWearStyleRustEdge,
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			low := DefaultTexWearOptions()
			low.Width = 64
			low.Height = 64
			low.Style = style
			low.Amount = 0.2
			low.Seed = 7

			mid := low
			mid.Amount = 0.5

			high := low
			high.Amount = 0.8

			imgLow, repLow, err := TexWear(nil, low)
			if err != nil {
				t.Fatalf("TexWear low failed: %v", err)
			}
			imgMid, repMid, err := TexWear(nil, mid)
			if err != nil {
				t.Fatalf("TexWear mid failed: %v", err)
			}
			imgHigh, repHigh, err := TexWear(nil, high)
			if err != nil {
				t.Fatalf("TexWear high failed: %v", err)
			}

			if repMid.Width != 64 || repMid.Height != 64 || repMid.Style != style || repMid.UsedInputMask {
				t.Fatalf("unexpected report metadata: %+v", repMid)
			}

			// Verify opaque grayscale output and non-trivial contrast.
			minU8, maxU8 := uint8(255), uint8(0)
			for y := range 64 {
				for x := range 64 {
					c := imgMid.NRGBAAt(x, y)
					if c.R != c.G || c.G != c.B || c.A != 255 {
						t.Fatalf("pixel (%d,%d) not opaque grayscale: %+v", x, y, c)
					}
					if c.R < minU8 {
						minU8 = c.R
					}
					if c.R > maxU8 {
						maxU8 = c.R
					}
				}
			}
			if maxU8-minU8 < 40 {
				t.Fatalf("style %s produced near-flat mask: min=%d max=%d", style, minU8, maxU8)
			}

			// Higher Amount must strictly increase MeanValue.
			if !(repLow.MeanValue < repMid.MeanValue && repMid.MeanValue < repHigh.MeanValue) {
				t.Fatalf("style %s meanValue not strictly increasing with amount: low=%.6f mid=%.6f high=%.6f",
					style, repLow.MeanValue, repMid.MeanValue, repHigh.MeanValue)
			}

			// Verify seamlessness by checking opposite-edge MAE is reasonable (not a hard seam).
			_ = imgLow
			_ = imgHigh
			hDiff, vDiff := twrTestEdgeDiff(imgMid)
			if hDiff > 0.35 || vDiff > 0.35 {
				t.Fatalf("style %s edge discontinuity too large: horiz=%.4f vert=%.4f", style, hDiff, vDiff)
			}
		})
	}
}

func TestTexWearMaskDrivenConcentratesOnBrightRegions(t *testing.T) {
	// Left half bright (curvature = 1.0), right half dark (curvature = 0.0).
	w, h := 64, 64
	mask := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(0)
			if x < w/2 {
				v = 255
			}
			mask.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	opts := DefaultTexWearOptions()
	opts.Style = TexWearStyleChips
	opts.Amount = 0.55
	opts.Contrast = 0.75
	opts.ScratchAmount = 0.15
	opts.Seed = 42

	out, rep, err := TexWear(mask, opts)
	if err != nil {
		t.Fatalf("TexWear mask-driven failed: %v", err)
	}
	if !rep.UsedInputMask {
		t.Fatalf("expected UsedInputMask=true")
	}
	if rep.Width != w || rep.Height != h {
		t.Fatalf("expected dimensions %dx%d, got %dx%d", w, h, rep.Width, rep.Height)
	}

	var brightSum, darkSum float64
	halfPixels := float64((w / 2) * h)
	for y := range h {
		for x := range w {
			v := float64(out.NRGBAAt(x, y).R) / 255.0
			if x < w/2 {
				brightSum += v
			} else {
				darkSum += v
			}
		}
	}
	brightMean := brightSum / halfPixels
	darkMean := darkSum / halfPixels

	if brightMean <= darkMean*3.0 || brightMean < 0.25 {
		t.Fatalf("expected wear concentrated on bright curvature region: brightMean=%.4f darkMean=%.4f", brightMean, darkMean)
	}
}

func TestTexWearInvertAndDeterminism(t *testing.T) {
	opts := DefaultTexWearOptions()
	opts.Width = 48
	opts.Height = 48
	opts.Style = TexWearStyleRustEdge
	opts.Seed = 99

	imgA, repA, err := TexWear(nil, opts)
	if err != nil {
		t.Fatalf("first TexWear failed: %v", err)
	}
	imgB, repB, err := TexWear(nil, opts)
	if err != nil {
		t.Fatalf("second TexWear failed: %v", err)
	}
	if repA != repB {
		t.Fatalf("reports not deterministic: %+v vs %+v", repA, repB)
	}
	for i := range imgA.Pix {
		if imgA.Pix[i] != imgB.Pix[i] {
			t.Fatalf("pixel byte %d differs across deterministic runs", i)
		}
	}

	invOpts := opts
	invOpts.Invert = true
	imgInv, repInv, err := TexWear(nil, invOpts)
	if err != nil {
		t.Fatalf("inverted TexWear failed: %v", err)
	}
	for y := range 48 {
		for x := range 48 {
			a := imgA.NRGBAAt(x, y)
			b := imgInv.NRGBAAt(x, y)
			if b.R != 255-a.R || b.G != 255-a.G || b.B != 255-a.B || b.A != 255 {
				t.Fatalf("pixel (%d,%d) not inverted: orig=%+v inv=%+v", x, y, a, b)
			}
		}
	}
	if math.Abs((repA.MeanValue+repInv.MeanValue)-1.0) > 1e-4 {
		t.Fatalf("expected inverted meanValue sum ~1.0, got %.6f + %.6f", repA.MeanValue, repInv.MeanValue)
	}
}

func TestTexWearFileIO(t *testing.T) {
	dir := t.TempDir()

	// Standalone file generation.
	standaloneOut := filepath.Join(dir, "sub", "wear.png")
	opts := DefaultTexWearOptions()
	opts.Width = 32
	opts.Height = 32
	opts.Style = TexWearStyleScuffs
	rep, err := TexWearFile("", standaloneOut, opts)
	if err != nil {
		t.Fatalf("TexWearFile standalone failed: %v", err)
	}
	if rep.UsedInputMask || rep.Output != standaloneOut || rep.Width != 32 || rep.Height != 32 {
		t.Fatalf("unexpected standalone report: %+v", rep)
	}
	if _, err := os.Stat(standaloneOut); err != nil {
		t.Fatalf("output file missing: %v", err)
	}

	// Mask-driven file generation.
	inMaskPath := filepath.Join(dir, "curv.png")
	mask := image.NewNRGBA(image.Rect(0, 0, 40, 24))
	for y := range 24 {
		for x := range 40 {
			v := uint8(x * 6)
			mask.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inMaskPath, mask); err != nil {
		t.Fatalf("WritePNG mask failed: %v", err)
	}

	maskedOut := filepath.Join(dir, "wear_masked.png")
	repMask, err := TexWearFile(inMaskPath, maskedOut, opts)
	if err != nil {
		t.Fatalf("TexWearFile mask-driven failed: %v", err)
	}
	if !repMask.UsedInputMask || repMask.Width != 40 || repMask.Height != 24 || repMask.Input != inMaskPath {
		t.Fatalf("unexpected mask-driven report: %+v", repMask)
	}
}

func TestTexWearInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexWearOptions)
	}{
		{"invalid_style", func(o *TexWearOptions) { o.Style = "plasma" }},
		{"zero_width", func(o *TexWearOptions) { o.Width = 0 }},
		{"neg_height", func(o *TexWearOptions) { o.Height = -4 }},
		{"amount_neg", func(o *TexWearOptions) { o.Amount = -0.1 }},
		{"amount_gt1", func(o *TexWearOptions) { o.Amount = 1.1 }},
		{"contrast_neg", func(o *TexWearOptions) { o.Contrast = -0.2 }},
		{"contrast_gt1", func(o *TexWearOptions) { o.Contrast = 1.5 }},
		{"scale_zero", func(o *TexWearOptions) { o.Scale = 0 }},
		{"scale_neg", func(o *TexWearOptions) { o.Scale = -2 }},
		{"scratches_neg", func(o *TexWearOptions) { o.ScratchAmount = -0.05 }},
		{"scratches_gt1", func(o *TexWearOptions) { o.ScratchAmount = 1.2 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexWearOptions()
			tc.mutate(&opts)
			if _, _, err := TexWear(nil, opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := TexWearFile("", "", DefaultTexWearOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := TexWearFile(filepath.Join(t.TempDir(), "missing.png"), filepath.Join(t.TempDir(), "out.png"), DefaultTexWearOptions()); err == nil {
		t.Fatalf("expected error for missing input mask file")
	}
}

func twrTestEdgeDiff(img *image.NRGBA) (horizMAE, vertMAE float64) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var hSum float64
	for y := range h {
		l := float64(img.NRGBAAt(0, y).R)
		r := float64(img.NRGBAAt(w-1, y).R)
		hSum += math.Abs(l - r)
	}
	horizMAE = hSum / (255.0 * float64(h))

	var vSum float64
	for x := range w {
		top := float64(img.NRGBAAt(x, 0).R)
		bot := float64(img.NRGBAAt(x, h-1).R)
		vSum += math.Abs(top - bot)
	}
	vertMAE = vSum / (255.0 * float64(w))
	return horizMAE, vertMAE
}
