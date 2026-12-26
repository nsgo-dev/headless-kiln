package mediatexwear

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func twarpMakeChecker(w, h, cell int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			on := ((x/cell)+(y/cell))%2 == 0
			if on {
				img.SetNRGBA(x, y, color.NRGBA{R: 240, G: 200, B: 80, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 30, G: 60, B: 180, A: 255})
			}
		}
	}
	return img
}

func TestTexWarpZeroStrengthIdentity(t *testing.T) {
	src := twarpMakeChecker(32, 32, 4)
	modes := []string{
		TexWarpModeWave,
		TexWarpModeRipple,
		TexWarpModeBulge,
		TexWarpModeSwirl,
		TexWarpModeBarrel,
		TexWarpModeTurbulence,
	}
	for _, mode := range modes {
		opts := DefaultTexWarpOptions()
		opts.Mode = mode
		opts.Strength = 0
		opts.Angle = 0
		out, rep, err := TexWarp(src, opts)
		if err != nil {
			t.Fatalf("mode %s strength=0 failed: %v", mode, err)
		}
		if rep.MaxDisplacement != 0 || rep.MeanDisplacement != 0 {
			t.Fatalf("mode %s strength=0: expected zero displacement, got mean=%v max=%v",
				mode, rep.MeanDisplacement, rep.MaxDisplacement)
		}
		if !bytes.Equal(out.Pix, src.Pix) {
			t.Fatalf("mode %s strength=0: output pixels differ from input", mode)
		}
	}
}

func TestTexWarpAllModes(t *testing.T) {
	src := twarpMakeChecker(48, 48, 6)
	modes := []string{
		TexWarpModeWave,
		TexWarpModeRipple,
		TexWarpModeBulge,
		TexWarpModeTurbulence,
		TexWarpModePolar,
		TexWarpModeCartesian,
	}
	for _, mode := range modes {
		opts := DefaultTexWarpOptions()
		opts.Mode = mode
		opts.Strength = 0.15
		opts.Frequency = 3.0
		out, rep, err := TexWarp(src, opts)
		if err != nil {
			t.Fatalf("mode %s failed: %v", mode, err)
		}
		if out.Bounds().Dx() != 48 || out.Bounds().Dy() != 48 {
			t.Fatalf("mode %s: unexpected bounds %v", mode, out.Bounds())
		}
		if rep.Mode != mode || rep.Width != 48 || rep.Height != 48 {
			t.Fatalf("mode %s: unexpected report %+v", mode, rep)
		}
		if rep.MaxDisplacement <= 0 || rep.MeanDisplacement <= 0 {
			t.Fatalf("mode %s: expected positive displacement, got mean=%v max=%v",
				mode, rep.MeanDisplacement, rep.MaxDisplacement)
		}
		if bytes.Equal(out.Pix, src.Pix) {
			t.Fatalf("mode %s: expected warped output to differ from input", mode)
		}
	}
}

func TestTexWarpPolarConcentricRings(t *testing.T) {
	// Horizontal top-to-bottom stripes: top half red, bottom half blue.
	const size = 64
	src := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		c := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
		if y >= size/2 {
			c = color.NRGBA{R: 0, G: 0, B: 255, A: 255}
		}
		for x := range size {
			src.SetNRGBA(x, y, c)
		}
	}

	opts := DefaultTexWarpOptions()
	opts.Mode = TexWarpModePolar
	opts.Radius = 0.5
	opts.Border = TexWarpBorderTransparent
	out, rep, err := TexWarp(src, opts)
	if err != nil {
		t.Fatalf("polar failed: %v", err)
	}
	if rep.MaxDisplacement <= 0 {
		t.Fatalf("expected positive displacement for polar")
	}

	// Inner circle (r < 0.25 -> v < 0.5) should be red at all 4 cardinal points around center (32, 32).
	innerPts := [][2]int{{32, 24}, {32, 40}, {24, 32}, {40, 32}}
	for _, p := range innerPts {
		c := out.NRGBAAt(p[0], p[1])
		if c.R < 240 || c.B > 15 || c.A != 255 {
			t.Fatalf("inner ring at %v: expected red, got %+v", p, c)
		}
	}

	// Outer ring (0.25 < r < 0.5 -> 0.5 < v < 1.0) should be blue at all 4 cardinal points.
	outerPts := [][2]int{{32, 8}, {32, 56}, {8, 32}, {56, 32}}
	for _, p := range outerPts {
		c := out.NRGBAAt(p[0], p[1])
		if c.B < 240 || c.R > 15 || c.A != 255 {
			t.Fatalf("outer ring at %v: expected blue, got %+v", p, c)
		}
	}

	// Corner (r > 0.5 -> v > 1.0) should be transparent with Border="transparent".
	corner := out.NRGBAAt(0, 0)
	if corner.A != 0 {
		t.Fatalf("expected transparent corner outside polar radius, got %+v", corner)
	}
}

