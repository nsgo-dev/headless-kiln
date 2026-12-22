package mediatexsandstone

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tprmAbsDiffU8(a, b uint8) int {
	if a >= b {
		return int(a - b)
	}
	return int(b - a)
}

func TestTexPremulPremultiplyAndUnpremultiply(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 128})
	src.SetNRGBA(1, 0, color.NRGBA{R: 40, G: 200, B: 100, A: 255})
	src.SetNRGBA(2, 0, color.NRGBA{R: 200, G: 50, B: 80, A: 0})

	opts := DefaultTexPremulOptions()
	opts.Mode = TexPremulModePremultiply
	premul, rep, err := TexPremul(src, opts)
	if err != nil {
		t.Fatalf("TexPremul premultiply failed: %v", err)
	}

	if rep.Width != 3 || rep.Height != 1 || rep.Mode != TexPremulModePremultiply ||
		rep.TransparentPixels != 1 || rep.SemiTransparentPixels != 1 || rep.OpaquePixels != 1 || rep.BledPixels != 0 {
		t.Fatalf("unexpected premultiply report: %+v", rep)
	}

	p0 := premul.NRGBAAt(0, 0)
	if tprmAbsDiffU8(p0.R, 128) > 1 || p0.G != 0 || p0.B != 0 || p0.A != 128 {
		t.Fatalf("expected premultiplied red ~(128,0,0,128), got %+v", p0)
	}
	if p1 := premul.NRGBAAt(1, 0); p1 != (color.NRGBA{R: 40, G: 200, B: 100, A: 255}) {
		t.Fatalf("opaque pixel should be unchanged, got %+v", p1)
	}
	if p2 := premul.NRGBAAt(2, 0); p2 != (color.NRGBA{R: 0, G: 0, B: 0, A: 0}) {
		t.Fatalf("transparent pixel should be zeroed, got %+v", p2)
	}

	// Unpremultiply restores straight alpha red.
	unOpts := DefaultTexPremulOptions()
	unOpts.Mode = TexPremulModeUnpremultiply
	unpremul, unRep, err := TexPremul(premul, unOpts)
	if err != nil {
		t.Fatalf("TexPremul unpremultiply failed: %v", err)
	}
	if unRep.Mode != TexPremulModeUnpremultiply || unRep.BledPixels != 0 {
		t.Fatalf("unexpected unpremultiply report: %+v", unRep)
	}
	u0 := unpremul.NRGBAAt(0, 0)
	if u0 != (color.NRGBA{R: 255, G: 0, B: 0, A: 128}) {
		t.Fatalf("expected unpremultiplied red (255,0,0,128), got %+v", u0)
	}

	// Unpremultiply with Bleed > 0 bleeds RGB into alpha == 0 pixels.
	unOpts.Bleed = 2
	unBled, unBledRep, err := TexPremul(premul, unOpts)
	if err != nil {
		t.Fatalf("TexPremul unpremultiply with bleed failed: %v", err)
	}
	if unBledRep.BledPixels != 1 {
		t.Fatalf("expected 1 bled pixel, got %d", unBledRep.BledPixels)
	}
	u2 := unBled.NRGBAAt(2, 0)
	if u2.A != 0 || u2.R != 40 || u2.G != 200 || u2.B != 100 {
		t.Fatalf("expected transparent pixel to receive adjacent RGB with A=0, got %+v", u2)
	}
}

