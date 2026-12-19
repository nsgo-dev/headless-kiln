package mediatexpack

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tbrdMakeSolidIcon(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func tbrdLuma(c color.NRGBA) float64 {
	return 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
}

func TestTexBorderSolidInset(t *testing.T) {
	centerCol := color.NRGBA{R: 30, G: 120, B: 200, A: 255}
	src := tbrdMakeSolidIcon(32, 32, centerCol)

	opts := DefaultTexBorderOptions()
	opts.Style = TexBorderStyleSolid
	opts.Color = "#ff0000"
	opts.Thickness = 4
	opts.Inset = true

	out, rep, err := TexBorder(src, opts)
	if err != nil {
		t.Fatalf("TexBorder failed: %v", err)
	}
	if rep.SrcWidth != 32 || rep.SrcHeight != 32 || rep.OutWidth != 32 || rep.OutHeight != 32 {
		t.Fatalf("unexpected dimensions in report: %+v", rep)
	}
	if out.Bounds().Dx() != 32 || out.Bounds().Dy() != 32 {
		t.Fatalf("unexpected output bounds: %v", out.Bounds())
	}
	if rep.Color != "#ff0000" || rep.Style != TexBorderStyleSolid || rep.Thickness != 4 || !rep.Inset {
		t.Fatalf("unexpected report fields: %+v", rep)
	}
	wantBorderPixels := 32*32 - 24*24
	if rep.BorderPixels != wantBorderPixels {
		t.Fatalf("BorderPixels = %d, want %d", rep.BorderPixels, wantBorderPixels)
	}

	wantRed := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	for y := range 32 {
		for x := range 32 {
			got := out.NRGBAAt(x, y)
			isBorder := x < 4 || x >= 28 || y < 4 || y >= 28
			if isBorder {
				if got != wantRed {
					t.Fatalf("border pixel (%d,%d) = %+v, want %+v", x, y, got, wantRed)
				}
			} else {
				if got != centerCol {
					t.Fatalf("center pixel (%d,%d) = %+v, want %+v", x, y, got, centerCol)
				}
			}
		}
	}
}

func TestTexBorderOutsetPreservesOriginal(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 7), G: uint8(y * 7), B: 99, A: 255})
		}
	}

	opts := DefaultTexBorderOptions()
	opts.Style = TexBorderStyleSolid
	opts.Color = "#00ff00"
	opts.Thickness = 4
	opts.Inset = false

	out, rep, err := TexBorder(src, opts)
	if err != nil {
		t.Fatalf("TexBorder outset failed: %v", err)
	}
	if rep.OutWidth != 40 || rep.OutHeight != 40 || rep.SrcWidth != 32 || rep.SrcHeight != 32 || rep.Inset {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if out.Bounds().Dx() != 40 || out.Bounds().Dy() != 40 {
		t.Fatalf("unexpected bounds: %v", out.Bounds())
	}

	// Entire 32x32 original must be preserved at offset (4, 4).
	for y := range 32 {
		for x := range 32 {
			want := src.NRGBAAt(x, y)
			got := out.NRGBAAt(x+4, y+4)
			if got != want {
				t.Fatalf("preserved pixel (%d,%d) = %+v, want %+v", x, y, got, want)
			}
		}
	}
	// Outer border pixel must be exact green.
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 255, B: 0, A: 255}) {
		t.Fatalf("outer corner = %+v, want green", got)
	}
}