func TestTexWarpBulgeOppositeDirections(t *testing.T) {
	// Radial gradient: brightness increases linearly with distance from center.
	const size = 64
	src := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			dx := (float64(x)+0.5)/size - 0.5
			dy := (float64(y)+0.5)/size - 0.5
			r := math.Hypot(dx, dy)
			v := mediatexpack.QuantizeU8(mediatexpack.Clamp01(r * 2.0))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	posOpts := DefaultTexWarpOptions()
	posOpts.Mode = TexWarpModeBulge
	posOpts.Strength = 0.8
	posOpts.Radius = 0.5
	posOut, _, err := TexWarp(src, posOpts)
	if err != nil {
		t.Fatalf("positive bulge failed: %v", err)
	}

	negOpts := posOpts
	negOpts.Strength = -0.8
	negOut, _, err := TexWarp(src, negOpts)
	if err != nil {
		t.Fatalf("negative bulge failed: %v", err)
	}

	// Probe halfway between center and radius: (48, 32) -> r = 0.25.
	origVal := src.NRGBAAt(48, 32).R
	posVal := posOut.NRGBAAt(48, 32).R
	negVal := negOut.NRGBAAt(48, 32).R
	// Positive bulge expands center outward (samples closer to center -> darker).
	// Negative pinch pulls outer area inward (samples further from center -> brighter).
	if !(posVal < origVal && origVal < negVal) {
		t.Fatalf("expected posVal (%d) < origVal (%d) < negVal (%d)", posVal, origVal, negVal)
	}
}

func TestTexWarpBorderModes(t *testing.T) {
	// Horizontal gradient: top row green (G=255), bottom row red (R=255).
	const size = 32
	src := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		c := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
		if y < size/2 {
			c = color.NRGBA{R: 0, G: 255, B: 0, A: 255}
		}
		for x := range size {
			src.SetNRGBA(x, y, c)
		}
	}

	// Polar mode at corner (0, 0) has r ≈ 0.685 > radius=0.5, so sv ≈ 1.37 (out of bounds):
	// - transparent -> alpha 0
	// - clamp -> clamps sv to bottom (red)
	// - wrap -> wraps sv ≈ 0.37 to top half (green)
	runBorder := func(border string) color.NRGBA {
		opts := DefaultTexWarpOptions()
		opts.Mode = TexWarpModePolar
		opts.Radius = 0.5
		opts.Border = border
		out, _, err := TexWarp(src, opts)
		if err != nil {
			t.Fatalf("border %s failed: %v", border, err)
		}
		return out.NRGBAAt(0, 0)
	}

	cTrans := runBorder(TexWarpBorderTransparent)
	cClamp := runBorder(TexWarpBorderClamp)
	cWrap := runBorder(TexWarpBorderWrap)

	if cTrans.A != 0 {
		t.Fatalf("transparent border: expected A=0, got %+v", cTrans)
	}
	if cClamp.R < 240 || cClamp.G > 15 || cClamp.A != 255 {
		t.Fatalf("clamp border: expected red, got %+v", cClamp)
	}
	if cWrap.G < 240 || cWrap.R > 15 || cWrap.A != 255 {
		t.Fatalf("wrap border: expected green, got %+v", cWrap)
	}
}

func TestTexWarpPremultipliedNoDarkHalo(t *testing.T) {
	// Bright yellow opaque half next to fully transparent black half.
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			if x < 8 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 0, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}

	opts := DefaultTexWarpOptions()
	opts.Mode = TexWarpModeWave
	opts.Strength = 0.08
	opts.Frequency = 1.0
	opts.Border = TexWarpBorderTransparent
	out, _, err := TexWarp(src, opts)
	if err != nil {
		t.Fatalf("warp failed: %v", err)
	}

	// Any semi-transparent pixel should retain pure yellow RGB without dark halo.
	foundSemi := false
	for y := range 16 {
		for x := range 16 {
			c := out.NRGBAAt(x, y)
			if c.A > 10 && c.A < 245 {
				foundSemi = true
				if c.R < 250 || c.G < 250 || c.B > 5 {
					t.Fatalf("dark halo at (%d,%d): got %+v", x, y, c)
				}
			}
		}
	}
	if !foundSemi {
		t.Fatalf("expected semi-transparent antialiased edge pixels")
	}
}

