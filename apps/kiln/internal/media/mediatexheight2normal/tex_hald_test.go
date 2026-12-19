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

func thldMakeTestImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8((x * 255) / max(w-1, 1))
			g := uint8((y * 255) / max(h-1, 1))
			b := uint8(((x*3 + y*5) * 255) / max((w-1)*3+(h-1)*5, 1))
			a := uint8(50 + ((x + y) % 206))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func TestTexHaldStripIdentityAndRoundTrip(t *testing.T) {
	opts := DefaultTexHaldOptions()
	opts.Layout = TexHaldLayoutStrip
	opts.Size = 16

	lut, idRep, err := TexHaldIdentity(opts)
	if err != nil {
		t.Fatalf("TexHaldIdentity strip: %v", err)
	}
	if lut.Bounds().Dx() != 256 || lut.Bounds().Dy() != 16 {
		t.Fatalf("strip size: got %dx%d, want 256x16", lut.Bounds().Dx(), lut.Bounds().Dy())
	}
	if idRep.Mode != TexHaldModeIdentity || idRep.Layout != TexHaldLayoutStrip ||
		idRep.CubeSize != 16 || idRep.Width != 256 || idRep.Height != 16 {
		t.Fatalf("unexpected identity report: %+v", idRep)
	}

	// Verify key corners of the 256x16 strip.
	if got := lut.NRGBAAt(0, 0); got != (color.NRGBA{0, 0, 0, 255}) {
		t.Fatalf("strip (0,0) = %+v, want black", got)
	}
	if got := lut.NRGBAAt(15, 0); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("strip (15,0) = %+v, want red", got)
	}
	if got := lut.NRGBAAt(0, 15); got != (color.NRGBA{0, 255, 0, 255}) {
		t.Fatalf("strip (0,15) = %+v, want green", got)
	}
	if got := lut.NRGBAAt(15*16, 0); got != (color.NRGBA{0, 0, 255, 255}) {
		t.Fatalf("strip (240,0) = %+v, want blue", got)
	}
	if got := lut.NRGBAAt(255, 15); got != (color.NRGBA{255, 255, 255, 255}) {
		t.Fatalf("strip (255,15) = %+v, want white", got)
	}

	src := thldMakeTestImage(37, 29)
	out, appRep, err := TexHaldApply(src, lut, DefaultTexHaldOptions())
	if err != nil {
		t.Fatalf("TexHaldApply strip identity: %v", err)
	}
	if appRep.Mode != TexHaldModeApply || appRep.Layout != TexHaldLayoutStrip || appRep.CubeSize != 16 {
		t.Fatalf("unexpected apply report: %+v", appRep)
	}
	if appRep.MeanDeltaRGB >= 0.01 {
		t.Fatalf("strip identity round-trip MeanDeltaRGB = %.6f, want < 0.01", appRep.MeanDeltaRGB)
	}
	if !bytes.Equal(out.Pix, src.Pix) {
		t.Fatalf("expected exact pixel preservation on N=16 identity strip")
	}
}

func TestTexHaldHaldIdentityAndRoundTrip(t *testing.T) {
	opts := DefaultTexHaldOptions()
	opts.Layout = TexHaldLayoutHald
	opts.Level = 4

	lut, idRep, err := TexHaldIdentity(opts)
	if err != nil {
		t.Fatalf("TexHaldIdentity hald: %v", err)
	}
	if lut.Bounds().Dx() != 64 || lut.Bounds().Dy() != 64 {
		t.Fatalf("hald level 4 size: got %dx%d, want 64x64", lut.Bounds().Dx(), lut.Bounds().Dy())
	}
	if idRep.Mode != TexHaldModeIdentity || idRep.Layout != TexHaldLayoutHald ||
		idRep.CubeSize != 16 || idRep.Width != 64 || idRep.Height != 64 {
		t.Fatalf("unexpected hald identity report: %+v", idRep)
	}

	src := thldMakeTestImage(33, 25)
	out, appRep, err := TexHaldApply(src, lut, DefaultTexHaldOptions())
	if err != nil {
		t.Fatalf("TexHaldApply hald identity: %v", err)
	}
	if appRep.Mode != TexHaldModeApply || appRep.Layout != TexHaldLayoutHald || appRep.CubeSize != 16 {
		t.Fatalf("unexpected hald apply report: %+v", appRep)
	}
	if appRep.MeanDeltaRGB >= 0.01 {
		t.Fatalf("hald identity round-trip MeanDeltaRGB = %.6f, want < 0.01", appRep.MeanDeltaRGB)
	}
	if !bytes.Equal(out.Pix, src.Pix) {
		t.Fatalf("expected exact pixel preservation on level=4 identity hald")
	}
}

