package mediatexpixelscale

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

func tormMakeGray(w, h int, v uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func TestTexORMPackLayouts(t *testing.T) {
	ao := tormMakeGray(4, 4, 200)
	rough := tormMakeGray(4, 4, 100)
	metal := tormMakeGray(4, 4, 50)
	height := tormMakeGray(4, 4, 180)

	// 1. orm: R=AO, G=Roughness, B=Metallic, A=Height
	ormImg, ormRep, err := PackTexORM(TexORMPackOptions{
		Layout:    TexORMLayoutORM,
		AO:        ao,
		Roughness: rough,
		Metallic:  metal,
		Height:    height,
	})
	if err != nil {
		t.Fatalf("pack orm: %v", err)
	}
	p := ormImg.NRGBAAt(2, 2)
	if p != (color.NRGBA{R: 200, G: 100, B: 50, A: 180}) {
		t.Fatalf("orm pixel = %+v, want (200,100,50,180)", p)
	}
	if ormRep.Layout != TexORMLayoutORM || ormRep.Width != 4 || ormRep.Height != 4 {
		t.Fatalf("unexpected orm report: %+v", ormRep)
	}

	// orm without height defaults A=255.
	ormNoH, _, err := PackTexORM(TexORMPackOptions{
		Layout:    TexORMLayoutORM,
		AO:        ao,
		Roughness: rough,
		Metallic:  metal,
	})
	if err != nil {
		t.Fatalf("pack orm default height: %v", err)
	}
	if got := ormNoH.NRGBAAt(0, 0); got != (color.NRGBA{R: 200, G: 100, B: 50, A: 255}) {
		t.Fatalf("orm default height pixel = %+v, want (200,100,50,255)", got)
	}

	// 2. mra: R=Metallic, G=Roughness, B=AO, A=255
	mraImg, mraRep, err := PackTexORM(TexORMPackOptions{
		Layout:    TexORMLayoutMRA,
		AO:        ao,
		Roughness: rough,
		Metallic:  metal,
	})
	if err != nil {
		t.Fatalf("pack mra: %v", err)
	}
	p = mraImg.NRGBAAt(1, 3)
	if p != (color.NRGBA{R: 50, G: 100, B: 200, A: 255}) {
		t.Fatalf("mra pixel = %+v, want (50,100,200,255)", p)
	}
	if mraRep.Layout != TexORMLayoutMRA {
		t.Fatalf("unexpected mra layout: %q", mraRep.Layout)
	}

	// 3. unity-mask: R=Metallic, G=AO, B=Detail/Height, A=Smoothness (255 - roughness)
	unityImg, unityRep, err := PackTexORM(TexORMPackOptions{
		Layout:    TexORMLayoutUnityMask,
		AO:        ao,
		Roughness: rough,
		Metallic:  metal,
		Height:    height,
	})
	if err != nil {
		t.Fatalf("pack unity-mask: %v", err)
	}
	p = unityImg.NRGBAAt(0, 0)
	wantSmooth := uint8(255 - 100)
	if p != (color.NRGBA{R: 50, G: 200, B: 180, A: wantSmooth}) {
		t.Fatalf("unity-mask pixel = %+v, want (50,200,180,%d)", p, wantSmooth)
	}
	if unityRep.Layout != TexORMLayoutUnityMask {
		t.Fatalf("unexpected unity-mask layout: %q", unityRep.Layout)
	}
	if math.Abs(unityRep.MeanRoughness-100.0/255.0) > 1e-4 {
		t.Fatalf("unity-mask MeanRoughness = %f, want %f", unityRep.MeanRoughness, 100.0/255.0)
	}
}

func TestTexORMPackMixedSizeBilinear(t *testing.T) {
	// 2x1 horizontal gradient [0, 255] for AO, 8x4 uniform for Roughness.
	aoSmall := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	aoSmall.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	aoSmall.SetNRGBA(1, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	roughLarge := tormMakeGray(8, 4, 128)
	metalMed := tormMakeGray(4, 2, 64)

	got, rep, err := PackTexORM(TexORMPackOptions{
		Layout:    TexORMLayoutORM,
		AO:        aoSmall,
		Roughness: roughLarge,
		Metallic:  metalMed,
	})
	if err != nil {
		t.Fatalf("pack mixed sizes: %v", err)
	}
	if rep.Width != 8 || rep.Height != 4 {
		t.Fatalf("expected largest input 8x4, got %dx%d", rep.Width, rep.Height)
	}
	// Left edge should be dark, right edge bright, and intermediate pixels smoothly interpolated.
	leftR := got.NRGBAAt(0, 0).R
	midR := got.NRGBAAt(4, 0).R
	rightR := got.NRGBAAt(7, 0).R
	if !(leftR < midR && midR < rightR) {
		t.Fatalf("expected bilinear gradient left < mid < right, got %d, %d, %d", leftR, midR, rightR)
	}
	if got.NRGBAAt(3, 2).G != 128 || got.NRGBAAt(3, 2).B != 64 {
		t.Fatalf("unexpected G/B channels: %+v", got.NRGBAAt(3, 2))
	}

	// Explicit override dimensions.
	resized, rep2, err := PackTexORM(TexORMPackOptions{
		Layout:    TexORMLayoutORM,
		AO:        aoSmall,
		Roughness: roughLarge,
		Width:     16,
		HeightPx:  12,
	})
	if err != nil {
		t.Fatalf("pack explicit dimensions: %v", err)
	}
	if resized.Bounds().Dx() != 16 || resized.Bounds().Dy() != 12 || rep2.Width != 16 || rep2.Height != 12 {
		t.Fatalf("expected 16x12, got %dx%d (rep %dx%d)", resized.Bounds().Dx(), resized.Bounds().Dy(), rep2.Width, rep2.Height)
	}
}

func TestTexORMPackConstantOnly(t *testing.T) {
	opts := DefaultTexORMPackOptions()
	opts.AOVal = 0.8
	opts.RoughnessVal = 0.4
	opts.MetallicVal = 0.2
	opts.Width = 8
	opts.HeightPx = 8

	got, rep, err := PackTexORM(opts)
	if err != nil {
		t.Fatalf("pack constant-only: %v", err)
	}
	if rep.Width != 8 || rep.Height != 8 {
		t.Fatalf("expected 8x8, got %dx%d", rep.Width, rep.Height)
	}
	wantR := mediatexpack.QuantizeU8(0.8)
	wantG := mediatexpack.QuantizeU8(0.4)
	wantB := mediatexpack.QuantizeU8(0.2)
	p := got.NRGBAAt(4, 4)
	if p != (color.NRGBA{R: wantR, G: wantG, B: wantB, A: 255}) {
		t.Fatalf("constant pixel = %+v, want (%d,%d,%d,255)", p, wantR, wantG, wantB)
	}
	if math.Abs(rep.MeanAO-0.8) > 0.01 || math.Abs(rep.MeanRoughness-0.4) > 0.01 || math.Abs(rep.MeanMetallic-0.2) > 0.01 {
		t.Fatalf("unexpected constant means: %+v", rep)
	}

	// Bare zero-value options default to 256x256, AO=1.0, Roughness=0.5, Metallic=0.0, Height=1.0.
	defImg, defRep, err := PackTexORM(TexORMPackOptions{})
	if err != nil {
		t.Fatalf("pack bare defaults: %v", err)
	}
	if defRep.Width != tormDefaultDim || defRep.Height != tormDefaultDim {
		t.Fatalf("expected default %dx%d, got %dx%d", tormDefaultDim, tormDefaultDim, defRep.Width, defRep.Height)
	}
	dp := defImg.NRGBAAt(0, 0)
	if dp.R != 255 || dp.G != mediatexpack.QuantizeU8(0.5) || dp.B != 0 || dp.A != 255 {
		t.Fatalf("unexpected bare default pixel: %+v", dp)
	}
}

func TestTexORMUnpackRoundTrip(t *testing.T) {
	w, h := 8, 6
	ao := image.NewNRGBA(image.Rect(0, 0, w, h))
	rough := image.NewNRGBA(image.Rect(0, 0, w, h))
	metal := image.NewNRGBA(image.Rect(0, 0, w, h))
	height := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			a := uint8((x*23 + y*11) & 255)
			r := uint8((x*17 + y*29 + 5) & 255)
			m := uint8((x*31 + y*7 + 13) & 255)
			hv := uint8((x*13 + y*19 + 40) & 255)
			ao.SetNRGBA(x, y, color.NRGBA{R: a, G: a, B: a, A: 255})
			rough.SetNRGBA(x, y, color.NRGBA{R: r, G: r, B: r, A: 255})
			metal.SetNRGBA(x, y, color.NRGBA{R: m, G: m, B: m, A: 255})
			height.SetNRGBA(x, y, color.NRGBA{R: hv, G: hv, B: hv, A: 255})
		}
	}

	for _, layout := range []string{TexORMLayoutORM, TexORMLayoutMRA, TexORMLayoutUnityMask} {
		packed, packRep, err := PackTexORM(TexORMPackOptions{
			Layout:    layout,
			AO:        ao,
			Roughness: rough,
			Metallic:  metal,
			Height:    height,
		})
		if err != nil {
			t.Fatalf("pack %s: %v", layout, err)
		}

		unpacked, unpackRep, err := UnpackTexORM(packed, layout, false)
		if err != nil {
			t.Fatalf("unpack %s: %v", layout, err)
		}

		if !bytes.Equal(unpacked["ao"].Pix, ao.Pix) {
			t.Fatalf("%s: unpacked ao mismatch", layout)
		}
		if !bytes.Equal(unpacked["roughness"].Pix, rough.Pix) {
			t.Fatalf("%s: unpacked roughness mismatch", layout)
		}
		if !bytes.Equal(unpacked["metallic"].Pix, metal.Pix) {
			t.Fatalf("%s: unpacked metallic mismatch", layout)
		}
		if !bytes.Equal(unpacked["height"].Pix, height.Pix) {
			t.Fatalf("%s: unpacked height mismatch", layout)
		}
		if layout == TexORMLayoutUnityMask {
			smooth, ok := unpacked["smoothness"]
			if !ok {
				t.Fatalf("unity-mask: expected smoothness channel")
			}
			for y := range h {
				for x := range w {
					wantS := 255 - rough.NRGBAAt(x, y).R
					if gotS := smooth.NRGBAAt(x, y).R; gotS != wantS {
						t.Fatalf("unity-mask smoothness(%d,%d) = %d, want %d", x, y, gotS, wantS)
					}
				}
			}
		}

		if packRep.MeanAO != unpackRep.MeanAO || packRep.MeanRoughness != unpackRep.MeanRoughness ||
			packRep.MeanMetallic != unpackRep.MeanMetallic || packRep.MeanHeight != unpackRep.MeanHeight {
			t.Fatalf("%s: report means mismatch pack=%+v unpack=%+v", layout, packRep, unpackRep)
		}
	}
}

