package mediaexr

import (
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"
)

func tchnSolidImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexChannelSwizzleModes(t *testing.T) {
	src := tchnSolidImage(4, 4, color.NRGBA{R: 200, G: 100, B: 50, A: 180})
	// Rec. 709 luminance of (200, 100, 50) = 0.2126*200 + 0.7152*100 + 0.0722*50 = 42.52 + 71.52 + 3.61 = 117.65 -> 118
	const wantLuma uint8 = 118

	cases := []struct {
		name    string
		swizzle string
		want    color.NRGBA
	}{
		{name: "default-empty", swizzle: "", want: color.NRGBA{R: 200, G: 100, B: 50, A: 180}},
		{name: "rgba", swizzle: "rgba", want: color.NRGBA{R: 200, G: 100, B: 50, A: 180}},
		{name: "bgra", swizzle: "bgra", want: color.NRGBA{R: 50, G: 100, B: 200, A: 180}},
		{name: "rGba-flip-green", swizzle: "rGba", want: color.NRGBA{R: 200, G: 155, B: 50, A: 180}},
		{name: "rrr1-red-grayscale", swizzle: "rrr1", want: color.NRGBA{R: 200, G: 200, B: 200, A: 255}},
		{name: "aaa1-alpha-extract", swizzle: "aaa1", want: color.NRGBA{R: 180, G: 180, B: 180, A: 255}},
		{name: "01la", swizzle: "01la", want: color.NRGBA{R: 0, G: 255, B: wantLuma, A: 180}},
		{name: "RBAL-all-inverted", swizzle: "RBAL", want: color.NRGBA{R: 55, G: 205, B: 75, A: 255 - wantLuma}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, rep, err := TransformTextureChannels(src, nil, TexChannelOptions{Swizzle: tc.swizzle})
			if err != nil {
				t.Fatalf("TransformTextureChannels(%q): %v", tc.swizzle, err)
			}
			got := out.NRGBAAt(2, 2)
			if got != tc.want {
				t.Fatalf("pixel = %+v, want %+v", got, tc.want)
			}
			wantSwizzle := tc.swizzle
			if wantSwizzle == "" {
				wantSwizzle = "rgba"
			}
			if rep.Swizzle != wantSwizzle || rep.Width != 4 || rep.Height != 4 {
				t.Fatalf("unexpected report: %+v", rep)
			}
		})
	}
}

