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

func TestTexPaletteSwapExactMode(t *testing.T) {
	// 6x2 sprite: 4 red, 4 green, 2 blue, 2 transparent pixels.
	src := image.NewNRGBA(image.Rect(0, 0, 6, 2))
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	green := color.NRGBA{R: 0, G: 255, B: 0, A: 255}
	blue := color.NRGBA{R: 0, G: 0, B: 255, A: 200}
	transparent := color.NRGBA{R: 255, G: 0, B: 0, A: 0}

	for y := range 2 {
		src.SetNRGBA(0, y, red)
		src.SetNRGBA(1, y, red)
		src.SetNRGBA(2, y, green)
		src.SetNRGBA(3, y, green)
		src.SetNRGBA(4, y, blue)
		src.SetNRGBA(5, y, transparent)
	}

	pairs, err := ParseTexPaletteSwapMap("#ff0000=#0000ff")
	if err != nil {
		t.Fatalf("ParseTexPaletteSwapMap: %v", err)
	}
	opts := DefaultTexPaletteSwapOptions()
	opts.Pairs = pairs

	out, rep, err := TexPaletteSwap(src, opts)
	if err != nil {
		t.Fatalf("TexPaletteSwap: %v", err)
	}
	if rep.Width != 6 || rep.Height != 2 || rep.Mode != TexPaletteSwapModeExact ||
		rep.PairCount != 1 || rep.SwappedPixels != 4 || rep.TotalPixels != 12 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	wantFrac := tpswRound6(4.0 / 12.0)
	if rep.SwappedFraction != wantFrac {
		t.Fatalf("SwappedFraction=%v, want %v", rep.SwappedFraction, wantFrac)
	}

	for y := range 2 {
		for x := range 2 {
			got := out.NRGBAAt(x, y)
			if got != (color.NRGBA{R: 0, G: 0, B: 255, A: 255}) {
				t.Fatalf("red pixel (%d,%d) got %+v, want pure blue", x, y, got)
			}
		}
		for x := 2; x < 4; x++ {
			if got := out.NRGBAAt(x, y); got != green {
				t.Fatalf("green pixel (%d,%d) modified: got %+v, want %+v", x, y, got, green)
			}
		}
		if got := out.NRGBAAt(4, y); got != blue {
			t.Fatalf("blue pixel (4,%d) modified: got %+v, want %+v", y, got, blue)
		}
		if got := out.NRGBAAt(5, y); got != transparent {
			t.Fatalf("transparent pixel (5,%d) modified: got %+v, want %+v", y, got, transparent)
		}
	}
}

func TestTexPaletteSwapNearestMode(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 210, G: 40, B: 30, A: 255})  // nearest to red
	src.SetNRGBA(1, 0, color.NRGBA{R: 30, G: 200, B: 50, A: 180})  // nearest to green, semi-transparent
	src.SetNRGBA(2, 0, color.NRGBA{R: 240, G: 100, B: 20, A: 255}) // nearest to red
	src.SetNRGBA(3, 0, color.NRGBA{R: 120, G: 120, B: 120, A: 0})  // transparent, untouched

	opts := DefaultTexPaletteSwapOptions()
	opts.Mode = TexPaletteSwapModeNearest
	opts.FromPalette = []string{"#ff0000", "#00ff00"}
	opts.ToPalette = []string{"#0000ff", "#ffff00"}

	out, rep, err := TexPaletteSwap(src, opts)
	if err != nil {
		t.Fatalf("TexPaletteSwap nearest: %v", err)
	}
	if rep.Mode != TexPaletteSwapModeNearest || rep.PairCount != 2 || rep.SwappedPixels != 3 || rep.TotalPixels != 4 {
		t.Fatalf("unexpected nearest report: %+v", rep)
	}

	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 0, B: 255, A: 255}) {
		t.Fatalf("pixel 0 got %+v, want blue", got)
	}
	if got := out.NRGBAAt(1, 0); got != (color.NRGBA{R: 255, G: 255, B: 0, A: 180}) {
		t.Fatalf("pixel 1 got %+v, want yellow with A=180", got)
	}
	if got := out.NRGBAAt(2, 0); got != (color.NRGBA{R: 0, G: 0, B: 255, A: 255}) {
		t.Fatalf("pixel 2 got %+v, want blue", got)
	}
	if got := out.NRGBAAt(3, 0); got != (color.NRGBA{R: 120, G: 120, B: 120, A: 0}) {
		t.Fatalf("transparent pixel 3 modified: got %+v", got)
	}
}