func TestTexBorderStyles(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 48, 48)) // transparent interior

	// Bevel: top-left outer border brighter than bottom-right outer border.
	bevelOpts := DefaultTexBorderOptions()
	bevelOpts.Style = TexBorderStyleBevel
	bevelOpts.Color = "#808080"
	bevelOpts.Thickness = 6
	bevelImg, rep, err := TexBorder(src, bevelOpts)
	if err != nil {
		t.Fatalf("bevel failed: %v", err)
	}
	if rep.Style != TexBorderStyleBevel {
		t.Fatalf("unexpected style: %q", rep.Style)
	}
	topLuma := tbrdLuma(bevelImg.NRGBAAt(24, 0))
	botLuma := tbrdLuma(bevelImg.NRGBAAt(24, 47))
	if !(topLuma > botLuma+20) {
		t.Fatalf("expected top bevel edge brighter than bottom: top=%.1f bot=%.1f", topLuma, botLuma)
	}

	// Double: outer rim brighter than dark groove, inner hairline brighter than groove.
	doubleOpts := DefaultTexBorderOptions()
	doubleOpts.Style = TexBorderStyleDouble
	doubleOpts.Color = "#c8a040"
	doubleOpts.Thickness = 6
	doubleImg, rep, err := TexBorder(src, doubleOpts)
	if err != nil {
		t.Fatalf("double failed: %v", err)
	}
	if rep.Style != TexBorderStyleDouble {
		t.Fatalf("unexpected style: %q", rep.Style)
	}
	outerLuma := tbrdLuma(doubleImg.NRGBAAt(24, 0))
	grooveLuma := tbrdLuma(doubleImg.NRGBAAt(24, 3))
	innerLuma := tbrdLuma(doubleImg.NRGBAAt(24, 5))
	if !(outerLuma > grooveLuma+30 && innerLuma > grooveLuma+30) {
		t.Fatalf("expected double-line groove darker than rims: outer=%.1f groove=%.1f inner=%.1f", outerLuma, grooveLuma, innerLuma)
	}

	// Glow: interior pixel just inside rim receives non-zero glow alpha over transparent source.
	glowOpts := DefaultTexBorderOptions()
	glowOpts.Style = TexBorderStyleGlow
	glowOpts.Rarity = TexBorderRarityEpic
	glowOpts.Thickness = 4
	glowImg, rep, err := TexBorder(src, glowOpts)
	if err != nil {
		t.Fatalf("glow failed: %v", err)
	}
	if rep.Style != TexBorderStyleGlow || rep.Rarity != TexBorderRarityEpic {
		t.Fatalf("unexpected glow report: %+v", rep)
	}
	nearRim := glowImg.NRGBAAt(24, 5)
	farCenter := glowImg.NRGBAAt(24, 24)
	if nearRim.A == 0 {
		t.Fatalf("expected inward glow alpha > 0 near rim, got %+v", nearRim)
	}
	if farCenter.A != 0 {
		t.Fatalf("expected center far from rim to remain transparent, got %+v", farCenter)
	}
}

func TestTexBorderRarityPresets(t *testing.T) {
	src := tbrdMakeSolidIcon(16, 16, color.NRGBA{R: 10, G: 10, B: 10, A: 255})

	cases := []struct {
		rarity string
		want   string
		rgb    color.NRGBA
	}{
		{TexBorderRarityCommon, "#9aa0a6", color.NRGBA{R: 0x9a, G: 0xa0, B: 0xa6, A: 255}},
		{TexBorderRarityUncommon, "#2ecc71", color.NRGBA{R: 0x2e, G: 0xcc, B: 0x71, A: 255}},
		{TexBorderRarityRare, "#3498db", color.NRGBA{R: 0x34, G: 0x98, B: 0xdb, A: 255}},
		{TexBorderRarityEpic, "#9b59b6", color.NRGBA{R: 0x9b, G: 0x59, B: 0xb6, A: 255}},
		{TexBorderRarityLegendary, "#f39c12", color.NRGBA{R: 0xf3, G: 0x9c, B: 0x12, A: 255}},
		{TexBorderRarityMythic, "#e74c3c", color.NRGBA{R: 0xe7, G: 0x4c, B: 0x3c, A: 255}},
		{TexBorderRarityCustom, "#d4af37", color.NRGBA{R: 0xd4, G: 0xaf, B: 0x37, A: 255}},
	}

	for _, tc := range cases {
		opts := DefaultTexBorderOptions()
		opts.Style = TexBorderStyleSolid
		opts.Rarity = tc.rarity
		opts.Thickness = 2

		out, rep, err := TexBorder(src, opts)
		if err != nil {
			t.Fatalf("rarity %q failed: %v", tc.rarity, err)
		}
		if rep.Color != tc.want || rep.Rarity != tc.rarity {
			t.Fatalf("rarity %q: got color=%q rarity=%q, want %q", tc.rarity, rep.Color, rep.Rarity, tc.want)
		}
		if got := out.NRGBAAt(0, 0); got != tc.rgb {
			t.Fatalf("rarity %q: border pixel = %+v, want %+v", tc.rarity, got, tc.rgb)
		}
	}

	// Explicit color overrides rarity preset.
	opts := DefaultTexBorderOptions()
	opts.Style = TexBorderStyleSolid
	opts.Rarity = TexBorderRarityLegendary
	opts.Color = "#112233"
	opts.Thickness = 2
	out, rep, err := TexBorder(src, opts)
	if err != nil {
		t.Fatalf("explicit color override failed: %v", err)
	}
	if rep.Color != "#112233" {
		t.Fatalf("expected #112233 override, got %q", rep.Color)
	}
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}) {
		t.Fatalf("override pixel = %+v, want #112233", got)
	}
}

