package mediatexfoam

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tedgSolidImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func tedgStepImage(w, h int, left, right color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	mid := w / 2
	for y := range h {
		for x := range w {
			if x < mid {
				img.SetNRGBA(x, y, left)
			} else {
				img.SetNRGBA(x, y, right)
			}
		}
	}
	return img
}

func tedgCircleImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx, cy := float64(w)/2.0, float64(h)/2.0
	rad := float64(min(w, h)) * 0.3
	for y := range h {
		for x := range w {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			d := math.Hypot(dx, dy)
			if d < rad {
				img.SetNRGBA(x, y, color.NRGBA{R: 230, G: 210, B: 180, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 30, G: 40, B: 60, A: 255})
			}
		}
	}
	return img
}

func TestTexEdgeMethodsFlatAndStep(t *testing.T) {
	flat := tedgSolidImage(32, 32, color.NRGBA{R: 120, G: 140, B: 160, A: 255})
	step := tedgStepImage(32, 32,
		color.NRGBA{R: 0, G: 0, B: 0, A: 255},
		color.NRGBA{R: 255, G: 255, B: 255, A: 255},
	)
	circle := tedgCircleImage(48, 48)

	methods := []string{
		TexEdgeMethodSobel,
		TexEdgeMethodScharr,
		TexEdgeMethodLaplacian,
		TexEdgeMethodDoG,
	}

	circleOuts := make(map[string]*image.NRGBA, len(methods))
	for _, method := range methods {
		opts := DefaultTexEdgeOptions()
		opts.Method = method

		// Flat image must yield zero edges.
		flatOut, flatRep, err := ApplyTexEdge(flat, opts)
		if err != nil {
			t.Fatalf("method %q flat: %v", method, err)
		}
		if flatRep.PeakStrength != 0 || flatRep.MeanStrength != 0 || flatRep.EdgePixelFraction != 0 {
			t.Fatalf("method %q flat: expected zero edges, got %+v", method, flatRep)
		}
		if c := flatOut.NRGBAAt(16, 16); c.R != 0 || c.G != 0 || c.B != 0 || c.A != 255 {
			t.Fatalf("method %q flat pixel: got %+v", method, c)
		}

		// Sharp step edge must produce a strong peak right along x=15..16.
		stepOut, stepRep, err := ApplyTexEdge(step, opts)
		if err != nil {
			t.Fatalf("method %q step: %v", method, err)
		}
		if stepRep.Width != 32 || stepRep.Height != 32 || stepRep.Method != method || stepRep.Style != TexEdgeStyleMask {
			t.Fatalf("method %q step report: %+v", method, stepRep)
		}
		if stepRep.PeakStrength < 0.7 {
			t.Fatalf("method %q step: expected strong peak >= 0.7, got %v", method, stepRep.PeakStrength)
		}
		if stepRep.EdgePixelFraction <= 0 || stepRep.EdgePixelFraction >= 0.5 {
			t.Fatalf("method %q step: unexpected edge pixel fraction %v", method, stepRep.EdgePixelFraction)
		}
		// Far from boundary must remain dark; boundary must be bright.
		if far := stepOut.NRGBAAt(2, 16).R; far != 0 {
			t.Fatalf("method %q step far pixel: expected 0, got %d", method, far)
		}
		if edge := max(stepOut.NRGBAAt(16, 16).R, stepOut.NRGBAAt(17, 16).R); edge < 180 {
			t.Fatalf("method %q step boundary band: expected >= 180, got %d", method, edge)
		}

		cOut, _, err := ApplyTexEdge(circle, opts)
		if err != nil {
			t.Fatalf("method %q circle: %v", method, err)
		}
		circleOuts[method] = cOut
	}

	for i := range methods {
		for j := i + 1; j < len(methods); j++ {
			a, b := methods[i], methods[j]
			if bytes.Equal(circleOuts[a].Pix, circleOuts[b].Pix) {
				t.Fatalf("expected methods %q and %q to produce distinct circle edges", a, b)
			}
		}
	}
}

