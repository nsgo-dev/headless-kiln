package mediatexthatch

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func ts2mSolidImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexSpec2MetalPureDielectric(t *testing.T) {
	// Bright red diffuse with non-opaque alpha to verify alpha preservation.
	diff := ts2mSolidImage(8, 8, color.NRGBA{R: 220, G: 20, B: 20, A: 180})
	// Linear 0.04 is ~0.2229 sRGB -> ~57..59 in uint8.
	spec := ts2mSolidImage(8, 8, color.NRGBA{R: 59, G: 59, B: 59, A: 204})

	opts := DefaultTexSpec2MetalOptions()
	out, rep, err := TexSpec2Metal(diff, spec, nil, opts)
	if err != nil {
		t.Fatalf("TexSpec2Metal dielectric: %v", err)
	}

	if rep.Width != 8 || rep.Height != 8 {
		t.Fatalf("size = %dx%d, want 8x8", rep.Width, rep.Height)
	}
	if rep.UsedGlossImage || !rep.UsedSpecAlpha {
		t.Fatalf("gloss flags: usedGloss=%v usedSpecAlpha=%v, want false/true", rep.UsedGlossImage, rep.UsedSpecAlpha)
	}
	if rep.MeanMetallic > 0.05 {
		t.Fatalf("meanMetallic = %v, want ~0", rep.MeanMetallic)
	}
	if rep.MetallicFraction != 0 {
		t.Fatalf("metallicFraction = %v, want 0", rep.MetallicFraction)
	}
	// Specular alpha 204/255 = 0.8 gloss -> roughness 0.2.
	if math.Abs(rep.MeanRoughness-0.2) > 0.01 {
		t.Fatalf("meanRoughness = %v, want ~0.2", rep.MeanRoughness)
	}

	bc := out.BaseColor.NRGBAAt(3, 3)
	if math.Abs(float64(bc.R)-220) > 6 || math.Abs(float64(bc.G)-20) > 6 || math.Abs(float64(bc.B)-20) > 6 {
		t.Fatalf("baseColor = %+v, want ~red(220,20,20)", bc)
	}
	if bc.A != 180 {
		t.Fatalf("baseColor alpha = %d, want 180", bc.A)
	}

	mPix := out.Metallic.NRGBAAt(3, 3)
	if mPix.R > 10 || mPix.G != mPix.R || mPix.B != mPix.R || mPix.A != 255 {
		t.Fatalf("metallic pixel = %+v, want near 0 opaque gray", mPix)
	}

	rPix := out.Roughness.NRGBAAt(3, 3)
	if math.Abs(float64(rPix.R)-51) > 1 || rPix.G != rPix.R || rPix.B != rPix.R || rPix.A != 255 {
		t.Fatalf("roughness pixel = %+v, want ~51 opaque gray", rPix)
	}
	if out.ORM != nil {
		t.Fatalf("ORM should be nil when PackORM is false")
	}
}