func TestTexWarpDeterminismAndFileRoundTrip(t *testing.T) {
	src := twarpMakeChecker(32, 32, 4)
	opts := DefaultTexWarpOptions()
	opts.Mode = TexWarpModeTurbulence
	opts.Strength = 0.12
	opts.Frequency = 4.0
	opts.Seed = 42

	out1, rep1, err := TexWarp(src, opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	out2, rep2, err := TexWarp(src, opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("non-deterministic output: rep1=%+v rep2=%+v", rep1, rep2)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	repFile, err := TexWarpFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexWarpFile: %v", err)
	}
	if repFile.Input != inPath || repFile.Output != outPath || repFile.MeanDisplacement != rep1.MeanDisplacement {
		t.Fatalf("unexpected file report: %+v", repFile)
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
	if !bytes.Equal(mediatexpack.InternalToNRGBA(decoded).Pix, out1.Pix) {
		t.Fatalf("file round-trip pixels differ from in-memory TexWarp")
	}
}

func TestTexWarpValidationErrors(t *testing.T) {
	src := twarpMakeChecker(8, 8, 2)

	if _, _, err := TexWarp(nil, DefaultTexWarpOptions()); err == nil {
		t.Fatal("expected error for nil image")
	}
	if _, _, err := TexWarp(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexWarpOptions()); err == nil {
		t.Fatal("expected error for empty image")
	}

	badOpts := []TexWarpOptions{
		func() TexWarpOptions { o := DefaultTexWarpOptions(); o.Mode = "vortex"; return o }(),
		func() TexWarpOptions { o := DefaultTexWarpOptions(); o.Border = "mirror"; return o }(),
		func() TexWarpOptions { o := DefaultTexWarpOptions(); o.Strength = 3.5; return o }(),
		func() TexWarpOptions { o := DefaultTexWarpOptions(); o.Strength = -3.5; return o }(),
		func() TexWarpOptions { o := DefaultTexWarpOptions(); o.Frequency = 0; return o }(),
		func() TexWarpOptions { o := DefaultTexWarpOptions(); o.Frequency = -1; return o }(),
		func() TexWarpOptions { o := DefaultTexWarpOptions(); o.Phase = math.NaN(); return o }(),
		func() TexWarpOptions { o := DefaultTexWarpOptions(); o.Radius = 0; return o }(),
		func() TexWarpOptions { o := DefaultTexWarpOptions(); o.Radius = 2.5; return o }(),
		func() TexWarpOptions { o := DefaultTexWarpOptions(); o.CenterX = math.Inf(-1); return o }(),
		func() TexWarpOptions { o := DefaultTexWarpOptions(); o.CenterY = math.NaN(); return o }(),
		func() TexWarpOptions { o := DefaultTexWarpOptions(); o.Mix = 1.5; return o }(),
		func() TexWarpOptions { o := DefaultTexWarpOptions(); o.Angle = 1441; return o }(),
	}
	for i, opts := range badOpts {
		if _, _, err := TexWarp(src, opts); err == nil {
			t.Fatalf("case %d: expected validation error for %+v", i, opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	if _, err := TexWarpFile("", filepath.Join(dir, "out.png"), DefaultTexWarpOptions()); err == nil {
		t.Fatal("expected error for empty inPath")
	}
	if _, err := TexWarpFile(inPath, "", DefaultTexWarpOptions()); err == nil {
		t.Fatal("expected error for empty outPath")
	}
	if _, err := TexWarpFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexWarpOptions()); err == nil {
		t.Fatal("expected error for non-png outPath")
	}
}

// TestTexWarpCircular checks that Circular keeps a bulge round on a wide image: a pixel as far below the centre as another is beside it moves by as much.
func TestTexWarpCircular(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 61, 31))
	for y := range 31 {
		for x := range 61 {
			d := math.Hypot(float64(x-30), float64(y-15))
			v := uint8(max(0, 255-8*d))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	opts := DefaultTexWarpOptions()
	opts.Mode, opts.Strength, opts.Radius, opts.Border = TexWarpModeBulge, 1, 0.8, TexWarpBorderClamp
	for _, circular := range []bool{false, true} {
		opts.Circular = circular
		out, _, err := TexWarp(src, opts)
		if err != nil {
			t.Fatal(err)
		}
		beside, below := out.NRGBAAt(38, 15).R, out.NRGBAAt(30, 23).R
		if round := beside == below; round != circular {
			t.Errorf("circular %v: %d beside the centre and %d below it", circular, beside, below)
		}
	}
}
