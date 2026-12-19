package mediatexdelight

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

func TestTexDelightRatioReducesLightingGradient(t *testing.T) {
	const w, h = 64, 64
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Smooth periodic directional lighting wave across X (0.45..1.0)
			// applied over a uniform terracotta albedo with subtle micro-detail.
			light := 0.725 + 0.275*math.Cos(2.0*math.Pi*float64(x)/float64(w))
			micro := 1.0
			if (x+y)%2 == 0 {
				micro = 1.04
			} else {
				micro = 0.96
			}
			r := mediatexpack.QuantizeU8(mediatexpack.Clamp01(0.75 * light * micro))
			g := mediatexpack.QuantizeU8(mediatexpack.Clamp01(0.45 * light * micro))
			b := mediatexpack.QuantizeU8(mediatexpack.Clamp01(0.32 * light * micro))
			a := uint8(255)
			if x < 4 && y < 4 {
				a = 64
			}
			src.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}

	opts := DefaultTexDelightOptions()
	opts.Radius = 8
	opts.Strength = 1.0
	opts.Tileable = true

	out, rep, err := DelightTex(src, opts)
	if err != nil {
		t.Fatalf("DelightTex: %v", err)
	}

	if rep.Width != w || rep.Height != h || rep.Mode != TexDelightModeRatio || rep.Radius != 8 || !rep.Tileable {
		t.Fatalf("unexpected report metadata: %+v", rep)
	}
	if rep.LumaStdAfter >= rep.LumaStdBefore*0.5 {
		t.Fatalf("expected strong lighting variance reduction: before=%.6f after=%.6f", rep.LumaStdBefore, rep.LumaStdAfter)
	}
	if math.Abs(rep.MeanLumaAfter-rep.MeanLumaBefore) > 0.05 {
		t.Fatalf("expected mean luminance preserved: before=%.6f after=%.6f", rep.MeanLumaBefore, rep.MeanLumaAfter)
	}

	// Verify alpha is preserved exactly.
	if got := out.NRGBAAt(2, 2).A; got != 64 {
		t.Fatalf("expected alpha=64 preserved at (2,2), got %d", got)
	}
	if got := out.NRGBAAt(32, 32).A; got != 255 {
		t.Fatalf("expected alpha=255 preserved at (32,32), got %d", got)
	}

	// Verify micro-detail contrast is still present between adjacent checkerboard pixels.
	cEven := out.NRGBAAt(16, 16)
	cOdd := out.NRGBAAt(17, 16)
	if cEven.R <= cOdd.R {
		t.Fatalf("expected local micro-detail preserved: even=%+v odd=%+v", cEven, cOdd)
	}
}

func TestTexDelightHighpassMode(t *testing.T) {
	const w, h = 64, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Linear non-periodic lighting ramp across X.
			ramp := 0.35 + 0.45*float64(x)/float64(w-1)
			detail := 0.0
			if (x/2+y/2)%2 == 0 {
				detail = 0.04
			}
			v := mediatexpack.QuantizeU8(mediatexpack.Clamp01(ramp + detail))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	opts := DefaultTexDelightOptions()
	opts.Mode = TexDelightModeHighpass
	opts.Radius = 10
	opts.Strength = 1.0
	opts.Tileable = false

	_, rep, err := DelightTex(src, opts)
	if err != nil {
		t.Fatalf("DelightTex highpass: %v", err)
	}
	if rep.Mode != TexDelightModeHighpass || rep.Tileable {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.LumaStdAfter >= rep.LumaStdBefore*0.5 {
		t.Fatalf("expected highpass variance reduction: before=%.6f after=%.6f", rep.LumaStdBefore, rep.LumaStdAfter)
	}
}

func TestTexDelightZeroStrengthIsIdentity(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 16),
				G: uint8(y * 16),
				B: uint8((x + y) * 8),
				A: uint8(100 + x*5),
			})
		}
	}

	for _, mode := range []string{TexDelightModeRatio, TexDelightModeHighpass} {
		opts := DefaultTexDelightOptions()
		opts.Mode = mode
		opts.Strength = 0.0
		out, _, err := DelightTex(src, opts)
		if err != nil {
			t.Fatalf("mode %s: %v", mode, err)
		}
		if !bytes.Equal(out.Pix, src.Pix) {
			t.Fatalf("mode %s: expected strength=0 to be exact identity", mode)
		}
	}
}

func TestTexDelightTargetLuma(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: 76, G: 76, B: 76, A: 255})
		}
	}

	opts := DefaultTexDelightOptions()
	opts.Radius = 4
	opts.Strength = 1.0
	opts.TargetLuma = 0.6

	_, rep, err := DelightTex(src, opts)
	if err != nil {
		t.Fatalf("DelightTex target luma: %v", err)
	}
	if math.Abs(rep.MeanLumaAfter-0.6) > 0.01 {
		t.Fatalf("expected mean luma near 0.6, got %.6f", rep.MeanLumaAfter)
	}
	if rep.TargetLuma != 0.6 {
		t.Fatalf("expected report TargetLuma=0.6, got %v", rep.TargetLuma)
	}
}

