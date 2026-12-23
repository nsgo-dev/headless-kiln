package mediatexfoam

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

func tembFlatImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func tembRaisedSquare(size int, bg, fg color.NRGBA) *image.NRGBA {
	img := tembFlatImage(size, size, bg)
	lo := size / 4
	hi := size - lo
	for y := lo; y < hi; y++ {
		for x := lo; x < hi; x++ {
			img.SetNRGBA(x, y, fg)
		}
	}
	return img
}

func TestTexEmbossFlatSurfaceAllBlends(t *testing.T) {
	albedo := color.NRGBA{R: 160, G: 100, B: 60, A: 185}
	src := tembFlatImage(16, 16, albedo)

	wantShade := 0.35 + (1.0-0.35)*math.Sin(45.0*math.Pi/180.0)
	wantReplace := mediatexpack.QuantizeU8(wantShade)

	// Replace mode on flat surface yields uniform neutral shade.
	repOut, rep, err := EmbossTex(src, TexEmbossOptions{})
	if err != nil {
		t.Fatalf("replace emboss: %v", err)
	}
	if rep.Angle != 315 || rep.Elevation != 45 || rep.Strength != 2.0 ||
		rep.Blend != TexEmbossBlendReplace || !rep.Tileable ||
		rep.LightColor != "#ffffff" || rep.ShadowColor != "#000000" {
		t.Fatalf("unexpected default report: %+v", rep)
	}
	if math.Abs(rep.MeanShade-wantShade) > 1e-5 || rep.MinShade != rep.MaxShade {
		t.Fatalf("expected uniform flat shade %.6f, got %+v", wantShade, rep)
	}
	for y := range 16 {
		for x := range 16 {
			c := repOut.NRGBAAt(x, y)
			if c.R != wantReplace || c.G != wantReplace || c.B != wantReplace || c.A != albedo.A {
				t.Fatalf("replace at (%d,%d): got %+v, want RGB=%d A=%d", x, y, c, wantReplace, albedo.A)
			}
		}
	}

	// Overlay mode on flat surface preserves original albedo exactly.
	ovOpts := DefaultTexEmbossOptions()
	ovOpts.Blend = TexEmbossBlendOverlay
	ovOut, ovRep, err := EmbossTex(src, ovOpts)
	if err != nil {
		t.Fatalf("overlay emboss: %v", err)
	}
	if ovRep.Blend != TexEmbossBlendOverlay {
		t.Fatalf("expected overlay blend in report, got %q", ovRep.Blend)
	}
	for y := range 16 {
		for x := range 16 {
			c := ovOut.NRGBAAt(x, y)
			if c != albedo {
				t.Fatalf("overlay flat at (%d,%d): got %+v, want %+v", x, y, c, albedo)
			}
		}
	}

	// Multiply mode scales albedo by flat shade and preserves alpha.
	mulOpts := DefaultTexEmbossOptions()
	mulOpts.Blend = TexEmbossBlendMultiply
	mulOut, _, err := EmbossTex(src, mulOpts)
	if err != nil {
		t.Fatalf("multiply emboss: %v", err)
	}
	gotMul := mulOut.NRGBAAt(8, 8)
	wantR := mediatexpack.QuantizeU8((float64(albedo.R) / 255.0) * wantShade)
	wantG := mediatexpack.QuantizeU8((float64(albedo.G) / 255.0) * wantShade)
	wantB := mediatexpack.QuantizeU8((float64(albedo.B) / 255.0) * wantShade)
	if gotMul.R != wantR || gotMul.G != wantG || gotMul.B != wantB || gotMul.A != albedo.A {
		t.Fatalf("multiply flat: got %+v, want (%d,%d,%d,%d)", gotMul, wantR, wantG, wantB, albedo.A)
	}
}

