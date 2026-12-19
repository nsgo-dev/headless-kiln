package mediatexpack

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tblmMakeDotImage(w, h, cx, cy, spotRad int, bg, fg color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dx := x - cx
			dy := y - cy
			if dx*dx+dy*dy <= spotRad*spotRad {
				img.SetNRGBA(x, y, fg)
			} else {
				img.SetNRGBA(x, y, bg)
			}
		}
	}
	return img
}

func TestTexBloomFogGlowIsotropic(t *testing.T) {
	src := tblmMakeDotImage(49, 49, 24, 24, 2,
		color.NRGBA{R: 10, G: 10, B: 10, A: 255},
		color.NRGBA{R: 255, G: 255, B: 255, A: 255},
	)
	opts := DefaultTexBloomOptions()
	opts.Mode = TexBloomModeFogGlow
	opts.Threshold = 0.5
	opts.SoftKnee = 0.25
	opts.Radius = 8.0
	opts.Intensity = 1.5
	opts.BloomOnly = true

	out, rep, err := ApplyTexBloom(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexBloom fog-glow: %v", err)
	}
	if rep.Mode != TexBloomModeFogGlow || rep.Width != 49 || rep.Height != 49 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.BrightPixelFraction <= 0 || rep.PeakBloom <= 0 {
		t.Fatalf("expected positive bright fraction and peak bloom, got %+v", rep)
	}

	right := out.NRGBAAt(29, 24).R
	left := out.NRGBAAt(19, 24).R
	down := out.NRGBAAt(24, 29).R
	up := out.NRGBAAt(24, 19).R
	if right == 0 {
		t.Fatalf("expected visible halo at offset +5")
	}
	if right != left || right != down || right != up {
		t.Fatalf("expected isotropic fog-glow halo, got R=%d L=%d D=%d U=%d", right, left, down, up)
	}
}

func TestTexBloomStreaksDirectional(t *testing.T) {
	src := tblmMakeDotImage(49, 49, 24, 24, 2,
		color.NRGBA{R: 0, G: 0, B: 0, A: 255},
		color.NRGBA{R: 255, G: 255, B: 255, A: 255},
	)

	// Horizontal streak (angle=0).
	opts := DefaultTexBloomOptions()
	opts.Mode = TexBloomModeStreaks
	opts.Threshold = 0.5
	opts.Radius = 12.0
	opts.Intensity = 2.0
	opts.Angle = 0.0
	opts.BloomOnly = true

	outH, _, err := ApplyTexBloom(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexBloom streaks 0deg: %v", err)
	}
	horiz := outH.NRGBAAt(32, 24).R
	vert := outH.NRGBAAt(24, 32).R
	if horiz == 0 || horiz <= vert {
		t.Fatalf("expected horizontal streak > vertical at angle=0, got horiz=%d vert=%d", horiz, vert)
	}

	// Vertical streak (angle=90).
	opts.Angle = 90.0
	outV, _, err := ApplyTexBloom(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexBloom streaks 90deg: %v", err)
	}
	horiz90 := outV.NRGBAAt(32, 24).R
	vert90 := outV.NRGBAAt(24, 32).R
	if vert90 == 0 || vert90 <= horiz90 {
		t.Fatalf("expected vertical streak > horizontal at angle=90, got vert=%d horiz=%d", vert90, horiz90)
	}
}

func TestTexBloomStarburst(t *testing.T) {
	src := tblmMakeDotImage(49, 49, 24, 24, 2,
		color.NRGBA{R: 0, G: 0, B: 0, A: 255},
		color.NRGBA{R: 255, G: 255, B: 255, A: 255},
	)
	opts := DefaultTexBloomOptions()
	opts.Mode = TexBloomModeStar
	opts.Threshold = 0.5
	opts.Radius = 12.0
	opts.Intensity = 2.5
	opts.Angle = 0.0
	opts.Streaks = 4
	opts.BloomOnly = true

	out, rep, err := ApplyTexBloom(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexBloom star: %v", err)
	}
	if rep.Mode != TexBloomModeStar || rep.Streaks != 4 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	onAxisX := out.NRGBAAt(31, 24).R
	onAxisY := out.NRGBAAt(24, 31).R
	offAxisDiag := out.NRGBAAt(29, 29).R
	if onAxisX == 0 || onAxisY == 0 {
		t.Fatalf("expected visible star rays along axes, got x=%d y=%d", onAxisX, onAxisY)
	}
	if onAxisX != onAxisY {
		t.Fatalf("expected symmetric 4-point star rays, got x=%d y=%d", onAxisX, onAxisY)
	}
	if onAxisX <= offAxisDiag {
		t.Fatalf("expected star rays brighter on axes than diagonal, got axis=%d diag=%d", onAxisX, offAxisDiag)
	}
}

