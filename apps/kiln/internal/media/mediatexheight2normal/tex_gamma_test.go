package mediatexheight2normal

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestTexGammaParseAndListOps(t *testing.T) {
	ops := ListTexGammaOps()
	if len(ops) < 5 {
		t.Fatalf("expected at least 5 ops, got %d", len(ops))
	}
	for _, op := range ops {
		parsed, err := ParseTexGammaOp(string(op))
		if err != nil {
			t.Fatalf("ParseTexGammaOp(%q): %v", op, err)
		}
		if parsed != op {
			t.Fatalf("ParseTexGammaOp(%q) = %q, want %q", op, parsed, op)
		}
	}
	for _, s := range []string{"bogus", "luma", "rgb-to-luma"} {
		if _, err := ParseTexGammaOp(s); err == nil {
			t.Fatalf("expected error for op %q", s)
		}
	}
}

func TestTexGammaMidGraySRGBAndLinear(t *testing.T) {
	// sRGB 187 (~0.733) -> linear ~0.5 (~128, exact IEC 61966-2-1 is 126.7 -> 127).
	srcSRGB := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			srcSRGB.SetNRGBA(x, y, color.NRGBA{R: 187, G: 187, B: 187, A: 200})
		}
	}
	linImg, rep, err := ConvertTextureGamma(srcSRGB, TexGammaOptions{Op: TexGammaSRGBToLinear})
	if err != nil {
		t.Fatalf("srgb-to-linear: %v", err)
	}
	gotLin := linImg.NRGBAAt(0, 0)
	if math.Abs(float64(gotLin.R)-128) > 1 {
		t.Fatalf("srgb-to-linear(187) = %d, want ~128 (±1)", gotLin.R)
	}
	if gotLin.A != 200 {
		t.Fatalf("expected alpha 200 preserved by default, got %d", gotLin.A)
	}
	if rep.MeanLumaAfter >= rep.MeanLumaBefore {
		t.Fatalf("expected srgb-to-linear to lower luma: before=%v after=%v", rep.MeanLumaBefore, rep.MeanLumaAfter)
	}

	// Linear 128 (~0.502) -> sRGB ~187 (exact IEC 61966-2-1 is 187.8 -> 188).
	srcLin := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			srcLin.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
		}
	}
	srgbImg, rep2, err := ConvertTextureGamma(srcLin, TexGammaOptions{Op: TexGammaLinearToSRGB})
	if err != nil {
		t.Fatalf("linear-to-srgb: %v", err)
	}
	gotSRGB := srgbImg.NRGBAAt(0, 0)
	if math.Abs(float64(gotSRGB.R)-187) > 1 {
		t.Fatalf("linear-to-srgb(128) = %d, want ~187 (±1)", gotSRGB.R)
	}
	if rep2.MeanLumaAfter <= rep2.MeanLumaBefore {
		t.Fatalf("expected linear-to-srgb to raise luma: before=%v after=%v", rep2.MeanLumaBefore, rep2.MeanLumaAfter)
	}
}

func TestTexGammaRoundTripAll256(t *testing.T) {
	// Build a 256x1 ramp covering every 8-bit code value 0..255.
	ramp := image.NewNRGBA(image.Rect(0, 0, 256, 1))
	for i := range 256 {
		ramp.SetNRGBA(i, 0, color.NRGBA{R: uint8(i), G: uint8(i), B: uint8(i), A: 255})
	}

	// Exact floating-point round-trip srgb-to-linear -> linear-to-srgb across all 0..255.
	for i := range 256 {
		c := float64(i) / 255.0
		rt := tgamLinearToSRGB(tgamSRGBToLinear(c))
		got := tgamQuantizeU8(rt)
		if math.Abs(float64(got)-float64(i)) > 1 {
			t.Fatalf("float round-trip srgb->linear->srgb(%d) = %d, want within ±1", i, got)
		}
	}

	// 8-bit image round-trip linear-to-srgb -> srgb-to-linear matches within ±1 across all 0..255.
	srgb, _, err := ConvertTextureGamma(ramp, TexGammaOptions{Op: TexGammaLinearToSRGB})
	if err != nil {
		t.Fatalf("linear-to-srgb: %v", err)
	}
	backLin, _, err := ConvertTextureGamma(srgb, TexGammaOptions{Op: TexGammaSRGBToLinear})
	if err != nil {
		t.Fatalf("srgb-to-linear: %v", err)
	}
	for i := range 256 {
		got := backLin.NRGBAAt(i, 0).R
		if math.Abs(float64(got)-float64(i)) > 1 {
			t.Fatalf("8-bit linear->srgb->linear(%d) = %d, want within ±1", i, got)
		}
	}

	// 8-bit image round-trip srgb-to-linear -> linear-to-srgb matches within ±1 for all codes
	// where 8-bit linear quantization has at least 1 step of resolution (i >= 64).
	lin, _, err := ConvertTextureGamma(ramp, TexGammaOptions{Op: TexGammaSRGBToLinear})
	if err != nil {
		t.Fatalf("srgb-to-linear: %v", err)
	}
	backSRGB, _, err := ConvertTextureGamma(lin, TexGammaOptions{Op: TexGammaLinearToSRGB})
	if err != nil {
		t.Fatalf("linear-to-srgb: %v", err)
	}
	for i := 64; i < 256; i++ {
		got := backSRGB.NRGBAAt(i, 0).R
		if math.Abs(float64(got)-float64(i)) > 1 {
			t.Fatalf("8-bit srgb->linear->srgb(%d) = %d, want within ±1", i, got)
		}
	}
}