func TestTexEmbossDirectionalLightOrientation(t *testing.T) {
	// Raised square in the center: top-left border slopes up toward center,
	// bottom-right border slopes down away from center.
	src := tembRaisedSquare(32,
		color.NRGBA{R: 40, G: 40, B: 40, A: 255},
		color.NRGBA{R: 220, G: 220, B: 220, A: 255},
	)

	// Default 315 deg (top-left light): top edge (16,8) and left edge (8,16)
	// should be brighter than bottom edge (16,24) and right edge (24,16).
	outTL, repTL, err := EmbossTex(src, DefaultTexEmbossOptions())
	if err != nil {
		t.Fatalf("top-left emboss: %v", err)
	}
	if repTL.MaxShade <= repTL.MinShade {
		t.Fatalf("expected shading contrast on raised square, got %+v", repTL)
	}
	topEdge := outTL.NRGBAAt(16, 8).R
	leftEdge := outTL.NRGBAAt(8, 16).R
	bottomEdge := outTL.NRGBAAt(16, 24).R
	rightEdge := outTL.NRGBAAt(24, 16).R
	if topEdge <= bottomEdge {
		t.Fatalf("expected top edge (%d) brighter than bottom edge (%d) for the 315 deg top-left light", topEdge, bottomEdge)
	}
	if leftEdge <= rightEdge {
		t.Fatalf("expected left edge (%d) brighter than right edge (%d) for the 315 deg top-left light", leftEdge, rightEdge)
	}

	// Opposite 135 deg (bottom-right light): flips lit and shadowed edges.
	optsBR := DefaultTexEmbossOptions()
	optsBR.Angle = 135
	outBR, _, err := EmbossTex(src, optsBR)
	if err != nil {
		t.Fatalf("bottom-right emboss: %v", err)
	}
	if outBR.NRGBAAt(16, 24).R <= outBR.NRGBAAt(16, 8).R {
		t.Fatalf("expected bottom edge (%d) brighter than top edge (%d) for the 135 deg bottom-right light",
			outBR.NRGBAAt(16, 24).R, outBR.NRGBAAt(16, 8).R)
	}
	if outBR.NRGBAAt(24, 16).R <= outBR.NRGBAAt(8, 16).R {
		t.Fatalf("expected right edge (%d) brighter than left edge (%d) for the 135 deg bottom-right light",
			outBR.NRGBAAt(24, 16).R, outBR.NRGBAAt(8, 16).R)
	}
}

func TestTexEmbossSpecularAndTintColors(t *testing.T) {
	// Smooth ramp so there are slopes aligned with the halfway vector.
	w, h := 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := mediatexpack.QuantizeU8(float64(x+y) / float64(w+h-2))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	optsDiff := DefaultTexEmbossOptions()
	optsDiff.Ambient = 0.2
	optsDiff.Specular = 0.0
	_, repDiff, err := EmbossTex(src, optsDiff)
	if err != nil {
		t.Fatalf("diffuse emboss: %v", err)
	}

	optsSpec := optsDiff
	optsSpec.Specular = 0.8
	_, repSpec, err := EmbossTex(src, optsSpec)
	if err != nil {
		t.Fatalf("specular emboss: %v", err)
	}
	if repSpec.MaxShade <= repDiff.MaxShade {
		t.Fatalf("expected specular to increase maxShade: spec=%.6f diff=%.6f", repSpec.MaxShade, repDiff.MaxShade)
	}

	// Custom warm light and cool shadow tints (including #RGB shorthand).
	optsTint := DefaultTexEmbossOptions()
	optsTint.LightColor = "#ff0"
	optsTint.ShadowColor = "#002080"
	outTint, repTint, err := EmbossTex(src, optsTint)
	if err != nil {
		t.Fatalf("tinted emboss: %v", err)
	}
	if repTint.LightColor != "#ffff00" || repTint.ShadowColor != "#002080" {
		t.Fatalf("expected normalized hex colors, got light=%q shadow=%q", repTint.LightColor, repTint.ShadowColor)
	}
	c := outTint.NRGBAAt(16, 16)
	if c.R == c.B {
		t.Fatalf("expected tinted color channels to differ, got %+v", c)
	}
}

