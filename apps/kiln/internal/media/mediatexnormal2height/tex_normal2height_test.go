package mediatexnormal2height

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

func tn2hTestFlatNormal(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
		}
	}
	return img
}

// tn2hTestHemisphereNormal builds a synthetic tangent-space normal map for a
// raised hemisphere bump centered in the image. When directX is false, it uses
// OpenGL (+X right, +Y up); when directX is true, it flips Y for DirectX (-Y).
func tn2hTestHemisphereNormal(w, h int, directX bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx := float64(w-1) * 0.5
	cy := float64(h-1) * 0.5
	radius := float64(min(w, h)) * 0.35

	for y := range h {
		for x := range w {
			dx := (float64(x) - cx) / radius
			dy := (float64(y) - cy) / radius
			r2 := dx*dx + dy*dy
			nx, ny, nz := 0.0, 0.0, 1.0
			if r2 < 0.92 {
				// Smooth hemisphere normal in OpenGL (+X right, +Y up):
				// right of center (dx>0) -> nx>0; above center (dy<0) -> ny>0.
				nx = dx
				ny = -dy
				nz = math.Sqrt(math.Max(1.0-r2, 0.08))
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= invLen
				ny *= invLen
				nz *= invLen
				if directX {
					ny = -ny
				}
			}
			r := uint8(math.Round(mediatexpack.Clamp01(nx*0.5+0.5) * 255.0))
			g := uint8(math.Round(mediatexpack.Clamp01(ny*0.5+0.5) * 255.0))
			b := uint8(math.Round(mediatexpack.Clamp01(nz*0.5+0.5) * 255.0))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func TestTexNormal2HeightFlat(t *testing.T) {
	src := tn2hTestFlatNormal(32, 32)
	for _, wrap := range []bool{true, false} {
		for _, norm := range []bool{true, false} {
			opts := DefaultTexNormal2HeightOptions()
			opts.Wrap = wrap
			opts.Normalize = norm

			out, rep, err := TexNormal2Height(src, opts)
			if err != nil {
				t.Fatalf("wrap=%t normalize=%t: unexpected error: %v", wrap, norm, err)
			}
			if rep.Width != 32 || rep.Height != 32 || rep.Levels < 2 {
				t.Fatalf("unexpected report dimensions/levels: %+v", rep)
			}
			if rep.MinHeight != rep.MaxHeight {
				t.Fatalf("wrap=%t normalize=%t: expected flat heightmap, got min=%f max=%f", wrap, norm, rep.MinHeight, rep.MaxHeight)
			}
			if math.Abs(rep.MeanHeight-128.0/255.0) > 0.01 {
				t.Fatalf("wrap=%t normalize=%t: expected mean ~0.5, got %f", wrap, norm, rep.MeanHeight)
			}
			px := out.NRGBAAt(16, 16)
			if px.R != px.G || px.G != px.B || px.A != 255 {
				t.Fatalf("expected opaque grayscale output, got %+v", px)
			}
		}
	}
}

func TestTexNormal2HeightHemispherePeak(t *testing.T) {
	for _, directX := range []bool{false, true} {
		src := tn2hTestHemisphereNormal(64, 64, directX)
		opts := DefaultTexNormal2HeightOptions()
		opts.FlipY = directX

		out, rep, err := TexNormal2Height(src, opts)
		if err != nil {
			t.Fatalf("directX=%t: unexpected error: %v", directX, err)
		}
		if rep.Levels < 5 {
			t.Fatalf("expected multi-scale pyramid levels >= 5 for 64x64, got %d", rep.Levels)
		}

		center := out.NRGBAAt(32, 32).R
		corners := []uint8{
			out.NRGBAAt(0, 0).R,
			out.NRGBAAt(63, 0).R,
			out.NRGBAAt(0, 63).R,
			out.NRGBAAt(63, 63).R,
		}
		edges := []uint8{
			out.NRGBAAt(32, 0).R,
			out.NRGBAAt(32, 63).R,
			out.NRGBAAt(0, 32).R,
			out.NRGBAAt(63, 32).R,
		}
		for i, c := range corners {
			if center <= c+80 {
				t.Fatalf("directX=%t: expected center (%d) strictly higher than corner[%d] (%d)", directX, center, i, c)
			}
		}
		for i, e := range edges {
			if center <= e+80 {
				t.Fatalf("directX=%t: expected center (%d) strictly higher than edge[%d] (%d)", directX, center, i, e)
			}
		}
	}
}

func TestTexNormal2HeightFlipYSlopeDirection(t *testing.T) {
	// Constant vertical tilt: OpenGL normal points up (+Y -> G=200),
	// so height rises toward the bottom (increasing y).
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			src.SetNRGBA(x, y, color.NRGBA{R: 128, G: 200, B: 230, A: 255})
		}
	}

	optsGL := DefaultTexNormal2HeightOptions()
	optsGL.Wrap = false
	optsGL.FlipY = false
	outGL, _, err := TexNormal2Height(src, optsGL)
	if err != nil {
		t.Fatalf("FlipY=false error: %v", err)
	}

	optsDX := optsGL
	optsDX.FlipY = true
	outDX, _, err := TexNormal2Height(src, optsDX)
	if err != nil {
		t.Fatalf("FlipY=true error: %v", err)
	}

	topGL := outGL.NRGBAAt(16, 1).R
	botGL := outGL.NRGBAAt(16, 30).R
	topDX := outDX.NRGBAAt(16, 1).R
	botDX := outDX.NRGBAAt(16, 30).R

	if botGL <= topGL+50 {
		t.Fatalf("expected OpenGL +Y normal to rise toward bottom: top=%d bottom=%d", topGL, botGL)
	}
	if topDX <= botDX+50 {
		t.Fatalf("expected FlipY=true to flip vertical slope direction: top=%d bottom=%d", topDX, botDX)
	}
}

func TestTexNormal2HeightInvertAndWrapAndScale(t *testing.T) {
	src := tn2hTestHemisphereNormal(48, 48, false)

	opts := DefaultTexNormal2HeightOptions()
	normalOut, _, err := TexNormal2Height(src, opts)
	if err != nil {
		t.Fatalf("normal run error: %v", err)
	}

	invOpts := opts
	invOpts.Invert = true
	invOut, _, err := TexNormal2Height(src, invOpts)
	if err != nil {
		t.Fatalf("invert run error: %v", err)
	}

	for y := range 48 {
		for x := range 48 {
			a := normalOut.NRGBAAt(x, y).R
			b := invOut.NRGBAAt(x, y).R
			if int(a)+int(b) != 255 {
				t.Fatalf("pixel (%d,%d): expected inverted sum 255, got %d + %d", x, y, a, b)
			}
		}
	}

	// Non-normalized mode with Scale scales height around 0.5.
	rawOpts := DefaultTexNormal2HeightOptions()
	rawOpts.Normalize = false
	rawOpts.Scale = 0.02
	rawSmall, _, err := TexNormal2Height(src, rawOpts)
	if err != nil {
		t.Fatalf("raw small scale error: %v", err)
	}
	rawOpts.Scale = 0.15
	rawLarge, _, err := TexNormal2Height(src, rawOpts)
	if err != nil {
		t.Fatalf("raw large scale error: %v", err)
	}
	if rawLarge.NRGBAAt(24, 24).R <= rawSmall.NRGBAAt(24, 24).R {
		t.Fatalf("expected larger scale to yield higher center peak: small=%d large=%d",
			rawSmall.NRGBAAt(24, 24).R, rawLarge.NRGBAAt(24, 24).R)
	}

	// Wrap=true vs Wrap=false on a non-periodic horizontal ramp.
	ramp := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			ramp.SetNRGBA(x, y, color.NRGBA{R: 80, G: 128, B: 230, A: 255})
		}
	}
	wrapOpts := DefaultTexNormal2HeightOptions()
	wrapOpts.Wrap = true
	outWrap, repWrap, err := TexNormal2Height(ramp, wrapOpts)
	if err != nil {
		t.Fatalf("wrap=true error: %v", err)
	}
	noWrapOpts := wrapOpts
	noWrapOpts.Wrap = false
	outNoWrap, repNoWrap, err := TexNormal2Height(ramp, noWrapOpts)
	if err != nil {
		t.Fatalf("wrap=false error: %v", err)
	}
	if repWrap.MaxHeight != repWrap.MinHeight {
		t.Fatalf("expected constant slope with wrap=true to stay flat (periodic), got min=%f max=%f", repWrap.MinHeight, repWrap.MaxHeight)
	}
	if repNoWrap.MaxHeight-repNoWrap.MinHeight < 0.8 {
		t.Fatalf("expected constant slope with wrap=false to span height range, got min=%f max=%f", repNoWrap.MinHeight, repNoWrap.MaxHeight)
	}
	if bytes.Equal(outWrap.Pix, outNoWrap.Pix) {
		t.Fatalf("expected wrap=true and wrap=false outputs to differ on constant ramp")
	}
}