func TestTexEdgeStyles(t *testing.T) {
	step := tedgStepImage(32, 32,
		color.NRGBA{R: 40, G: 80, B: 120, A: 255},
		color.NRGBA{R: 240, G: 200, B: 160, A: 255},
	)

	// Mask style: grayscale, dark background, bright edge.
	maskOpts := DefaultTexEdgeOptions()
	maskOpts.Style = TexEdgeStyleMask
	maskOut, maskRep, err := ApplyTexEdge(step, maskOpts)
	if err != nil {
		t.Fatalf("mask: %v", err)
	}
	if maskRep.Style != TexEdgeStyleMask {
		t.Fatalf("mask style report: %+v", maskRep)
	}
	cMaskBg := maskOut.NRGBAAt(2, 16)
	cMaskEdge := maskOut.NRGBAAt(16, 16)
	if cMaskBg.R != 0 || cMaskBg.G != 0 || cMaskBg.B != 0 || cMaskEdge.R != cMaskEdge.G || cMaskEdge.G != cMaskEdge.B || cMaskEdge.R < 200 {
		t.Fatalf("unexpected mask pixels bg=%+v edge=%+v", cMaskBg, cMaskEdge)
	}

	// Ink style: custom bgColor away from edge, custom edgeColor on edge.
	inkOpts := DefaultTexEdgeOptions()
	inkOpts.Style = TexEdgeStyleInk
	inkOpts.EdgeColor = "#201030"
	inkOpts.BgColor = "#F0E8D0"
	inkOut, _, err := ApplyTexEdge(step, inkOpts)
	if err != nil {
		t.Fatalf("ink: %v", err)
	}
	cInkBg := inkOut.NRGBAAt(2, 16)
	cInkEdge := inkOut.NRGBAAt(16, 16)
	if cInkBg != (color.NRGBA{R: 0xF0, G: 0xE8, B: 0xD0, A: 255}) {
		t.Fatalf("ink bg pixel: got %+v, want #F0E8D0", cInkBg)
	}
	if cInkEdge.R > 0x30 || cInkEdge.G > 0x20 || cInkEdge.B > 0x40 {
		t.Fatalf("ink edge pixel: expected close to #201030, got %+v", cInkEdge)
	}

	// Overlay style: preserves background pixels, darkens edge pixels; Mix=0 is identity.
	ovOpts := DefaultTexEdgeOptions()
	ovOpts.Style = TexEdgeStyleOverlay
	ovOpts.EdgeColor = "#000000"
	ovOpts.Mix = 1.0
	ovOut, _, err := ApplyTexEdge(step, ovOpts)
	if err != nil {
		t.Fatalf("overlay: %v", err)
	}
	if ovOut.NRGBAAt(2, 16) != step.NRGBAAt(2, 16) {
		t.Fatalf("overlay bg changed: got %+v, want %+v", ovOut.NRGBAAt(2, 16), step.NRGBAAt(2, 16))
	}
	if ovOut.NRGBAAt(16, 16).R >= 50 {
		t.Fatalf("overlay edge expected dark ink, got %+v", ovOut.NRGBAAt(16, 16))
	}

	ovZero := DefaultTexEdgeOptions()
	ovZero.Style = TexEdgeStyleOverlay
	ovZero.Mix = 0.0
	ovZeroOut, _, err := ApplyTexEdge(step, ovZero)
	if err != nil {
		t.Fatalf("overlay mix=0: %v", err)
	}
	if !bytes.Equal(step.Pix, ovZeroOut.Pix) {
		t.Fatal("expected overlay mix=0 to be bit-exact identical to input")
	}

	// Alpha style: transparent away from edge, opaque edgeColor along edge.
	alphaOpts := DefaultTexEdgeOptions()
	alphaOpts.Style = TexEdgeStyleAlpha
	alphaOpts.EdgeColor = "#FF3366"
	alphaOut, _, err := ApplyTexEdge(step, alphaOpts)
	if err != nil {
		t.Fatalf("alpha: %v", err)
	}
	cAlphaBg := alphaOut.NRGBAAt(2, 16)
	cAlphaEdge := alphaOut.NRGBAAt(16, 16)
	if cAlphaBg != (color.NRGBA{R: 0xFF, G: 0x33, B: 0x66, A: 0}) {
		t.Fatalf("alpha bg pixel: got %+v", cAlphaBg)
	}
	if cAlphaEdge.R != 0xFF || cAlphaEdge.G != 0x33 || cAlphaEdge.B != 0x66 || cAlphaEdge.A < 200 {
		t.Fatalf("alpha edge pixel: got %+v", cAlphaEdge)
	}
}

