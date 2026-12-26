package mediatexpixelscale

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func toutMakeCenteredSquare() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	// White 12x12 square centered at [10..21] x [10..21].
	for y := 10; y < 22; y++ {
		for x := 10; x < 22; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	return img
}

func TestTexOutlineSolidOutline(t *testing.T) {
	src := toutMakeCenteredSquare()
	opts := DefaultTexOutlineOptions()
	opts.OutlineWidth = 2.0
	opts.OutlineColor = "#ff0000"

	out, rep, err := ApplyTextureOutline(src, opts)
	if err != nil {
		t.Fatalf("ApplyTextureOutline: %v", err)
	}
	if rep.WidthBefore != 32 || rep.HeightBefore != 32 || rep.WidthAfter != 32 || rep.HeightAfter != 32 {
		t.Fatalf("unexpected dimensions: %+v", rep)
	}
	if rep.OutlineWidth != 2.0 || rep.GlowRadius != 0 || rep.HasShadow {
		t.Fatalf("unexpected report fields: %+v", rep)
	}
	if rep.PixelsAdded <= 0 {
		t.Fatalf("expected PixelsAdded > 0, got %d", rep.PixelsAdded)
	}

	// Interior of the 12x12 square must remain pure white.
	for y := 10; y < 22; y++ {
		for x := 10; x < 22; x++ {
			c := out.NRGBAAt(x, y)
			if c != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
				t.Fatalf("interior (%d,%d) = %v, want pure white", x, y, c)
			}
		}
	}

	// 1px outside along an edge -> full red.
	c1 := out.NRGBAAt(9, 15)
	if c1 != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("1px outside (9,15) = %v, want opaque red", c1)
	}
	// 2px outside along an edge -> antialiased red (alpha ~128).
	c2 := out.NRGBAAt(8, 15)
	if c2.R != 255 || c2.G != 0 || c2.B != 0 || c2.A < 100 || c2.A > 160 {
		t.Fatalf("2px outside (8,15) = %v, want antialiased red", c2)
	}
	// 3px outside along an edge -> transparent.
	c3 := out.NRGBAAt(7, 15)
	if c3.A != 0 {
		t.Fatalf("3px outside (7,15) = %v, want transparent", c3)
	}
	// Far corner -> transparent.
	if c := out.NRGBAAt(0, 0); c.A != 0 {
		t.Fatalf("corner (0,0) = %v, want transparent", c)
	}
}

func TestTexOutlineGlowFalloff(t *testing.T) {
	src := toutMakeCenteredSquare()
	opts := DefaultTexOutlineOptions()
	opts.OutlineWidth = 0
	opts.GlowRadius = 4.0
	opts.GlowColor = "#ffdd44"
	opts.GlowIntensity = 1.0

	out, rep, err := ApplyTextureOutline(src, opts)
	if err != nil {
		t.Fatalf("ApplyTextureOutline glow: %v", err)
	}
	if rep.GlowRadius != 4.0 || rep.OutlineWidth != 0 || rep.PixelsAdded <= 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// Check strictly decreasing alpha falloff at distances 1, 2, 3, 4 from left edge x=10.
	a1 := out.NRGBAAt(9, 15).A
	a2 := out.NRGBAAt(8, 15).A
	a3 := out.NRGBAAt(7, 15).A
	a4 := out.NRGBAAt(6, 15).A
	if !(a1 > a2 && a2 > a3 && a3 > 0 && a4 == 0) {
		t.Fatalf("expected smooth falloff a1>a2>a3>0 and a4==0, got a1=%d a2=%d a3=%d a4=%d", a1, a2, a3, a4)
	}
	// Verify glow color hue on glowing pixel.
	g1 := out.NRGBAAt(9, 15)
	if g1.R != 255 || g1.G != 0xdd || g1.B != 0x44 {
		t.Fatalf("glow pixel color = %v, want #ffdd44", g1)
	}
}

