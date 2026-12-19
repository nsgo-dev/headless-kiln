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

func nrmdTestEncode(nx, ny, nz float64, alpha uint8) color.NRGBA {
	v := nrmdNormalize(nrmdVec3{x: nx, y: ny, z: nz})
	return color.NRGBA{
		R: nrmdToU8(v.x*0.5 + 0.5),
		G: nrmdToU8(v.y*0.5 + 0.5),
		B: nrmdToU8(v.z*0.5 + 0.5),
		A: alpha,
	}
}

func nrmdTestSolid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestNormDetailParseAndListModes(t *testing.T) {
	modes := NormDetailBlendModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d", len(modes))
	}
	for _, m := range modes {
		got, err := ParseNormDetailBlendMode(string(m))
		if err != nil || got != m {
			t.Fatalf("ParseNormDetailBlendMode(%q) = %q, %v", m, got, err)
		}
	}
	if got, err := ParseNormDetailBlendMode("  RNM "); err != nil || got != NormDetailRNM {
		t.Fatalf("expected case-insensitive rnm, got %q, %v", got, err)
	}
	if _, err := ParseNormDetailBlendMode("overlay"); err == nil {
		t.Fatalf("expected error for unknown mode")
	}
}

func TestNormDetailZeroStrengthIdentityAllModes(t *testing.T) {
	baseCol := nrmdTestEncode(0.4, -0.3, 0.866, 173)
	detailCol := nrmdTestEncode(-0.5, 0.5, 0.707, 255)
	base := nrmdTestSolid(8, 8, baseCol)
	detail := nrmdTestSolid(4, 4, detailCol)

	for _, mode := range NormDetailBlendModes() {
		opts := DefaultNormDetailOptions()
		opts.Mode = mode
		opts.Strength = 0
		opts.StrengthSet = true

		out, rep, err := CombineDetailNormal(base, detail, opts)
		if err != nil {
			t.Fatalf("mode %s: %v", mode, err)
		}
		if rep.MeanAngularDeviationDeg > 1e-4 {
			t.Fatalf("mode %s: expected 0 deviation at strength 0, got %v", mode, rep.MeanAngularDeviationDeg)
		}
		got := out.NRGBAAt(3, 3)
		if got.A != 173 {
			t.Fatalf("mode %s: alpha = %d, want 173", mode, got.A)
		}
		if math.Abs(float64(got.R)-float64(baseCol.R)) > 1 ||
			math.Abs(float64(got.G)-float64(baseCol.G)) > 1 ||
			math.Abs(float64(got.B)-float64(baseCol.B)) > 1 {
			t.Fatalf("mode %s: pixel = %+v, want near %+v", mode, got, baseCol)
		}
	}
}

func TestNormDetailBlendModesMath(t *testing.T) {
	baseCol := nrmdTestEncode(0.4, 0.2, 0.8944, 210)
	detailCol := nrmdTestEncode(-0.3, 0.4, 0.866, 255)
	base := nrmdTestSolid(8, 8, baseCol)
	detail := nrmdTestSolid(8, 8, detailCol)

	// Decode exact quantized inputs to verify RNM formula precisely.
	n1 := nrmdDecodeNormal(baseCol.R, baseCol.G, baseCol.B, false)
	n2 := nrmdDecodeNormal(detailCol.R, detailCol.G, detailCol.B, false)
	tv := nrmdVec3{n1.x, n1.y, n1.z + 1.0}
	uv := nrmdVec3{-n2.x, -n2.y, n2.z}
	dot := tv.x*uv.x + tv.y*uv.y + tv.z*uv.z
	wantRNM := nrmdNormalize(nrmdVec3{
		x: tv.x*dot - uv.x*tv.z,
		y: tv.y*dot - uv.y*tv.z,
		z: tv.z*dot - uv.z*tv.z,
	})

	results := make(map[NormDetailBlendMode]color.NRGBA)
	for _, mode := range NormDetailBlendModes() {
		opts := DefaultNormDetailOptions()
		opts.Mode = mode
		opts.ScaleX = 1.0
		opts.ScaleY = 1.0

		out, rep, err := CombineDetailNormal(base, detail, opts)
		if err != nil {
			t.Fatalf("mode %s: %v", mode, err)
		}
		if rep.MeanAngularDeviationDeg <= 1.0 {
			t.Fatalf("mode %s: expected noticeable angular deviation, got %v", mode, rep.MeanAngularDeviationDeg)
		}
		p := out.NRGBAAt(4, 4)
		if p.B < 128 {
			t.Fatalf("mode %s: expected z > 0 (B >= 128), got %d", mode, p.B)
		}
		if p.A != 210 {
			t.Fatalf("mode %s: expected alpha 210, got %d", mode, p.A)
		}
		results[mode] = p
	}

	gotRNM := results[NormDetailRNM]
	if math.Abs(float64(gotRNM.R)-float64(nrmdToU8(wantRNM.x*0.5+0.5))) > 1 ||
		math.Abs(float64(gotRNM.G)-float64(nrmdToU8(wantRNM.y*0.5+0.5))) > 1 ||
		math.Abs(float64(gotRNM.B)-float64(nrmdToU8(wantRNM.z*0.5+0.5))) > 1 {
		t.Fatalf("RNM mismatch: got %+v, want near (%d,%d,%d)",
			gotRNM, nrmdToU8(wantRNM.x*0.5+0.5), nrmdToU8(wantRNM.y*0.5+0.5), nrmdToU8(wantRNM.z*0.5+0.5))
	}
}

