package mediasprite

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func tsdfSolidImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func tsdfBruteEDT2D(mask []bool, w, h int, target bool, tileable bool) []float64 {
	out := make([]float64, w*h)
	for y := range h {
		for x := range w {
			best := tsdfInf
			for qy := range h {
				dy := tsdfAbsInt(y - qy)
				if tileable && h-dy < dy {
					dy = h - dy
				}
				for qx := range w {
					if mask[qy*w+qx] != target {
						continue
					}
					dx := tsdfAbsInt(x - qx)
					if tileable && w-dx < dx {
						dx = w - dx
					}
					d2 := float64(dx*dx + dy*dy)
					if d2 < best {
						best = d2
					}
				}
			}
			out[y*w+x] = best
		}
	}
	return out
}

func tsdfAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestTexSDFExactEDTMatchesBruteForce(t *testing.T) {
	w, h := 19, 17
	mask := make([]bool, w*h)
	// Irregular L-shape plus an edge dot to test diagonal and wrap-around distances.
	for y := 3; y <= 10; y++ {
		for x := 2; x <= 6; x++ {
			mask[y*w+x] = true
		}
	}
	for y := 8; y <= 12; y++ {
		for x := 6; x <= 13; x++ {
			mask[y*w+x] = true
		}
	}
	mask[0*w+0] = true
	mask[(h-1)*w+(w-1)] = true

	for _, tileable := range []bool{false, true} {
		fOut := make([]float64, w*h)
		fIn := make([]float64, w*h)
		for i, in := range mask {
			if in {
				fOut[i] = 0
				fIn[i] = tsdfInf
			} else {
				fOut[i] = tsdfInf
				fIn[i] = 0
			}
		}

		gotOut := tsdfEDT2D(fOut, w, h, tileable)
		wantOut := tsdfBruteEDT2D(mask, w, h, true, tileable)
		gotIn := tsdfEDT2D(fIn, w, h, tileable)
		wantIn := tsdfBruteEDT2D(mask, w, h, false, tileable)

		for i := range w * h {
			if math.Abs(gotOut[i]-wantOut[i]) > 1e-9 {
				t.Fatalf("tileable=%t exterior mismatch at idx=%d: got=%v want=%v", tileable, i, gotOut[i], wantOut[i])
			}
			if math.Abs(gotIn[i]-wantIn[i]) > 1e-9 {
				t.Fatalf("tileable=%t interior mismatch at idx=%d: got=%v want=%v", tileable, i, gotIn[i], wantIn[i])
			}
		}
	}
}

func TestTexSDFModesAndAccuracy(t *testing.T) {
	w, h := 64, 64
	src := tsdfSolidImage(w, h, color.NRGBA{R: 255, G: 255, B: 255, A: 0})
	// Centered 24x24 solid alpha square: x in [20..43], y in [20..43].
	for y := 20; y < 44; y++ {
		for x := 20; x < 44; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}

	// Signed mode with spread=10.
	optsSigned := DefaultTexSDFOptions()
	optsSigned.Spread = 10.0
	signedOut, signedRep, err := BakeTexSDF(src, optsSigned)
	if err != nil {
		t.Fatalf("signed bake: %v", err)
	}
	wantFrac := tsdfRound6(float64(24*24) / float64(w*h))
	if signedRep.InsideFraction != wantFrac {
		t.Fatalf("insideFraction: got %v want %v", signedRep.InsideFraction, wantFrac)
	}
	// Center pixel (31, 31): d_in = 12 >= 10 -> 1.0 -> 255.
	if got := signedOut.NRGBAAt(31, 31).R; got != 255 {
		t.Fatalf("signed deep interior: got %d want 255", got)
	}
	// Far outside pixel (0, 0): d_out >= 20 -> 0.0 -> 0.
	if got := signedOut.NRGBAAt(0, 0).R; got != 0 {
		t.Fatalf("signed far exterior: got %d want 0", got)
	}
	// Just inside (20, 31): d_in=1, d_out=0 -> 0.5 + 1/20 = 0.55 -> 140.
	justIn := signedOut.NRGBAAt(20, 31)
	// Just outside (19, 31): d_in=0, d_out=1 -> 0.5 - 1/20 = 0.45 -> 115.
	justOut := signedOut.NRGBAAt(19, 31)
	if justIn.R != mediatexpack.QuantizeU8(0.55) {
		t.Fatalf("signed just inside: got %d want %d", justIn.R, mediatexpack.QuantizeU8(0.55))
	}
	if justOut.R != mediatexpack.QuantizeU8(0.45) {
		t.Fatalf("signed just outside: got %d want %d", justOut.R, mediatexpack.QuantizeU8(0.45))
	}
	// Default alphaCopy=false keeps output alpha opaque 255.
	if justOut.A != 255 {
		t.Fatalf("expected opaque alpha 255 when alphaCopy=false, got %d", justOut.A)
	}

	// Unsigned mode with spread=10.
	optsUnsigned := optsSigned
	optsUnsigned.Mode = TexSDFModeUnsigned
	unsignedOut, _, err := BakeTexSDF(src, optsUnsigned)
	if err != nil {
		t.Fatalf("unsigned bake: %v", err)
	}
	if got := unsignedOut.NRGBAAt(20, 31).R; got != 255 {
		t.Fatalf("unsigned inside edge: got %d want 255", got)
	}
	// 5 pixels outside (15, 31): 1 - 5/10 = 0.5 -> 128.
	if got := unsignedOut.NRGBAAt(15, 31).R; got != mediatexpack.QuantizeU8(0.5) {
		t.Fatalf("unsigned 5px outside: got %d want %d", got, mediatexpack.QuantizeU8(0.5))
	}
	if got := unsignedOut.NRGBAAt(5, 31).R; got != 0 {
		t.Fatalf("unsigned 15px outside: got %d want 0", got)
	}

	// Inner mode with spread=10.
	optsInner := optsSigned
	optsInner.Mode = TexSDFModeInner
	innerOut, _, err := BakeTexSDF(src, optsInner)
	if err != nil {
		t.Fatalf("inner bake: %v", err)
	}
	if got := innerOut.NRGBAAt(19, 31).R; got != 0 {
		t.Fatalf("inner outside edge: got %d want 0", got)
	}
	// 5 pixels inside (24, 31): d_in = 5 -> 5/10 = 0.5 -> 128.
	if got := innerOut.NRGBAAt(24, 31).R; got != mediatexpack.QuantizeU8(0.5) {
		t.Fatalf("inner 5px inside: got %d want %d", got, mediatexpack.QuantizeU8(0.5))
	}
	if got := innerOut.NRGBAAt(31, 31).R; got != 255 {
		t.Fatalf("inner deep inside: got %d want 255", got)
	}
}