func TestTexHaldInvertedAndTintedStrengthAndAlpha(t *testing.T) {
	// Build an inverted 256x16 strip LUT.
	lut, _, err := TexHaldIdentity(TexHaldOptions{Layout: TexHaldLayoutStrip, Size: 16})
	if err != nil {
		t.Fatalf("identity strip: %v", err)
	}
	invLUT := image.NewNRGBA(lut.Bounds())
	for i := 0; i < len(lut.Pix); i += 4 {
		invLUT.Pix[i+0] = 255 - lut.Pix[i+0]
		invLUT.Pix[i+1] = 255 - lut.Pix[i+1]
		invLUT.Pix[i+2] = 255 - lut.Pix[i+2]
		invLUT.Pix[i+3] = 255
	}

	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	pixels := []color.NRGBA{
		{R: 20, G: 100, B: 220, A: 42},
		{R: 200, G: 50, B: 10, A: 128},
		{R: 0, G: 255, B: 127, A: 255},
		{R: 64, G: 192, B: 32, A: 0},
	}
	for i, c := range pixels {
		src.SetNRGBA(i, 0, c)
		src.SetNRGBA(i, 1, c)
	}

	// Full strength inversion.
	outFull, repFull, err := TexHaldApply(src, invLUT, DefaultTexHaldOptions())
	if err != nil {
		t.Fatalf("apply full invert: %v", err)
	}
	if repFull.MeanDeltaRGB < 0.2 {
		t.Fatalf("expected significant MeanDeltaRGB on invert, got %.6f", repFull.MeanDeltaRGB)
	}
	for i, c := range pixels {
		got := outFull.NRGBAAt(i, 0)
		want := color.NRGBA{R: 255 - c.R, G: 255 - c.G, B: 255 - c.B, A: c.A}
		if got != want {
			t.Fatalf("full invert pixel %d: got %+v, want %+v", i, got, want)
		}
	}

	// Strength = 0.5 blends 50/50 with original RGB and preserves alpha.
	halfOpts := DefaultTexHaldOptions()
	halfOpts.Strength = 0.5
	outHalf, repHalf, err := TexHaldApply(src, invLUT, halfOpts)
	if err != nil {
		t.Fatalf("apply half invert: %v", err)
	}
	if math.Abs(repHalf.Strength-0.5) > 1e-9 {
		t.Fatalf("report strength = %v, want 0.5", repHalf.Strength)
	}
	for i, c := range pixels {
		got := outHalf.NRGBAAt(i, 0)
		if got.A != c.A {
			t.Fatalf("alpha not preserved at pixel %d: got %d, want %d", i, got.A, c.A)
		}
		// 50/50 blend between c and (255-c) is ~127.5 (127 or 128).
		for _, ch := range []uint8{got.R, got.G, got.B} {
			if ch < 127 || ch > 128 {
				t.Fatalf("half invert pixel %d expected ~128, got %+v", i, got)
			}
		}
	}

	// Strength = 0.0 leaves image unchanged.
	zeroOpts := DefaultTexHaldOptions()
	zeroOpts.Strength = 0
	outZero, repZero, err := TexHaldApply(src, invLUT, zeroOpts)
	if err != nil {
		t.Fatalf("apply zero strength: %v", err)
	}
	if repZero.MeanDeltaRGB != 0 {
		t.Fatalf("zero strength MeanDeltaRGB = %.6f, want 0", repZero.MeanDeltaRGB)
	}
	if !bytes.Equal(outZero.Pix, src.Pix) {
		t.Fatalf("zero strength modified pixels")
	}

	// Warm tint LUT: boost red, attenuate blue.
	tintLUT := image.NewNRGBA(lut.Bounds())
	for i := 0; i < len(lut.Pix); i += 4 {
		r := math.Min(1.0, float64(lut.Pix[i+0])/255.0*1.25)
		g := float64(lut.Pix[i+1]) / 255.0
		b := float64(lut.Pix[i+2]) / 255.0 * 0.5
		tintLUT.Pix[i+0] = uint8(math.Round(r * 255))
		tintLUT.Pix[i+1] = uint8(math.Round(g * 255))
		tintLUT.Pix[i+2] = uint8(math.Round(b * 255))
		tintLUT.Pix[i+3] = 255
	}
	mid := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			mid.SetNRGBA(x, y, color.NRGBA{R: 120, G: 120, B: 120, A: 200})
		}
	}
	tinted, _, err := TexHaldApply(mid, tintLUT, DefaultTexHaldOptions())
	if err != nil {
		t.Fatalf("apply tint: %v", err)
	}
	gotTint := tinted.NRGBAAt(0, 0)
	if gotTint.R < 148 || gotTint.R > 152 || gotTint.G < 119 || gotTint.G > 121 || gotTint.B < 58 || gotTint.B > 62 || gotTint.A != 200 {
		t.Fatalf("unexpected tinted pixel: got %+v, want ~(150,120,60,200)", gotTint)
	}
}