func TestTexGammaExposureLinearDoubling(t *testing.T) {
	// Pick sRGB 128 -> linear ~0.21586. Exposure +1.0 doubles linear light to ~0.43172 -> sRGB ~175.
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			src.SetNRGBA(x, y, color.NRGBA{R: 128, G: 100, B: 64, A: 180})
		}
	}

	out, _, err := ConvertTextureGamma(src, TexGammaOptions{Op: TexGammaExposure, EV: 1.0})
	if err != nil {
		t.Fatalf("exposure +1.0: %v", err)
	}
	p := out.NRGBAAt(0, 0)

	for _, tc := range []struct {
		name string
		in   uint8
		got  uint8
	}{
		{"R", 128, p.R},
		{"G", 100, p.G},
		{"B", 64, p.B},
	} {
		inLin := tgamSRGBToLinear(float64(tc.in) / 255.0)
		gotLin := tgamSRGBToLinear(float64(tc.got) / 255.0)
		ratio := gotLin / inLin
		if math.Abs(ratio-2.0) > 0.05 {
			t.Fatalf("exposure +1.0 channel %s: linear ratio = %.4f, want ~2.0 (in=%d got=%d)", tc.name, ratio, tc.in, tc.got)
		}
	}
	if p.A != 180 {
		t.Fatalf("expected alpha 180, got %d", p.A)
	}

	// EV 0.0 must be exact identity across all channels.
	id, _, err := ConvertTextureGamma(src, TexGammaOptions{Op: TexGammaExposure, EV: 0.0})
	if err != nil {
		t.Fatalf("exposure 0.0: %v", err)
	}
	if id.NRGBAAt(0, 0) != src.NRGBAAt(0, 0) {
		t.Fatalf("exposure 0.0 changed pixel: got %+v want %+v", id.NRGBAAt(0, 0), src.NRGBAAt(0, 0))
	}
}

// TestTexGrayscaleKeepsTexGammaLuma holds kiln texgrayscale's default mode to the Rec.709 luma texgamma's removed -op luma wrote, which its usage error points at.
func TestTexGrayscaleKeepsTexGammaLuma(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 120})
	src.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 255, B: 0, A: 180})
	src.SetNRGBA(2, 0, color.NRGBA{R: 0, G: 0, B: 255, A: 240})
	src.SetNRGBA(3, 0, color.NRGBA{R: 100, G: 150, B: 200, A: 255})

	out, _, err := TexGrayscale(src, DefaultTexGrayscaleOptions())
	if err != nil {
		t.Fatalf("luma: %v", err)
	}

	want := []uint8{
		uint8(math.Round(0.2126 * 255)),
		uint8(math.Round(0.7152 * 255)),
		uint8(math.Round(0.0722 * 255)),
		uint8(math.Round(0.2126*100 + 0.7152*150 + 0.0722*200)),
	}
	for i, w := range want {
		p := out.NRGBAAt(i, 0)
		if p.R != p.G || p.G != p.B {
			t.Fatalf("pixel %d not grayscale: %+v", i, p)
		}
		if p.R != w {
			t.Fatalf("pixel %d luma = %d, want %d", i, p.R, w)
		}
		if p.A != src.NRGBAAt(i, 0).A {
			t.Fatalf("pixel %d alpha = %d, want %d", i, p.A, src.NRGBAAt(i, 0).A)
		}
	}
}

func TestTexGammaPowAndRec709AndAlphaDrop(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			src.SetNRGBA(x, y, color.NRGBA{R: 128, G: 192, B: 64, A: 90})
		}
	}

	opts := DefaultTexGammaOptions()
	opts.Op = TexGammaPow
	opts.Gamma = 2.2
	opts.PreserveAlpha = false

	out, _, err := ConvertTextureGamma(src, opts)
	if err != nil {
		t.Fatalf("pow 2.2: %v", err)
	}
	p := out.NRGBAAt(0, 0)
	wantR := tgamQuantizeU8(math.Pow(128.0/255.0, 2.2))
	wantG := tgamQuantizeU8(math.Pow(192.0/255.0, 2.2))
	wantB := tgamQuantizeU8(math.Pow(64.0/255.0, 2.2))
	if p != (color.NRGBA{R: wantR, G: wantG, B: wantB, A: 255}) {
		t.Fatalf("pow 2.2 got %+v, want {%d %d %d 255}", p, wantR, wantG, wantB)
	}

	// Rec.709 to sRGB should be deterministic and preserve alpha by default.
	recOut, _, err := ConvertTextureGamma(src, TexGammaOptions{Op: TexGammaRec709ToSRGB})
	if err != nil {
		t.Fatalf("rec709-to-srgb: %v", err)
	}
	if recOut.NRGBAAt(0, 0).A != 90 {
		t.Fatalf("rec709-to-srgb expected alpha 90, got %d", recOut.NRGBAAt(0, 0).A)
	}
}

func TestTexGammaFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPNG := filepath.Join(dir, "in.png")
	inJPG := filepath.Join(dir, "in.jpg")
	outPNG1 := filepath.Join(dir, "out1.png")
	outPNG2 := filepath.Join(dir, "out2.png")
	outJPG := filepath.Join(dir, "out.jpg")

	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 16),
				G: uint8(y * 16),
				B: uint8((x + y) * 8),
				A: uint8(128 + x*8),
			})
		}
	}
	if err := mediaexr.WritePNG(inPNG, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	jf, err := os.Create(inJPG)
	if err != nil {
		t.Fatalf("create jpg: %v", err)
	}
	if err := jpeg.Encode(jf, src, &jpeg.Options{Quality: 95}); err != nil {
		jf.Close()
		t.Fatalf("jpeg.Encode: %v", err)
	}
	jf.Close()

	// PNG round-trip + byte-for-byte determinism.
	rep1, err := ConvertTextureGammaFile(inPNG, outPNG1, TexGammaOptions{Op: TexGammaSRGBToLinear})
	if err != nil {
		t.Fatalf("ConvertTextureGammaFile PNG 1: %v", err)
	}
	rep2, err := ConvertTextureGammaFile(inPNG, outPNG2, TexGammaOptions{Op: TexGammaSRGBToLinear})
	if err != nil {
		t.Fatalf("ConvertTextureGammaFile PNG 2: %v", err)
	}
	if rep1.Width != 16 || rep1.Height != 16 || rep1.Op != string(TexGammaSRGBToLinear) {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep1.MeanLumaBefore != rep2.MeanLumaBefore || rep1.MeanLumaAfter != rep2.MeanLumaAfter {
		t.Fatalf("non-deterministic luma: %+v vs %+v", rep1, rep2)
	}
	b1, err := os.ReadFile(outPNG1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(outPNG2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("PNG outputs are not byte-identical")
	}

	// JPEG round-trip.
	repJ, err := ConvertTextureGammaFile(inJPG, outJPG, TexGammaOptions{Op: TexGammaExposure, EV: 0.5})
	if err != nil {
		t.Fatalf("ConvertTextureGammaFile JPG: %v", err)
	}
	if repJ.Width != 16 || repJ.Height != 16 || repJ.Output != outJPG {
		t.Fatalf("unexpected JPG report: %+v", repJ)
	}
	if _, err := os.Stat(outJPG); err != nil {
		t.Fatalf("expected output jpg: %v", err)
	}
}

func TestTexGammaValidationErrors(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))

	if _, _, err := ConvertTextureGamma(nil, DefaultTexGammaOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := ConvertTextureGamma(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexGammaOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}
	if _, _, err := ConvertTextureGamma(img, TexGammaOptions{Op: "bad"}); err == nil {
		t.Fatalf("expected error for unknown op")
	}

	badGamma := DefaultTexGammaOptions()
	badGamma.Gamma = 0.01
	if _, _, err := ConvertTextureGamma(img, badGamma); err == nil {
		t.Fatalf("expected error for gamma < 0.05")
	}
	badGamma.Gamma = 11.0
	if _, _, err := ConvertTextureGamma(img, badGamma); err == nil {
		t.Fatalf("expected error for gamma > 10.0")
	}

	badEV := DefaultTexGammaOptions()
	badEV.EV = -11.0
	if _, _, err := ConvertTextureGamma(img, badEV); err == nil {
		t.Fatalf("expected error for ev < -10")
	}
	badEV.EV = 11.0
	if _, _, err := ConvertTextureGamma(img, badEV); err == nil {
		t.Fatalf("expected error for ev > 10")
	}

	dir := t.TempDir()
	if _, err := ConvertTextureGammaFile("", filepath.Join(dir, "out.png"), DefaultTexGammaOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := ConvertTextureGammaFile(filepath.Join(dir, "in.png"), "", DefaultTexGammaOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := ConvertTextureGammaFile(filepath.Join(dir, "in.png"), filepath.Join(dir, "out.bmp"), DefaultTexGammaOptions()); err == nil {
		t.Fatalf("expected error for unsupported extension")
	}
}