func TestTexBloomThresholdAndSoftKnee(t *testing.T) {
	// Uniform mid-gray image (luma ~ 0.6).
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: 153, G: 153, B: 153, A: 255})
		}
	}

	// Hard threshold above 0.6 with soft-knee=0 => zero bloom.
	opts := DefaultTexBloomOptions()
	opts.Threshold = 0.75
	opts.SoftKnee = 0.0
	opts.Radius = 4.0
	opts.Intensity = 1.0

	out, rep, err := ApplyTexBloom(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexBloom hard threshold: %v", err)
	}
	if rep.BrightPixelFraction != 0 || rep.PeakBloom != 0 {
		t.Fatalf("expected zero bloom below hard threshold, got %+v", rep)
	}
	if !bytes.Equal(out.Pix, src.Pix) {
		t.Fatalf("expected output identical to input when no pixels exceed threshold")
	}

	// With soft-knee=0.5, knee = 0.375, so luma 0.6 > 0.75-0.375 triggers smooth bloom.
	opts.SoftKnee = 0.5
	_, repKnee, err := ApplyTexBloom(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexBloom soft knee: %v", err)
	}
	if repKnee.BrightPixelFraction != 1.0 || repKnee.PeakBloom <= 0 {
		t.Fatalf("expected soft-knee bloom to activate, got %+v", repKnee)
	}
}

func TestTexBloomTintAndBloomOnly(t *testing.T) {
	src := tblmMakeDotImage(33, 33, 16, 16, 2,
		color.NRGBA{R: 40, G: 40, B: 40, A: 255},
		color.NRGBA{R: 255, G: 255, B: 255, A: 255},
	)
	opts := DefaultTexBloomOptions()
	opts.Threshold = 0.5
	opts.Radius = 6.0
	opts.Intensity = 1.5
	opts.Tint = "#FF0040"
	opts.BloomOnly = true

	out, rep, err := ApplyTexBloom(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexBloom tint: %v", err)
	}
	if rep.Tint != "#FF0040" {
		t.Fatalf("expected normalized tint #FF0040, got %q", rep.Tint)
	}
	// Far corner should be black in BloomOnly mode (original R=40 not added).
	corner := out.NRGBAAt(0, 0)
	if corner.R != 0 || corner.G != 0 || corner.B != 0 || corner.A != 255 {
		t.Fatalf("expected black opaque corner in BloomOnly mode, got %+v", corner)
	}
	// Center should be tinted red-magenta (G == 0, R > B > 0).
	center := out.NRGBAAt(16, 16)
	if center.G != 0 || center.R == 0 || center.B == 0 || center.R <= center.B {
		t.Fatalf("expected #FF0040 tinted bloom at center, got %+v", center)
	}
}

func TestTexBloomWrapBorders(t *testing.T) {
	// Bright pixels on left border x=0..1.
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			v := uint8(0)
			if x < 2 {
				v = 255
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	opts := DefaultTexBloomOptions()
	opts.Threshold = 0.5
	opts.Radius = 6.0
	opts.Intensity = 2.0
	opts.BloomOnly = true

	opts.Wrap = false
	outNoWrap, _, err := ApplyTexBloom(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexBloom no wrap: %v", err)
	}
	if outNoWrap.NRGBAAt(31, 16).R != 0 {
		t.Fatalf("expected no bloom on far right edge without wrap, got %d", outNoWrap.NRGBAAt(31, 16).R)
	}

	opts.Wrap = true
	outWrap, _, err := ApplyTexBloom(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexBloom wrap: %v", err)
	}
	if outWrap.NRGBAAt(31, 16).R == 0 {
		t.Fatalf("expected wrapped bloom on right edge x=31 when Wrap=true")
	}
}

func TestTexBloomTransparentSpriteAlpha(t *testing.T) {
	// Transparent background with hidden white RGB (A=0) must NOT emit bloom,
	// while opaque white core emits visible halo into transparent neighbors.
	src := tblmMakeDotImage(33, 33, 16, 16, 2,
		color.NRGBA{R: 255, G: 255, B: 255, A: 0},
		color.NRGBA{R: 255, G: 180, B: 60, A: 255},
	)
	opts := DefaultTexBloomOptions()
	opts.Threshold = 0.5
	opts.Radius = 6.0
	opts.Intensity = 1.5

	out, rep, err := ApplyTexBloom(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexBloom transparent sprite: %v", err)
	}
	// Only the opaque core pixels should count as bright (not the A=0 background).
	if rep.BrightPixelFraction > 0.05 {
		t.Fatalf("expected only opaque core to emit bloom, got brightFraction=%v", rep.BrightPixelFraction)
	}
	// Far corner stays fully transparent.
	if out.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("expected far corner to stay transparent, got %+v", out.NRGBAAt(0, 0))
	}
	// Neighbor just outside core should have non-zero alpha and warm glow.
	halo := out.NRGBAAt(20, 16)
	if halo.A == 0 || halo.R == 0 {
		t.Fatalf("expected visible halo in transparent region around sprite, got %+v", halo)
	}
}

