package mediatexpixelscale

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"
)

func tnblMakeSolidNormal(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func tnblMakeGradientNormal(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			nx := (float64(x)/float64(max(1, w-1)) - 0.5) * 0.9
			ny := (float64(y)/float64(max(1, h-1)) - 0.5) * 0.9
			nz := math.Sqrt(math.Max(0.01, 1.0-nx*nx-ny*ny))
			img.SetNRGBA(x, y, color.NRGBA{
				R: tnblToU8(nx*0.5 + 0.5),
				G: tnblToU8(ny*0.5 + 0.5),
				B: tnblToU8(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tnblCheckUnitAndPositiveZ(t *testing.T, img *image.NRGBA) {
	t.Helper()
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			if c.B < 128 {
				t.Fatalf("pixel (%d,%d) has B=%d < 128: %+v", x, y, c.B, c)
			}
			if c.A != 255 {
				t.Fatalf("pixel (%d,%d) has A=%d != 255", x, y, c.A)
			}
			nx := (float64(c.R)/255.0)*2.0 - 1.0
			ny := (float64(c.G)/255.0)*2.0 - 1.0
			nz := (float64(c.B)/255.0)*2.0 - 1.0
			length := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if math.Abs(length-1.0) > 0.03 {
				t.Fatalf("pixel (%d,%d) normal length %.4f not unit (rgb=%d,%d,%d)", x, y, length, c.R, c.G, c.B)
			}
		}
	}
}

func tnblDiffU8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func TestTexNormalBlendAllMethodsAndUnitNormals(t *testing.T) {
	base := tnblMakeGradientNormal(16, 16)
	detail := tnblMakeSolidNormal(16, 16, color.NRGBA{R: 180, G: 96, B: 235, A: 255})

	methods := []string{
		TexNormalBlendMethodRNM,
		TexNormalBlendMethodWhiteout,
		TexNormalBlendMethodUDN,
		TexNormalBlendMethodLinear,
	}

	results := make(map[string]*image.NRGBA, len(methods))
	for _, method := range methods {
		opts := DefaultTexNormalBlendOptions()
		opts.Method = method
		out, rep, err := BlendTexNormals(base, detail, nil, opts)
		if err != nil {
			t.Fatalf("method %s: %v", method, err)
		}
		if rep.Width != 16 || rep.Height != 16 || rep.Method != method {
			t.Fatalf("method %s: unexpected report %+v", method, rep)
		}
		if rep.MeanZ <= 0 || rep.MeanZ > 1.0 {
			t.Fatalf("method %s: MeanZ out of range: %f", method, rep.MeanZ)
		}
		if rep.MeanTiltDeg <= 0 || rep.MeanTiltDeg >= 90 {
			t.Fatalf("method %s: MeanTiltDeg out of range: %f", method, rep.MeanTiltDeg)
		}
		tnblCheckUnitAndPositiveZ(t, out)
		results[method] = out
	}

	// RNM and linear should produce distinct results on tilted base + detail.
	if bytes.Equal(results[TexNormalBlendMethodRNM].Pix, results[TexNormalBlendMethodLinear].Pix) {
		t.Fatalf("expected rnm and linear to differ")
	}
}

func TestTexNormalBlendFlatDetailIdentity(t *testing.T) {
	base := tnblMakeGradientNormal(16, 16)
	flat := tnblMakeSolidNormal(16, 16, color.NRGBA{R: 128, G: 128, B: 255, A: 255})

	for _, method := range []string{
		TexNormalBlendMethodRNM,
		TexNormalBlendMethodWhiteout,
		TexNormalBlendMethodUDN,
	} {
		opts := DefaultTexNormalBlendOptions()
		opts.Method = method
		out, _, err := BlendTexNormals(base, flat, nil, opts)
		if err != nil {
			t.Fatalf("method %s: %v", method, err)
		}
		tnblCheckUnitAndPositiveZ(t, out)
		for y := range 16 {
			for x := range 16 {
				bc := base.NRGBAAt(x, y)
				oc := out.NRGBAAt(x, y)
				if tnblDiffU8(bc.R, oc.R) > 2 || tnblDiffU8(bc.G, oc.G) > 2 || tnblDiffU8(bc.B, oc.B) > 2 {
					t.Fatalf("method %s flat detail altered pixel (%d,%d): base=%+v out=%+v", method, x, y, bc, oc)
				}
			}
		}
	}
}

func TestTexNormalBlendZeroDetailStrengthInvariant(t *testing.T) {
	base := tnblMakeGradientNormal(12, 12)
	detail := tnblMakeSolidNormal(12, 12, color.NRGBA{R: 220, G: 60, B: 200, A: 255})

	for _, method := range []string{
		TexNormalBlendMethodRNM,
		TexNormalBlendMethodWhiteout,
		TexNormalBlendMethodUDN,
		TexNormalBlendMethodLinear,
	} {
		opts := DefaultTexNormalBlendOptions()
		opts.Method = method
		opts.DetailStrength = 0
		out, _, err := BlendTexNormals(base, detail, nil, opts)
		if err != nil {
			t.Fatalf("method %s: %v", method, err)
		}
		for y := range 12 {
			for x := range 12 {
				bc := base.NRGBAAt(x, y)
				oc := out.NRGBAAt(x, y)
				if tnblDiffU8(bc.R, oc.R) > 1 || tnblDiffU8(bc.G, oc.G) > 1 || tnblDiffU8(bc.B, oc.B) > 1 {
					t.Fatalf("method %s DetailStrength=0 altered pixel (%d,%d): base=%+v out=%+v", method, x, y, bc, oc)
				}
			}
		}
	}
}

func TestTexNormalBlendDetailTileWraps(t *testing.T) {
	base := tnblMakeSolidNormal(16, 16, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
	detail := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			if x < 4 {
				detail.SetNRGBA(x, y, color.NRGBA{R: 190, G: 128, B: 220, A: 255})
			} else {
				detail.SetNRGBA(x, y, color.NRGBA{R: 70, G: 128, B: 220, A: 255})
			}
		}
	}

	opts := DefaultTexNormalBlendOptions()
	opts.DetailTile = 2.0
	out, rep, err := BlendTexNormals(base, detail, nil, opts)
	if err != nil {
		t.Fatalf("BlendTexNormals: %v", err)
	}
	if rep.DetailTile != 2.0 {
		t.Fatalf("expected DetailTile=2.0, got %v", rep.DetailTile)
	}
	tnblCheckUnitAndPositiveZ(t, out)

	// With tile=2 on 16x16 base and 8x8 detail, (x, y) must match (x+8, y) and (x, y+8).
	for y := range 8 {
		for x := range 8 {
			c00 := out.NRGBAAt(x, y)
			c10 := out.NRGBAAt(x+8, y)
			c01 := out.NRGBAAt(x, y+8)
			c11 := out.NRGBAAt(x+8, y+8)
			if c00 != c10 || c00 != c01 || c00 != c11 {
				t.Fatalf("tile=2 mismatch at (%d,%d): %+v %+v %+v %+v", x, y, c00, c10, c01, c11)
			}
		}
	}
}

func TestTexNormalBlendFlipY(t *testing.T) {
	base := tnblMakeSolidNormal(8, 8, color.NRGBA{R: 128, G: 200, B: 220, A: 255})
	flat := tnblMakeSolidNormal(8, 8, color.NRGBA{R: 128, G: 128, B: 255, A: 255})

	optsNormal := DefaultTexNormalBlendOptions()
	outNormal, _, err := BlendTexNormals(base, flat, nil, optsNormal)
	if err != nil {
		t.Fatalf("normal: %v", err)
	}

	optsFlipOut := DefaultTexNormalBlendOptions()
	optsFlipOut.FlipOutY = true
	outFlip, _, err := BlendTexNormals(base, flat, nil, optsFlipOut)
	if err != nil {
		t.Fatalf("flip-out-y: %v", err)
	}

	p0 := outNormal.NRGBAAt(4, 4)
	p1 := outFlip.NRGBAAt(4, 4)
	if p0.G <= 150 || p1.G >= 105 {
		t.Fatalf("expected green channel inverted across 128, got normal=%d flipped=%d", p0.G, p1.G)
	}
	if tnblDiffU8(p0.G, uint8(255-p1.G)) > 1 {
		t.Fatalf("expected G_flipped ~= 255-G_normal, got %d vs %d", p1.G, 255-p0.G)
	}

	// FlipBaseY + FlipOutY should cancel out on flat detail.
	optsBoth := DefaultTexNormalBlendOptions()
	optsBoth.FlipBaseY = true
	optsBoth.FlipOutY = true
	outBoth, _, err := BlendTexNormals(base, flat, nil, optsBoth)
	if err != nil {
		t.Fatalf("flip both: %v", err)
	}
	if tnblDiffU8(outBoth.NRGBAAt(4, 4).G, p0.G) > 1 {
		t.Fatalf("expected FlipBaseY + FlipOutY to cancel, got %d vs %d", outBoth.NRGBAAt(4, 4).G, p0.G)
	}
}

func TestTexNormalBlendMask(t *testing.T) {
	base := tnblMakeSolidNormal(8, 8, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
	detail := tnblMakeSolidNormal(8, 8, color.NRGBA{R: 210, G: 128, B: 210, A: 255})
	mask := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			if x < 4 {
				mask.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			} else {
				mask.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}

	out, _, err := BlendTexNormals(base, detail, mask, DefaultTexNormalBlendOptions())
	if err != nil {
		t.Fatalf("BlendTexNormals with mask: %v", err)
	}
	tnblCheckUnitAndPositiveZ(t, out)

	// Left half (black mask): base unchanged (~128, 128, 255).
	left := out.NRGBAAt(1, 4)
	if tnblDiffU8(left.R, 128) > 1 || tnblDiffU8(left.G, 128) > 1 || tnblDiffU8(left.B, 255) > 1 {
		t.Fatalf("black mask pixel altered base: got %+v", left)
	}
	// Right half (white mask): detail applied (R clearly elevated).
	right := out.NRGBAAt(6, 4)
	if right.R < 190 {
		t.Fatalf("white mask pixel did not apply detail: got %+v", right)
	}
}

func TestTexNormalBlendDeterminismAndErrors(t *testing.T) {
	base := tnblMakeGradientNormal(10, 10)
	detail := tnblMakeGradientNormal(10, 10)

	opts := DefaultTexNormalBlendOptions()
	opts.Method = TexNormalBlendMethodRNM
	opts.DetailTile = 1.5

	a, ra, err := BlendTexNormals(base, detail, nil, opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	b, rb, err := BlendTexNormals(base, detail, nil, opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) || ra != rb {
		t.Fatalf("non-deterministic output: %+v vs %+v", ra, rb)
	}

	// Invalid inputs and options.
	if _, _, err := BlendTexNormals(nil, detail, nil, opts); err == nil {
		t.Fatalf("expected error for nil base")
	}
	if _, _, err := BlendTexNormals(base, nil, nil, opts); err == nil {
		t.Fatalf("expected error for nil detail")
	}
	badMethod := opts
	badMethod.Method = "bogus"
	if _, _, err := BlendTexNormals(base, detail, nil, badMethod); err == nil {
		t.Fatalf("expected error for unknown method")
	}
	badBaseStr := opts
	badBaseStr.BaseStrength = 5.0
	if _, _, err := BlendTexNormals(base, detail, nil, badBaseStr); err == nil {
		t.Fatalf("expected error for base-strength > 4")
	}
	badDetStr := opts
	badDetStr.DetailStrength = -0.5
	if _, _, err := BlendTexNormals(base, detail, nil, badDetStr); err == nil {
		t.Fatalf("expected error for detail-strength < 0")
	}
	badTile := opts
	badTile.DetailTile = -2.0
	if _, _, err := BlendTexNormals(base, detail, nil, badTile); err == nil {
		t.Fatalf("expected error for detail-tile <= 0")
	}

	// File helper validation.
	dir := t.TempDir()
	if _, err := BlendTexNormalsFile("", "d.png", filepath.Join(dir, "out.png"), opts); err == nil {
		t.Fatalf("expected error for empty base path")
	}
	if _, err := BlendTexNormalsFile("b.png", "d.png", filepath.Join(dir, "out.jpg"), opts); err == nil {
		t.Fatalf("expected error for non-png output")
	}
}