func TestTexPaletteSwapPreserveLumaGradient(t *testing.T) {
	// Horizontal dark-red to bright-red gradient.
	const w = 5
	reds := []uint8{64, 112, 160, 208, 255}
	src := image.NewNRGBA(image.Rect(0, 0, w, 1))
	for x, r := range reds {
		src.SetNRGBA(x, 0, color.NRGBA{R: r, G: 0, B: 0, A: 255})
	}

	opts := DefaultTexPaletteSwapOptions()
	opts.Mode = TexPaletteSwapModePreserveLuma
	opts.Pairs = []TexPaletteSwapPair{{From: "#c00000", To: "#0066ff"}}
	opts.Tolerance = 0.8

	out, rep, err := TexPaletteSwap(src, opts)
	if err != nil {
		t.Fatalf("TexPaletteSwap preserve-luma: %v", err)
	}
	if rep.SwappedPixels != w {
		t.Fatalf("SwappedPixels=%d, want %d", rep.SwappedPixels, w)
	}

	prevLuma := -1.0
	for x := range w {
		c := out.NRGBAAt(x, 0)
		// Blue channel should dominate red channel (shifted from red hue to blue hue).
		if c.B <= c.R {
			t.Fatalf("pixel %d did not shift hue to blue: got %+v", x, c)
		}
		luma := tpswLuma(float64(c.R)/255.0, float64(c.G)/255.0, float64(c.B)/255.0)
		if luma <= prevLuma {
			t.Fatalf("luminance ordering not strictly increasing at x=%d: prev=%.6f curr=%.6f color=%+v",
				x, prevLuma, luma, c)
		}
		prevLuma = luma
	}
}

func TestTexPaletteSwapStrengthAndSoftness(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 255, G: 26, B: 0, A: 255}) // dist ~ 0.102 from #ff0000

	opts := DefaultTexPaletteSwapOptions()
	opts.Pairs = []TexPaletteSwapPair{{From: "#ff0000", To: "#0000ff"}}
	opts.Tolerance = 0.05
	opts.Softness = 0.10
	opts.Strength = 0.5

	out, rep, err := TexPaletteSwap(src, opts)
	if err != nil {
		t.Fatalf("TexPaletteSwap strength/softness: %v", err)
	}
	if rep.SwappedPixels != 2 {
		t.Fatalf("SwappedPixels=%d, want 2", rep.SwappedPixels)
	}
	// Pixel 0: exact match with Strength=0.5 -> ~50% red + 50% blue.
	p0 := out.NRGBAAt(0, 0)
	if p0.R < 126 || p0.R > 129 || p0.G != 0 || p0.B < 126 || p0.B > 129 || p0.A != 255 {
		t.Fatalf("pixel 0 unexpected 50%% blend: %+v", p0)
	}
	// Pixel 1: inside softness band -> partially swapped, less blue than pixel 0.
	p1 := out.NRGBAAt(1, 0)
	if p1.B == 0 || p1.B >= p0.B {
		t.Fatalf("pixel 1 expected softer blend than pixel 0: p0=%+v p1=%+v", p0, p1)
	}
}

func TestTexPaletteSwapDeterminismAndFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	out1 := filepath.Join(dir, "out1.png")
	out2 := filepath.Join(dir, "out2.png")

	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			if (x+y)%2 == 0 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 136, G: 0, B: 0, A: 220})
			}
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexPaletteSwapOptions()
	opts.FromPalette = []string{"#ff0000", "#880000"}
	opts.ToPalette = []string{"#0066ff", "#002288"}

	rep1, err := TexPaletteSwapFile(inPath, out1, opts)
	if err != nil {
		t.Fatalf("TexPaletteSwapFile 1: %v", err)
	}
	rep2, err := TexPaletteSwapFile(inPath, out2, opts)
	if err != nil {
		t.Fatalf("TexPaletteSwapFile 2: %v", err)
	}
	if rep1.SwappedPixels != 64 || rep2.SwappedPixels != 64 || rep1.Input != inPath || rep1.Output != out1 {
		t.Fatalf("unexpected file reports: %+v / %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic PNG output across identical runs")
	}
}

func TestTexPaletteSwapInvalidOptions(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))

	cases := []struct {
		name string
		img  image.Image
		opts TexPaletteSwapOptions
	}{
		{
			name: "nil image",
			img:  nil,
			opts: TexPaletteSwapOptions{
				Pairs:    []TexPaletteSwapPair{{From: "#ff0000", To: "#0000ff"}},
				Strength: 1,
			},
		},
		{
			name: "empty pairs",
			img:  img,
			opts: DefaultTexPaletteSwapOptions(),
		},
		{
			name: "mismatched palette lengths",
			img:  img,
			opts: TexPaletteSwapOptions{
				FromPalette: []string{"#ff0000", "#00ff00"},
				ToPalette:   []string{"#0000ff"},
				Strength:    1,
			},
		},
		{
			name: "both pairs and palettes",
			img:  img,
			opts: TexPaletteSwapOptions{
				Pairs:       []TexPaletteSwapPair{{From: "#ff0000", To: "#0000ff"}},
				FromPalette: []string{"#00ff00"},
				ToPalette:   []string{"#ffff00"},
				Strength:    1,
			},
		},
		{
			name: "bad hex in pair",
			img:  img,
			opts: TexPaletteSwapOptions{
				Pairs:    []TexPaletteSwapPair{{From: "#zzzzzz", To: "#0000ff"}},
				Strength: 1,
			},
		},
		{
			name: "bad hex in palette",
			img:  img,
			opts: TexPaletteSwapOptions{
				FromPalette: []string{"#ff0000"},
				ToPalette:   []string{"#12345"},
				Strength:    1,
			},
		},
		{
			name: "bad mode",
			img:  img,
			opts: TexPaletteSwapOptions{
				Pairs:    []TexPaletteSwapPair{{From: "#ff0000", To: "#0000ff"}},
				Mode:     "bogus",
				Strength: 1,
			},
		},
		{
			name: "negative tolerance",
			img:  img,
			opts: TexPaletteSwapOptions{
				Pairs:     []TexPaletteSwapPair{{From: "#ff0000", To: "#0000ff"}},
				Tolerance: -0.1,
				Strength:  1,
			},
		},
		{
			name: "tolerance above max",
			img:  img,
			opts: TexPaletteSwapOptions{
				Pairs:     []TexPaletteSwapPair{{From: "#ff0000", To: "#0000ff"}},
				Tolerance: 1.75,
				Strength:  1,
			},
		},
		{
			name: "softness out of range",
			img:  img,
			opts: TexPaletteSwapOptions{
				Pairs:    []TexPaletteSwapPair{{From: "#ff0000", To: "#0000ff"}},
				Softness: 1.2,
				Strength: 1,
			},
		},
		{
			name: "strength out of range",
			img:  img,
			opts: TexPaletteSwapOptions{
				Pairs:    []TexPaletteSwapPair{{From: "#ff0000", To: "#0000ff"}},
				Strength: 1.5,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := TexPaletteSwap(tc.img, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := ParseTexPaletteSwapMap("not-a-pair"); err == nil {
		t.Fatalf("expected error for invalid map syntax")
	}
	if _, err := ParseTexPaletteSwapPalette("#ff0000,#bad"); err == nil {
		t.Fatalf("expected error for invalid palette hex")
	}
}
