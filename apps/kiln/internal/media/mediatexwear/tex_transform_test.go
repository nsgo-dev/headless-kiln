package mediatexwear

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func txfmMakePattern(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x*30 + 10),
				G: uint8(y*40 + 20),
				B: uint8((x + y*w) * 15),
				A: uint8(200 + (x+y)%55),
			})
		}
	}
	return img
}

func TestTexTransformCrop(t *testing.T) {
	src := txfmMakePattern(6, 5)
	opts := DefaultTexTransformOptions()
	opts.HasCrop = true
	opts.Crop = [4]int{2, 1, 3, 2}

	out, rep, err := TransformTextureImage(src, opts)
	if err != nil {
		t.Fatalf("TransformTextureImage crop: %v", err)
	}
	if rep.WidthBefore != 6 || rep.HeightBefore != 5 || rep.WidthAfter != 3 || rep.HeightAfter != 2 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if out.Bounds().Dx() != 3 || out.Bounds().Dy() != 2 {
		t.Fatalf("bounds = %v, want 3x2", out.Bounds())
	}
	for y := range 2 {
		for x := range 3 {
			got := out.NRGBAAt(x, y)
			want := src.NRGBAAt(x+2, y+1)
			if got != want {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestTexTransformOffset(t *testing.T) {
	src := txfmMakePattern(4, 3)

	cases := []struct {
		name   string
		dx, dy int
	}{
		{"positive", 1, 2},
		{"negative", -1, -2},
		{"large_wrap", 9, -7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexTransformOptions()
			opts.OffsetX = tc.dx
			opts.OffsetY = tc.dy

			out, rep, err := TransformTextureImage(src, opts)
			if err != nil {
				t.Fatalf("TransformTextureImage offset: %v", err)
			}
			if rep.WidthAfter != 4 || rep.HeightAfter != 3 {
				t.Fatalf("unexpected size: %+v", rep)
			}
			for y := range 3 {
				for x := range 4 {
					sx := txfmMod(x-tc.dx, 4)
					sy := txfmMod(y-tc.dy, 3)
					got := out.NRGBAAt(x, y)
					want := src.NRGBAAt(sx, sy)
					if got != want {
						t.Fatalf("pixel (%d,%d) = %v, want src(%d,%d)=%v", x, y, got, sx, sy, want)
					}
				}
			}
		})
	}
}

func TestTexTransformFlip(t *testing.T) {
	src := txfmMakePattern(4, 3)

	// FlipH
	outH, repH, err := TransformTextureImage(src, TexTransformOptions{FlipH: true})
	if err != nil {
		t.Fatalf("FlipH: %v", err)
	}
	if !repH.FlipH || repH.FlipV {
		t.Fatalf("unexpected FlipH report: %+v", repH)
	}
	for y := range 3 {
		for x := range 4 {
			if got, want := outH.NRGBAAt(x, y), src.NRGBAAt(3-x, y); got != want {
				t.Fatalf("FlipH (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}

	// FlipV
	outV, repV, err := TransformTextureImage(src, TexTransformOptions{FlipV: true})
	if err != nil {
		t.Fatalf("FlipV: %v", err)
	}
	if repV.FlipH || !repV.FlipV {
		t.Fatalf("unexpected FlipV report: %+v", repV)
	}
	for y := range 3 {
		for x := range 4 {
			if got, want := outV.NRGBAAt(x, y), src.NRGBAAt(x, 2-y); got != want {
				t.Fatalf("FlipV (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}

	// FlipH + FlipV
	outHV, _, err := TransformTextureImage(src, TexTransformOptions{FlipH: true, FlipV: true})
	if err != nil {
		t.Fatalf("FlipHV: %v", err)
	}
	for y := range 3 {
		for x := range 4 {
			if got, want := outHV.NRGBAAt(x, y), src.NRGBAAt(3-x, 2-y); got != want {
				t.Fatalf("FlipHV (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestTexTransformRotate(t *testing.T) {
	// Non-square 3x2 image:
	// (0,0) (1,0) (2,0)
	// (0,1) (1,1) (2,1)
	src := txfmMakePattern(3, 2)

	// 90 deg clockwise -> 2x3:
	// (0,1) (0,0)
	// (1,1) (1,0)
	// (2,1) (2,0)
	r90, rep90, err := TransformTextureImage(src, TexTransformOptions{RotateDeg: 90})
	if err != nil {
		t.Fatalf("Rotate 90: %v", err)
	}
	if rep90.WidthAfter != 2 || rep90.HeightAfter != 3 || rep90.RotateDeg != 90 {
		t.Fatalf("unexpected 90 report: %+v", rep90)
	}
	if got, want := r90.NRGBAAt(1, 0), src.NRGBAAt(0, 0); got != want {
		t.Fatalf("r90(1,0) = %v, want src(0,0)=%v", got, want)
	}
	if got, want := r90.NRGBAAt(1, 2), src.NRGBAAt(2, 0); got != want {
		t.Fatalf("r90(1,2) = %v, want src(2,0)=%v", got, want)
	}
	if got, want := r90.NRGBAAt(0, 0), src.NRGBAAt(0, 1); got != want {
		t.Fatalf("r90(0,0) = %v, want src(0,1)=%v", got, want)
	}
	if got, want := r90.NRGBAAt(0, 2), src.NRGBAAt(2, 1); got != want {
		t.Fatalf("r90(0,2) = %v, want src(2,1)=%v", got, want)
	}

	// 180 deg clockwise -> 3x2
	r180, rep180, err := TransformTextureImage(src, TexTransformOptions{RotateDeg: 180})
	if err != nil {
		t.Fatalf("Rotate 180: %v", err)
	}
	if rep180.WidthAfter != 3 || rep180.HeightAfter != 2 || rep180.RotateDeg != 180 {
		t.Fatalf("unexpected 180 report: %+v", rep180)
	}
	for y := range 2 {
		for x := range 3 {
			if got, want := r180.NRGBAAt(x, y), src.NRGBAAt(2-x, 1-y); got != want {
				t.Fatalf("r180(%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}

	// 270 deg clockwise -> 2x3:
	// (2,0) (2,1)
	// (1,0) (1,1)
	// (0,0) (0,1)
	r270, rep270, err := TransformTextureImage(src, TexTransformOptions{RotateDeg: 270})
	if err != nil {
		t.Fatalf("Rotate 270: %v", err)
	}
	if rep270.WidthAfter != 2 || rep270.HeightAfter != 3 || rep270.RotateDeg != 270 {
		t.Fatalf("unexpected 270 report: %+v", rep270)
	}
	if got, want := r270.NRGBAAt(0, 2), src.NRGBAAt(0, 0); got != want {
		t.Fatalf("r270(0,2) = %v, want src(0,0)=%v", got, want)
	}
	if got, want := r270.NRGBAAt(0, 0), src.NRGBAAt(2, 0); got != want {
		t.Fatalf("r270(0,0) = %v, want src(2,0)=%v", got, want)
	}
	if got, want := r270.NRGBAAt(1, 2), src.NRGBAAt(0, 1); got != want {
		t.Fatalf("r270(1,2) = %v, want src(0,1)=%v", got, want)
	}

	// 90 followed by 270 restores original exactly.
	back, _, err := TransformTextureImage(r90, TexTransformOptions{RotateDeg: 270})
	if err != nil {
		t.Fatalf("Rotate 90->270: %v", err)
	}
	if !bytes.Equal(back.Pix, src.Pix) {
		t.Fatalf("90+270 did not restore original pixels")
	}
}

func TestTexTransformTile(t *testing.T) {
	src := txfmMakePattern(3, 2)
	out, rep, err := TransformTextureImage(src, TexTransformOptions{TileX: 2, TileY: 3})
	if err != nil {
		t.Fatalf("Tile 2x3: %v", err)
	}
	if rep.WidthAfter != 6 || rep.HeightAfter != 6 || rep.TileX != 2 || rep.TileY != 3 {
		t.Fatalf("unexpected tile report: %+v", rep)
	}
	for y := range 6 {
		for x := range 6 {
			got := out.NRGBAAt(x, y)
			want := src.NRGBAAt(x%3, y%2)
			if got != want {
				t.Fatalf("tile(%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestTexTransformPadModes(t *testing.T) {
	src := txfmMakePattern(2, 2)
	pad := [4]int{1, 2, 3, 1} // left=1, top=2, right=3, bottom=1 -> 6x5

	// Transparent
	outT, repT, err := TransformTextureImage(src, TexTransformOptions{Pad: pad, PadMode: "transparent"})
	if err != nil {
		t.Fatalf("Pad transparent: %v", err)
	}
	if repT.WidthAfter != 6 || repT.HeightAfter != 5 {
		t.Fatalf("unexpected pad report: %+v", repT)
	}
	if got := outT.NRGBAAt(0, 0); got != (color.NRGBA{}) {
		t.Fatalf("transparent corner = %v, want zero", got)
	}
	if got, want := outT.NRGBAAt(1, 2), src.NRGBAAt(0, 0); got != want {
		t.Fatalf("transparent inner(1,2) = %v, want %v", got, want)
	}

	// Clamp
	outC, _, err := TransformTextureImage(src, TexTransformOptions{Pad: pad, PadMode: "clamp"})
	if err != nil {
		t.Fatalf("Pad clamp: %v", err)
	}
	if got, want := outC.NRGBAAt(0, 0), src.NRGBAAt(0, 0); got != want {
		t.Fatalf("clamp top-left = %v, want %v", got, want)
	}
	if got, want := outC.NRGBAAt(5, 0), src.NRGBAAt(1, 0); got != want {
		t.Fatalf("clamp top-right = %v, want %v", got, want)
	}
	if got, want := outC.NRGBAAt(5, 4), src.NRGBAAt(1, 1); got != want {
		t.Fatalf("clamp bottom-right = %v, want %v", got, want)
	}
	if got, want := outC.NRGBAAt(0, 4), src.NRGBAAt(0, 1); got != want {
		t.Fatalf("clamp bottom-left = %v, want %v", got, want)
	}

	// Solid hex #RRGGBB
	outHex6, _, err := TransformTextureImage(src, TexTransformOptions{Pad: pad, PadMode: "#112233"})
	if err != nil {
		t.Fatalf("Pad #112233: %v", err)
	}
	wantHex6 := color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}
	if got := outHex6.NRGBAAt(0, 0); got != wantHex6 {
		t.Fatalf("hex6 corner = %v, want %v", got, wantHex6)
	}
	if got, want := outHex6.NRGBAAt(2, 3), src.NRGBAAt(1, 1); got != want {
		t.Fatalf("hex6 inner = %v, want %v", got, want)
	}

	// Solid hex #RRGGBBAA
	outHex8, _, err := TransformTextureImage(src, TexTransformOptions{Pad: pad, PadMode: "#AABBCC80"})
	if err != nil {
		t.Fatalf("Pad #AABBCC80: %v", err)
	}
	wantHex8 := color.NRGBA{R: 0xAA, G: 0xBB, B: 0xCC, A: 0x80}
	if got := outHex8.NRGBAAt(5, 4); got != wantHex8 {
		t.Fatalf("hex8 corner = %v, want %v", got, wantHex8)
	}
}

func TestTexTransformCombinedPipelineAndDeterminism(t *testing.T) {
	src := txfmMakePattern(8, 6)
	opts := TexTransformOptions{
		HasCrop:   true,
		Crop:      [4]int{1, 1, 4, 2}, // 4x2
		OffsetX:   1,
		OffsetY:   -1,
		FlipH:     true,
		FlipV:     false,
		RotateDeg: 90, // 2x4
		TileX:     2,  // 4x8
		TileY:     2,
		Pad:       [4]int{1, 2, 1, 2}, // 6x12
		PadMode:   "#FF0088CC",
	}

	out1, rep1, err := TransformTextureImage(src, opts)
	if err != nil {
		t.Fatalf("combined pipeline 1: %v", err)
	}
	out2, rep2, err := TransformTextureImage(src, opts)
	if err != nil {
		t.Fatalf("combined pipeline 2: %v", err)
	}
	if rep1 != rep2 {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatalf("output pixels are not byte-deterministic")
	}
	if rep1.WidthBefore != 8 || rep1.HeightBefore != 6 || rep1.WidthAfter != 6 || rep1.HeightAfter != 12 {
		t.Fatalf("unexpected combined dimensions: %+v", rep1)
	}

	// Verify step-by-step equivalence with pipeline order: Crop -> Offset -> Flip -> Rotate -> Tile -> Pad.
	step1, _, _ := TransformTextureImage(src, TexTransformOptions{HasCrop: true, Crop: opts.Crop})
	step2, _, _ := TransformTextureImage(step1, TexTransformOptions{OffsetX: opts.OffsetX, OffsetY: opts.OffsetY})
	step3, _, _ := TransformTextureImage(step2, TexTransformOptions{FlipH: opts.FlipH, FlipV: opts.FlipV})
	step4, _, _ := TransformTextureImage(step3, TexTransformOptions{RotateDeg: opts.RotateDeg})
	step5, _, _ := TransformTextureImage(step4, TexTransformOptions{TileX: opts.TileX, TileY: opts.TileY})
	step6, _, _ := TransformTextureImage(step5, TexTransformOptions{Pad: opts.Pad, PadMode: opts.PadMode})
	if !bytes.Equal(out1.Pix, step6.Pix) {
		t.Fatalf("combined pipeline does not match sequential Crop->Offset->Flip->Rotate->Tile->Pad")
	}
}

func TestTexTransformIdentityClonesSource(t *testing.T) {
	src := txfmMakePattern(3, 3)
	out, _, err := TransformTextureImage(src, TexTransformOptions{})
	if err != nil {
		t.Fatalf("identity: %v", err)
	}
	out.SetNRGBA(0, 0, color.NRGBA{R: 1, G: 2, B: 3, A: 4})
	if src.NRGBAAt(0, 0) == out.NRGBAAt(0, 0) {
		t.Fatalf("identity transform aliased source pixel buffer")
	}
}

func TestTexTransformFileRoundTripPNGAndJPEG(t *testing.T) {
	dir := t.TempDir()
	src := txfmMakePattern(8, 6)

	inPNG := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPNG, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	outPNG := filepath.Join(dir, "sub", "out.png")
	repPNG, err := TransformTextureFile(inPNG, outPNG, TexTransformOptions{
		RotateDeg: 90,
		TileX:     2,
		TileY:     1,
	})
	if err != nil {
		t.Fatalf("TransformTextureFile PNG: %v", err)
	}
	if repPNG.Input != inPNG || repPNG.Output != outPNG || repPNG.WidthAfter != 12 || repPNG.HeightAfter != 8 {
		t.Fatalf("unexpected PNG report: %+v", repPNG)
	}

	// Byte determinism on PNG file output.
	outPNG2 := filepath.Join(dir, "sub", "out2.png")
	if _, err := TransformTextureFile(inPNG, outPNG2, TexTransformOptions{
		RotateDeg: 90,
		TileX:     2,
		TileY:     1,
	}); err != nil {
		t.Fatalf("TransformTextureFile PNG 2: %v", err)
	}
	b1, err := os.ReadFile(outPNG)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(outPNG2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("PNG output bytes are not deterministic")
	}

	// JPEG round-trip.
	inJPG := filepath.Join(dir, "in.jpg")
	jf, err := os.Create(inJPG)
	if err != nil {
		t.Fatalf("create jpg: %v", err)
	}
	if err := jpeg.Encode(jf, src, &jpeg.Options{Quality: 95}); err != nil {
		jf.Close()
		t.Fatalf("encode jpg: %v", err)
	}
	jf.Close()

	outJPG := filepath.Join(dir, "out.jpeg")
	repJPG, err := TransformTextureFile(inJPG, outJPG, TexTransformOptions{
		FlipV:   true,
		Pad:     [4]int{2, 2, 2, 2},
		PadMode: "clamp",
	})
	if err != nil {
		t.Fatalf("TransformTextureFile JPEG: %v", err)
	}
	if repJPG.WidthAfter != 12 || repJPG.HeightAfter != 10 {
		t.Fatalf("unexpected JPEG report: %+v", repJPG)
	}
	f, err := os.Open(outJPG)
	if err != nil {
		t.Fatalf("open out jpg: %v", err)
	}
	defer f.Close()
	dec, format, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode out jpg: %v", err)
	}
	if format != "jpeg" || dec.Bounds().Dx() != 12 || dec.Bounds().Dy() != 10 {
		t.Fatalf("decoded jpg format=%q bounds=%v", format, dec.Bounds())
	}
}

func TestTexTransformInvalidParameters(t *testing.T) {
	src := txfmMakePattern(4, 4)

	if _, _, err := TransformTextureImage(nil, DefaultTexTransformOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TransformTextureImage(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexTransformOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []TexTransformOptions{
		{HasCrop: true, Crop: [4]int{-1, 0, 2, 2}},
		{HasCrop: true, Crop: [4]int{0, 0, 0, 2}},
		{HasCrop: true, Crop: [4]int{2, 2, 3, 2}},
		{RotateDeg: 45},
		{RotateDeg: -90},
		{TileX: -1, TileY: 1},
		{TileX: 17, TileY: 1},
		{TileX: 1, TileY: 17},
		{Pad: [4]int{-1, 0, 0, 0}},
		{Pad: [4]int{0, 0, 0, -2}},
		{PadMode: "invalid"},
		{PadMode: "#12345"},
		{PadMode: "#ZZZZZZ"},
	}
	for i, opts := range badOpts {
		if _, _, err := TransformTextureImage(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	dir := t.TempDir()
	inPNG := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPNG, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	if _, err := TransformTextureFile("", filepath.Join(dir, "o.png"), DefaultTexTransformOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := TransformTextureFile(inPNG, "", DefaultTexTransformOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := TransformTextureFile(inPNG, filepath.Join(dir, "o.webp"), DefaultTexTransformOptions()); err == nil {
		t.Fatalf("expected error for unsupported extension")
	}
}