func TestTexSDFChannelsInvertAndAlphaCopy(t *testing.T) {
	w, h := 16, 16
	src := tsdfSolidImage(w, h, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
	// Paint distinct pixels for each channel.
	src.SetNRGBA(4, 4, color.NRGBA{R: 255, G: 0, B: 0, A: 0})
	src.SetNRGBA(8, 4, color.NRGBA{R: 0, G: 255, B: 0, A: 0})
	src.SetNRGBA(12, 4, color.NRGBA{R: 0, G: 0, B: 255, A: 0})
	src.SetNRGBA(8, 12, color.NRGBA{R: 0, G: 0, B: 0, A: 255})

	for _, tc := range []struct {
		channel string
		px, py  int
	}{
		{TexSDFChannelR, 4, 4},
		{TexSDFChannelG, 8, 4},
		{TexSDFChannelB, 12, 4},
		{TexSDFChannelAlpha, 8, 12},
		{TexSDFChannelLuma, 8, 4}, // Green has 0.7152 Rec.709 luma >= 0.5, R (0.2126) and B (0.0722) do not.
	} {
		opts := DefaultTexSDFOptions()
		opts.Channel = tc.channel
		opts.Spread = 4.0
		opts.AlphaCopy = true
		out, rep, err := BakeTexSDF(src, opts)
		if err != nil {
			t.Fatalf("channel %s: %v", tc.channel, err)
		}
		if rep.Channel != tc.channel || !rep.AlphaCopy {
			t.Fatalf("channel %s: unexpected report %+v", tc.channel, rep)
		}
		c := out.NRGBAAt(tc.px, tc.py)
		if c.R <= 128 {
			t.Fatalf("channel %s at (%d,%d): expected inside (>128), got %d", tc.channel, tc.px, tc.py, c.R)
		}
		if c.A != c.R {
			t.Fatalf("channel %s: expected alphaCopy A==R (%d), got A=%d", tc.channel, c.R, c.A)
		}
	}

	// Invert swaps inside and outside.
	optsBase := DefaultTexSDFOptions()
	optsBase.Channel = TexSDFChannelR
	optsBase.Spread = 4.0
	baseOut, baseRep, err := BakeTexSDF(src, optsBase)
	if err != nil {
		t.Fatalf("base bake: %v", err)
	}
	optsInv := optsBase
	optsInv.Invert = true
	invOut, invRep, err := BakeTexSDF(src, optsInv)
	if err != nil {
		t.Fatalf("invert bake: %v", err)
	}
	if math.Abs((baseRep.InsideFraction+invRep.InsideFraction)-1.0) > 1e-5 {
		t.Fatalf("expected inverted inside fractions to sum to 1: base=%v inv=%v", baseRep.InsideFraction, invRep.InsideFraction)
	}
	if baseOut.NRGBAAt(4, 4).R <= 128 || invOut.NRGBAAt(4, 4).R >= 128 {
		t.Fatalf("expected invert to flip pixel (4,4): base=%d inv=%d", baseOut.NRGBAAt(4, 4).R, invOut.NRGBAAt(4, 4).R)
	}
}

func TestTexSDFTileableAndDeterminism(t *testing.T) {
	w, h := 32, 32
	src := tsdfSolidImage(w, h, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
	// Vertical stripe on left edge x=0.
	for y := range h {
		src.SetNRGBA(0, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}

	optsNoTile := DefaultTexSDFOptions()
	optsNoTile.Mode = TexSDFModeUnsigned
	optsNoTile.Spread = 8.0
	optsNoTile.Tileable = false
	outNoTile, _, err := BakeTexSDF(src, optsNoTile)
	if err != nil {
		t.Fatalf("non-tile bake: %v", err)
	}
	// Right edge x=31 is 31px away -> 0.
	if got := outNoTile.NRGBAAt(w-1, 16).R; got != 0 {
		t.Fatalf("non-tile right edge: got %d want 0", got)
	}

	optsTile := optsNoTile
	optsTile.Tileable = true
	outTile1, repTile, err := BakeTexSDF(src, optsTile)
	if err != nil {
		t.Fatalf("tile bake 1: %v", err)
	}
	outTile2, _, err := BakeTexSDF(src, optsTile)
	if err != nil {
		t.Fatalf("tile bake 2: %v", err)
	}
	if !bytes.Equal(outTile1.Pix, outTile2.Pix) {
		t.Fatalf("expected deterministic output across repeated calls")
	}
	if !repTile.Tileable {
		t.Fatalf("expected report Tileable=true")
	}
	// Right edge x=31 wraps to x=0 at distance 1 -> 1 - 1/8 = 0.875.
	want := mediatexpack.QuantizeU8(1.0 - 1.0/8.0)
	if got := outTile1.NRGBAAt(w-1, 16).R; got != want {
		t.Fatalf("tile right edge: got %d want %d", got, want)
	}
}

func TestTexSDFUniformImages(t *testing.T) {
	allIn := tsdfSolidImage(8, 8, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	allOut := tsdfSolidImage(8, 8, color.NRGBA{R: 0, G: 0, B: 0, A: 0})

	for _, mode := range []string{TexSDFModeSigned, TexSDFModeUnsigned, TexSDFModeInner} {
		opts := DefaultTexSDFOptions()
		opts.Mode = mode
		outIn, repIn, err := BakeTexSDF(allIn, opts)
		if err != nil {
			t.Fatalf("all-in mode %s: %v", mode, err)
		}
		if repIn.InsideFraction != 1 || outIn.NRGBAAt(4, 4).R != 255 {
			t.Fatalf("all-in mode %s: got R=%d frac=%v", mode, outIn.NRGBAAt(4, 4).R, repIn.InsideFraction)
		}

		outOut, repOut, err := BakeTexSDF(allOut, opts)
		if err != nil {
			t.Fatalf("all-out mode %s: %v", mode, err)
		}
		if repOut.InsideFraction != 0 || outOut.NRGBAAt(4, 4).R != 0 {
			t.Fatalf("all-out mode %s: got R=%d frac=%v", mode, outOut.NRGBAAt(4, 4).R, repOut.InsideFraction)
		}
	}
}

func TestTexSDFFileRoundTripAndValidation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "mask.png")
	outPNG := filepath.Join(dir, "sdf.png")
	outJPG := filepath.Join(dir, "sdf.jpg")

	src := tsdfSolidImage(16, 16, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
	for y := 4; y < 12; y++ {
		for x := 4; x < 12; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}

	rep, err := BakeTexSDFFile(inPath, outPNG, TexSDFOptions{})
	if err != nil {
		t.Fatalf("BakeTexSDFFile png: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPNG || rep.Width != 16 || rep.Height != 16 ||
		rep.Channel != TexSDFChannelAlpha || rep.Mode != TexSDFModeSigned || rep.Spread != 16.0 || rep.Threshold != 0.5 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	if _, err := BakeTexSDFFile(inPath, outJPG, DefaultTexSDFOptions()); err != nil {
		t.Fatalf("BakeTexSDFFile jpg: %v", err)
	}

	// ThresholdSet=true with Threshold=0 is valid and treats every pixel as inside.
	optsZero := DefaultTexSDFOptions()
	optsZero.Threshold = 0
	optsZero.ThresholdSet = true
	_, repZero, err := BakeTexSDF(src, optsZero)
	if err != nil {
		t.Fatalf("threshold=0 bake: %v", err)
	}
	if repZero.InsideFraction != 1 {
		t.Fatalf("expected insideFraction=1 for threshold=0, got %v", repZero.InsideFraction)
	}

	if _, _, err := BakeTexSDF(nil, DefaultTexSDFOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, err := BakeTexSDFFile("", outPNG, DefaultTexSDFOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := BakeTexSDFFile(inPath, "", DefaultTexSDFOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := BakeTexSDFFile(inPath, filepath.Join(dir, "out.bmp"), DefaultTexSDFOptions()); err == nil {
		t.Fatalf("expected error for unsupported extension")
	}

	badOpts := []TexSDFOptions{
		{Channel: "hue"},
		{Mode: "radial"},
		{Threshold: -0.1, ThresholdSet: true},
		{Threshold: 1.1, ThresholdSet: true},
		{Threshold: math.NaN(), ThresholdSet: true},
		{Spread: 0, SpreadSet: true},
		{Spread: -4, SpreadSet: true},
		{Spread: math.Inf(1), SpreadSet: true},
	}
	for i, opts := range badOpts {
		if _, _, err := BakeTexSDF(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error", i, opts)
		}
	}
}