func TestTexChannelFlipNormalYAndRenormalize(t *testing.T) {
	// OpenGL tangent-space normal tilted +X, +Y, +Z, then slightly unnormalized.
	src := tchnSolidImage(4, 4, color.NRGBA{R: 220, G: 180, B: 200, A: 255})

	flipped, repFlip, err := TransformTextureChannels(src, nil, TexChannelOptions{FlipNormalY: true})
	if err != nil {
		t.Fatalf("FlipNormalY: %v", err)
	}
	if !repFlip.FlipNormalY || repFlip.Renormalized {
		t.Fatalf("unexpected flip report: %+v", repFlip)
	}
	pFlip := flipped.NRGBAAt(1, 1)
	if pFlip != (color.NRGBA{R: 220, G: 75, B: 200, A: 255}) {
		t.Fatalf("flipped normal = %+v, want {220 75 200 255}", pFlip)
	}

	// Flip + Renormalize should produce a unit-length tangent-space normal with flipped Y.
	normImg, repNorm, err := TransformTextureChannels(src, nil, TexChannelOptions{
		FlipNormalY: true,
		Renormalize: true,
	})
	if err != nil {
		t.Fatalf("FlipNormalY+Renormalize: %v", err)
	}
	if !repNorm.FlipNormalY || !repNorm.Renormalized {
		t.Fatalf("unexpected renorm report: %+v", repNorm)
	}
	p := normImg.NRGBAAt(1, 1)
	nx := float64(p.R)/255.0*2.0 - 1.0
	ny := float64(p.G)/255.0*2.0 - 1.0
	nz := float64(p.B)/255.0*2.0 - 1.0
	length := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if math.Abs(length-1.0) > 0.02 {
		t.Fatalf("renormalized normal (%v) length = %.4f, want ~1.0", p, length)
	}
	if ny >= 0 {
		t.Fatalf("expected negative Y after FlipNormalY, got ny=%.4f (G=%d)", ny, p.G)
	}

	// Degenerate zero vector (127.5, 127.5, 127.5) -> flat normal (0, 0, 1) => (128, 128, 255).
	zeroSrc := tchnSolidImage(2, 2, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	flatOut, _, err := TransformTextureChannels(zeroSrc, nil, TexChannelOptions{Renormalize: true})
	if err != nil {
		t.Fatalf("Renormalize degenerate: %v", err)
	}
	fp := flatOut.NRGBAAt(0, 0)
	if fp.B < 250 {
		t.Fatalf("expected +Z flat normal for near-zero input, got %+v", fp)
	}
}

func TestTexChannelAlphaMaskInjection(t *testing.T) {
	src := tchnSolidImage(8, 8, color.NRGBA{R: 120, G: 180, B: 240, A: 255})

	// Same-size alpha mask: left half 0, right half 200.
	sameMask := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			v := uint8(0)
			if x >= 4 {
				v = 200
			}
			sameMask.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	outSame, repSame, err := TransformTextureChannels(src, sameMask, TexChannelOptions{})
	if err != nil {
		t.Fatalf("same-size mask: %v", err)
	}
	if !repSame.AlphaInjected {
		t.Fatalf("expected AlphaInjected=true, got %+v", repSame)
	}
	if got := outSame.NRGBAAt(1, 3); got != (color.NRGBA{R: 120, G: 180, B: 240, A: 0}) {
		t.Fatalf("left pixel = %+v, want alpha 0", got)
	}
	if got := outSame.NRGBAAt(6, 3); got != (color.NRGBA{R: 120, G: 180, B: 240, A: 200}) {
		t.Fatalf("right pixel = %+v, want alpha 200", got)
	}

	// Resized mask (2x2 -> 8x8 bilinear): top-left=0, top-right=255, bottom-left=0, bottom-right=255.
	smallMask := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	smallMask.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	smallMask.SetNRGBA(1, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	smallMask.SetNRGBA(0, 1, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	smallMask.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	outResized, repResized, err := TransformTextureChannels(src, smallMask, TexChannelOptions{})
	if err != nil {
		t.Fatalf("resized mask: %v", err)
	}
	if !repResized.AlphaInjected {
		t.Fatalf("expected AlphaInjected=true on resized mask")
	}
	leftA := outResized.NRGBAAt(0, 4).A
	midA := outResized.NRGBAAt(4, 4).A
	rightA := outResized.NRGBAAt(7, 4).A
	if leftA != 0 || rightA != 255 || midA <= leftA || midA >= rightA {
		t.Fatalf("expected smooth bilinear alpha ramp across x: left=%d mid=%d right=%d", leftA, midA, rightA)
	}
}

func TestTexChannelPremultiplyRoundTrip(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 128})
	src.SetNRGBA(1, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 0})

	premul, _, err := TransformTextureChannels(src, nil, TexChannelOptions{Premultiply: true})
	if err != nil {
		t.Fatalf("Premultiply: %v", err)
	}
	p0 := premul.NRGBAAt(0, 0)
	if p0 != (color.NRGBA{R: 100, G: 50, B: 25, A: 128}) {
		t.Fatalf("premul pixel 0 = %+v, want {100 50 25 128}", p0)
	}
	p1 := premul.NRGBAAt(1, 0)
	if p1 != (color.NRGBA{R: 0, G: 0, B: 0, A: 0}) {
		t.Fatalf("premul zero-alpha pixel = %+v, want {0 0 0 0}", p1)
	}

	unpremul, _, err := TransformTextureChannels(premul, nil, TexChannelOptions{Unpremultiply: true})
	if err != nil {
		t.Fatalf("Unpremultiply: %v", err)
	}
	u0 := unpremul.NRGBAAt(0, 0)
	if math.Abs(float64(u0.R)-200) > 2 || math.Abs(float64(u0.G)-100) > 2 || math.Abs(float64(u0.B)-50) > 2 || u0.A != 128 {
		t.Fatalf("unpremul round-trip pixel 0 = %+v, want ~{200 100 50 128}", u0)
	}
	u1 := unpremul.NRGBAAt(1, 0)
	if u1 != (color.NRGBA{R: 0, G: 0, B: 0, A: 0}) {
		t.Fatalf("unpremul zero-alpha pixel = %+v, want {0 0 0 0}", u1)
	}
}