func TestTexPremulBleed(t *testing.T) {
	// 8x8 transparent canvas with a 2x2 opaque red square at [3..4, 3..4].
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 3; y <= 4; y++ {
		for x := 3; x <= 4; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}

	opts := DefaultTexPremulOptions()
	opts.Mode = TexPremulModeBleed
	// Bleed == 0 in bleed mode defaults to 8.
	out, rep, err := TexPremul(src, opts)
	if err != nil {
		t.Fatalf("TexPremul bleed failed: %v", err)
	}

	if rep.Mode != TexPremulModeBleed || rep.Bleed != 8 {
		t.Fatalf("expected mode=bleed bleed=8, got %+v", rep)
	}
	if rep.OpaquePixels != 4 || rep.TransparentPixels != 60 || rep.BledPixels != 60 {
		t.Fatalf("unexpected bleed counts: %+v", rep)
	}

	// Adjacent transparent pixel should have red RGB and alpha == 0.
	adj := out.NRGBAAt(2, 3)
	if adj != (color.NRGBA{R: 255, G: 0, B: 0, A: 0}) {
		t.Fatalf("expected adjacent transparent pixel (255,0,0,0), got %+v", adj)
	}
	// Interior opaque pixel must remain untouched.
	center := out.NRGBAAt(3, 3)
	if center != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("expected opaque pixel unchanged, got %+v", center)
	}
}

func TestTexPremulFlatten(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 128})
	src.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
	src.SetNRGBA(2, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 255})

	opts := DefaultTexPremulOptions()
	opts.Mode = TexPremulModeFlatten
	opts.BgColor = "#ffffff"
	out, rep, err := TexPremul(src, opts)
	if err != nil {
		t.Fatalf("TexPremul flatten failed: %v", err)
	}

	if rep.OpaquePixels != 3 || rep.TransparentPixels != 0 || rep.SemiTransparentPixels != 0 {
		t.Fatalf("expected all pixels opaque after flatten: %+v", rep)
	}

	p0 := out.NRGBAAt(0, 0)
	if p0.R != 255 || tprmAbsDiffU8(p0.G, 128) > 1 || tprmAbsDiffU8(p0.B, 128) > 1 || p0.A != 255 {
		t.Fatalf("expected flattened semi-transparent red ~(255,128,128,255), got %+v", p0)
	}
	if p1 := out.NRGBAAt(1, 0); p1 != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("expected transparent pixel flattened to white, got %+v", p1)
	}
	if p2 := out.NRGBAAt(2, 0); p2 != (color.NRGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Fatalf("expected opaque pixel unchanged, got %+v", p2)
	}
}

func TestTexPremulLinearDiffersAndDeterministic(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 120, B: 60, A: 128})
		}
	}

	gammaOpts := DefaultTexPremulOptions()
	gammaOpts.Mode = TexPremulModePremultiply
	gammaOpts.Linear = false

	linOpts := gammaOpts
	linOpts.Linear = true

	gammaOut, _, err := TexPremul(src, gammaOpts)
	if err != nil {
		t.Fatalf("gamma premultiply failed: %v", err)
	}
	linOut1, rep1, err := TexPremul(src, linOpts)
	if err != nil {
		t.Fatalf("linear premultiply failed: %v", err)
	}
	linOut2, rep2, err := TexPremul(src, linOpts)
	if err != nil {
		t.Fatalf("linear premultiply second run failed: %v", err)
	}

	if bytes.Equal(gammaOut.Pix, linOut1.Pix) {
		t.Fatalf("expected Linear=true output to differ from Linear=false on semi-transparent midtones")
	}
	if !bytes.Equal(linOut1.Pix, linOut2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output across repeated calls")
	}

	// Verify linear flatten also differs from gamma flatten.
	fGammaOpts := DefaultTexPremulOptions()
	fGammaOpts.Mode = TexPremulModeFlatten
	fGammaOpts.BgColor = "#ffffff"
	fLinOpts := fGammaOpts
	fLinOpts.Linear = true

	fgOut, _, err := TexPremul(src, fGammaOpts)
	if err != nil {
		t.Fatalf("gamma flatten failed: %v", err)
	}
	flOut, _, err := TexPremul(src, fLinOpts)
	if err != nil {
		t.Fatalf("linear flatten failed: %v", err)
	}
	if bytes.Equal(fgOut.Pix, flOut.Pix) {
		t.Fatalf("expected linear flatten to differ from gamma flatten")
	}
}

func TestTexPremulFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "straight.png")
	premulPath := filepath.Join(dir, "premul.png")
	restoredPath := filepath.Join(dir, "restored.png")

	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			if x < 2 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 128})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG failed: %v", err)
	}

	pOpts := DefaultTexPremulOptions()
	pOpts.Mode = TexPremulModePremultiply
	pRep, err := TexPremulFile(inPath, premulPath, pOpts)
	if err != nil {
		t.Fatalf("TexPremulFile premultiply failed: %v", err)
	}
	if pRep.Input != inPath || pRep.Output != premulPath {
		t.Fatalf("unexpected file report paths: %+v", pRep)
	}

	// Verify raw bytes in premul.png are premultiplied.
	f, err := os.Open(premulPath)
	if err != nil {
		t.Fatalf("open premul.png: %v", err)
	}
	decoded, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatalf("decode premul.png: %v", err)
	}
	nrgba, ok := decoded.(*image.NRGBA)
	if !ok {
		t.Fatalf("expected *image.NRGBA from png.Decode, got %T", decoded)
	}
	if got := nrgba.NRGBAAt(0, 0); tprmAbsDiffU8(got.R, 128) > 1 || got.A != 128 {
		t.Fatalf("expected premultiplied PNG pixel ~(128,0,0,128), got %+v", got)
	}

	// Unpremultiply from disk back to straight alpha.
	uOpts := DefaultTexPremulOptions()
	uOpts.Mode = TexPremulModeUnpremultiply
	uOpts.Bleed = 2
	uRep, err := TexPremulFile(premulPath, restoredPath, uOpts)
	if err != nil {
		t.Fatalf("TexPremulFile unpremultiply failed: %v", err)
	}
	if uRep.BledPixels != 8 {
		t.Fatalf("expected 8 bled pixels, got %d", uRep.BledPixels)
	}

	f2, err := os.Open(restoredPath)
	if err != nil {
		t.Fatalf("open restored.png: %v", err)
	}
	decoded2, err := png.Decode(f2)
	f2.Close()
	if err != nil {
		t.Fatalf("decode restored.png: %v", err)
	}
	restored := decoded2.(*image.NRGBA)
	if got := restored.NRGBAAt(0, 0); got != (color.NRGBA{R: 255, G: 0, B: 0, A: 128}) {
		t.Fatalf("expected restored straight red (255,0,0,128), got %+v", got)
	}
	if got := restored.NRGBAAt(2, 0); got != (color.NRGBA{R: 255, G: 0, B: 0, A: 0}) {
		t.Fatalf("expected bled transparent pixel (255,0,0,0), got %+v", got)
	}
}

func TestTexPremulInvalidOptions(t *testing.T) {
	validImg := image.NewNRGBA(image.Rect(0, 0, 2, 2))

	if _, _, err := TexPremul(nil, DefaultTexPremulOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexPremul(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexPremulOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}
	if _, _, err := TexPremul(validImg, TexPremulOptions{Mode: "bogus"}); err == nil {
		t.Fatalf("expected error for invalid mode")
	}
	if _, _, err := TexPremul(validImg, TexPremulOptions{Bleed: -1}); err == nil {
		t.Fatalf("expected error for negative bleed")
	}
	for _, mode := range []string{TexPremulModePremultiply, TexPremulModeFlatten} {
		if _, _, err := TexPremul(validImg, TexPremulOptions{Mode: mode, Bleed: 2}); err == nil || !strings.Contains(err.Error(), "bleed applies") {
			t.Fatalf("%s with bleed: err %v, want the bleed rejected", mode, err)
		}
	}
	if _, _, err := TexPremul(validImg, TexPremulOptions{BgColor: "ffffff"}); err == nil {
		t.Fatalf("expected error for bg-color without #")
	}
	if _, _, err := TexPremul(validImg, TexPremulOptions{BgColor: "#gggggg"}); err == nil {
		t.Fatalf("expected error for non-hex bg-color")
	}
	if _, err := TexPremulFile("", "out.png", DefaultTexPremulOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexPremulFile("in.png", "", DefaultTexPremulOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
}