func TestNormDetailTilingScaleAndOffset(t *testing.T) {
	flat := color.NRGBA{R: 128, G: 128, B: 255, A: 255}
	tilted := nrmdTestEncode(0.6, 0.0, 0.8, 255)

	base := nrmdTestSolid(16, 16, flat)
	// Detail map: left half flat, right half tilted.
	detail := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			if x < 4 {
				detail.SetNRGBA(x, y, flat)
			} else {
				detail.SetNRGBA(x, y, tilted)
			}
		}
	}

	opts := DefaultNormDetailOptions()
	opts.ScaleX = 2.0
	opts.ScaleY = 1.0
	out, _, err := CombineDetailNormal(base, detail, opts)
	if err != nil {
		t.Fatalf("CombineDetailNormal: %v", err)
	}
	// With scaleX=2 on width 16:
	// [0..3] -> u in [0, 0.5) -> flat
	// [4..7] -> u in [0.5, 1) -> tilted
	// [8..11] -> wrapped u in [0, 0.5) -> flat
	// [12..15] -> wrapped u in [0.5, 1) -> tilted
	if out.NRGBAAt(1, 4).R > 140 || out.NRGBAAt(9, 4).R > 140 {
		t.Fatalf("expected flat bands at x=1 and x=9, got R=%d and R=%d", out.NRGBAAt(1, 4).R, out.NRGBAAt(9, 4).R)
	}
	if out.NRGBAAt(5, 4).R < 180 || out.NRGBAAt(13, 4).R < 180 {
		t.Fatalf("expected tilted bands at x=5 and x=13, got R=%d and R=%d", out.NRGBAAt(5, 4).R, out.NRGBAAt(13, 4).R)
	}

	// OffsetX = 0.5 should invert the flat and tilted bands.
	opts.OffsetX = 0.5
	shifted, _, err := CombineDetailNormal(base, detail, opts)
	if err != nil {
		t.Fatalf("CombineDetailNormal offset: %v", err)
	}
	if shifted.NRGBAAt(1, 4).R < 180 || shifted.NRGBAAt(5, 4).R > 140 {
		t.Fatalf("expected offset 0.5 to swap bands, got x=1 R=%d, x=5 R=%d", shifted.NRGBAAt(1, 4).R, shifted.NRGBAAt(5, 4).R)
	}
}

