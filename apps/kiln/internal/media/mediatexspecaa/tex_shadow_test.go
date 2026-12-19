package mediatexspecaa

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tshdMakeRedSquare(size, sqMin, sqMax int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := sqMin; y < sqMax; y++ {
		for x := sqMin; x < sqMax; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	return img
}

func TestTexShadowDropShadowAndPreservesForeground(t *testing.T) {
	src := tshdMakeRedSquare(32, 10, 22)
	opts := DefaultTexShadowOptions()
	opts.OffsetX = 4
	opts.OffsetY = 4
	opts.Blur = 2.0

	out, rep, err := TexShadow(src, opts)
	if err != nil {
		t.Fatalf("TexShadow: %v", err)
	}
	if rep.SrcWidth != 32 || rep.SrcHeight != 32 || rep.OutWidth != 32 || rep.OutHeight != 32 {
		t.Fatalf("unexpected dimensions: %+v", rep)
	}
	if rep.ShadowPixels <= 0 {
		t.Fatalf("expected ShadowPixels > 0, got %d", rep.ShadowPixels)
	}
	if rep.Color != "#000000" {
		t.Fatalf("expected color #000000, got %q", rep.Color)
	}

	// Original red square pixels must be preserved exactly on top.
	for y := 10; y < 22; y++ {
		for x := 10; x < 22; x++ {
			got := out.NRGBAAt(x, y)
			want := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
			if got != want {
				t.Fatalf("foreground pixel (%d,%d) = %+v, want %+v", x, y, got, want)
			}
		}
	}

	// Bottom-right region outside the red square should have semi-transparent black shadow.
	br := out.NRGBAAt(23, 23)
	if br.R != 0 || br.G != 0 || br.B != 0 || br.A == 0 || br.A == 255 {
		t.Fatalf("expected semi-transparent black shadow at (23,23), got %+v", br)
	}

	// Far top-left corner should remain completely transparent.
	tl := out.NRGBAAt(0, 0)
	if tl.A != 0 {
		t.Fatalf("expected transparent corner (0,0), got %+v", tl)
	}
}

func TestTexShadowExpandPreventsClipping(t *testing.T) {
	// Place opaque sprite right up against the bottom-right edge so unexpanded shadow clips.
	src := tshdMakeRedSquare(16, 4, 16)

	optsNoExpand := DefaultTexShadowOptions()
	optsNoExpand.OffsetX = 4
	optsNoExpand.OffsetY = 4
	optsNoExpand.Blur = 2.0
	optsNoExpand.Expand = false

	_, repClip, err := TexShadow(src, optsNoExpand)
	if err != nil {
		t.Fatalf("TexShadow (no expand): %v", err)
	}

	optsExpand := optsNoExpand
	optsExpand.Expand = true

	outExp, repExp, err := TexShadow(src, optsExpand)
	if err != nil {
		t.Fatalf("TexShadow (expand): %v", err)
	}
	if repExp.OutWidth <= repExp.SrcWidth || repExp.OutHeight <= repExp.SrcHeight {
		t.Fatalf("expected expanded canvas > %dx%d, got %dx%d", repExp.SrcWidth, repExp.SrcHeight, repExp.OutWidth, repExp.OutHeight)
	}
	if outExp.Bounds().Dx() != repExp.OutWidth || outExp.Bounds().Dy() != repExp.OutHeight {
		t.Fatalf("image bounds %v do not match report %dx%d", outExp.Bounds(), repExp.OutWidth, repExp.OutHeight)
	}
	if repExp.ShadowPixels <= repClip.ShadowPixels {
		t.Fatalf("expected expanded shadow pixels (%d) > clipped shadow pixels (%d)", repExp.ShadowPixels, repClip.ShadowPixels)
	}

	// Verify the expanded border around the shadow is unclipped (all 4 corners transparent).
	for _, pt := range [][2]int{
		{0, 0},
		{repExp.OutWidth - 1, 0},
		{0, repExp.OutHeight - 1},
		{repExp.OutWidth - 1, repExp.OutHeight - 1},
	} {
		if a := outExp.NRGBAAt(pt[0], pt[1]).A; a != 0 {
			t.Fatalf("expected unclipped corner (%d,%d) to have A=0, got %d", pt[0], pt[1], a)
		}
	}
}

func TestTexShadowShadowOnly(t *testing.T) {
	src := tshdMakeRedSquare(32, 10, 22)
	opts := DefaultTexShadowOptions()
	opts.OffsetX = 4
	opts.OffsetY = 4
	opts.Blur = 2.0
	opts.Color = "#000000"
	opts.ShadowOnly = true

	out, rep, err := TexShadow(src, opts)
	if err != nil {
		t.Fatalf("TexShadow (shadow-only): %v", err)
	}
	if !rep.ShadowOnly {
		t.Fatalf("expected report.ShadowOnly=true")
	}

	nonZeroAlpha := 0
	for y := range 32 {
		for x := range 32 {
			px := out.NRGBAAt(x, y)
			if px.R != 0 || px.G != 0 || px.B != 0 {
				t.Fatalf("expected zero foreground RGB at (%d,%d), got %+v", x, y, px)
			}
			if px.A > 0 {
				nonZeroAlpha++
			}
		}
	}
	if nonZeroAlpha == 0 {
		t.Fatalf("expected non-empty shadow layer")
	}
}

func TestTexShadowSpreadAndOuterGlow(t *testing.T) {
	src := tshdMakeRedSquare(32, 12, 20)

	baseOpts := DefaultTexShadowOptions()
	baseOpts.OffsetX = 0
	baseOpts.OffsetY = 0
	baseOpts.Blur = 1.0
	baseOpts.Spread = 0
	baseOpts.Color = "#00FFFF"
	baseOpts.Opacity = 0.8

	outBase, repBase, err := TexShadow(src, baseOpts)
	if err != nil {
		t.Fatalf("TexShadow base glow: %v", err)
	}
	if repBase.Color != "#00ffff" {
		t.Fatalf("expected normalized color #00ffff, got %q", repBase.Color)
	}

	// Verify cyan glow is symmetric on all 4 sides around the centered square.
	for _, pt := range [][2]int{{11, 16}, {20, 16}, {16, 11}, {16, 20}} {
		px := outBase.NRGBAAt(pt[0], pt[1])
		if px.R != 0 || px.G != 255 || px.B != 255 || px.A == 0 {
			t.Fatalf("expected cyan glow at (%d,%d), got %+v", pt[0], pt[1], px)
		}
	}

	spreadOpts := baseOpts
	spreadOpts.Spread = 2
	_, repSpread, err := TexShadow(src, spreadOpts)
	if err != nil {
		t.Fatalf("TexShadow spread=2: %v", err)
	}
	if repSpread.ShadowPixels <= repBase.ShadowPixels {
		t.Fatalf("expected spread=2 shadow pixels (%d) > spread=0 (%d)", repSpread.ShadowPixels, repBase.ShadowPixels)
	}
}

func TestTexShadowDeterminism(t *testing.T) {
	src := tshdMakeRedSquare(24, 8, 16)
	opts := DefaultTexShadowOptions()
	opts.OffsetX = 3
	opts.OffsetY = 2
	opts.Blur = 2.5
	opts.Spread = 1
	opts.Color = "#123456"
	opts.Opacity = 0.7
	opts.Expand = true

	out1, rep1, err := TexShadow(src, opts)
	if err != nil {
		t.Fatalf("first TexShadow: %v", err)
	}
	out2, rep2, err := TexShadow(src, opts)
	if err != nil {
		t.Fatalf("second TexShadow: %v", err)
	}
	if rep1 != rep2 {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatalf("pixel output is not deterministic")
	}
}

func TestTexShadowFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	outPath := filepath.Join(dir, "shadow.png")

	src := tshdMakeRedSquare(24, 8, 16)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexShadowOptions()
	opts.OffsetX = 3
	opts.OffsetY = 3
	opts.Blur = 2.0
	opts.Expand = true

	rep, err := TexShadowFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexShadowFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath {
		t.Fatalf("unexpected paths in report: %+v", rep)
	}
	if rep.ShadowPixels <= 0 {
		t.Fatalf("expected ShadowPixels > 0, got %d", rep.ShadowPixels)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode output png: %v", err)
	}
	if decoded.Bounds().Dx() != rep.OutWidth || decoded.Bounds().Dy() != rep.OutHeight {
		t.Fatalf("decoded bounds %v != report %dx%d", decoded.Bounds(), rep.OutWidth, rep.OutHeight)
	}
}

