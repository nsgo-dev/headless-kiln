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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func tsrgSolidImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func tsrgAbsDiffU8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func TestTexSRGBMidGrayToLinearAndToSRGB(t *testing.T) {
	// sRGB (188, 188, 188) -> linear ~(128, 128, 128)
	srgbMid := tsrgSolidImage(8, 8, color.NRGBA{R: 188, G: 188, B: 188, A: 200})
	opts := DefaultTexSRGBOptions()
	opts.Mode = TexSRGBModeToLinear
	linOut, linRep, err := TexSRGB(srgbMid, opts)
	if err != nil {
		t.Fatalf("TexSRGB to-linear: %v", err)
	}
	p := linOut.NRGBAAt(4, 4)
	if tsrgAbsDiffU8(p.R, 128) > 1 || tsrgAbsDiffU8(p.G, 128) > 1 || tsrgAbsDiffU8(p.B, 128) > 1 {
		t.Fatalf("expected linear mid-gray ~(128,128,128), got %+v", p)
	}
	if p.A != 200 {
		t.Fatalf("expected alpha preserved at 200, got %d", p.A)
	}
	if linRep.MeanLumaAfter >= linRep.MeanLumaBefore {
		t.Fatalf("expected to-linear to lower encoded luma: before=%v after=%v", linRep.MeanLumaBefore, linRep.MeanLumaAfter)
	}

	// linear (128, 128, 128) -> sRGB ~(188, 188, 188)
	linMid := tsrgSolidImage(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 140})
	opts.Mode = TexSRGBModeToSRGB
	srgbOut, srgbRep, err := TexSRGB(linMid, opts)
	if err != nil {
		t.Fatalf("TexSRGB to-srgb: %v", err)
	}
	p2 := srgbOut.NRGBAAt(4, 4)
	if tsrgAbsDiffU8(p2.R, 188) > 1 || tsrgAbsDiffU8(p2.G, 188) > 1 || tsrgAbsDiffU8(p2.B, 188) > 1 {
		t.Fatalf("expected sRGB mid-gray ~(188,188,188), got %+v", p2)
	}
	if p2.A != 140 {
		t.Fatalf("expected alpha preserved at 140, got %d", p2.A)
	}
	if srgbRep.MeanLumaAfter <= srgbRep.MeanLumaBefore {
		t.Fatalf("expected to-srgb to raise encoded luma: before=%v after=%v", srgbRep.MeanLumaBefore, srgbRep.MeanLumaAfter)
	}
}

func TestTexSRGBRoundTripMidtones(t *testing.T) {
	ramp := image.NewNRGBA(image.Rect(0, 0, 256, 1))
	for x := range 256 {
		v := uint8(x)
		ramp.SetNRGBA(x, 0, color.NRGBA{R: v, G: v, B: v, A: 255})
	}

	toLin := DefaultTexSRGBOptions()
	toLin.Mode = TexSRGBModeToLinear
	linImg, _, err := TexSRGB(ramp, toLin)
	if err != nil {
		t.Fatalf("to-linear: %v", err)
	}

	toSRGB := DefaultTexSRGBOptions()
	toSRGB.Mode = TexSRGBModeToSRGB
	rtImg, _, err := TexSRGB(linImg, toSRGB)
	if err != nil {
		t.Fatalf("to-srgb: %v", err)
	}

	for x := 32; x <= 240; x++ {
		got := rtImg.NRGBAAt(x, 0).R
		want := uint8(x)
		if diff := tsrgAbsDiffU8(got, want); diff > 2 {
			t.Fatalf("round-trip drift at x=%d: got %d, want %d (diff=%d)", x, got, want, diff)
		}
	}
}