func TestTexOutlineDropShadow(t *testing.T) {
	src := toutMakeCenteredSquare()
	opts := DefaultTexOutlineOptions()
	opts.OutlineWidth = 0
	opts.ShadowDX = 3
	opts.ShadowDY = 3
	opts.ShadowBlur = 0
	opts.ShadowColor = "#000000"
	opts.ShadowOpacity = 0.6

	out, rep, err := ApplyTextureOutline(src, opts)
	if err != nil {
		t.Fatalf("ApplyTextureOutline shadow: %v", err)
	}
	if !rep.HasShadow || rep.PixelsAdded <= 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// Down-right of square [10..21] shifted by (+3,+3) -> [13..24].
	// Pixel (23, 23) is inside shadow but outside original square.
	cs := out.NRGBAAt(23, 23)
	if cs.R != 0 || cs.G != 0 || cs.B != 0 || cs.A < 150 || cs.A > 156 {
		t.Fatalf("shadow pixel (23,23) = %v, want black with ~60%% alpha (~153)", cs)
	}
	// Up-left of square (8, 8) should remain transparent.
	if c := out.NRGBAAt(8, 8); c.A != 0 {
		t.Fatalf("up-left (8,8) = %v, want transparent", c)
	}
	// Interior of square stays pure white.
	if c := out.NRGBAAt(15, 15); c != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("interior (15,15) = %v, want pure white", c)
	}

	// Also verify blurred shadow spreads smoothly.
	opts.ShadowBlur = 2.0
	outBlur, _, err := ApplyTextureOutline(src, opts)
	if err != nil {
		t.Fatalf("ApplyTextureOutline blurred shadow: %v", err)
	}
	if outBlur.NRGBAAt(25, 23).A == 0 {
		t.Fatalf("expected blurred shadow to extend to (25,23)")
	}
}