func TestTexHaldDeterminism(t *testing.T) {
	lutA, _, err := TexHaldIdentity(TexHaldOptions{Layout: TexHaldLayoutHald, Level: 4})
	if err != nil {
		t.Fatalf("identity A: %v", err)
	}
	lutB, _, err := TexHaldIdentity(TexHaldOptions{Layout: TexHaldLayoutHald, Level: 4})
	if err != nil {
		t.Fatalf("identity B: %v", err)
	}
	if !bytes.Equal(lutA.Pix, lutB.Pix) {
		t.Fatalf("TexHaldIdentity is non-deterministic")
	}

	src := thldMakeTestImage(24, 24)
	opts := TexHaldOptions{Strength: 0.75, StrengthSet: true}
	outA, repA, err := TexHaldApply(src, lutA, opts)
	if err != nil {
		t.Fatalf("apply A: %v", err)
	}
	outB, repB, err := TexHaldApply(src, lutB, opts)
	if err != nil {
		t.Fatalf("apply B: %v", err)
	}
	if !bytes.Equal(outA.Pix, outB.Pix) || repA != repB {
		t.Fatalf("TexHaldApply is non-deterministic")
	}
}

func TestTexHaldFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	lutPath := filepath.Join(dir, "lut.png")
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	idRep, err := TexHaldFile("", "", lutPath, TexHaldOptions{Layout: TexHaldLayoutStrip, Size: 16})
	if err != nil {
		t.Fatalf("TexHaldFile identity: %v", err)
	}
	if idRep.Mode != TexHaldModeIdentity || idRep.Width != 256 || idRep.Height != 16 || idRep.Output != lutPath {
		t.Fatalf("unexpected file identity report: %+v", idRep)
	}

	src := thldMakeTestImage(16, 12)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}

	appRep, err := TexHaldFile(inPath, lutPath, outPath, DefaultTexHaldOptions())
	if err != nil {
		t.Fatalf("TexHaldFile apply: %v", err)
	}
	if appRep.Mode != TexHaldModeApply || appRep.Layout != TexHaldLayoutStrip ||
		appRep.Input != inPath || appRep.LUT != lutPath || appRep.Output != outPath ||
		appRep.MeanDeltaRGB >= 0.01 {
		t.Fatalf("unexpected file apply report: %+v", appRep)
	}
}

func TestTexHaldValidationErrors(t *testing.T) {
	validSrc := thldMakeTestImage(8, 8)
	validLUT, _, err := TexHaldIdentity(TexHaldOptions{Layout: TexHaldLayoutStrip, Size: 8})
	if err != nil {
		t.Fatalf("setup LUT: %v", err)
	}

	// Identity errors.
	badIdentity := []TexHaldOptions{
		{Layout: "cube"},
		{Layout: TexHaldLayoutStrip, Size: 3, SizeSet: true},
		{Layout: TexHaldLayoutStrip, Size: 65, SizeSet: true},
		{Layout: TexHaldLayoutStrip, Size: 0, SizeSet: true},
		{Layout: TexHaldLayoutHald, Level: 1, LevelSet: true},
		{Layout: TexHaldLayoutHald, Level: 17, LevelSet: true},
		{Layout: TexHaldLayoutHald, Level: 0, LevelSet: true},
	}
	for _, opts := range badIdentity {
		if _, _, err := TexHaldIdentity(opts); err == nil {
			t.Fatalf("expected error for identity opts %+v", opts)
		}
	}

	// Apply errors.
	if _, _, err := TexHaldApply(nil, validLUT, DefaultTexHaldOptions()); err == nil {
		t.Fatalf("expected error for nil input image")
	}
	if _, _, err := TexHaldApply(validSrc, nil, DefaultTexHaldOptions()); err == nil {
		t.Fatalf("expected error for nil LUT image")
	}
	badLUT := image.NewNRGBA(image.Rect(0, 0, 100, 50))
	if _, _, err := TexHaldApply(validSrc, badLUT, DefaultTexHaldOptions()); err == nil {
		t.Fatalf("expected error for invalid LUT dimensions 100x50")
	}
	badSquareLUT := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	if _, _, err := TexHaldApply(validSrc, badSquareLUT, DefaultTexHaldOptions()); err == nil {
		t.Fatalf("expected error for non-cube square LUT 32x32")
	}
	for _, s := range []float64{-0.1, 1.1, math.NaN(), math.Inf(1)} {
		opts := DefaultTexHaldOptions()
		opts.Strength = s
		if _, _, err := TexHaldApply(validSrc, validLUT, opts); err == nil {
			t.Fatalf("expected error for invalid strength %v", s)
		}
	}

	// File errors.
	dir := t.TempDir()
	if _, err := TexHaldFile("", "", "", DefaultTexHaldOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexHaldFile("only-in.png", "", filepath.Join(dir, "out.png"), DefaultTexHaldOptions()); err == nil {
		t.Fatalf("expected error when only inPath is provided")
	}
	if _, err := TexHaldFile("", "only-lut.png", filepath.Join(dir, "out.png"), DefaultTexHaldOptions()); err == nil {
		t.Fatalf("expected error when only lutPath is provided")
	}
	if _, err := TexHaldFile("", "", filepath.Join(dir, "out.png"), TexHaldOptions{Mode: "bogus"}); err == nil {
		t.Fatalf("expected error for invalid mode")
	}
}