func TestTexBloomZeroIntensityAndDeterminism(t *testing.T) {
	src := tblmMakeDotImage(24, 24, 12, 12, 3,
		color.NRGBA{R: 30, G: 60, B: 90, A: 255},
		color.NRGBA{R: 255, G: 240, B: 200, A: 255},
	)
	opts := DefaultTexBloomOptions()
	opts.Intensity = 0.0
	outZero, repZero, err := ApplyTexBloom(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexBloom intensity=0: %v", err)
	}
	if repZero.PeakBloom != 0 || !bytes.Equal(outZero.Pix, src.Pix) {
		t.Fatalf("expected intensity=0 to leave opaque image unchanged, peak=%v", repZero.PeakBloom)
	}

	opts.Intensity = 1.2
	opts.Mode = TexBloomModeStar
	a, ra, err := ApplyTexBloom(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexBloom run 1: %v", err)
	}
	b, rb, err := ApplyTexBloom(src, opts)
	if err != nil {
		t.Fatalf("ApplyTexBloom run 2: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) || ra != rb {
		t.Fatalf("expected bit-exact determinism")
	}
}

func TestTexBloomValidationErrors(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	if _, _, err := ApplyTexBloom(nil, DefaultTexBloomOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := ApplyTexBloom(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexBloomOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	bad := []TexBloomOptions{
		func() TexBloomOptions { o := DefaultTexBloomOptions(); o.Mode = "bogus"; return o }(),
		func() TexBloomOptions { o := DefaultTexBloomOptions(); o.Threshold = -0.1; return o }(),
		func() TexBloomOptions { o := DefaultTexBloomOptions(); o.Threshold = 1.1; return o }(),
		func() TexBloomOptions { o := DefaultTexBloomOptions(); o.SoftKnee = -0.1; return o }(),
		func() TexBloomOptions { o := DefaultTexBloomOptions(); o.SoftKnee = 1.5; return o }(),
		func() TexBloomOptions { o := DefaultTexBloomOptions(); o.Radius = 0.5; return o }(),
		func() TexBloomOptions { o := DefaultTexBloomOptions(); o.Radius = 200; return o }(),
		func() TexBloomOptions { o := DefaultTexBloomOptions(); o.Intensity = -0.1; return o }(),
		func() TexBloomOptions { o := DefaultTexBloomOptions(); o.Intensity = 6.0; return o }(),
		func() TexBloomOptions { o := DefaultTexBloomOptions(); o.Angle = math.NaN(); return o }(),
		func() TexBloomOptions { o := DefaultTexBloomOptions(); o.Streaks = 0; return o }(),
		func() TexBloomOptions { o := DefaultTexBloomOptions(); o.Streaks = 9; return o }(),
		func() TexBloomOptions { o := DefaultTexBloomOptions(); o.Tint = "not-a-hex"; return o }(),
	}
	for i, opts := range bad {
		if _, _, err := ApplyTexBloom(src, opts); err == nil {
			t.Fatalf("case %d: expected error for invalid options %+v", i, opts)
		}
	}
}

func TestTexBloomFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	src := tblmMakeDotImage(32, 32, 16, 16, 3,
		color.NRGBA{R: 15, G: 15, B: 20, A: 255},
		color.NRGBA{R: 255, G: 255, B: 255, A: 255},
	)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	rep, err := ApplyTexBloomFile(inPath, outPath, TexBloomOptions{})
	if err != nil {
		t.Fatalf("ApplyTexBloomFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 32 || rep.Height != 32 || rep.Mode != TexBloomModeFogGlow {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	if _, err := ApplyTexBloomFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexBloomOptions()); err == nil {
		t.Fatalf("expected error for non-.png output extension")
	}
}