func TestTexEmbossOverlayAndMultiplyOnColoredBump(t *testing.T) {
	bg := color.NRGBA{R: 120, G: 80, B: 60, A: 255}
	fg := color.NRGBA{R: 180, G: 130, B: 100, A: 255}
	src := tembRaisedSquare(32, bg, fg)

	ovOpts := DefaultTexEmbossOptions()
	ovOpts.Blend = TexEmbossBlendOverlay
	ovOpts.Strength = 3.0
	ovOut, _, err := EmbossTex(src, ovOpts)
	if err != nil {
		t.Fatalf("overlay emboss: %v", err)
	}
	// Far from edges, albedo is preserved.
	if got := ovOut.NRGBAAt(2, 2); got != bg {
		t.Fatalf("expected flat background preserved in overlay, got %+v want %+v", got, bg)
	}
	// Top-left edge should be brightened; bottom-right edge should be darkened.
	if ovOut.NRGBAAt(16, 8).R <= ovOut.NRGBAAt(16, 24).R {
		t.Fatalf("expected lit top edge brighter than shadowed bottom edge in overlay: top=%+v bottom=%+v",
			ovOut.NRGBAAt(16, 8), ovOut.NRGBAAt(16, 24))
	}

	mulOpts := DefaultTexEmbossOptions()
	mulOpts.Blend = TexEmbossBlendMultiply
	mulOpts.Strength = 3.0
	mulOut, _, err := EmbossTex(src, mulOpts)
	if err != nil {
		t.Fatalf("multiply emboss: %v", err)
	}
	if mulOut.NRGBAAt(16, 8).R <= mulOut.NRGBAAt(16, 24).R {
		t.Fatalf("expected lit top edge brighter than shadowed bottom edge in multiply: top=%+v bottom=%+v",
			mulOut.NRGBAAt(16, 8), mulOut.NRGBAAt(16, 24))
	}
}

func TestTexEmbossTileableAndDeterminism(t *testing.T) {
	// Bright vertical stripe at x=0: with tileable=true, x=w-1 sees the jump across
	// the periodic seam and gets shaded; with tileable=false, x=w-1 stays flat.
	w, h := 16, 16
	src := tembFlatImage(w, h, color.NRGBA{R: 100, G: 100, B: 100, A: 255})
	for y := range h {
		src.SetNRGBA(0, y, color.NRGBA{R: 250, G: 250, B: 250, A: 255})
	}

	optsTile := DefaultTexEmbossOptions()
	optsTile.Tileable = true
	out1, _, err := EmbossTex(src, optsTile)
	if err != nil {
		t.Fatalf("tile emboss 1: %v", err)
	}
	out2, _, err := EmbossTex(src, optsTile)
	if err != nil {
		t.Fatalf("tile emboss 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatalf("expected deterministic output across repeated calls")
	}

	optsClamp := DefaultTexEmbossOptions()
	optsClamp.Tileable = false
	outClamp, repClamp, err := EmbossTex(src, optsClamp)
	if err != nil {
		t.Fatalf("clamp emboss: %v", err)
	}
	if repClamp.Tileable {
		t.Fatalf("expected report Tileable=false")
	}
	if out1.NRGBAAt(w-1, 8).R == outClamp.NRGBAAt(w-1, 8).R {
		t.Fatalf("expected tileable seam pixel to differ from clamped pixel, both got %d", out1.NRGBAAt(w-1, 8).R)
	}
}

func TestTexEmbossFileRoundTripAndValidation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "emboss.png")

	src := tembRaisedSquare(16,
		color.NRGBA{R: 60, G: 60, B: 60, A: 255},
		color.NRGBA{R: 200, G: 200, B: 200, A: 255},
	)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}

	rep, err := EmbossTexFile(inPath, outPath, DefaultTexEmbossOptions())
	if err != nil {
		t.Fatalf("EmbossTexFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 16 || rep.Height != 16 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	if _, _, err := EmbossTex(nil, DefaultTexEmbossOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, err := EmbossTexFile("", outPath, DefaultTexEmbossOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := EmbossTexFile(inPath, "", DefaultTexEmbossOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := EmbossTexFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexEmbossOptions()); err == nil {
		t.Fatalf("expected error for non-png output")
	}

	badOpts := []TexEmbossOptions{
		{Angle: math.NaN(), AngleSet: true},
		{Elevation: 4, ElevationSet: true},
		{Elevation: 90, ElevationSet: true},
		{Strength: 0, StrengthSet: true},
		{Strength: -1, StrengthSet: true},
		{Ambient: -0.1, AmbientSet: true},
		{Ambient: 1.1, AmbientSet: true},
		{Specular: -0.1, SpecularSet: true},
		{Specular: 1.5, SpecularSet: true},
		{Blend: "screen"},
		{LightColor: "not-a-color"},
		{ShadowColor: "#12345"},
	}
	for i, opts := range badOpts {
		if _, _, err := EmbossTex(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error", i, opts)
		}
	}
}
