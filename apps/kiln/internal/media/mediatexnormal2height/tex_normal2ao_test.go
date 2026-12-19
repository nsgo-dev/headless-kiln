package mediatexnormal2height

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

func tn2aoTestMakeFlatNormal(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
		}
	}
	return img
}

// tn2aoTestMakePitNormal builds a synthetic tangent-space normal map for a
// circular concave pit centered at (cx, cy) with radius pitR and depth.
// When directX is false, it encodes OpenGL (+Y up); when true, DirectX (-Y).
func tn2aoTestMakePitNormal(w, h int, cx, cy, pitR, depth float64, directX bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	ySign := 1.0
	if directX {
		ySign = -1.0
	}
	for y := range h {
		for x := range w {
			dx := float64(x) - cx
			dy := float64(y) - cy
			r := math.Hypot(dx, dy)
			nx, ny, nz := 0.0, 0.0, 1.0
			if r > 0 && r < pitR {
				// Parabolic bowl H(r) = depth * (r / pitR)^2:
				// dH/dx = 2*depth*dx / pitR^2, dH/dy_img = 2*depth*dy / pitR^2.
				// OpenGL normal is (-dH/dx, +dH/dy_img, 1) normalized.
				scale := 2.0 * depth / (pitR * pitR)
				dhx := scale * dx
				dhy := scale * dy
				nx = -dhx
				ny = dhy * ySign
				nz = 1.0
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= invLen
				ny *= invLen
				nz *= invLen
			}
			enc := func(v float64) uint8 {
				u := math.Round(v*127.0 + 128.0)
				if u < 0 {
					return 0
				}
				if u > 255 {
					return 255
				}
				return uint8(u)
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: enc(nx),
				G: enc(ny),
				B: enc(nz),
				A: 255,
			})
		}
	}
	return img
}

func TestTexNormal2AOFlatNormalIsPureWhite(t *testing.T) {
	src := tn2aoTestMakeFlatNormal(32, 32)
	opts := DefaultTexNormal2AOOptions()
	out, rep, err := TexNormal2AO(src, opts)
	if err != nil {
		t.Fatalf("TexNormal2AO failed: %v", err)
	}
	if rep.Width != 32 || rep.Height != 32 {
		t.Fatalf("unexpected dimensions: %dx%d", rep.Width, rep.Height)
	}
	if rep.MeanAO != 1.0 || rep.MinAO != 1.0 || rep.MaxAO != 1.0 {
		t.Fatalf("expected pure white AO (1.0), got min=%v max=%v mean=%v", rep.MinAO, rep.MaxAO, rep.MeanAO)
	}
	for y := range 32 {
		for x := range 32 {
			c := out.NRGBAAt(x, y)
			if c.R != 255 || c.G != 255 || c.B != 255 || c.A != 255 {
				t.Fatalf("pixel (%d,%d) = %+v, want opaque white", x, y, c)
			}
		}
	}
}

func TestTexNormal2AOConcavePitAndControls(t *testing.T) {
	pit := tn2aoTestMakePitNormal(64, 64, 32, 32, 10, 10, false)

	opts := DefaultTexNormal2AOOptions()
	out, rep, err := TexNormal2AO(pit, opts)
	if err != nil {
		t.Fatalf("TexNormal2AO pit failed: %v", err)
	}

	centerAO := float64(out.NRGBAAt(32, 32).R) / 255.0
	rimAO := float64(out.NRGBAAt(2, 2).R) / 255.0
	if centerAO >= 0.7 {
		t.Fatalf("expected pit center strictly darker (< 0.7), got %.4f", centerAO)
	}
	if rimAO < 0.99 {
		t.Fatalf("expected flat outer rim near 1.0, got %.4f", rimAO)
	}
	if !(rep.MinAO < rep.MeanAO && rep.MeanAO < rep.MaxAO) {
		t.Fatalf("expected MinAO < MeanAO < MaxAO, got %+v", rep)
	}

	// Verify output is opaque grayscale.
	for y := range 64 {
		for x := range 64 {
			c := out.NRGBAAt(x, y)
			if c.R != c.G || c.G != c.B || c.A != 255 {
				t.Fatalf("pixel (%d,%d) not opaque grayscale: %+v", x, y, c)
			}
		}
	}

	// Higher Strength darkens crevices further.
	strongOpts := opts
	strongOpts.Strength = 2.0
	strongOut, strongRep, err := TexNormal2AO(pit, strongOpts)
	if err != nil {
		t.Fatalf("TexNormal2AO strong failed: %v", err)
	}
	strongCenterAO := float64(strongOut.NRGBAAt(32, 32).R) / 255.0
	if strongCenterAO >= centerAO {
		t.Fatalf("expected higher strength to darken pit center: strong=%.4f <= base=%.4f", strongCenterAO, centerAO)
	}
	if strongRep.MeanAO >= rep.MeanAO {
		t.Fatalf("expected higher strength to lower meanAO: strong=%.4f <= base=%.4f", strongRep.MeanAO, rep.MeanAO)
	}

	// Power=2.0 darkens mid-tones compared to Power=1.0.
	powOpts := opts
	powOpts.Power = 2.0
	powOut, _, err := TexNormal2AO(pit, powOpts)
	if err != nil {
		t.Fatalf("TexNormal2AO power=2 failed: %v", err)
	}
	powCenterAO := float64(powOut.NRGBAAt(32, 32).R) / 255.0
	if powCenterAO >= centerAO {
		t.Fatalf("expected power=2.0 to darken pit center: pow=%.4f <= base=%.4f", powCenterAO, centerAO)
	}
}