func TestTexSRGBGammaIdentityAndCurve(t *testing.T) {
	ramp := image.NewNRGBA(image.Rect(0, 0, 256, 2))
	for y := range 2 {
		for x := range 256 {
			v := uint8(x)
			ramp.SetNRGBA(x, y, color.NRGBA{R: v, G: 255 - v, B: v / 2, A: uint8(100 + y*50)})
		}
	}

	opts := DefaultTexSRGBOptions()
	opts.Mode = TexSRGBModeGamma
	opts.Gamma = 1.0
	idOut, rep, err := TexSRGB(ramp, opts)
	if err != nil {
		t.Fatalf("gamma 1.0: %v", err)
	}
	if !bytes.Equal(idOut.Pix, ramp.Pix) {
		t.Fatalf("expected gamma=1.0 to be exact identity")
	}
	if rep.MeanLumaBefore != rep.MeanLumaAfter {
		t.Fatalf("expected identical mean luma for gamma=1.0: before=%v after=%v", rep.MeanLumaBefore, rep.MeanLumaAfter)
	}

	// Gamma > 1 darkens midtones: out = c^2.2.
	opts.Gamma = 2.2
	darkOut, _, err := TexSRGB(tsrgSolidImage(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 180}), opts)
	if err != nil {
		t.Fatalf("gamma 2.2: %v", err)
	}
	p := darkOut.NRGBAAt(1, 1)
	if p.R >= 128 || p.R < 50 || p.R > 62 {
		t.Fatalf("expected gamma=2.2 on 128 to yield ~56, got %d", p.R)
	}
	if p.A != 180 {
		t.Fatalf("expected alpha untouched at 180, got %d", p.A)
	}
}

func TestTexSRGBToneMappingACESAndReinhard(t *testing.T) {
	ramp := image.NewNRGBA(image.Rect(0, 0, 256, 1))
	for x := range 256 {
		v := uint8(x)
		ramp.SetNRGBA(x, 0, color.NRGBA{R: v, G: v, B: v, A: 210})
	}

	for _, mode := range []string{TexSRGBModeACES, TexSRGBModeReinhard} {
		opts := DefaultTexSRGBOptions()
		opts.Mode = mode
		opts.Exposure = 0.0
		out0, _, err := TexSRGB(ramp, opts)
		if err != nil {
			t.Fatalf("%s exposure 0: %v", mode, err)
		}

		// Verify monotonic non-decreasing highlight compression and black anchor.
		if out0.NRGBAAt(0, 0).R != 0 {
			t.Fatalf("%s: expected 0 -> 0, got %d", mode, out0.NRGBAAt(0, 0).R)
		}
		prev := uint8(0)
		for x := range 256 {
			px := out0.NRGBAAt(x, 0)
			if px.R < prev {
				t.Fatalf("%s: non-monotonic at x=%d: %d < %d", mode, x, px.R, prev)
			}
			if px.A != 210 {
				t.Fatalf("%s: alpha changed at x=%d: got %d, want 210", mode, x, px.A)
			}
			prev = px.R
		}
		// White input (linear 1.0) is compressed below 255 by both ACES and Reinhard.
		peak := out0.NRGBAAt(255, 0).R
		if peak >= 255 || peak < 180 {
			t.Fatalf("%s: expected smooth highlight compression in [180, 254], got %d", mode, peak)
		}

		// Positive exposure brightens midtones while still compressing highlights.
		opts.Exposure = 2.0
		outPlus, _, err := TexSRGB(ramp, opts)
		if err != nil {
			t.Fatalf("%s exposure +2: %v", mode, err)
		}
		if outPlus.NRGBAAt(128, 0).R <= out0.NRGBAAt(128, 0).R {
			t.Fatalf("%s: expected exposure +2 to brighten midtone: %d vs %d",
				mode, outPlus.NRGBAAt(128, 0).R, out0.NRGBAAt(128, 0).R)
		}
	}
}