func TestTexChannelValidationErrors(t *testing.T) {
	valid := tchnSolidImage(2, 2, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	empty := image.NewNRGBA(image.Rect(0, 0, 0, 0))

	if _, _, err := TransformTextureChannels(nil, nil, TexChannelOptions{}); err == nil {
		t.Fatal("expected error for nil source")
	}
	if _, _, err := TransformTextureChannels(empty, nil, TexChannelOptions{}); err == nil {
		t.Fatal("expected error for empty source")
	}
	if _, _, err := TransformTextureChannels(valid, empty, TexChannelOptions{}); err == nil {
		t.Fatal("expected error for empty alpha mask")
	}
	if _, _, err := TransformTextureChannels(valid, nil, TexChannelOptions{Premultiply: true, Unpremultiply: true}); err == nil {
		t.Fatal("expected error for premultiply + unpremultiply")
	}
	for _, bad := range []string{"rgb", "rgbaa", "rgxa", "rg2a", "r-ga"} {
		if _, _, err := TransformTextureChannels(valid, nil, TexChannelOptions{Swizzle: bad}); err == nil {
			t.Fatalf("expected error for invalid swizzle %q", bad)
		}
	}
	if _, err := TransformTextureChannelsFile("", "out.png", TexChannelOptions{}); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := TransformTextureChannelsFile("in.png", "", TexChannelOptions{}); err == nil {
		t.Fatal("expected error for empty output path")
	}
}

func TestTexChannelFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	maskPath := filepath.Join(dir, "mask.png")
	outPath := filepath.Join(dir, "sub", "out.png")

	src := tchnSolidImage(4, 4, color.NRGBA{R: 255, G: 0, B: 128, A: 255})
	mask := tchnSolidImage(2, 2, color.NRGBA{R: 64, G: 64, B: 64, A: 255})
	if err := WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG src: %v", err)
	}
	if err := WritePNG(maskPath, mask); err != nil {
		t.Fatalf("WritePNG mask: %v", err)
	}

	rep, err := TransformTextureChannelsFile(inPath, outPath, TexChannelOptions{
		Swizzle:       "rGba",
		AlphaMaskPath: maskPath,
	})
	if err != nil {
		t.Fatalf("TransformTextureChannelsFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 4 || rep.Height != 4 || !rep.AlphaInjected {
		t.Fatalf("unexpected file report: %+v", rep)
	}
	if rep.ChannelMeans[0] != 1.0 || rep.ChannelMeans[1] != 1.0 {
		t.Fatalf("unexpected channel means: %+v", rep.ChannelMeans)
	}

	decoded, err := tchnDecodeImage(outPath)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	got := tchnToNRGBA(decoded).NRGBAAt(2, 2)
	if got != (color.NRGBA{R: 255, G: 255, B: 128, A: 64}) {
		t.Fatalf("decoded output pixel = %+v, want {255 255 128 64}", got)
	}
}

func TestTexChannelExpressionsAndInvert(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 100, G: 200, B: 50, A: 120})
	src.SetNRGBA(1, 0, color.NRGBA{R: 30, G: 90, B: 180, A: 210})

	out, rep, err := TransformTextureChannels(src, nil, TexChannelOptions{Exprs: [4]string{"1-g", "luma", "!0.25", "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := rep.Channels; len(got) != 4 || got[0] != "1-g" || got[1] != "luma" || got[2] != "0.75" || got[3] != "1" {
		t.Fatalf("Channels = %v, want [1-g luma 0.75 1]", got)
	}
	wantLuma := uint8(math.Round(0.2126*100 + 0.7152*200 + 0.0722*50))
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 55, G: wantLuma, B: 191, A: 255}) {
		t.Fatalf("pixel (0,0) = %+v", got)
	}

	// Reducers, a swizzle token kept where no expression is given, and -invert toggling an inverted source and flipping a constant.
	out, rep, err = TransformTextureChannels(src, nil, TexChannelOptions{Swizzle: "Rgb0", Exprs: [4]string{"", "avg", "max", ""}, Invert: "rgba"})
	if err != nil {
		t.Fatal(err)
	}
	if got := rep.Channels; got[0] != "r" || got[1] != "1-avg" || got[2] != "1-max" || got[3] != "1" {
		t.Fatalf("Channels = %v, want [r 1-avg 1-max 1]", got)
	}
	if got := out.NRGBAAt(1, 0); got != (color.NRGBA{R: 30, G: 155, B: 75, A: 255}) {
		t.Fatalf("pixel (1,0) = %+v, want {30 155 75 255}", got)
	}

	// The swizzle alone leaves Channels unset, so the report reads as before.
	if _, rep, err := TransformTextureChannels(src, nil, TexChannelOptions{Swizzle: "bgra"}); err != nil || rep.Channels != nil || rep.Linear {
		t.Fatalf("swizzle only: err %v, report %+v", err, rep)
	}

	for _, opts := range []TexChannelOptions{
		{Exprs: [4]string{"x"}},
		{Exprs: [4]string{"", "2"}},
		{Exprs: [4]string{"", "", "!"}},
		{Invert: "q"},
	} {
		if _, _, err := TransformTextureChannels(src, nil, opts); err == nil {
			t.Errorf("TransformTextureChannels(%+v) = nil error", opts)
		}
	}
}

func TestTexChannelLinearInvert(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 128, B: 255, A: 128})
	out, rep, err := TransformTextureChannels(src, nil, TexChannelOptions{Invert: "rgba", Linear: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Linear {
		t.Fatal("report.Linear = false")
	}
	p := out.NRGBAAt(0, 0)
	// Endpoints map exactly; sRGB 128 (about 0.216 linear) inverts to about 0.784 linear, about 229 in sRGB; alpha inverts as stored.
	if p.R != 255 || p.B != 0 || p.G < 225 || p.G > 233 || p.A != 127 {
		t.Fatalf("linear invert = %+v, want R 255, G about 229, B 0, A 127", p)
	}
	// An inverted alpha source stays linear even with -linear, wherever it goes.
	out, _, err = TransformTextureChannels(src, nil, TexChannelOptions{Swizzle: "Aaaa", Linear: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := out.NRGBAAt(0, 0).R; got != 127 {
		t.Fatalf("inverted alpha source = %d, want 127", got)
	}
}
