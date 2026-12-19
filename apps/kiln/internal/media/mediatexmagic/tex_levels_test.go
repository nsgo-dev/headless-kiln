package mediatexmagic

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestTexLevelsIdentity(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 17),
				G: uint8(y * 17),
				B: uint8((x + y) * 8),
				A: uint8(100 + x*9),
			})
		}
	}

	got, rep, err := ApplyTexLevels(src, TexLevelsOptions{})
	if err != nil {
		t.Fatalf("ApplyTexLevels identity: %v", err)
	}
	if !bytes.Equal(got.Pix, src.Pix) {
		t.Fatalf("identity levels modified pixels")
	}
	if rep.Width != 16 || rep.Height != 16 || rep.Channel != "rgb" {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	if rep.ResolvedInBlack != 0 || rep.ResolvedInWhite != 1 || rep.Gamma != 1 || rep.OutBlack != 0 || rep.OutWhite != 1 {
		t.Fatalf("unexpected resolved params: %+v", rep)
	}
	if math.Abs(rep.MeanBefore-rep.MeanAfter) > 1e-6 {
		t.Fatalf("identity changed mean: before=%f after=%f", rep.MeanBefore, rep.MeanAfter)
	}
}

func TestTexLevelsInputStretch(t *testing.T) {
	// Pixels with R=G=B in [51, 204] (0.2..0.8). Stretching [0.2, 0.8] -> [0, 1].
	src := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 51, G: 51, B: 51, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	src.SetNRGBA(2, 0, color.NRGBA{R: 204, G: 204, B: 204, A: 255})
	src.SetNRGBA(3, 0, color.NRGBA{R: 20, G: 240, B: 10, A: 200})

	got, rep, err := ApplyTexLevels(src, TexLevelsOptions{
		InBlack: 0.2,
		InWhite: 0.8,
	})
	if err != nil {
		t.Fatalf("ApplyTexLevels stretch: %v", err)
	}
	if got.NRGBAAt(0, 0).R != 0 {
		t.Fatalf("expected 51 (0.2) -> 0, got %d", got.NRGBAAt(0, 0).R)
	}
	if got.NRGBAAt(2, 0).R != 255 {
		t.Fatalf("expected 204 (0.8) -> 255, got %d", got.NRGBAAt(2, 0).R)
	}
	// Clipped tails: 20 -> 0, 240 -> 255, alpha preserved at 200.
	p3 := got.NRGBAAt(3, 0)
	if p3.R != 0 || p3.G != 255 || p3.B != 0 || p3.A != 200 {
		t.Fatalf("expected clipped pixel (0,255,0,200), got %+v", p3)
	}
	if rep.MinAfter != 0 || rep.MaxAfter != 1 {
		t.Fatalf("expected MinAfter=0 MaxAfter=1, got min=%f max=%f", rep.MinAfter, rep.MaxAfter)
	}
}

func TestTexLevelsGamma(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			src.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
		}
	}

	bright, repB, err := ApplyTexLevels(src, TexLevelsOptions{Gamma: 2.0})
	if err != nil {
		t.Fatalf("gamma 2.0: %v", err)
	}
	dark, repD, err := ApplyTexLevels(src, TexLevelsOptions{Gamma: 0.5})
	if err != nil {
		t.Fatalf("gamma 0.5: %v", err)
	}

	// Gamma > 1 brightens midtones: 0.5^(1/2) ~= 0.7071 -> ~180.
	if bVal := bright.NRGBAAt(0, 0).R; bVal < 175 || bVal > 185 {
		t.Fatalf("gamma 2.0 on 128: got %d, want ~180", bVal)
	}
	// Gamma < 1 darkens midtones: 0.5^(1/0.5) = 0.25 -> ~64.
	if dVal := dark.NRGBAAt(0, 0).R; dVal < 60 || dVal > 68 {
		t.Fatalf("gamma 0.5 on 128: got %d, want ~64", dVal)
	}
	if repB.MeanAfter <= repB.MeanBefore {
		t.Fatalf("expected gamma > 1 to increase mean: before=%f after=%f", repB.MeanBefore, repB.MeanAfter)
	}
	if repD.MeanAfter >= repD.MeanBefore {
		t.Fatalf("expected gamma < 1 to decrease mean: before=%f after=%f", repD.MeanBefore, repD.MeanAfter)
	}
}