func TestTexNormal2AOFlipYMatchesDirectX(t *testing.T) {
	pitGL := tn2aoTestMakePitNormal(48, 48, 24, 24, 9, 9, false)
	pitDX := tn2aoTestMakePitNormal(48, 48, 24, 24, 9, 9, true)

	optsGL := DefaultTexNormal2AOOptions()
	outGL, repGL, err := TexNormal2AO(pitGL, optsGL)
	if err != nil {
		t.Fatalf("TexNormal2AO GL failed: %v", err)
	}

	optsDX := DefaultTexNormal2AOOptions()
	optsDX.FlipY = true
	outDX, repDX, err := TexNormal2AO(pitDX, optsDX)
	if err != nil {
		t.Fatalf("TexNormal2AO DX failed: %v", err)
	}

	if !bytes.Equal(outGL.Pix, outDX.Pix) {
		t.Fatalf("expected DirectX pit with FlipY=true to match OpenGL pit with FlipY=false")
	}
	if repGL.MeanAO != repDX.MeanAO || !repDX.FlipY {
		t.Fatalf("unexpected report mismatch: GL=%+v DX=%+v", repGL, repDX)
	}
}

func TestTexNormal2AOWrapVsClamp(t *testing.T) {
	// Place pit near the left border so rays going left cross x=0.
	pit := tn2aoTestMakePitNormal(48, 48, 4, 24, 8, 10, false)

	wrapOpts := DefaultTexNormal2AOOptions()
	wrapOpts.Radius = 12
	wrapOpts.Wrap = true
	wrapOut, _, err := TexNormal2AO(pit, wrapOpts)
	if err != nil {
		t.Fatalf("TexNormal2AO wrap=true failed: %v", err)
	}

	clampOpts := wrapOpts
	clampOpts.Wrap = false
	clampOut, repClamp, err := TexNormal2AO(pit, clampOpts)
	if err != nil {
		t.Fatalf("TexNormal2AO wrap=false failed: %v", err)
	}
	if repClamp.Wrap {
		t.Fatalf("expected report.Wrap=false")
	}
	if bytes.Equal(wrapOut.Pix, clampOut.Pix) {
		t.Fatalf("expected Wrap=true and Wrap=false to differ for a border pit")
	}
}

func TestTexNormal2AODeterminismAndFileRoundTrip(t *testing.T) {
	pit := tn2aoTestMakePitNormal(32, 32, 16, 16, 7, 8, false)
	opts := DefaultTexNormal2AOOptions()
	opts.Radius = 10
	opts.Directions = 12

	out1, rep1, err := TexNormal2AO(pit, opts)
	if err != nil {
		t.Fatalf("first TexNormal2AO failed: %v", err)
	}
	out2, rep2, err := TexNormal2AO(pit, opts)
	if err != nil {
		t.Fatalf("second TexNormal2AO failed: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("TexNormal2AO is not deterministic")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "normal.png")
	outPath := filepath.Join(dir, "ao.png")
	if err := mediaexr.WritePNG(inPath, pit); err != nil {
		t.Fatalf("WritePNG failed: %v", err)
	}

	fileRep, err := TexNormal2AOFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexNormal2AOFile failed: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath {
		t.Fatalf("unexpected paths in report: %+v", fileRep)
	}
	if fileRep.MinAO != rep1.MinAO || fileRep.MaxAO != rep1.MaxAO || fileRep.MeanAO != rep1.MeanAO {
		t.Fatalf("file report stats differ from in-memory: file=%+v mem=%+v", fileRep, rep1)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output PNG: %v", err)
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode output PNG: %v", err)
	}
	if !bytes.Equal(mediatexpack.InternalToNRGBA(decoded).Pix, out1.Pix) {
		t.Fatalf("round-tripped PNG pixels differ from in-memory output")
	}
}

func TestTexNormal2AOInvalidOptions(t *testing.T) {
	flat := tn2aoTestMakeFlatNormal(8, 8)
	base := DefaultTexNormal2AOOptions()

	if _, _, err := TexNormal2AO(nil, base); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexNormal2AO(image.NewNRGBA(image.Rect(0, 0, 0, 0)), base); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badCases := []struct {
		name string
		mod  func(*TexNormal2AOOptions)
	}{
		{"radius-low", func(o *TexNormal2AOOptions) { o.Radius = 0 }},
		{"radius-high", func(o *TexNormal2AOOptions) { o.Radius = 65 }},
		{"dirs-low", func(o *TexNormal2AOOptions) { o.Directions = 3 }},
		{"dirs-high", func(o *TexNormal2AOOptions) { o.Directions = 65 }},
		{"strength-zero", func(o *TexNormal2AOOptions) { o.Strength = 0 }},
		{"strength-neg", func(o *TexNormal2AOOptions) { o.Strength = -1 }},
		{"strength-nan", func(o *TexNormal2AOOptions) { o.Strength = math.NaN() }},
		{"power-zero", func(o *TexNormal2AOOptions) { o.Power = 0 }},
		{"power-inf", func(o *TexNormal2AOOptions) { o.Power = math.Inf(1) }},
		{"bias-neg", func(o *TexNormal2AOOptions) { o.Bias = -0.01 }},
		{"bias-high", func(o *TexNormal2AOOptions) { o.Bias = 0.51 }},
		{"bias-nan", func(o *TexNormal2AOOptions) { o.Bias = math.NaN() }},
	}
	for _, tc := range badCases {
		o := base
		tc.mod(&o)
		if _, _, err := TexNormal2AO(flat, o); err == nil {
			t.Errorf("case %s: expected error, got nil", tc.name)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, flat); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	if _, err := TexNormal2AOFile("", filepath.Join(dir, "out.png"), base); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexNormal2AOFile(inPath, "", base); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexNormal2AOFile(inPath, filepath.Join(dir, "out.bmp"), base); err == nil {
		t.Fatalf("expected error for unsupported extension")
	}
}