func TestTexORMInvertRoughness(t *testing.T) {
	ao := tormMakeGray(4, 4, 210)
	rough := tormMakeGray(4, 4, 60)
	metal := tormMakeGray(4, 4, 30)

	// Pack ORM with invert-roughness: G should store 255 - 60 = 195.
	ormInv, _, err := PackTexORM(TexORMPackOptions{
		Layout:          TexORMLayoutORM,
		AO:              ao,
		Roughness:       rough,
		Metallic:        metal,
		InvertRoughness: true,
	})
	if err != nil {
		t.Fatalf("pack orm invert: %v", err)
	}
	if g := ormInv.NRGBAAt(0, 0).G; g != 195 {
		t.Fatalf("orm invert G = %d, want 195", g)
	}

	// Unpack with invert-roughness restores original 60.
	ch, _, err := UnpackTexORM(ormInv, TexORMLayoutORM, true)
	if err != nil {
		t.Fatalf("unpack orm invert: %v", err)
	}
	if r := ch["roughness"].NRGBAAt(0, 0).R; r != 60 {
		t.Fatalf("unpack orm invert roughness = %d, want 60", r)
	}

	// Pack unity-mask with invert-roughness (input is already smoothness): A should store 60 directly.
	unityInv, _, err := PackTexORM(TexORMPackOptions{
		Layout:          TexORMLayoutUnityMask,
		AO:              ao,
		Roughness:       rough,
		Metallic:        metal,
		InvertRoughness: true,
	})
	if err != nil {
		t.Fatalf("pack unity-mask invert: %v", err)
	}
	if a := unityInv.NRGBAAt(0, 0).A; a != 60 {
		t.Fatalf("unity-mask invert A = %d, want 60", a)
	}
}

