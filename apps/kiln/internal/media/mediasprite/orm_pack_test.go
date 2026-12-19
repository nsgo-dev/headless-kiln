package mediasprite

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func ormpTestSolidGray(w, h int, v uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func ormpTestGradGray(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(math.Round(float64(x) / float64(max(1, w-1)) * 255.0))
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func ormpAssertNearU8(t *testing.T, label string, got, want, tol uint8) {
	t.Helper()
	diff := int(got) - int(want)
	if diff < 0 {
		diff = -diff
	}
	if diff > int(tol) {
		t.Fatalf("%s: got %d, want %d (±%d)", label, got, want, tol)
	}
}

func TestORMPackGLTFAndUnityHDRP(t *testing.T) {
	ao := ormpTestSolidGray(16, 16, 204)        // 0.8
	roughness := ormpTestSolidGray(16, 16, 102) // 0.4
	metallic := ormpTestSolidGray(16, 16, 51)   // 0.2

	// glTF ORM: R=AO(204), G=Roughness(102), B=Metallic(51), A=255
	gltfImg, gltfRep, err := PackORM(ORMPackOptions{
		Preset:    ORMPresetGLTF,
		AO:        ao,
		Roughness: roughness,
		Metallic:  metallic,
	})
	if err != nil {
		t.Fatalf("PackORM(gltf): %v", err)
	}
	if gltfRep.Mode != "pack" || gltfRep.Preset != "gltf" || gltfRep.Width != 16 || gltfRep.Height != 16 {
		t.Fatalf("unexpected gltf report: %+v", gltfRep)
	}
	p := gltfImg.NRGBAAt(8, 8)
	ormpAssertNearU8(t, "gltf.R (AO)", p.R, 204, 1)
	ormpAssertNearU8(t, "gltf.G (Roughness)", p.G, 102, 1)
	ormpAssertNearU8(t, "gltf.B (Metallic)", p.B, 51, 1)
	if p.A != 255 {
		t.Fatalf("gltf.A = %d, want 255", p.A)
	}

	// Unity HDRP MaskMap: R=Metallic(51), G=AO(204), B=Detail(255), A=Smoothness=1-0.4=0.6(153)
	hdrpImg, hdrpRep, err := PackORM(ORMPackOptions{
		Preset:    ORMPresetUnityHDRP,
		AO:        ao,
		Roughness: roughness,
		Metallic:  metallic,
	})
	if err != nil {
		t.Fatalf("PackORM(unity-hdrp): %v", err)
	}
	if hdrpRep.Preset != "unity-hdrp" {
		t.Fatalf("unexpected hdrp report: %+v", hdrpRep)
	}
	hp := hdrpImg.NRGBAAt(8, 8)
	ormpAssertNearU8(t, "hdrp.R (Metallic)", hp.R, 51, 1)
	ormpAssertNearU8(t, "hdrp.G (AO)", hp.G, 204, 1)
	if hp.B != 255 {
		t.Fatalf("hdrp.B (Detail default) = %d, want 255", hp.B)
	}
	ormpAssertNearU8(t, "hdrp.A (Smoothness=1-Roughness)", hp.A, 153, 1)

	// Smoothness input auto-inverted to Roughness in glTF preset.
	smoothness := ormpTestSolidGray(16, 16, 153) // 0.6 -> roughness 0.4 (102)
	gltfSmooth, _, err := PackORM(ORMPackOptions{
		Preset:     ORMPresetGLTF,
		AO:         ao,
		Smoothness: smoothness,
		Metallic:   metallic,
	})
	if err != nil {
		t.Fatalf("PackORM(gltf smoothness): %v", err)
	}
	ormpAssertNearU8(t, "gltf smoothness->roughness G", gltfSmooth.NRGBAAt(4, 4).G, 102, 1)
}

func TestORMPackOtherPresets(t *testing.T) {
	ao := ormpTestSolidGray(8, 8, 204)
	rough := ormpTestSolidGray(8, 8, 102)
	metal := ormpTestSolidGray(8, 8, 51)

	// Unity URP: RGB=Metallic, A=Smoothness(1-Roughness)
	urpImg, _, err := PackORM(ORMPackOptions{
		Preset:    ORMPresetUnityURP,
		Metallic:  metal,
		Roughness: rough,
	})
	if err != nil {
		t.Fatalf("PackORM(unity-urp): %v", err)
	}
	up := urpImg.NRGBAAt(2, 2)
	ormpAssertNearU8(t, "urp.R", up.R, 51, 1)
	ormpAssertNearU8(t, "urp.G", up.G, 51, 1)
	ormpAssertNearU8(t, "urp.B", up.B, 51, 1)
	ormpAssertNearU8(t, "urp.A", up.A, 153, 1)

	// MRAO: R=Metallic, G=Roughness, B=AO, A=255
	mraoImg, _, err := PackORM(ORMPackOptions{
		Preset:    ORMPresetMRAO,
		Metallic:  metal,
		Roughness: rough,
		AO:        ao,
	})
	if err != nil {
		t.Fatalf("PackORM(mrao): %v", err)
	}
	mp := mraoImg.NRGBAAt(2, 2)
	ormpAssertNearU8(t, "mrao.R", mp.R, 51, 1)
	ormpAssertNearU8(t, "mrao.G", mp.G, 102, 1)
	ormpAssertNearU8(t, "mrao.B", mp.B, 204, 1)
	if mp.A != 255 {
		t.Fatalf("mrao.A = %d, want 255", mp.A)
	}

	// Albedo+Alpha
	albedo := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			albedo.SetNRGBA(x, y, color.NRGBA{R: 180, G: 90, B: 45, A: 255})
		}
	}
	alpha := ormpTestSolidGray(8, 8, 128)
	aaImg, _, err := PackORM(ORMPackOptions{
		Preset: ORMPresetAlbedoAlpha,
		Albedo: albedo,
		Alpha:  alpha,
	})
	if err != nil {
		t.Fatalf("PackORM(albedo-alpha): %v", err)
	}
	ap := aaImg.NRGBAAt(3, 3)
	if ap != (color.NRGBA{R: 180, G: 90, B: 45, A: 128}) {
		t.Fatalf("albedo-alpha pixel = %+v, want {180 90 45 128}", ap)
	}

	// Custom preset with inverted channel and constant
	custImg, _, err := PackORM(ORMPackOptions{
		Preset:  ORMPresetCustom,
		CustomR: &ORMCustomChannel{Source: "ao", Image: ao},
		CustomG: &ORMCustomChannel{Source: "inv:roughness", Image: rough, Invert: true},
		CustomB: &ORMCustomChannel{Source: "0.25", Constant: 0.25},
		CustomA: &ORMCustomChannel{Source: "1.0", Constant: 1.0},
	})
	if err != nil {
		t.Fatalf("PackORM(custom): %v", err)
	}
	cp := custImg.NRGBAAt(1, 1)
	ormpAssertNearU8(t, "custom.R", cp.R, 204, 1)
	ormpAssertNearU8(t, "custom.G", cp.G, 153, 1)
	ormpAssertNearU8(t, "custom.B", cp.B, 64, 1)
	if cp.A != 255 {
		t.Fatalf("custom.A = %d, want 255", cp.A)
	}
}