func TestTexOutlineShadowSpreadAndOnly(t *testing.T) {
	src := toutMakeCenteredSquare()
	opts := DefaultTexOutlineOptions()
	opts.ShadowDX, opts.ShadowSpread, opts.ShadowOpacity, opts.ShadowOnly = 1, 3, 1, true
	out, rep, err := ApplyTextureOutline(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.HasShadow {
		t.Fatalf("no shadow reported: %+v", rep)
	}
	// The square covers [10..21]: spread by 3 and moved by 1 it covers [8..25] along its middle row, black and without the white sprite.
	for x := range 32 {
		want := color.NRGBA{}
		if x >= 8 && x <= 25 {
			want.A = 255
		}
		if got := out.NRGBAAt(x, 15); got != want {
			t.Fatalf("(%d,15) = %v, want %v", x, got, want)
		}
	}
}

// TestTexOutlineShadowAtCanvasEdge checks that the canvas edge does not blur into the shadow of a sprite that touches it.
func TestTexOutlineShadowAtCanvasEdge(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 8 {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	opts := DefaultTexOutlineOptions()
	opts.ShadowBlur, opts.ShadowOpacity, opts.ShadowOnly = 5, 1, true
	out, _, err := ApplyTextureOutline(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.Expand = true
	wide, _, err := ApplyTextureOutline(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	pad := (wide.Bounds().Dx() - 16) / 2
	for y := range 16 {
		for x := range 16 {
			if got, want := out.NRGBAAt(x, y), wide.NRGBAAt(x+pad, y+pad); got != want {
				t.Fatalf("(%d,%d) = %v, but %v on the padded canvas", x, y, got, want)
			}
		}
	}
}

func TestTexOutlineExpandCanvas(t *testing.T) {
	src := toutMakeCenteredSquare()
	opts := DefaultTexOutlineOptions()
	opts.OutlineWidth = 2.0
	opts.OutlineColor = "#00ff00"
	opts.GlowRadius = 3.0
	opts.GlowIntensity = 0.8
	opts.ShadowDX = 5
	opts.ShadowDY = 4
	opts.ShadowBlur = 2.0
	opts.ShadowOpacity = 0.5
	opts.Expand = true

	out, rep, err := ApplyTextureOutline(src, opts)
	if err != nil {
		t.Fatalf("ApplyTextureOutline expand: %v", err)
	}
	// Padding: left=3, top=3, right=max(3, 5+2)=7, bottom=max(3, 4+2)=6.
	wantW := 32 + 3 + 7
	wantH := 32 + 3 + 6
	if rep.WidthBefore != 32 || rep.HeightBefore != 32 || rep.WidthAfter != wantW || rep.HeightAfter != wantH {
		t.Fatalf("expanded size = %dx%d, want %dx%d (report=%+v)", rep.WidthAfter, rep.HeightAfter, wantW, wantH, rep)
	}
	if out.Bounds().Dx() != wantW || out.Bounds().Dy() != wantH {
		t.Fatalf("image bounds = %v, want %dx%d", out.Bounds(), wantW, wantH)
	}
	// Original square at [10..21] shifted by (padLeft=3, padTop=3) -> [13..24].
	if c := out.NRGBAAt(13, 13); c != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("shifted square corner (13,13) = %v, want pure white", c)
	}
	// 1px left of shifted square (12, 18) -> solid green outline over glow.
	if c := out.NRGBAAt(12, 18); c != (color.NRGBA{R: 0, G: 255, B: 0, A: 255}) {
		t.Fatalf("outline at (12,18) = %v, want opaque green", c)
	}
}

func TestTexOutlineFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	outPath1 := filepath.Join(dir, "out1.png")
	outPath2 := filepath.Join(dir, "out2.png")

	if err := mediaexr.WritePNG(inPath, toutMakeCenteredSquare()); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexOutlineOptions()
	opts.OutlineWidth = 2.0
	opts.OutlineColor = "#ff0000cc"
	opts.GlowRadius = 4.0
	opts.GlowColor = "#ffdd44"
	opts.GlowIntensity = 0.8
	opts.ShadowDX = 3
	opts.ShadowDY = 3
	opts.ShadowBlur = 2.0
	opts.ShadowOpacity = 0.5
	opts.Expand = true

	rep1, err := ApplyTextureOutlineFile(inPath, outPath1, opts)
	if err != nil {
		t.Fatalf("ApplyTextureOutlineFile 1: %v", err)
	}
	rep2, err := ApplyTextureOutlineFile(inPath, outPath2, opts)
	if err != nil {
		t.Fatalf("ApplyTextureOutlineFile 2: %v", err)
	}

	if rep1.Input != inPath || rep1.Output != outPath1 {
		t.Fatalf("unexpected report paths: %+v", rep1)
	}
	if rep1.WidthAfter != rep2.WidthAfter || rep1.HeightAfter != rep2.HeightAfter || rep1.PixelsAdded != rep2.PixelsAdded {
		t.Fatalf("nondeterministic report: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(outPath1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("PNG outputs are not byte-identical")
	}
}

func TestTexOutlineTransparentCanvasAndValidation(t *testing.T) {
	empty := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	out, rep, err := ApplyTextureOutline(empty, DefaultTexOutlineOptions())
	if err != nil {
		t.Fatalf("empty transparent canvas: %v", err)
	}
	if rep.PixelsAdded != 0 || out.NRGBAAt(8, 8).A != 0 {
		t.Fatalf("expected no pixels added on fully transparent canvas, got %+v", rep)
	}

	if _, _, err := ApplyTextureOutline(nil, DefaultTexOutlineOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}

	badOpts := []TexOutlineOptions{
		{OutlineWidth: -1, OutlineWidthSet: true},
		{OutlineWidth: 513, OutlineWidthSet: true},
		{OutlineColor: "red"},
		{OutlineColor: "#12345"},
		{GlowRadius: -1},
		{GlowRadius: 65},
		{GlowColor: "#zzzzzz"},
		{GlowIntensity: -0.1, GlowIntensitySet: true},
		{GlowIntensity: 2.5, GlowIntensitySet: true},
		{ShadowBlur: -1},
		{ShadowBlur: 257},
		{ShadowSpread: -1},
		{ShadowSpread: 129},
		{ShadowColor: "000000"},
		{ShadowOpacity: -0.1, ShadowOpacitySet: true},
		{ShadowOpacity: 1.5, ShadowOpacitySet: true},
	}
	src := toutMakeCenteredSquare()
	for i, opts := range badOpts {
		if _, _, err := ApplyTextureOutline(src, opts); err == nil {
			t.Fatalf("case %d: expected validation error for %+v", i, opts)
		}
	}
}