func TestTexSpec2MetalPureGoldMetal(t *testing.T) {
	diff := ts2mSolidImage(8, 8, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	spec := ts2mSolidImage(8, 8, color.NRGBA{R: 255, G: 215, B: 100, A: 255})

	opts := DefaultTexSpec2MetalOptions()
	out, rep, err := TexSpec2Metal(diff, spec, nil, opts)
	if err != nil {
		t.Fatalf("TexSpec2Metal gold: %v", err)
	}

	if rep.MeanMetallic < 0.99 {
		t.Fatalf("meanMetallic = %v, want ~1.0", rep.MeanMetallic)
	}
	if rep.MetallicFraction != 1.0 {
		t.Fatalf("metallicFraction = %v, want 1.0", rep.MetallicFraction)
	}

	bc := out.BaseColor.NRGBAAt(2, 2)
	if math.Abs(float64(bc.R)-255) > 2 || math.Abs(float64(bc.G)-215) > 2 || math.Abs(float64(bc.B)-100) > 2 || bc.A != 255 {
		t.Fatalf("baseColor = %+v, want ~gold(255,215,100,255)", bc)
	}
	mPix := out.Metallic.NRGBAAt(2, 2)
	if mPix.R < 253 {
		t.Fatalf("metallic pixel = %+v, want ~255", mPix)
	}
}

func TestTexSpec2MetalGlossModesAndPackORM(t *testing.T) {
	diff := ts2mSolidImage(4, 4, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	spec := ts2mSolidImage(4, 4, color.NRGBA{R: 240, G: 200, B: 120, A: 50})
	// Separate gloss image with 0.8 (204) overrides specular alpha (50).
	gloss := ts2mSolidImage(4, 4, color.NRGBA{R: 204, G: 204, B: 204, A: 255})

	opts := DefaultTexSpec2MetalOptions()
	opts.PackORM = true
	out, rep, err := TexSpec2Metal(diff, spec, gloss, opts)
	if err != nil {
		t.Fatalf("TexSpec2Metal separate gloss + PackORM: %v", err)
	}
	if !rep.UsedGlossImage || rep.UsedSpecAlpha || !rep.PackORM {
		t.Fatalf("unexpected report flags: %+v", rep)
	}
	if math.Abs(rep.MeanRoughness-0.2) > 0.01 {
		t.Fatalf("meanRoughness = %v, want ~0.2", rep.MeanRoughness)
	}
	if out.ORM == nil {
		t.Fatalf("ORM is nil, want non-nil when PackORM=true")
	}

	orm := out.ORM.NRGBAAt(1, 1)
	rPix := out.Roughness.NRGBAAt(1, 1)
	mPix := out.Metallic.NRGBAAt(1, 1)
	if orm.R != 255 || orm.G != rPix.R || orm.B != mPix.R || orm.A != 255 {
		t.Fatalf("orm pixel = %+v, want (255, %d, %d, 255)", orm, rPix.R, mPix.R)
	}

	// DefaultGloss fallback when gloss == nil and GlossFromSpecAlpha == false.
	optsFallback := DefaultTexSpec2MetalOptions()
	optsFallback.GlossFromSpecAlpha = false
	optsFallback.DefaultGloss = 0.75
	out2, rep2, err := TexSpec2Metal(diff, spec, nil, optsFallback)
	if err != nil {
		t.Fatalf("TexSpec2Metal default gloss: %v", err)
	}
	if rep2.UsedGlossImage || rep2.UsedSpecAlpha {
		t.Fatalf("expected neither gloss image nor spec alpha, got %+v", rep2)
	}
	if math.Abs(rep2.MeanRoughness-0.25) > 0.01 {
		t.Fatalf("meanRoughness = %v, want 0.25", rep2.MeanRoughness)
	}
	if got := out2.Roughness.NRGBAAt(0, 0).R; math.Abs(float64(got)-64) > 1 {
		t.Fatalf("roughness pixel = %d, want ~64", got)
	}
}

func TestTexSpec2MetalDeterminism(t *testing.T) {
	diff := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	spec := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			diff.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 16), G: uint8(y * 16), B: 80, A: 255})
			spec.SetNRGBA(x, y, color.NRGBA{R: uint8(255 - x*10), G: uint8(60 + y*8), B: 90, A: uint8(40 + x*12)})
		}
	}

	opts := DefaultTexSpec2MetalOptions()
	opts.PackORM = true
	a, repA, err := TexSpec2Metal(diff, spec, nil, opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	b, repB, err := TexSpec2Metal(diff, spec, nil, opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(a.BaseColor.Pix, b.BaseColor.Pix) ||
		!bytes.Equal(a.Metallic.Pix, b.Metallic.Pix) ||
		!bytes.Equal(a.Roughness.Pix, b.Roughness.Pix) ||
		!bytes.Equal(a.ORM.Pix, b.ORM.Pix) {
		t.Fatalf("non-deterministic output pixels")
	}
	if repA.MeanMetallic != repB.MeanMetallic || repA.MeanRoughness != repB.MeanRoughness || repA.MetallicFraction != repB.MetallicFraction {
		t.Fatalf("non-deterministic report: %+v vs %+v", repA, repB)
	}
}

func TestTexSpec2MetalFiles(t *testing.T) {
	dir := t.TempDir()
	diffPath := filepath.Join(dir, "gold_diff.png")
	specPath := filepath.Join(dir, "gold_spec.png")
	glossPath := filepath.Join(dir, "gold_gloss.png")
	outDir := filepath.Join(dir, "out")

	if err := mediaexr.WritePNG(diffPath, ts2mSolidImage(6, 6, color.NRGBA{R: 0, G: 0, B: 0, A: 255})); err != nil {
		t.Fatalf("write diff: %v", err)
	}
	if err := mediaexr.WritePNG(specPath, ts2mSolidImage(6, 6, color.NRGBA{R: 255, G: 215, B: 100, A: 255})); err != nil {
		t.Fatalf("write spec: %v", err)
	}
	if err := mediaexr.WritePNG(glossPath, ts2mSolidImage(6, 6, color.NRGBA{R: 204, G: 204, B: 204, A: 255})); err != nil {
		t.Fatalf("write gloss: %v", err)
	}

	opts := DefaultTexSpec2MetalOptions()
	opts.PackORM = true
	rep, err := TexSpec2MetalFiles(diffPath, specPath, glossPath, outDir, opts)
	if err != nil {
		t.Fatalf("TexSpec2MetalFiles: %v", err)
	}
	if rep.Prefix != "gold_diff" {
		t.Fatalf("prefix = %q, want gold_diff", rep.Prefix)
	}
	if len(rep.Files) != 4 {
		t.Fatalf("files count = %d, want 4: %v", len(rep.Files), rep.Files)
	}
	for _, p := range rep.Files {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing output file %s: %v", p, err)
		}
	}
	ormPath := filepath.Join(outDir, "gold_diff_orm.png")
	ormImg, err := ts2mDecodeImage(ormPath)
	if err != nil {
		t.Fatalf("decode orm: %v", err)
	}
	orm := mediatexpack.InternalToNRGBA(ormImg).NRGBAAt(2, 2)
	if orm.R != 255 || math.Abs(float64(orm.G)-51) > 1 || orm.B < 253 || orm.A != 255 {
		t.Fatalf("orm pixel = %+v, want (255, ~51, ~255, 255)", orm)
	}
}