func TestTexEdgeColorEdgesIsoLuminant(t *testing.T) {
	// Pure red (lum = 0.2126) vs dark green (G=76 -> lum = 0.7152 * 76/255 = 0.2131).
	iso := tedgStepImage(32, 32,
		color.NRGBA{R: 255, G: 0, B: 0, A: 255},
		color.NRGBA{R: 0, G: 76, B: 0, A: 255},
	)

	colorOpts := DefaultTexEdgeOptions()
	colorOpts.ColorEdges = true
	_, colorRep, err := ApplyTexEdge(iso, colorOpts)
	if err != nil {
		t.Fatalf("color-edges=true: %v", err)
	}

	lumOpts := DefaultTexEdgeOptions()
	lumOpts.ColorEdges = false
	_, lumRep, err := ApplyTexEdge(iso, lumOpts)
	if err != nil {
		t.Fatalf("color-edges=false: %v", err)
	}

	if colorRep.PeakStrength < 0.9 {
		t.Fatalf("expected strong peak with color-edges=true on iso-luminant step, got %v", colorRep.PeakStrength)
	}
	if lumRep.PeakStrength > 0.05 {
		t.Fatalf("expected near-zero peak with color-edges=false on iso-luminant step, got %v", lumRep.PeakStrength)
	}
}

func TestTexEdgeWrapThresholdInvert(t *testing.T) {
	step := tedgStepImage(32, 32,
		color.NRGBA{R: 0, G: 0, B: 0, A: 255},
		color.NRGBA{R: 255, G: 255, B: 255, A: 255},
	)

	// Wrap=false has no edge at x=0; Wrap=true detects seam between x=31 and x=0.
	clampOpts := DefaultTexEdgeOptions()
	clampOpts.Wrap = false
	clampOut, _, err := ApplyTexEdge(step, clampOpts)
	if err != nil {
		t.Fatalf("wrap=false: %v", err)
	}
	wrapOpts := DefaultTexEdgeOptions()
	wrapOpts.Wrap = true
	wrapOut, _, err := ApplyTexEdge(step, wrapOpts)
	if err != nil {
		t.Fatalf("wrap=true: %v", err)
	}
	if clampOut.NRGBAAt(0, 16).R != 0 {
		t.Fatalf("wrap=false border x=0 expected 0, got %d", clampOut.NRGBAAt(0, 16).R)
	}
	if wrapOut.NRGBAAt(0, 16).R < 200 {
		t.Fatalf("wrap=true border x=0 expected seam edge >= 200, got %d", wrapOut.NRGBAAt(0, 16).R)
	}

	// Threshold suppresses a gentle step while keeping a sharp step.
	weakStep := tedgStepImage(32, 32,
		color.NRGBA{R: 100, G: 100, B: 100, A: 255},
		color.NRGBA{R: 120, G: 120, B: 120, A: 255},
	)
	threshOpts := DefaultTexEdgeOptions()
	threshOpts.Threshold = 0.25
	_, weakRep, err := ApplyTexEdge(weakStep, threshOpts)
	if err != nil {
		t.Fatalf("threshold weak: %v", err)
	}
	if weakRep.PeakStrength != 0 {
		t.Fatalf("expected weak step suppressed below threshold, got peak=%v", weakRep.PeakStrength)
	}
	_, strongRep, err := ApplyTexEdge(step, threshOpts)
	if err != nil {
		t.Fatalf("threshold strong: %v", err)
	}
	if strongRep.PeakStrength < 0.9 {
		t.Fatalf("expected strong step preserved above threshold, got peak=%v", strongRep.PeakStrength)
	}

	// Invert flips flat image from 0 to 1.
	flat := tedgSolidImage(16, 16, color.NRGBA{R: 90, G: 90, B: 90, A: 255})
	invOpts := DefaultTexEdgeOptions()
	invOpts.Invert = true
	invOut, invRep, err := ApplyTexEdge(flat, invOpts)
	if err != nil {
		t.Fatalf("invert: %v", err)
	}
	if invRep.MeanStrength != 1.0 || invRep.EdgePixelFraction != 1.0 {
		t.Fatalf("inverted flat report: %+v", invRep)
	}
	if invOut.NRGBAAt(8, 8).R != 255 {
		t.Fatalf("inverted flat pixel: got %d, want 255", invOut.NRGBAAt(8, 8).R)
	}
}