func TestTexNormal2HeightDeterminismAndFile(t *testing.T) {
	src := tn2hTestHemisphereNormal(40, 36, false)
	opts := DefaultTexNormal2HeightOptions()
	opts.Iterations = 48

	out1, rep1, err := TexNormal2Height(src, opts)
	if err != nil {
		t.Fatalf("first run error: %v", err)
	}
	out2, rep2, err := TexNormal2Height(src, opts)
	if err != nil {
		t.Fatalf("second run error: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatalf("expected deterministic pixel output across runs")
	}
	if rep1 != rep2 {
		t.Fatalf("expected identical reports: %+v vs %+v", rep1, rep2)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "normal.png")
	outPath := filepath.Join(dir, "height.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input png: %v", err)
	}
	fileRep, err := TexNormal2HeightFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexNormal2HeightFile error: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath || fileRep.Width != 40 || fileRep.Height != 36 {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}
}

func TestTexNormal2HeightInvalidOptions(t *testing.T) {
	src := tn2hTestFlatNormal(16, 16)

	if _, _, err := TexNormal2Height(nil, DefaultTexNormal2HeightOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}

	cases := []struct {
		name string
		mod  func(*TexNormal2HeightOptions)
	}{
		{"iterations-zero", func(o *TexNormal2HeightOptions) { o.Iterations = 0 }},
		{"iterations-neg", func(o *TexNormal2HeightOptions) { o.Iterations = -5 }},
		{"iterations-high", func(o *TexNormal2HeightOptions) { o.Iterations = 1025 }},
		{"scale-zero", func(o *TexNormal2HeightOptions) { o.Scale = 0 }},
		{"scale-neg", func(o *TexNormal2HeightOptions) { o.Scale = -1.5 }},
		{"scale-nan", func(o *TexNormal2HeightOptions) { o.Scale = math.NaN() }},
		{"scale-inf", func(o *TexNormal2HeightOptions) { o.Scale = math.Inf(1) }},
	}

	for _, tc := range cases {
		opts := DefaultTexNormal2HeightOptions()
		tc.mod(&opts)
		if _, _, err := TexNormal2Height(src, opts); err == nil {
			t.Fatalf("case %s: expected error, got nil", tc.name)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "n.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}
	if _, err := TexNormal2HeightFile("", filepath.Join(dir, "h.png"), DefaultTexNormal2HeightOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := TexNormal2HeightFile(inPath, "", DefaultTexNormal2HeightOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := TexNormal2HeightFile(inPath, filepath.Join(dir, "h.bmp"), DefaultTexNormal2HeightOptions()); err == nil {
		t.Fatalf("expected error for unsupported output extension")
	}
}
