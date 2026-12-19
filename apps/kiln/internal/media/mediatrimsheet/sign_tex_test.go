package mediatrimsheet

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func countDistinctColors(img *image.NRGBA) int {
	seen := make(map[color.NRGBA]struct{})
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			seen[img.NRGBAAt(x, y)] = struct{}{}
		}
	}
	return len(seen)
}

func countMatchingColor(img *image.NRGBA, target color.NRGBA) int {
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y) == target {
				n++
			}
		}
	}
	return n
}

func TestRenderSignTextureTextAndIcons(t *testing.T) {
	bg := color.NRGBA{R: 30, G: 40, B: 50, A: 255}
	fg := color.NRGBA{R: 250, G: 220, B: 120, A: 255}

	baseNone, err := RenderSignTexture(SignTextureOptions{
		Icon:    SignIconNone,
		Style:   "road-sign",
		Width:   256,
		Height:  128,
		BgColor: bg,
		FgColor: fg,
		Seed:    1,
	})
	if err != nil {
		t.Fatalf("RenderSignTexture(none): %v", err)
	}
	if baseNone.BaseColor == nil || baseNone.Width != 256 || baseNone.Height != 128 {
		t.Fatalf("unexpected texture dimensions: %dx%d", baseNone.Width, baseNone.Height)
	}
	if baseNone.Emissive != nil {
		t.Fatalf("expected nil emissive texture when Emissive == 0")
	}

	// Text rendering produces foreground pixels and differs from empty sign.
	withText, err := RenderSignTexture(SignTextureOptions{
		Text:    "INN",
		Icon:    SignIconNone,
		Style:   "tavern-sign",
		Width:   256,
		Height:  128,
		BgColor: bg,
		FgColor: fg,
		Seed:    1,
	})
	if err != nil {
		t.Fatalf("RenderSignTexture(INN): %v", err)
	}
	if fgCount := countMatchingColor(withText.BaseColor, fg); fgCount < 100 {
		t.Errorf("expected crisp foreground pixels for text INN, got %d", fgCount)
	}
	if countDistinctColors(withText.BaseColor) < 3 {
		t.Errorf("expected non-uniform pixels for text sign")
	}

	// Every non-none icon renders distinct, non-uniform pixels.
	for _, ic := range SignIcons() {
		if ic == SignIconNone {
			continue
		}
		res, err := RenderSignTexture(SignTextureOptions{
			Text:    "OPEN",
			Icon:    ic,
			Style:   "road-sign",
			Width:   256,
			Height:  128,
			BgColor: bg,
			FgColor: fg,
			Seed:    1,
		})
		if err != nil {
			t.Fatalf("RenderSignTexture(icon=%s): %v", ic, err)
		}
		if bytes.Equal(res.BaseColor.Pix, baseNone.BaseColor.Pix) {
			t.Errorf("icon %q produced identical pixels to empty sign", ic)
		}
		if fgCount := countMatchingColor(res.BaseColor, fg); fgCount < 120 {
			t.Errorf("icon %q + text produced too few foreground pixels: %d", ic, fgCount)
		}
	}
}

func TestRenderSignTexturePortraitAndEmissive(t *testing.T) {
	bg := color.NRGBA{R: 12, G: 18, B: 30, A: 255}
	fg := color.NRGBA{R: 50, G: 230, B: 255, A: 255}

	res, err := RenderSignTexture(SignTextureOptions{
		Text:     "SECTOR\n07",
		Icon:     SignIconHazard,
		Style:    "holo-kiosk",
		Width:    160,
		Height:   256,
		BgColor:  bg,
		FgColor:  fg,
		Emissive: 2.5,
		Seed:     42,
	})
	if err != nil {
		t.Fatalf("RenderSignTexture(portrait+emissive): %v", err)
	}
	if res.Emissive == nil {
		t.Fatal("expected non-nil Emissive map when Emissive > 0")
	}
	if fgCount := countMatchingColor(res.Emissive, fg); fgCount < 150 {
		t.Errorf("expected glowing foreground pixels in emissive map, got %d", fgCount)
	}
	if blackCount := countMatchingColor(res.Emissive, color.NRGBA{R: 0, G: 0, B: 0, A: 255}); blackCount < 1000 {
		t.Errorf("expected dark background in emissive map, got %d black pixels", blackCount)
	}
}

func TestRenderSignTextureDeterminismAndErrors(t *testing.T) {
	opts := SignTextureOptions{
		Text:     "FORGE",
		Icon:     SignIconSword,
		Style:    "tavern-sign",
		Width:    256,
		Height:   160,
		BgColor:  color.NRGBA{R: 74, G: 47, B: 27, A: 255},
		FgColor:  color.NRGBA{R: 245, G: 215, B: 142, A: 255},
		Emissive: 1.0,
		Seed:     9,
	}
	a, err := RenderSignTexture(opts)
	if err != nil {
		t.Fatalf("first RenderSignTexture: %v", err)
	}
	b, err := RenderSignTexture(opts)
	if err != nil {
		t.Fatalf("second RenderSignTexture: %v", err)
	}
	if !bytes.Equal(a.BaseColor.Pix, b.BaseColor.Pix) {
		t.Error("BaseColor is not deterministic")
	}
	if !bytes.Equal(a.Emissive.Pix, b.Emissive.Pix) {
		t.Error("Emissive is not deterministic")
	}

	if _, err := RenderSignTexture(SignTextureOptions{Icon: "dragon"}); err == nil {
		t.Error("expected error for unsupported sign icon")
	}
}