func TestTexSRGBAffectAlpha(t *testing.T) {
	src := tsrgSolidImage(4, 4, color.NRGBA{R: 188, G: 188, B: 188, A: 188})

	opts := DefaultTexSRGBOptions()
	opts.Mode = TexSRGBModeToLinear
	opts.AffectAlpha = false
	keepOut, _, err := TexSRGB(src, opts)
	if err != nil {
		t.Fatalf("affectAlpha=false: %v", err)
	}
	if got := keepOut.NRGBAAt(0, 0).A; got != 188 {
		t.Fatalf("expected alpha preserved at 188, got %d", got)
	}

	opts.AffectAlpha = true
	modOut, _, err := TexSRGB(src, opts)
	if err != nil {
		t.Fatalf("affectAlpha=true: %v", err)
	}
	if got := modOut.NRGBAAt(0, 0).A; tsrgAbsDiffU8(got, 128) > 1 {
		t.Fatalf("expected alpha converted to ~128, got %d", got)
	}
}

func TestTexSRGBDeterminism(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 8) % 256),
				G: uint8((y * 8) % 256),
				B: uint8(((x + y) * 4) % 256),
				A: uint8(128 + (x % 128)),
			})
		}
	}

	opts := DefaultTexSRGBOptions()
	opts.Mode = TexSRGBModeACES
	opts.Exposure = 0.5

	a, repA, err := TexSRGB(src, opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	b, repB, err := TexSRGB(src, opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) || repA != repB {
		t.Fatalf("non-deterministic output: repA=%+v repB=%+v", repA, repB)
	}
}

func TestTexSRGBFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "nested", "out.png")

	src := tsrgSolidImage(16, 12, color.NRGBA{R: 188, G: 188, B: 188, A: 222})
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input png: %v", err)
	}

	opts := DefaultTexSRGBOptions()
	opts.Mode = TexSRGBModeToLinear
	rep, err := TexSRGBFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexSRGBFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 16 || rep.Height != 12 || rep.Mode != TexSRGBModeToLinear {
		t.Fatalf("unexpected report: %+v", rep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode output png: %v", err)
	}
	got := mediatexpack.InternalToNRGBA(decoded).NRGBAAt(8, 6)
	if tsrgAbsDiffU8(got.R, 128) > 1 || got.A != 222 {
		t.Fatalf("unexpected output pixel: %+v", got)
	}
}

func TestTexSRGBInvalidOptions(t *testing.T) {
	validImg := tsrgSolidImage(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	if _, _, err := TexSRGB(nil, DefaultTexSRGBOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexSRGB(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexSRGBOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []TexSRGBOptions{
		{Mode: "bogus", Gamma: 2.2, Exposure: 0},
		{Mode: TexSRGBModeGamma, Gamma: 0, Exposure: 0},
		{Mode: TexSRGBModeGamma, Gamma: -1.5, Exposure: 0},
		{Mode: TexSRGBModeGamma, Gamma: math.NaN(), Exposure: 0},
		{Mode: TexSRGBModeGamma, Gamma: math.Inf(1), Exposure: 0},
		{Mode: TexSRGBModeACES, Gamma: 2.2, Exposure: -10.1},
		{Mode: TexSRGBModeACES, Gamma: 2.2, Exposure: 10.1},
		{Mode: TexSRGBModeReinhard, Gamma: 2.2, Exposure: math.NaN()},
		{Mode: TexSRGBModeToSRGB, Gamma: 2.2, AffectAlpha: true, OpaqueAlpha: true},
		{Mode: TexSRGBModeReinhard, Gamma: 2.2, Exposure: math.Inf(-1)},
	}
	for i, opts := range badOpts {
		if _, _, err := TexSRGB(validImg, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, validImg); err != nil {
		t.Fatalf("write png: %v", err)
	}
	if _, err := TexSRGBFile("", filepath.Join(dir, "out.png"), DefaultTexSRGBOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexSRGBFile(inPath, "", DefaultTexSRGBOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexSRGBFile(inPath, filepath.Join(dir, "out.tga"), DefaultTexSRGBOptions()); err == nil {
		t.Fatalf("expected error for non-.png output extension")
	}
}