func TestTexORMDeterminism(t *testing.T) {
	ao := tormMakeGray(8, 8, 190)
	rough := tormMakeGray(4, 4, 110)
	metal := tormMakeGray(8, 8, 25)
	opts := TexORMPackOptions{
		Layout:    TexORMLayoutUnityMask,
		AO:        ao,
		Roughness: rough,
		Metallic:  metal,
	}

	a, repA, err := PackTexORM(opts)
	if err != nil {
		t.Fatalf("pack 1: %v", err)
	}
	b, repB, err := PackTexORM(opts)
	if err != nil {
		t.Fatalf("pack 2: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("non-deterministic pack pixels")
	}
	if repA.MeanAO != repB.MeanAO || repA.MeanRoughness != repB.MeanRoughness || repA.MeanMetallic != repB.MeanMetallic {
		t.Fatalf("non-deterministic pack report: %+v != %+v", repA, repB)
	}
}

func TestTexORMInvalidOptions(t *testing.T) {
	valid := tormMakeGray(4, 4, 128)

	if _, _, err := UnpackTexORM(nil, TexORMLayoutORM, false); err == nil {
		t.Errorf("expected error for nil unpack image")
	}
	if _, _, err := UnpackTexORM(valid, "bad-layout", false); err == nil {
		t.Errorf("expected error for invalid unpack layout")
	}

	cases := []struct {
		name string
		opts TexORMPackOptions
	}{
		{"badLayout", TexORMPackOptions{Layout: "invalid"}},
		{"aoNeg", TexORMPackOptions{AOVal: -0.1, AOValSet: true}},
		{"aoHigh", TexORMPackOptions{AOVal: 1.5, AOValSet: true}},
		{"roughNaN", TexORMPackOptions{RoughnessVal: math.NaN(), RoughnessValSet: true}},
		{"metalNeg", TexORMPackOptions{MetallicVal: -0.5, MetallicValSet: true}},
		{"heightHigh", TexORMPackOptions{HeightVal: 2.0, HeightValSet: true}},
		{"negWidth", TexORMPackOptions{Width: -1}},
		{"negHeight", TexORMPackOptions{HeightPx: -1}},
		{"hugeWidth", TexORMPackOptions{Width: tormMaxDim + 1}},
	}
	for _, tc := range cases {
		if _, _, err := PackTexORM(tc.opts); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}
}

func TestTexORMFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	aoPath := filepath.Join(dir, "ao.png")
	roughPath := filepath.Join(dir, "rough.png")
	metalPath := filepath.Join(dir, "metal.png")
	packedPath := filepath.Join(dir, "packed.png")
	unpackDir := filepath.Join(dir, "unpacked")

	if err := mediaexr.WritePNG(aoPath, tormMakeGray(8, 8, 220)); err != nil {
		t.Fatal(err)
	}
	if err := mediaexr.WritePNG(roughPath, tormMakeGray(8, 8, 90)); err != nil {
		t.Fatal(err)
	}
	if err := mediaexr.WritePNG(metalPath, tormMakeGray(8, 8, 40)); err != nil {
		t.Fatal(err)
	}

	packRep, err := PackTexORMFile(TexORMPackFileOptions{
		Layout:        TexORMLayoutORM,
		AOPath:        aoPath,
		RoughnessPath: roughPath,
		MetallicPath:  metalPath,
		OutPath:       packedPath,
	})
	if err != nil {
		t.Fatalf("PackTexORMFile: %v", err)
	}
	if packRep.Output != packedPath || len(packRep.Files) != 1 || packRep.Width != 8 || packRep.Height != 8 {
		t.Fatalf("unexpected pack file report: %+v", packRep)
	}

	unpackRep, err := UnpackTexORMFile(packedPath, unpackDir, TexORMLayoutORM, false)
	if err != nil {
		t.Fatalf("UnpackTexORMFile: %v", err)
	}
	if unpackRep.Input != packedPath || unpackRep.OutDir != unpackDir || len(unpackRep.Files) != 4 {
		t.Fatalf("unexpected unpack file report: %+v", unpackRep)
	}
	for _, name := range []string{"ao.png", "roughness.png", "metallic.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(unpackDir, name)); err != nil {
			t.Fatalf("expected unpacked file %s: %v", name, err)
		}
	}
}
