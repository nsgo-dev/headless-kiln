package mediatexdelight

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestIconParseRarity(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"", IconRarityNone},
		{"none", IconRarityNone},
		{"COMMON", IconRarityCommon},
		{"uncommon", IconRarityUncommon},
		{"Rare", IconRarityRare},
		{"epic", IconRarityEpic},
		{"legendary", IconRarityLegendary},
	} {
		got, err := ParseIconRarity(tc.in)
		if err != nil {
			t.Fatalf("ParseIconRarity(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("ParseIconRarity(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if _, err := ParseIconRarity("mythic"); err == nil {
		t.Error("expected error for unknown rarity")
	}
}

func TestIconTrimAndCentering(t *testing.T) {
	// Place a small 16x8 solid orange rectangle in the top-left corner of a 64x64 transparent image.
	src := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 4; y < 12; y++ {
		for x := 6; x < 22; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 220, G: 130, B: 40, A: 255})
		}
	}

	bounds := AlphaBounds(src, 4)
	wantBounds := image.Rect(6, 4, 22, 12)
	if bounds != wantBounds {
		t.Fatalf("AlphaBounds = %v, want %v", bounds, wantBounds)
	}

	untrimmed, statsUntrimmed := ComposeIcon(src, IconOptions{
		Size: 64,
		Trim: false,
		Pad:  0.12,
	})
	trimmed, statsTrimmed := ComposeIcon(src, IconOptions{
		Size: 64,
		Trim: true,
		Pad:  0.12,
	})

	if untrimmed.Bounds() != image.Rect(0, 0, 64, 64) || trimmed.Bounds() != image.Rect(0, 0, 64, 64) {
		t.Fatalf("unexpected bounds: untrimmed=%v trimmed=%v", untrimmed.Bounds(), trimmed.Bounds())
	}
	if statsTrimmed.FillRatio <= statsUntrimmed.FillRatio*4 {
		t.Errorf("expected trimmed fillRatio (%v) to be much larger than untrimmed (%v)", statsTrimmed.FillRatio, statsUntrimmed.FillRatio)
	}

	// Trimmed rectangle should now be centered horizontally and vertically with ~12% margin on left/right.
	tb := AlphaBounds(trimmed, 4)
	cx := float64(tb.Min.X+tb.Max.X) * 0.5
	cy := float64(tb.Min.Y+tb.Max.Y) * 0.5
	if cx < 30 || cx > 34 || cy < 30 || cy > 34 {
		t.Errorf("trimmed icon not centered: bounds=%v center=(%.1f, %.1f)", tb, cx, cy)
	}
	// Width should be roughly 64 * (1 - 0.24) = 48.6 -> ~49px.
	if tb.Dx() < 46 || tb.Dx() > 51 {
		t.Errorf("trimmed width = %d, want ~49", tb.Dx())
	}
}

func TestIconOutlineAndDropShadow(t *testing.T) {
	// Centered 24x24 white square in 64x64.
	src := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 20; y < 44; y++ {
		for x := 20; x < 44; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}

	outlined, _ := ComposeIcon(src, IconOptions{
		Size:         64,
		Trim:         false,
		Outline:      2,
		OutlineColor: color.RGBA{R: 20, G: 10, B: 30, A: 255},
	})
	// Pixel at (19, 32) is 1px left of the white square and should be fully opaque outline color.
	if c := outlined.RGBAAt(19, 32); c != (color.RGBA{R: 20, G: 10, B: 30, A: 255}) {
		t.Errorf("expected full outline color at (19,32), got %+v", c)
	}
	// Pixel at (18, 32) is on the outer edge of the 2px disk and should be anti-aliased.
	if edge := outlined.RGBAAt(18, 32); edge.A == 0 || edge.B <= edge.G {
		t.Errorf("expected anti-aliased outline edge at (18,32), got %+v", edge)
	}
	// Center pixel must remain pure white.
	if center := outlined.RGBAAt(32, 32); center != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("center pixel altered by outline: got %+v", center)
	}

	shadowed, _ := ComposeIcon(src, IconOptions{
		Size:       64,
		Trim:       false,
		DropShadow: true,
	})
	// Just below-right of the square (45, 45) should have non-zero dark shadow alpha, while far top-left (2, 2) stays transparent.
	if sh := shadowed.RGBAAt(45, 45); sh.A == 0 || sh.R != 0 || sh.G != 0 || sh.B != 0 {
		t.Errorf("expected translucent black drop shadow at (45,45), got %+v", sh)
	}
	if corner := shadowed.RGBAAt(2, 2); corner.A != 0 {
		t.Errorf("expected transparent top-left corner, got %+v", corner)
	}
}

func TestIconRarityCardsAndDeterminism(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 22; y < 42; y++ {
		for x := 22; x < 42; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 200, G: 200, B: 210, A: 255})
		}
	}

	rarities := []string{IconRarityCommon, IconRarityUncommon, IconRarityRare, IconRarityEpic, IconRarityLegendary}
	seen := make([][]byte, 0, len(rarities))
	for _, r := range rarities {
		opts := IconOptions{
			Size:         64,
			Trim:         true,
			Pad:          0.14,
			Outline:      2,
			OutlineColor: color.RGBA{R: 0, G: 0, B: 0, A: 255},
			DropShadow:   true,
			Rarity:       r,
		}
		img1, stats1 := ComposeIcon(src, opts)
		img2, stats2 := ComposeIcon(src, opts)
		if !bytes.Equal(img1.Pix, img2.Pix) {
			t.Fatalf("rarity %s is not deterministic", r)
		}
		if stats1 != stats2 {
			t.Fatalf("rarity %s stats mismatch: %+v vs %+v", r, stats1, stats2)
		}
		// Outer corner (0,0) should be transparent due to rounded frame.
		if corner := img1.RGBAAt(0, 0); corner.A != 0 {
			t.Errorf("rarity %s corner (0,0) alpha = %d, want 0", r, corner.A)
		}
		// Interior backdrop pixel (10, 32) should be opaque.
		if bg := img1.RGBAAt(10, 32); bg.A != 255 {
			t.Errorf("rarity %s interior backdrop (10,32) alpha = %d, want 255", r, bg.A)
		}
		for _, prev := range seen {
			if bytes.Equal(prev, img1.Pix) {
				t.Errorf("rarity %s produced identical pixels to another rarity tier", r)
			}
		}
		seen = append(seen, img1.Pix)
	}
}
