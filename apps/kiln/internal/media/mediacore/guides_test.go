package mediacore

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"
)

func TestGuideParseStyles(t *testing.T) {
	opts, err := ParseGuideStyles("thirds, golden, diagonals, center, safe, passepartout")
	if err != nil {
		t.Fatalf("ParseGuideStyles valid list: %v", err)
	}
	if !opts.Thirds || !opts.Golden || !opts.Diagonals || !opts.Center || !opts.Safe || !opts.Passepartout {
		t.Errorf("expected all flags enabled, got %+v", opts)
	}
	if opts.PassepartoutOpacity != DefaultPassepartoutOpacity {
		t.Errorf("PassepartoutOpacity = %v, want %v", opts.PassepartoutOpacity, DefaultPassepartoutOpacity)
	}

	allOpts, err := ParseGuideStyles("ALL")
	if err != nil {
		t.Fatalf("ParseGuideStyles(ALL): %v", err)
	}
	if allOpts != opts {
		t.Errorf("ParseGuideStyles(ALL) = %+v, want %+v", allOpts, opts)
	}

	for _, bad := range []string{"", " , ", "bogus", "thirds,unknown"} {
		if _, err := ParseGuideStyles(bad); err == nil {
			t.Errorf("ParseGuideStyles(%q): expected error, got nil", bad)
		}
	}
}

func TestGuideBackwardCompatibility(t *testing.T) {
	mkRGBA := func() *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 64, 36))
		fill(img, img.Rect, color.RGBA{R: 120, G: 120, B: 120, A: 255})
		return img
	}
	a := mkRGBA()
	b := mkRGBA()
	DrawGuides(a)
	DrawGuidesWith(b, DefaultGuideOptions())
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Errorf("DrawGuides and DrawGuidesWith(DefaultGuideOptions()) differ on RGBA")
	}

	mkRGBA64 := func() *image.RGBA64 {
		img := image.NewRGBA64(image.Rect(0, 0, 64, 36))
		for y := range 36 {
			for x := range 64 {
				img.SetRGBA64(x, y, color.RGBA64{R: 30000, G: 30000, B: 30000, A: 65535})
			}
		}
		return img
	}
	a64 := mkRGBA64()
	b64 := mkRGBA64()
	DrawGuides(a64)
	DrawGuidesWith(b64, DefaultGuideOptions())
	if !bytes.Equal(a64.Pix, b64.Pix) {
		t.Errorf("DrawGuides and DrawGuidesWith(DefaultGuideOptions()) differ on RGBA64")
	}
}

func TestGuideStylesDistinctAndDeterministic(t *testing.T) {
	const w, h = 80, 60
	mkFlat := func() *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		fill(img, img.Rect, color.RGBA{R: 100, G: 100, B: 100, A: 255})
		return img
	}

	// Golden ratio draws at 1-1/phi and 1/phi, leaving corners untouched.
	golden := mkFlat()
	DrawGuidesWith(golden, GuideOptions{Golden: true})
	const invPhi = 0.6180339887498949
	gx0 := int(math.Round(float64(w) * (1.0 - invPhi)))
	if golden.RGBAAt(gx0, 5) == (color.RGBA{R: 100, G: 100, B: 100, A: 255}) {
		t.Errorf("expected golden ratio line at x=%d to modify pixel", gx0)
	}
	if golden.RGBAAt(0, 0) != (color.RGBA{R: 100, G: 100, B: 100, A: 255}) {
		t.Errorf("expected golden ratio guide to leave (0,0) untouched, got %+v", golden.RGBAAt(0, 0))
	}

	// Diagonals touch corners (0,0) and (w-1,0).
	diag := mkFlat()
	DrawGuidesWith(diag, GuideOptions{Diagonals: true})
	if diag.RGBAAt(0, 0) == (color.RGBA{R: 100, G: 100, B: 100, A: 255}) {
		t.Errorf("expected diagonal guide to draw through (0,0)")
	}
	if diag.RGBAAt(w-1, 0) == (color.RGBA{R: 100, G: 100, B: 100, A: 255}) {
		t.Errorf("expected diagonal guide to draw through (%d,0)", w-1)
	}

	// Passepartout darkens outer border while leaving center untouched.
	pp := mkFlat()
	DrawGuidesWith(pp, GuideOptions{Passepartout: true, PassepartoutOpacity: 0.6})
	corner := pp.RGBAAt(0, 0)
	if corner.R >= 50 || corner.R <= 30 {
		t.Errorf("passepartout 0.6 on gray(100): corner R=%d, want ~40", corner.R)
	}
	center := pp.RGBAAt(w/2, h/2)
	if center != (color.RGBA{R: 100, G: 100, B: 100, A: 255}) {
		t.Errorf("passepartout modified center pixel: got %+v", center)
	}

	// Full all-guides determinism.
	all1 := mkFlat()
	all2 := mkFlat()
	allOpts, err := ParseGuideStyles("all")
	if err != nil {
		t.Fatal(err)
	}
	DrawGuidesWith(all1, allOpts)
	DrawGuidesWith(all2, allOpts)
	if !bytes.Equal(all1.Pix, all2.Pix) {
		t.Errorf("DrawGuidesWith(all) is not deterministic")
	}
}