func TestTexSpec2MetalErrors(t *testing.T) {
	img4 := ts2mSolidImage(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	img8 := ts2mSolidImage(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	if _, _, err := TexSpec2Metal(nil, img4, nil, DefaultTexSpec2MetalOptions()); err == nil {
		t.Fatalf("expected error for nil diffuse")
	}
	if _, _, err := TexSpec2Metal(img4, nil, nil, DefaultTexSpec2MetalOptions()); err == nil {
		t.Fatalf("expected error for nil specular")
	}
	if _, _, err := TexSpec2Metal(img4, img8, nil, DefaultTexSpec2MetalOptions()); err == nil {
		t.Fatalf("expected error for mismatched specular size")
	}
	if _, _, err := TexSpec2Metal(img4, img4, img8, DefaultTexSpec2MetalOptions()); err == nil {
		t.Fatalf("expected error for mismatched gloss size")
	}

	badF0 := []float64{0, -0.04, 1.0, 1.5, math.NaN(), math.Inf(1)}
	for _, f0 := range badF0 {
		opts := DefaultTexSpec2MetalOptions()
		opts.DielectricF0 = f0
		if _, _, err := TexSpec2Metal(img4, img4, nil, opts); err == nil {
			t.Fatalf("expected error for DielectricF0=%v", f0)
		}
	}

	badGloss := []float64{-0.1, 1.1, math.NaN(), math.Inf(-1)}
	for _, g := range badGloss {
		opts := DefaultTexSpec2MetalOptions()
		opts.DefaultGloss = g
		if _, _, err := TexSpec2Metal(img4, img4, nil, opts); err == nil {
			t.Fatalf("expected error for DefaultGloss=%v", g)
		}
	}

	optsBadPrefix := DefaultTexSpec2MetalOptions()
	optsBadPrefix.Prefix = "../../escape"
	if _, _, err := TexSpec2Metal(img4, img4, nil, optsBadPrefix); err == nil {
		t.Fatalf("expected error for invalid prefix")
	}

	if _, err := TexSpec2MetalFiles("", "spec.png", "", "out", DefaultTexSpec2MetalOptions()); err == nil {
		t.Fatalf("expected error for empty diffPath")
	}
	if _, err := TexSpec2MetalFiles("diff.png", "", "", "out", DefaultTexSpec2MetalOptions()); err == nil {
		t.Fatalf("expected error for empty specPath")
	}
	if _, err := TexSpec2MetalFiles("diff.png", "spec.png", "", "", DefaultTexSpec2MetalOptions()); err == nil {
		t.Fatalf("expected error for empty outDir")
	}
}
