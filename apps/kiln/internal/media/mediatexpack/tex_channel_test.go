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

func tchxMakeSampleImage() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	pixels := []color.NRGBA{
		{R: 255, G: 0, B: 0, A: 255},
		{R: 0, G: 255, B: 0, A: 128},
		{R: 0, G: 0, B: 255, A: 64},
		{R: 60, G: 120, B: 180, A: 200},
		{R: 10, G: 20, B: 30, A: 40},
		{R: 200, G: 150, B: 50, A: 255},
		{R: 128, G: 128, B: 128, A: 0},
		{R: 0, G: 0, B: 0, A: 255},
	}
	for i, px := range pixels {
		img.SetNRGBA(i%4, i/4, px)
	}
	return img
}

func TestTexChannelIdentity(t *testing.T) {
	src := tchxMakeSampleImage()
	out, rep, err := TexChannel(src, DefaultTexChannelRemapOptions())
	if err != nil {
		t.Fatalf("TexChannel identity failed: %v", err)
	}
	if rep.Width != 4 || rep.Height != 2 {
		t.Fatalf("unexpected dimensions: %dx%d", rep.Width, rep.Height)
	}
	if rep.R != "r" || rep.G != "g" || rep.B != "b" || rep.A != "a" {
		t.Fatalf("unexpected report exprs: %+v", rep)
	}
	if !bytes.Equal(out.Pix, src.Pix) {
		t.Fatalf("identity pass modified pixels")
	}
}

func TestTexChannelSwizzle(t *testing.T) {
	src := tchxMakeSampleImage()

	// bgra swizzle
	outBGRA, repBGRA, err := TexChannel(src, TexChannelRemapOptions{Swizzle: "bgra"})
	if err != nil {
		t.Fatalf("swizzle bgra failed: %v", err)
	}
	if repBGRA.R != "b" || repBGRA.G != "g" || repBGRA.B != "r" || repBGRA.A != "a" {
		t.Fatalf("unexpected bgra report: %+v", repBGRA)
	}
	for y := range 2 {
		for x := range 4 {
			inPx := src.NRGBAAt(x, y)
			got := outBGRA.NRGBAAt(x, y)
			want := color.NRGBA{R: inPx.B, G: inPx.G, B: inPx.R, A: inPx.A}
			if got != want {
				t.Fatalf("bgra (%d,%d): got %+v, want %+v", x, y, got, want)
			}
		}
	}

	// rrr1 swizzle
	outRRR1, repRRR1, err := TexChannel(src, TexChannelRemapOptions{Swizzle: "rrr1"})
	if err != nil {
		t.Fatalf("swizzle rrr1 failed: %v", err)
	}
	if repRRR1.R != "r" || repRRR1.G != "r" || repRRR1.B != "r" || repRRR1.A != "1" {
		t.Fatalf("unexpected rrr1 report: %+v", repRRR1)
	}
	for y := range 2 {
		for x := range 4 {
			inPx := src.NRGBAAt(x, y)
			got := outRRR1.NRGBAAt(x, y)
			want := color.NRGBA{R: inPx.R, G: inPx.R, B: inPx.R, A: 255}
			if got != want {
				t.Fatalf("rrr1 (%d,%d): got %+v, want %+v", x, y, got, want)
			}
		}
	}

	// Swizzle overridden by explicit channel
	outOverride, repOverride, err := TexChannel(src, TexChannelRemapOptions{Swizzle: "bgra", A: "0"})
	if err != nil {
		t.Fatalf("swizzle with override failed: %v", err)
	}
	if repOverride.R != "b" || repOverride.A != "0" {
		t.Fatalf("unexpected override report: %+v", repOverride)
	}
	if got := outOverride.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 0, B: 255, A: 0}) {
		t.Fatalf("override (0,0): got %+v", got)
	}
}