func TestNormDetailMaskModulation(t *testing.T) {
	baseCol := color.NRGBA{R: 128, G: 128, B: 255, A: 255}
	detailCol := nrmdTestEncode(0.6, 0.0, 0.8, 255)
	base := nrmdTestSolid(16, 8, baseCol)
	detail := nrmdTestSolid(4, 4, detailCol)

	mask := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	for y := range 8 {
		for x := range 16 {
			if x < 8 {
				mask.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			} else {
				mask.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}

	opts := DefaultNormDetailOptions()
	opts.Mask = mask
	out, _, err := CombineDetailNormal(base, detail, opts)
	if err != nil {
		t.Fatalf("CombineDetailNormal masked: %v", err)
	}
	if out.NRGBAAt(2, 4).R != 128 {
		t.Fatalf("masked-out pixel R = %d, want 128", out.NRGBAAt(2, 4).R)
	}
	if out.NRGBAAt(12, 4).R < 190 {
		t.Fatalf("masked-in pixel R = %d, want >= 190", out.NRGBAAt(12, 4).R)
	}
}

func TestNormDetailDirectXFlips(t *testing.T) {
	flat := color.NRGBA{R: 128, G: 128, B: 255, A: 255}
	// OpenGL +Y normal (G > 128).
	posY := nrmdTestEncode(0.0, 0.5, 0.866, 255)

	base := nrmdTestSolid(4, 4, flat)
	detail := nrmdTestSolid(4, 4, posY)

	optsGL := DefaultNormDetailOptions()
	outGL, _, err := CombineDetailNormal(base, detail, optsGL)
	if err != nil {
		t.Fatalf("GL: %v", err)
	}
	if outGL.NRGBAAt(1, 1).G <= 150 {
		t.Fatalf("expected GL G > 150, got %d", outGL.NRGBAAt(1, 1).G)
	}

	// Flip detail Y on decode -> should yield -Y in GL output (G < 100).
	optsDXDetail := DefaultNormDetailOptions()
	optsDXDetail.DirectXDetail = true
	outDXDetail, _, err := CombineDetailNormal(base, detail, optsDXDetail)
	if err != nil {
		t.Fatalf("DX detail: %v", err)
	}
	if outDXDetail.NRGBAAt(1, 1).G >= 100 {
		t.Fatalf("expected DirectXDetail G < 100, got %d", outDXDetail.NRGBAAt(1, 1).G)
	}

	// Flip both detail and output -> round-trips back to G > 150.
	optsBoth := DefaultNormDetailOptions()
	optsBoth.DirectXDetail = true
	optsBoth.DirectXOut = true
	outBoth, _, err := CombineDetailNormal(base, detail, optsBoth)
	if err != nil {
		t.Fatalf("DX detail+out: %v", err)
	}
	if outBoth.NRGBAAt(1, 1).G <= 150 {
		t.Fatalf("expected DirectXDetail+DirectXOut G > 150, got %d", outBoth.NRGBAAt(1, 1).G)
	}
}

func TestNormDetailFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.png")
	detailPath := filepath.Join(dir, "detail.png")
	maskPath := filepath.Join(dir, "mask.png")
	out1 := filepath.Join(dir, "out1.png")
	out2 := filepath.Join(dir, "out2.png")

	if err := mediaexr.WritePNG(basePath, nrmdTestSolid(12, 10, nrmdTestEncode(0.2, -0.1, 0.97, 200))); err != nil {
		t.Fatal(err)
	}
	if err := mediaexr.WritePNG(detailPath, nrmdTestSolid(6, 6, nrmdTestEncode(-0.3, 0.3, 0.9, 255))); err != nil {
		t.Fatal(err)
	}
	if err := mediaexr.WritePNG(maskPath, nrmdTestSolid(6, 5, color.NRGBA{R: 128, G: 128, B: 128, A: 255})); err != nil {
		t.Fatal(err)
	}

	opts := DefaultNormDetailOptions()
	opts.MaskPath = maskPath
	rep1, err := CombineDetailNormalFile(basePath, detailPath, out1, opts)
	if err != nil {
		t.Fatalf("CombineDetailNormalFile 1: %v", err)
	}
	rep2, err := CombineDetailNormalFile(basePath, detailPath, out2, opts)
	if err != nil {
		t.Fatalf("CombineDetailNormalFile 2: %v", err)
	}
	if rep1.BaseWidth != 12 || rep1.BaseHeight != 10 || rep1.DetailWidth != 6 || rep1.DetailHeight != 6 {
		t.Fatalf("unexpected report dimensions: %+v", rep1)
	}
	if rep1.MeanAngularDeviationDeg != rep2.MeanAngularDeviationDeg {
		t.Fatalf("non-deterministic deviation: %v vs %v", rep1.MeanAngularDeviationDeg, rep2.MeanAngularDeviationDeg)
	}

	img1, err := nrmdDecodeFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	img2, err := nrmdDecodeFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(InternalToNRGBA(img1).Pix, InternalToNRGBA(img2).Pix) {
		t.Fatalf("expected deterministic byte-identical output")
	}
}

func TestNormDetailValidationErrors(t *testing.T) {
	flat := nrmdTestSolid(4, 4, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
	if _, _, err := CombineDetailNormal(nil, flat, DefaultNormDetailOptions()); err == nil {
		t.Fatal("expected error for nil base")
	}
	if _, _, err := CombineDetailNormal(flat, nil, DefaultNormDetailOptions()); err == nil {
		t.Fatal("expected error for nil detail")
	}
	badMode := DefaultNormDetailOptions()
	badMode.Mode = "bogus"
	if _, _, err := CombineDetailNormal(flat, flat, badMode); err == nil {
		t.Fatal("expected error for unknown mode")
	}
	badStrength := DefaultNormDetailOptions()
	badStrength.Strength = -0.5
	if _, _, err := CombineDetailNormal(flat, flat, badStrength); err == nil {
		t.Fatal("expected error for negative strength")
	}
	badScale := DefaultNormDetailOptions()
	badScale.ScaleX = -2.0
	if _, _, err := CombineDetailNormal(flat, flat, badScale); err == nil {
		t.Fatal("expected error for negative scaleX")
	}
	badOffset := DefaultNormDetailOptions()
	badOffset.OffsetX = math.NaN()
	if _, _, err := CombineDetailNormal(flat, flat, badOffset); err == nil {
		t.Fatal("expected error for NaN offsetX")
	}
	if _, err := CombineDetailNormalFile("a.png", "b.png", "out.jpg", DefaultNormDetailOptions()); err == nil {
		t.Fatal("expected error for non-png output")
	}
}