func TestTexDelightShadowFloorAndMaxGainClamp(t *testing.T) {
	// Dark pixel (R=10,G=10,B=10) boosted toward targetLuma=0.8.
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: 10, G: 10, B: 10, A: 255})
		}
	}

	opts := DefaultTexDelightOptions()
	opts.Radius = 2
	opts.Strength = 1.0
	opts.TargetLuma = 0.8
	opts.ShadowFloor = 0.2
	opts.MaxGain = 2.0

	out, _, err := DelightTex(src, opts)
	if err != nil {
		t.Fatalf("DelightTex: %v", err)
	}
	// Gain is clamped to MaxGain=2.0 -> 10 * 2.0 = 20.
	got := out.NRGBAAt(8, 8).R
	if got != 20 {
		t.Fatalf("expected max-gain clamped R=20, got %d", got)
	}
}

func TestTexDelightPreserveChromaOnHighlightClip(t *testing.T) {
	// Saturated red-orange pixel boosted hard enough to push R past 1.0.
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: 204, G: 51, B: 26, A: 255})
		}
	}

	optsKeep := DefaultTexDelightOptions()
	optsKeep.Radius = 2
	optsKeep.Strength = 1.0
	optsKeep.TargetLuma = 0.64
	optsKeep.PreserveChroma = true

	optsClip := optsKeep
	optsClip.PreserveChroma = false

	outKeep, _, err := DelightTex(src, optsKeep)
	if err != nil {
		t.Fatalf("DelightTex preserveChroma=true: %v", err)
	}
	outClip, _, err := DelightTex(src, optsClip)
	if err != nil {
		t.Fatalf("DelightTex preserveChroma=false: %v", err)
	}

	pk := outKeep.NRGBAAt(8, 8)
	pc := outClip.NRGBAAt(8, 8)

	// Hue ratio (R - G) / (R - B) of input (204, 51, 26) is 153/178 = 0.8595.
	origRatio := float64(204-51) / float64(204-26)
	keepRatio := float64(int(pk.R)-int(pk.G)) / float64(int(pk.R)-int(pk.B))
	clipRatio := float64(int(pc.R)-int(pc.G)) / float64(int(pc.R)-int(pc.B))

	if math.Abs(keepRatio-origRatio) >= math.Abs(clipRatio-origRatio) {
		t.Fatalf("expected preserve-chroma to preserve hue ratio better: orig=%.4f keep=%.4f (%+v) clip=%.4f (%+v)",
			origRatio, keepRatio, pk, clipRatio, pc)
	}
}

func TestTexDelightDeterminismAndTileability(t *testing.T) {
	const w, h = 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Non-periodic dark-to-bright ramp so tileable=true vs false differs at borders.
			v := uint8(40 + x*6)
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	out1, rep1, err := DelightTex(src, TexDelightOptions{})
	if err != nil {
		t.Fatalf("DelightTex run 1: %v", err)
	}
	out2, rep2, err := DelightTex(src, TexDelightOptions{})
	if err != nil {
		t.Fatalf("DelightTex run 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output across identical runs")
	}

	optsClamp := DefaultTexDelightOptions()
	optsClamp.Tileable = false
	outClamp, _, err := DelightTex(src, optsClamp)
	if err != nil {
		t.Fatalf("DelightTex non-tileable: %v", err)
	}
	if bytes.Equal(out1.Pix, outClamp.Pix) {
		t.Fatalf("expected tileable=true and tileable=false to differ on non-periodic gradient")
	}
}

func TestTexDelightFileAndValidation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			v := uint8(80 + x*8)
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	rep, err := DelightTexFile(inPath, outPath, DefaultTexDelightOptions())
	if err != nil {
		t.Fatalf("DelightTexFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 16 || rep.Height != 16 {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	if _, _, err := DelightTex(nil, DefaultTexDelightOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, err := DelightTexFile("", outPath, DefaultTexDelightOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := DelightTexFile(inPath, "", DefaultTexDelightOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := DelightTexFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexDelightOptions()); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}

	badOpts := []TexDelightOptions{
		{Mode: "invalid"},
		{Radius: 0, RadiusSet: true},
		{Radius: 129, RadiusSet: true},
		{Strength: -0.1, StrengthSet: true},
		{Strength: 1.1, StrengthSet: true},
		{Strength: math.NaN(), StrengthSet: true},
		{ShadowFloor: 0.005, ShadowFloorSet: true},
		{ShadowFloor: 0.6, ShadowFloorSet: true},
		{MaxGain: 0.5, MaxGainSet: true},
		{MaxGain: 9.0, MaxGainSet: true},
		{TargetLuma: -0.1, TargetLumaSet: true},
		{TargetLuma: 1.1, TargetLumaSet: true},
	}
	for i, opts := range badOpts {
		if _, _, err := DelightTex(src, opts); err == nil {
			t.Fatalf("badOpts[%d] (%+v): expected validation error", i, opts)
		}
	}
}