func TestTexChannelExpressions(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 100, G: 200, B: 50, A: 120})
	src.SetNRGBA(1, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 0})

	out, rep, err := TexChannel(src, TexChannelRemapOptions{
		R: "1-g",
		G: "luma",
		B: "0.5",
		A: "1",
	})
	if err != nil {
		t.Fatalf("expressions failed: %v", err)
	}
	if rep.R != "1-g" || rep.G != "luma" || rep.B != "0.5" || rep.A != "1" {
		t.Fatalf("unexpected report: %+v", rep)
	}

	wantLuma0 := uint8(math.Round((0.2126*(100.0/255.0) + 0.7152*(200.0/255.0) + 0.0722*(50.0/255.0)) * 255.0))
	want0 := color.NRGBA{R: 55, G: wantLuma0, B: 128, A: 255}
	if got := out.NRGBAAt(0, 0); got != want0 {
		t.Fatalf("pixel (0,0): got %+v, want %+v", got, want0)
	}

	wantLuma1 := uint8(math.Round(0.2126 * 255.0))
	want1 := color.NRGBA{R: 255, G: wantLuma1, B: 128, A: 255}
	if got := out.NRGBAAt(1, 0); got != want1 {
		t.Fatalf("pixel (1,0): got %+v, want %+v", got, want1)
	}

	// Also verify ! prefix and 1-luma
	outBang, repBang, err := TexChannel(src, TexChannelRemapOptions{
		R: "!r",
		G: "1-luma",
		B: "!0.25",
		A: "a",
	})
	if err != nil {
		t.Fatalf("bang prefix failed: %v", err)
	}
	if repBang.R != "1-r" || repBang.G != "1-luma" || repBang.B != "0.75" || repBang.A != "a" {
		t.Fatalf("unexpected bang report: %+v", repBang)
	}
	if got := outBang.NRGBAAt(0, 0); got.R != 155 || got.B != uint8(math.Round(0.75*255.0)) || got.A != 120 {
		t.Fatalf("bang pixel (0,0): got %+v", got)
	}
}

func TestTexChannelInvertAndReducers(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 30, G: 90, B: 180, A: 210})

	// -invert rg
	outInv, repInv, err := TexChannel(src, TexChannelRemapOptions{Invert: "rg"})
	if err != nil {
		t.Fatalf("invert rg failed: %v", err)
	}
	if repInv.R != "1-r" || repInv.G != "1-g" || repInv.B != "b" || repInv.A != "a" {
		t.Fatalf("unexpected invert report: %+v", repInv)
	}
	wantInv := color.NRGBA{R: 225, G: 165, B: 180, A: 210}
	if got := outInv.NRGBAAt(0, 0); got != wantInv {
		t.Fatalf("invert rg: got %+v, want %+v", got, wantInv)
	}

	// avg / min / max
	outRed, repRed, err := TexChannel(src, TexChannelRemapOptions{
		R: "avg",
		G: "min",
		B: "max",
		A: "1",
	})
	if err != nil {
		t.Fatalf("reducers failed: %v", err)
	}
	if repRed.R != "avg" || repRed.G != "min" || repRed.B != "max" || repRed.A != "1" {
		t.Fatalf("unexpected reducers report: %+v", repRed)
	}
	wantRed := color.NRGBA{R: 100, G: 30, B: 180, A: 255}
	if got := outRed.NRGBAAt(0, 0); got != wantRed {
		t.Fatalf("reducers: got %+v, want %+v", got, wantRed)
	}
	if math.Abs(repRed.MeanRGBA[0]-100.0/255.0) > 1e-5 || math.Abs(repRed.MeanRGBA[3]-1.0) > 1e-6 {
		t.Fatalf("unexpected MeanRGBA: %+v", repRed.MeanRGBA)
	}
}

func TestTexChannelDeterminismAndFile(t *testing.T) {
	src := tchxMakeSampleImage()
	opts := TexChannelRemapOptions{R: "1-g", G: "luma", B: "avg", A: "max", Invert: "b"}

	a, repA, err := TexChannel(src, opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	b, repB, err := TexChannel(src, opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) || repA != repB {
		t.Fatalf("non-deterministic output")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}
	fileRep, err := TexChannelFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexChannelFile failed: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath || fileRep.MeanRGBA != repA.MeanRGBA {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}
}

func TestTexChannelErrors(t *testing.T) {
	src := tchxMakeSampleImage()

	if _, _, err := TexChannel(nil, DefaultTexChannelRemapOptions()); err == nil {
		t.Fatal("expected error for nil image")
	}

	badCases := []TexChannelRemapOptions{
		{R: "foo"},
		{G: "1-"},
		{B: "!"},
		{A: "-0.1"},
		{R: "1.5"},
		{R: "NaN"},
		{R: "1-1-r"},
		{Swizzle: "rgb"},
		{Swizzle: "rgbad"},
		{Swizzle: "rgbx"},
		{Invert: "x"},
		{Invert: "1"},
	}
	for _, tc := range badCases {
		if _, _, err := TexChannel(src, tc); err == nil {
			t.Fatalf("expected error for options %+v, got nil", tc)
		}
	}
}