func TestTexEdgeDeterminismAndZeroDefaults(t *testing.T) {
	src := tedgCircleImage(40, 36)
	opts := TexEdgeOptions{} // zero-value defaults

	out1, rep1, err := ApplyTexEdge(src, opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	out2, rep2, err := ApplyTexEdge(src, opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatal("expected deterministic pixel output across runs")
	}
	if rep1 != rep2 {
		t.Fatalf("expected identical reports, got %+v vs %+v", rep1, rep2)
	}
	if rep1.Method != TexEdgeMethodSobel || rep1.Style != TexEdgeStyleMask {
		t.Fatalf("unexpected zero-value defaults report: %+v", rep1)
	}
}

func TestTexEdgeInvalidOptions(t *testing.T) {
	src := tedgSolidImage(16, 16, color.NRGBA{R: 100, G: 100, B: 100, A: 255})

	if _, _, err := ApplyTexEdge(nil, DefaultTexEdgeOptions()); err == nil {
		t.Fatal("expected error for nil image")
	}
	empty := image.NewNRGBA(image.Rect(0, 0, 0, 0))
	if _, _, err := ApplyTexEdge(empty, DefaultTexEdgeOptions()); err == nil {
		t.Fatal("expected error for empty image")
	}

	cases := []struct {
		name string
		mut  func(*TexEdgeOptions)
	}{
		{"bad method", func(o *TexEdgeOptions) { o.Method = "canny" }},
		{"bad style", func(o *TexEdgeOptions) { o.Style = "neon" }},
		{"strength too low", func(o *TexEdgeOptions) { o.Strength = 0.05 }},
		{"strength too high", func(o *TexEdgeOptions) { o.Strength = 25.0 }},
		{"strength NaN", func(o *TexEdgeOptions) { o.Strength = math.NaN() }},
		{"threshold negative", func(o *TexEdgeOptions) { o.Threshold = -0.1 }},
		{"threshold > 1", func(o *TexEdgeOptions) { o.Threshold = 1.2 }},
		{"sigma too low", func(o *TexEdgeOptions) { o.Sigma = 0.1 }},
		{"sigma too high", func(o *TexEdgeOptions) { o.Sigma = 10.0 }},
		{"mix negative", func(o *TexEdgeOptions) { o.Mix = -0.1 }},
		{"mix > 1", func(o *TexEdgeOptions) { o.Mix = 1.5 }},
		{"bad edge color", func(o *TexEdgeOptions) { o.EdgeColor = "#12345" }},
		{"bad bg color", func(o *TexEdgeOptions) { o.BgColor = "zzzzzz" }},
	}

	for _, tc := range cases {
		opts := DefaultTexEdgeOptions()
		tc.mut(&opts)
		if _, _, err := ApplyTexEdge(src, opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}
}

func TestTexEdgeFileRoundtripAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	src := tedgCircleImage(32, 32)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}

	opts := DefaultTexEdgeOptions()
	opts.Method = TexEdgeMethodDoG
	opts.Style = TexEdgeStyleInk
	rep, err := ApplyTexEdgeFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ApplyTexEdgeFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 32 || rep.Height != 32 || rep.Method != TexEdgeMethodDoG || rep.Style != TexEdgeStyleInk {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	if _, err := ApplyTexEdgeFile("", outPath, opts); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := ApplyTexEdgeFile(inPath, "", opts); err == nil {
		t.Fatal("expected error for empty output path")
	}
	if _, err := ApplyTexEdgeFile(inPath, filepath.Join(dir, "out.jpg"), opts); err == nil {
		t.Fatal("expected error for non-png output extension")
	}
}