func TestTexLevelsOutputRangeAndInvert(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	// Compress roughness into [0.2, 0.8].
	opts := DefaultTexLevelsOptions()
	opts.OutBlack = 0.2
	opts.OutWhite = 0.8
	got, rep, err := ApplyTexLevels(src, opts)
	if err != nil {
		t.Fatalf("output range: %v", err)
	}
	if got.NRGBAAt(0, 0).R != 51 || got.NRGBAAt(1, 0).R != 204 {
		t.Fatalf("expected 51 and 204, got %d and %d", got.NRGBAAt(0, 0).R, got.NRGBAAt(1, 0).R)
	}
	if math.Abs(rep.MinAfter-0.2) > 1e-3 || math.Abs(rep.MaxAfter-0.8) > 1e-3 {
		t.Fatalf("unexpected output bounds: min=%f max=%f", rep.MinAfter, rep.MaxAfter)
	}

	// Invert + compress: OutBlack=0.8, OutWhite=0.2.
	invOpts := DefaultTexLevelsOptions()
	invOpts.OutBlack = 0.8
	invOpts.OutWhite = 0.2
	inv, _, err := ApplyTexLevels(src, invOpts)
	if err != nil {
		t.Fatalf("inverted output range: %v", err)
	}
	if inv.NRGBAAt(0, 0).R != 204 || inv.NRGBAAt(1, 0).R != 51 {
		t.Fatalf("expected inverted 204 and 51, got %d and %d", inv.NRGBAAt(0, 0).R, inv.NRGBAAt(1, 0).R)
	}
}

func TestTexLevelsAutoStretch(t *testing.T) {
	// Low-contrast gradient spanning [0.3..0.6] (uint8 77..153).
	src := image.NewNRGBA(image.Rect(0, 0, 100, 2))
	for y := range 2 {
		for x := range 100 {
			v := uint8(77 + (x*76)/99)
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	got, rep, err := ApplyTexLevels(src, TexLevelsOptions{
		Auto: true,
	})
	if err != nil {
		t.Fatalf("auto levels: %v", err)
	}
	if rep.ResolvedInBlack < 0.29 || rep.ResolvedInBlack > 0.33 {
		t.Fatalf("unexpected ResolvedInBlack=%f (want ~0.30)", rep.ResolvedInBlack)
	}
	if rep.ResolvedInWhite < 0.57 || rep.ResolvedInWhite > 0.61 {
		t.Fatalf("unexpected ResolvedInWhite=%f (want ~0.60)", rep.ResolvedInWhite)
	}
	if got.NRGBAAt(0, 0).R != 0 || got.NRGBAAt(99, 0).R != 255 {
		t.Fatalf("expected auto stretch to [0, 255], got %d..%d", got.NRGBAAt(0, 0).R, got.NRGBAAt(99, 0).R)
	}
	if rep.MinAfter != 0 || rep.MaxAfter != 1 {
		t.Fatalf("expected MinAfter=0 MaxAfter=1, got min=%f max=%f", rep.MinAfter, rep.MaxAfter)
	}
}

func TestTexLevelsAutoFlatImage(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			src.SetNRGBA(x, y, color.NRGBA{R: 120, G: 120, B: 120, A: 255})
		}
	}
	got, rep, err := ApplyTexLevels(src, TexLevelsOptions{Auto: true})
	if err != nil {
		t.Fatalf("auto flat: %v", err)
	}
	if !bytes.Equal(got.Pix, src.Pix) {
		t.Fatalf("expected flat image auto-levels to fall back to identity")
	}
	if rep.ResolvedInBlack != 0 || rep.ResolvedInWhite != 1 {
		t.Fatalf("expected fallback [0,1], got [%f,%f]", rep.ResolvedInBlack, rep.ResolvedInWhite)
	}
}

