package mediatexspecaa

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexSparkParseAndList(t *testing.T) {
	shapes := ListTexSparkShapes()
	if len(shapes) != 8 {
		t.Fatalf("expected 8 gen tex spark shapes, got %d (%v)", len(shapes), shapes)
	}
	for _, name := range shapes {
		got, err := ParseTexSparkShape("  " + name + " ")
		if err != nil || string(got) != name {
			t.Fatalf("ParseTexSparkShape(%q) = %q, %v", name, got, err)
		}
	}
	if _, err := ParseTexSparkShape("lightning"); err == nil {
		t.Fatalf("expected error for invalid shape")
	}
}

func TestTexSparkAllShapesZeroBorderAlpha(t *testing.T) {
	for _, shapeName := range ListTexSparkShapes() {
		t.Run(shapeName, func(t *testing.T) {
			opts := DefaultTexSparkOptions()
			opts.Shape = TexSparkShape(shapeName)
			opts.Width = 96
			opts.Height = 96
			opts.Seed = 7

			img, rep, err := GenerateTexSpark(opts)
			if err != nil {
				t.Fatalf("GenerateTexSpark(%s) failed: %v", shapeName, err)
			}
			if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Shape != shapeName || rep.Width != 96 || rep.Height != 96 {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			if rep.MaxBorderAlpha != 0 {
				t.Fatalf("%s expected MaxBorderAlpha == 0, got %.6f", shapeName, rep.MaxBorderAlpha)
			}
			if rep.Coverage <= 0.02 || rep.Coverage >= 0.95 {
				t.Fatalf("%s unexpected coverage: %.4f", shapeName, rep.Coverage)
			}
			if rep.PeakLuma <= 0.5 {
				t.Fatalf("%s expected PeakLuma > 0.5, got %.4f", shapeName, rep.PeakLuma)
			}

			// Verify every single border pixel in the image has zero alpha.
			w, h := img.Bounds().Dx(), img.Bounds().Dy()
			for x := range w {
				topA := img.Pix[x*4+3]
				botA := img.Pix[(h-1)*img.Stride+x*4+3]
				if topA != 0 || botA != 0 {
					t.Fatalf("%s non-zero top/bottom border alpha at x=%d: top=%d bot=%d", shapeName, x, topA, botA)
				}
			}
			for y := range h {
				leftA := img.Pix[y*img.Stride+3]
				rightA := img.Pix[y*img.Stride+(w-1)*4+3]
				if leftA != 0 || rightA != 0 {
					t.Fatalf("%s non-zero left/right border alpha at y=%d: left=%d right=%d", shapeName, y, leftA, rightA)
				}
			}
		})
	}
}

func TestTexSparkPremultiplyAndOpaqueBg(t *testing.T) {
	baseOpts := DefaultTexSparkOptions()
	baseOpts.Shape = TexSparkFlare
	baseOpts.Width = 64
	baseOpts.Height = 64

	straightImg, _, err := GenerateTexSpark(baseOpts)
	if err != nil {
		t.Fatalf("straight GenerateTexSpark failed: %v", err)
	}

	premulOpts := baseOpts
	premulOpts.Premultiply = true
	premulImg, premulRep, err := GenerateTexSpark(premulOpts)
	if err != nil {
		t.Fatalf("premultiply GenerateTexSpark failed: %v", err)
	}
	if !premulRep.Premultiply || premulRep.OpaqueBg || premulRep.MaxBorderAlpha != 0 {
		t.Fatalf("unexpected premultiply report: %+v", premulRep)
	}
	if bytes.Equal(straightImg.Pix, premulImg.Pix) {
		t.Fatalf("expected premultiply output to differ from straight alpha output")
	}
	for i := 0; i < len(premulImg.Pix); i += 4 {
		r, g, b, a := premulImg.Pix[i], premulImg.Pix[i+1], premulImg.Pix[i+2], premulImg.Pix[i+3]
		if r > a || g > a || b > a {
			t.Fatalf("premultiplied invariant violated at pixel %d: rgba=(%d,%d,%d,%d)", i/4, r, g, b, a)
		}
	}

	opaqueOpts := baseOpts
	opaqueOpts.OpaqueBg = true
	opaqueImg, opaqueRep, err := GenerateTexSpark(opaqueOpts)
	if err != nil {
		t.Fatalf("opaque-bg GenerateTexSpark failed: %v", err)
	}
	if !opaqueRep.OpaqueBg || opaqueRep.MaxBorderAlpha != 1.0 {
		t.Fatalf("unexpected opaque-bg report: %+v", opaqueRep)
	}
	for i := 0; i < len(opaqueImg.Pix); i += 4 {
		if opaqueImg.Pix[i+3] != 255 {
			t.Fatalf("expected alpha=255 in opaque-bg mode, got %d at pixel %d", opaqueImg.Pix[i+3], i/4)
		}
	}
	// Corner pixel must be black (0,0,0,255) on opaque-bg.
	if opaqueImg.Pix[0] != 0 || opaqueImg.Pix[1] != 0 || opaqueImg.Pix[2] != 0 {
		t.Fatalf("expected black corner on opaque-bg, got (%d,%d,%d)", opaqueImg.Pix[0], opaqueImg.Pix[1], opaqueImg.Pix[2])
	}
}

func TestTexSparkDirectionalAngleAndShapeGeometry(t *testing.T) {
	opts := DefaultTexSparkOptions()
	opts.Shape = TexSparkSpark
	opts.Width = 64
	opts.Height = 64
	opts.Angle = 0
	opts.Noise = 0

	img0, _, err := GenerateTexSpark(opts)
	if err != nil {
		t.Fatalf("spark angle=0 failed: %v", err)
	}
	opts.Angle = 90
	img90, _, err := GenerateTexSpark(opts)
	if err != nil {
		t.Fatalf("spark angle=90 failed: %v", err)
	}
	if bytes.Equal(img0.Pix, img90.Pix) {
		t.Fatalf("expected angle=90 to rotate spark")
	}

	// Head at rx=+0.28 maps to (+x, 0) for angle=0 and (0, +y) for angle=90.
	head0A := img0.NRGBAAt(41, 32).A
	head90A := img90.NRGBAAt(32, 41).A
	if head0A < 180 || head90A < 180 {
		t.Fatalf("expected bright spark head along angle direction, got head0A=%d head90A=%d", head0A, head90A)
	}

	// Ring should be hollow in the center and bright along the ring band.
	ringOpts := DefaultTexSparkOptions()
	ringOpts.Shape = TexSparkRing
	ringOpts.Width = 64
	ringOpts.Height = 64
	ringOpts.Noise = 0
	ringOpts.Thickness = 0.12
	ringImg, _, err := GenerateTexSpark(ringOpts)
	if err != nil {
		t.Fatalf("ring failed: %v", err)
	}
	centerA := ringImg.NRGBAAt(32, 32).A
	bandA := ringImg.NRGBAAt(50, 32).A // r ~= 0.56
	if bandA <= centerA+100 {
		t.Fatalf("expected hollow ring center (%d) << band (%d)", centerA, bandA)
	}
}

func TestTexSparkDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexSparkOptions()
	opts.Shape = TexSparkPuff
	opts.Width = 64
	opts.Height = 64
	opts.Noise = 0.6
	opts.Seed = 42

	img1, rep1, err := GenerateTexSpark(opts)
	if err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	img2, rep2, err := GenerateTexSpark(opts)
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("expected byte-identical deterministic output")
	}
	if rep1 != rep2 {
		t.Fatalf("expected identical reports: %+v vs %+v", rep1, rep2)
	}

	opts.Seed = 99
	img3, _, err := GenerateTexSpark(opts)
	if err != nil {
		t.Fatalf("different seed run failed: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce different puff output")
	}
}

func TestTexSparkValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexSparkOptions)
	}{
		{"bad-shape", func(o *TexSparkOptions) { o.Shape = "bogus" }},
		{"width-low", func(o *TexSparkOptions) { o.Width = 8 }},
		{"width-high", func(o *TexSparkOptions) { o.Width = 4096 }},
		{"height-low", func(o *TexSparkOptions) { o.Height = 4 }},
		{"height-high", func(o *TexSparkOptions) { o.Height = 4096 }},
		{"bad-color", func(o *TexSparkOptions) { o.Color = "not-hex" }},
		{"bad-core-color", func(o *TexSparkOptions) { o.CoreColor = "#12" }},
		{"softness-neg", func(o *TexSparkOptions) { o.Softness = -0.2 }},
		{"softness-high", func(o *TexSparkOptions) { o.Softness = 99 }},
		{"softness-nan", func(o *TexSparkOptions) { o.Softness = math.NaN() }},
		{"thickness-neg", func(o *TexSparkOptions) { o.Thickness = -0.1 }},
		{"thickness-high", func(o *TexSparkOptions) { o.Thickness = 1.5 }},
		{"arms-low", func(o *TexSparkOptions) { o.Arms = 2 }},
		{"arms-high", func(o *TexSparkOptions) { o.Arms = 17 }},
		{"angle-inf", func(o *TexSparkOptions) { o.Angle = math.Inf(1) }},
		{"noise-neg", func(o *TexSparkOptions) { o.Noise = -0.1 }},
		{"noise-high", func(o *TexSparkOptions) { o.Noise = 1.2 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexSparkOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexSpark(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestTexSparkFileRoundtrip(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "vfx", "rune.png")

	opts := DefaultTexSparkOptions()
	opts.Shape = TexSparkRuneRing
	opts.Width = 64
	opts.Height = 48
	opts.Arms = 8

	rep, err := GenerateTexSparkFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexSparkFile failed: %v", err)
	}
	if rep.Output != outPath {
		t.Fatalf("unexpected report output: %q", rep.Output)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output png: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode output png: %v", err)
	}
	if decoded.Bounds().Dx() != 64 || decoded.Bounds().Dy() != 48 {
		t.Fatalf("unexpected decoded bounds: %v", decoded.Bounds())
	}

	if _, err := GenerateTexSparkFile("  ", opts); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