func TestORMPackMixedResolutions(t *testing.T) {
	ao32 := ormpTestGradGray(32, 32)
	rough64 := ormpTestSolidGray(64, 64, 102)

	packed, rep, err := PackORM(ORMPackOptions{
		Preset:    ORMPresetGLTF,
		AO:        ao32,
		Roughness: rough64,
	})
	if err != nil {
		t.Fatalf("PackORM mixed sizes: %v", err)
	}
	if packed.Bounds().Dx() != 64 || packed.Bounds().Dy() != 64 {
		t.Fatalf("packed size = %dx%d, want 64x64", packed.Bounds().Dx(), packed.Bounds().Dy())
	}
	if rep.Width != 64 || rep.Height != 64 {
		t.Fatalf("report size = %dx%d, want 64x64", rep.Width, rep.Height)
	}
	// Check gradient endpoints and midpoint resampled smoothly.
	if left := packed.NRGBAAt(0, 32).R; left > 8 {
		t.Fatalf("resampled gradient left = %d, want near 0", left)
	}
	if mid := packed.NRGBAAt(32, 32).R; mid < 118 || mid > 138 {
		t.Fatalf("resampled gradient mid = %d, want near 128", mid)
	}
	if right := packed.NRGBAAt(63, 32).R; right < 247 {
		t.Fatalf("resampled gradient right = %d, want near 255", right)
	}
	if g := packed.NRGBAAt(32, 32).G; g != 102 {
		t.Fatalf("roughness G = %d, want 102", g)
	}
}