func TestTexLevelsSingleChannel(t *testing.T) {
	// Packed ORM-like pixel: R=AO(80), G=Roughness(128), B=Metallic(200), A=255.
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			src.SetNRGBA(x, y, color.NRGBA{R: 80, G: 128, B: 200, A: 255})
		}
	}

	opts := DefaultTexLevelsOptions()
	opts.Channel = "g"
	opts.Gamma = 2.0
	got, rep, err := ApplyTexLevels(src, opts)
	if err != nil {
		t.Fatalf("channel g: %v", err)
	}
	p := got.NRGBAAt(0, 0)
	if p.R != 80 || p.B != 200 || p.A != 255 {
		t.Fatalf("channel g modified untouched channels: got %+v", p)
	}
	if p.G <= 128 {
		t.Fatalf("expected channel g to brighten with gamma=2.0, got %d", p.G)
	}
	if rep.Channel != "g" {
		t.Fatalf("expected report channel g, got %q", rep.Channel)
	}
}

func TestTexLevelsDeterminism(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x*13 + y*7) & 255),
				G: uint8((x*5 + y*19) & 255),
				B: uint8((x*11 + y*3) & 255),
				A: 255,
			})
		}
	}
	opts := DefaultTexLevelsOptions()
	opts.Auto = true
	opts.Gamma = 1.4
	opts.OutBlack = 0.1
	opts.OutWhite = 0.9

	a, repA, err := ApplyTexLevels(src, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	b, repB, err := ApplyTexLevels(src, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("non-deterministic output pixels")
	}
	if repA != repB {
		t.Fatalf("non-deterministic report: %+v != %+v", repA, repB)
	}
}

func TestTexLevelsInvalidOptions(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))

	if _, _, err := ApplyTexLevels(nil, TexLevelsOptions{}); err == nil {
		t.Fatalf("expected error for nil image")
	}

	cases := []struct {
		name string
		opts TexLevelsOptions
	}{
		{"inBlack>=inWhite", TexLevelsOptions{InBlack: 0.6, InWhite: 0.6, InWhiteSet: true}},
		{"inBlack>inWhite", TexLevelsOptions{InBlack: 0.8, InWhite: 0.2, InWhiteSet: true}},
		{"inBlack<0", TexLevelsOptions{InBlack: -0.1, InWhite: 1.0, InWhiteSet: true}},
		{"inWhite>1", TexLevelsOptions{InBlack: 0.0, InWhite: 1.1, InWhiteSet: true}},
		{"gammaLow", TexLevelsOptions{Gamma: 0.01, GammaSet: true}},
		{"gammaHigh", TexLevelsOptions{Gamma: 12.0, GammaSet: true}},
		{"gammaNaN", TexLevelsOptions{Gamma: math.NaN(), GammaSet: true}},
		{"outBlack<0", TexLevelsOptions{OutBlack: -0.1, OutWhite: 1.0, OutWhiteSet: true}},
		{"outWhite>1", TexLevelsOptions{OutBlack: 0.0, OutWhite: 1.2, OutWhiteSet: true}},
		{"autoClipHigh", TexLevelsOptions{Auto: true, AutoClip: 0.3, AutoClipSet: true}},
		{"autoClipNeg", TexLevelsOptions{Auto: true, AutoClip: -0.05, AutoClipSet: true}},
		{"badChannel", TexLevelsOptions{Channel: "xyz"}},
	}

	for _, tc := range cases {
		if _, _, err := ApplyTexLevels(src, tc.opts); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}
}

func TestTexLevelsFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			src.SetNRGBA(x, y, color.NRGBA{R: 100, G: 150, B: 200, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}

	opts := DefaultTexLevelsOptions()
	opts.InBlack = 0.2
	opts.InWhite = 0.8
	rep, err := ApplyTexLevelsFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ApplyTexLevelsFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 8 || rep.Height != 8 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}