func TestTexBorderRoundedCorners(t *testing.T) {
	src := tbrdMakeSolidIcon(32, 32, color.NRGBA{R: 200, G: 200, B: 200, A: 255})

	opts := DefaultTexBorderOptions()
	opts.Style = TexBorderStyleSolid
	opts.Color = "#d4af37"
	opts.Thickness = 4
	opts.Radius = 6

	out, rep, err := TexBorder(src, opts)
	if err != nil {
		t.Fatalf("rounded border failed: %v", err)
	}
	if rep.Radius != 6 {
		t.Fatalf("Radius = %d, want 6", rep.Radius)
	}
	for _, pt := range [][2]int{{0, 0}, {31, 0}, {0, 31}, {31, 31}} {
		if a := out.NRGBAAt(pt[0], pt[1]).A; a != 0 {
			t.Fatalf("corner (%d,%d) alpha = %d, want 0", pt[0], pt[1], a)
		}
	}
	if c := out.NRGBAAt(16, 16); c != (color.NRGBA{R: 200, G: 200, B: 200, A: 255}) {
		t.Fatalf("center pixel = %+v, want untouched interior", c)
	}
}

func TestTexBorderBgColorVignette(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	// Opaque foreground sprite block in the center.
	fg := color.NRGBA{R: 240, G: 80, B: 40, A: 255}
	for y := 12; y < 20; y++ {
		for x := 12; x < 20; x++ {
			src.SetNRGBA(x, y, fg)
		}
	}

	opts := DefaultTexBorderOptions()
	opts.Style = TexBorderStyleSolid
	opts.Color = "#d4af37"
	opts.Thickness = 4
	opts.BgColor = "#1a1a24"

	out, _, err := TexBorder(src, opts)
	if err != nil {
		t.Fatalf("bg-color failed: %v", err)
	}
	// Transparent interior pixel should now be opaque with vignette backing.
	bgNear := out.NRGBAAt(10, 16)
	bgCorner := out.NRGBAAt(5, 5)
	if bgNear.A != 255 || bgCorner.A != 255 {
		t.Fatalf("expected opaque bg backing: near=%+v corner=%+v", bgNear, bgCorner)
	}
	if !(tbrdLuma(bgNear) > tbrdLuma(bgCorner)) {
		t.Fatalf("expected vignette brighter near center than corner: near=%+v corner=%+v", bgNear, bgCorner)
	}
	// Opaque foreground sprite pixel must remain intact.
	if got := out.NRGBAAt(16, 16); got != fg {
		t.Fatalf("foreground pixel = %+v, want %+v", got, fg)
	}
}

func TestTexBorderDeterministicAndFileRoundTrip(t *testing.T) {
	src := tbrdMakeSolidIcon(32, 32, color.NRGBA{R: 40, G: 60, B: 80, A: 200})
	opts := DefaultTexBorderOptions()
	opts.Style = TexBorderStyleBevel
	opts.Rarity = TexBorderRarityLegendary
	opts.Thickness = 4
	opts.Radius = 6
	opts.BgColor = "#1a1a24"

	a, repA, err := TexBorder(src, opts)
	if err != nil {
		t.Fatalf("first TexBorder failed: %v", err)
	}
	b, repB, err := TexBorder(src, opts)
	if err != nil {
		t.Fatalf("second TexBorder failed: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) || repA != repB {
		t.Fatalf("TexBorder is not deterministic")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "sub", "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG failed: %v", err)
	}

	rep, err := TexBorderFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexBorderFile failed: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.OutWidth != 32 || rep.OutHeight != 32 {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if !bytes.Equal(InternalToNRGBA(decoded).Pix, a.Pix) {
		t.Fatalf("file round-trip pixels differ from in-memory result")
	}
}

func TestTexBorderInvalidOptions(t *testing.T) {
	src := tbrdMakeSolidIcon(16, 16, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	if _, _, err := TexBorder(nil, DefaultTexBorderOptions()); err == nil {
		t.Fatal("expected error for nil image")
	}
	if _, _, err := TexBorder(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexBorderOptions()); err == nil {
		t.Fatal("expected error for empty image")
	}

	badOpts := []TexBorderOptions{
		{Style: "neon", Thickness: 4},
		{Rarity: "godlike", Thickness: 4},
		{Style: TexBorderStyleSolid, Thickness: 0},
		{Style: TexBorderStyleSolid, Thickness: -2},
		{Style: TexBorderStyleSolid, Thickness: 4, Radius: -1},
		{Style: TexBorderStyleSolid, Thickness: 4, Color: "ff0000"},
		{Style: TexBorderStyleSolid, Thickness: 4, Color: "#xyz123"},
		{Style: TexBorderStyleSolid, Thickness: 4, BgColor: "#123"},
	}
	for i, opts := range badOpts {
		if _, _, err := TexBorder(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	if _, err := TexBorderFile("", "out.png", DefaultTexBorderOptions()); err == nil {
		t.Fatal("expected error for empty inPath")
	}
	if _, err := TexBorderFile("in.png", "", DefaultTexBorderOptions()); err == nil {
		t.Fatal("expected error for empty outPath")
	}
}