func TestORMPackUnpackRoundTrip(t *testing.T) {
	ao := ormpTestGradGray(16, 16)
	rough := ormpTestSolidGray(16, 16, 102)
	metal := ormpTestSolidGray(16, 16, 51)
	detail := ormpTestSolidGray(16, 16, 200)

	// glTF pack -> unpack
	packedGLTF, _, err := PackORM(ORMPackOptions{
		Preset:    ORMPresetGLTF,
		AO:        ao,
		Roughness: rough,
		Metallic:  metal,
	})
	if err != nil {
		t.Fatalf("PackORM(gltf): %v", err)
	}
	maps, order, rep, err := UnpackORM(packedGLTF, ORMUnpackOptions{Preset: ORMPresetGLTF})
	if err != nil {
		t.Fatalf("UnpackORM(gltf): %v", err)
	}
	if rep.Mode != "unpack" || len(order) != 3 {
		t.Fatalf("unexpected unpack gltf report/order: %+v %v", rep, order)
	}
	for y := range 16 {
		for x := range 16 {
			ormpAssertNearU8(t, "ao roundtrip", maps["ao.png"].NRGBAAt(x, y).R, ao.NRGBAAt(x, y).R, 1)
			ormpAssertNearU8(t, "roughness roundtrip", maps["roughness.png"].NRGBAAt(x, y).R, 102, 1)
			ormpAssertNearU8(t, "metallic roundtrip", maps["metallic.png"].NRGBAAt(x, y).R, 51, 1)
		}
	}

	// Unity HDRP pack -> unpack with EmitRoughness
	packedHDRP, _, err := PackORM(ORMPackOptions{
		Preset:    ORMPresetUnityHDRP,
		AO:        ao,
		Roughness: rough,
		Metallic:  metal,
		Detail:    detail,
	})
	if err != nil {
		t.Fatalf("PackORM(unity-hdrp): %v", err)
	}
	hMaps, hOrder, _, err := UnpackORM(packedHDRP, ORMUnpackOptions{
		Preset:        ORMPresetUnityHDRP,
		EmitRoughness: true,
	})
	if err != nil {
		t.Fatalf("UnpackORM(unity-hdrp): %v", err)
	}
	if len(hOrder) != 5 {
		t.Fatalf("hdrp unpack with EmitRoughness got %d files (%v), want 5", len(hOrder), hOrder)
	}
	ormpAssertNearU8(t, "hdrp metallic", hMaps["metallic.png"].NRGBAAt(4, 4).R, 51, 1)
	ormpAssertNearU8(t, "hdrp ao", hMaps["ao.png"].NRGBAAt(4, 4).R, ao.NRGBAAt(4, 4).R, 1)
	ormpAssertNearU8(t, "hdrp detail", hMaps["detail.png"].NRGBAAt(4, 4).R, 200, 1)
	ormpAssertNearU8(t, "hdrp smoothness", hMaps["smoothness.png"].NRGBAAt(4, 4).R, 153, 1)
	ormpAssertNearU8(t, "hdrp roughness inverted", hMaps["roughness.png"].NRGBAAt(4, 4).R, 102, 1)
}

func TestORMPackDeterminism(t *testing.T) {
	ao := ormpTestGradGray(32, 32)
	rough := ormpTestSolidGray(16, 16, 102)
	metal := ormpTestSolidGray(32, 32, 51)

	opts := ORMPackOptions{
		Preset:    ORMPresetUnityHDRP,
		AO:        ao,
		Roughness: rough,
		Metallic:  metal,
	}
	img1, _, err := PackORM(opts)
	if err != nil {
		t.Fatalf("PackORM run 1: %v", err)
	}
	img2, _, err := PackORM(opts)
	if err != nil {
		t.Fatalf("PackORM run 2: %v", err)
	}

	var b1, b2 bytes.Buffer
	if err := mediaexr.EncodePNG(&b1, img1); err != nil {
		t.Fatalf("encode 1: %v", err)
	}
	if err := mediaexr.EncodePNG(&b2, img2); err != nil {
		t.Fatalf("encode 2: %v", err)
	}
	if !bytes.Equal(b1.Bytes(), b2.Bytes()) {
		t.Fatalf("packed PNG bytes are not deterministic")
	}
}

func TestORMPackCustomExprParse(t *testing.T) {
	p, c, isC, inv, err := ParseORMCustomExpr("inv:rough.png")
	if err != nil || isC || !inv || p != "rough.png" || c != 0 {
		t.Fatalf("ParseORMCustomExpr(inv:rough.png) = (%q, %v, %v, %v, %v)", p, c, isC, inv, err)
	}
	_, c, isC, inv, err = ParseORMCustomExpr("0.75")
	if err != nil || !isC || inv || c != 0.75 {
		t.Fatalf("ParseORMCustomExpr(0.75) = (%v, %v, %v, %v)", c, isC, inv, err)
	}
	if _, _, _, _, err := ParseORMCustomExpr("1.5"); err == nil {
		t.Fatalf("expected error for out-of-range constant 1.5")
	}
}