func TestTexShadowInvalidOptions(t *testing.T) {
	src := tshdMakeRedSquare(16, 4, 12)

	if _, _, err := TexShadow(nil, DefaultTexShadowOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexShadow(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexShadowOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	cases := []struct {
		name   string
		mutate func(*TexShadowOptions)
	}{
		{"negative blur", func(o *TexShadowOptions) { o.Blur = -1 }},
		{"nan blur", func(o *TexShadowOptions) { o.Blur = math.NaN() }},
		{"inf blur", func(o *TexShadowOptions) { o.Blur = math.Inf(1) }},
		{"negative spread", func(o *TexShadowOptions) { o.Spread = -1 }},
		{"opacity below 0", func(o *TexShadowOptions) { o.Opacity = -0.1 }},
		{"opacity above 1", func(o *TexShadowOptions) { o.Opacity = 1.1 }},
		{"nan opacity", func(o *TexShadowOptions) { o.Opacity = math.NaN() }},
		{"bad color format", func(o *TexShadowOptions) { o.Color = "red" }},
		{"short hex color", func(o *TexShadowOptions) { o.Color = "#fff" }},
		{"non-hex color", func(o *TexShadowOptions) { o.Color = "#gggggg" }},
	}
	for _, tc := range cases {
		opts := DefaultTexShadowOptions()
		tc.mutate(&opts)
		if _, _, err := TexShadow(src, opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	_ = mediaexr.WritePNG(inPath, src)
	if _, err := TexShadowFile("", filepath.Join(dir, "out.png"), DefaultTexShadowOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexShadowFile(inPath, "", DefaultTexShadowOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexShadowFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexShadowOptions()); err == nil {
		t.Fatalf("expected error for non-png output")
	}
}
