package mediatexpack

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tchrSolidImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexChromaGreenScreenAndShadedBackdrop(t *testing.T) {
	w, h := 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Shaded green backdrop ranging from (0, 210, 0) to (0, 255, 0).
			g := uint8(210 + (x*45)/(w-1))
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: g, B: 0, A: 255})
		}
	}
	// Foreground red/gray sprite in center [10..21].
	for y := 10; y < 22; y++ {
		for x := 10; x < 22; x++ {
			if x < 16 {
				src.SetNRGBA(x, y, color.NRGBA{R: 220, G: 40, B: 40, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 140, G: 140, B: 140, A: 255})
			}
		}
	}

	opts := DefaultTexChromaOptions()
	opts.Key = TexChromaKeyGreen
	opts.Space = TexChromaSpaceYCbCr
	out, rep, err := KeyTexChroma(src, opts)
	if err != nil {
		t.Fatalf("KeyTexChroma: %v", err)
	}
	if rep.Key != "#00ff00" || rep.Space != TexChromaSpaceYCbCr || rep.Width != w || rep.Height != h {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// Backdrop corners (both dark and bright green) should be fully transparent.
	if a := out.NRGBAAt(0, 0).A; a != 0 {
		t.Fatalf("expected shaded green corner (0,0) transparent, got A=%d", a)
	}
	if a := out.NRGBAAt(w-1, h-1).A; a != 0 {
		t.Fatalf("expected bright green corner transparent, got A=%d", a)
	}
	// Foreground red and neutral gray should remain opaque.
	if a := out.NRGBAAt(12, 16).A; a != 255 {
		t.Fatalf("expected red foreground opaque, got A=%d", a)
	}
	if a := out.NRGBAAt(18, 16).A; a != 255 {
		t.Fatalf("expected gray foreground opaque, got A=%d", a)
	}

	wantOpaque := tchrRound6(float64(12*12) / float64(w*h))
	wantTrans := tchrRound6(float64(w*h-12*12) / float64(w*h))
	if rep.OpaqueFraction != wantOpaque || rep.TransparentFraction != wantTrans || rep.SemiFraction != 0 {
		t.Fatalf("unexpected fractions: trans=%v opaque=%v semi=%v (want trans=%v opaque=%v)",
			rep.TransparentFraction, rep.OpaqueFraction, rep.SemiFraction, wantTrans, wantOpaque)
	}
}

func TestTexChromaAutoCornerMedianAndPresets(t *testing.T) {
	w, h := 16, 16
	src := tchrSolidImage(w, h, color.NRGBA{R: 255, G: 0, B: 255, A: 255})
	// Outlier bottom-right corner should not sway the median away from #ff00ff.
	src.SetNRGBA(w-1, h-1, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	// Center square in white.
	for y := 6; y < 10; y++ {
		for x := 6; x < 10; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}

	opts := DefaultTexChromaOptions()
	opts.Key = TexChromaKeyAuto
	opts.Space = TexChromaSpaceRGB
	out, rep, err := KeyTexChroma(src, opts)
	if err != nil {
		t.Fatalf("auto key: %v", err)
	}
	if rep.Key != "#ff00ff" {
		t.Fatalf("expected auto key #ff00ff, got %q", rep.Key)
	}
	if out.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("expected magenta backdrop transparent, got A=%d", out.NRGBAAt(0, 0).A)
	}
	if out.NRGBAAt(8, 8).A != 255 {
		t.Fatalf("expected white center opaque, got A=%d", out.NRGBAAt(8, 8).A)
	}

	// Verify all named presets and custom hex resolve properly.
	for _, tc := range []struct {
		key  string
		want string
	}{
		{TexChromaKeyGreen, "#00ff00"},
		{TexChromaKeyBlue, "#0000ff"},
		{TexChromaKeyMagenta, "#ff00ff"},
		{TexChromaKeyBlack, "#000000"},
		{TexChromaKeyWhite, "#ffffff"},
		{"#1A2b3C", "#1a2b3c"},
	} {
		o := DefaultTexChromaOptions()
		o.Key = tc.key
		_, r, err := KeyTexChroma(src, o)
		if err != nil {
			t.Fatalf("key %q: %v", tc.key, err)
		}
		if r.Key != tc.want {
			t.Fatalf("key %q: got %q want %q", tc.key, r.Key, tc.want)
		}
	}
}

func TestTexChromaFeatherDespillAndInputAlpha(t *testing.T) {
	w, h := 16, 4
	src := tchrSolidImage(w, h, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	// Row 0: gradient from pure green (x=0) to neutral gray (x=15) to produce semi-transparent edge pixels.
	for x := range w {
		t := float64(x) / float64(w-1)
		r := QuantizeU8(0.5 * t)
		g := QuantizeU8(1.0*(1.0-t) + 0.5*t)
		b := QuantizeU8(0.5 * t)
		for y := range h {
			a := uint8(255)
			if y == h-1 {
				a = 128 // Half-transparent input row.
			}
			src.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}

	optsNoDespill := DefaultTexChromaOptions()
	optsNoDespill.Key = TexChromaKeyGreen
	optsNoDespill.Space = TexChromaSpaceRGB
	optsNoDespill.Tolerance = 0.15
	optsNoDespill.Softness = 0.30
	optsNoDespill.Despill = 0.0

	outRaw, repRaw, err := KeyTexChroma(src, optsNoDespill)
	if err != nil {
		t.Fatalf("no-despill: %v", err)
	}
	if repRaw.SemiFraction <= 0 {
		t.Fatalf("expected semi-transparent edge pixels, got semiFraction=%v", repRaw.SemiFraction)
	}

	optsDespill := optsNoDespill
	optsDespill.Despill = 1.0
	outClean, _, err := KeyTexChroma(src, optsDespill)
	if err != nil {
		t.Fatalf("despill: %v", err)
	}

	// Find a semi-transparent boundary pixel on row 0 and verify green spill is reduced.
	foundSemi := false
	for x := range w {
		cRaw := outRaw.NRGBAAt(x, 0)
		cClean := outClean.NRGBAAt(x, 0)
		if cRaw.A > 20 && cRaw.A < 235 {
			foundSemi = true
			if cClean.G >= cRaw.G {
				t.Fatalf("expected despill to reduce green at x=%d: raw=%+v clean=%+v", x, cRaw, cClean)
			}
		}
	}
	if !foundSemi {
		t.Fatalf("expected at least one semi-transparent pixel in gradient")
	}

	// Verify input alpha is multiplied (bottom row at opaque x=15 should stay ~128, not 255).
	if got := outClean.NRGBAAt(w-1, h-1).A; got != 128 {
		t.Fatalf("expected input alpha preserved on opaque foreground: got %d want 128", got)
	}
	// Far foreground pixel at x=15 (gray 128,128,128) should not be shifted by despill.
	far := outClean.NRGBAAt(w-1, 0)
	if far.R != 128 || far.G != 128 || far.B != 128 {
		t.Fatalf("expected far foreground untouched by despill, got %+v", far)
	}
}

func TestTexChromaErodeInvertAndDeterminism(t *testing.T) {
	w, h := 16, 16
	src := tchrSolidImage(w, h, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
	// 8x8 foreground square [4..11].
	for y := 4; y < 12; y++ {
		for x := 4; x < 12; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 240, G: 200, B: 40, A: 255})
		}
	}

	optsBase := DefaultTexChromaOptions()
	optsBase.Key = TexChromaKeyBlue
	outBase1, repBase, err := KeyTexChroma(src, optsBase)
	if err != nil {
		t.Fatalf("base: %v", err)
	}
	outBase2, _, err := KeyTexChroma(src, optsBase)
	if err != nil {
		t.Fatalf("base repeat: %v", err)
	}
	if !bytes.Equal(outBase1.Pix, outBase2.Pix) {
		t.Fatalf("expected deterministic output across repeated calls")
	}

	// Erode by 1 shrinks the 8x8 opaque square to 6x6 [5..10].
	optsErode := optsBase
	optsErode.Erode = 1
	outErode, repErode, err := KeyTexChroma(src, optsErode)
	if err != nil {
		t.Fatalf("erode: %v", err)
	}
	if outBase1.NRGBAAt(4, 4).A != 255 || outErode.NRGBAAt(4, 4).A != 0 {
		t.Fatalf("expected erode=1 to clear corner (4,4): base=%d erode=%d", outBase1.NRGBAAt(4, 4).A, outErode.NRGBAAt(4, 4).A)
	}
	if outErode.NRGBAAt(5, 5).A != 255 {
		t.Fatalf("expected interior (5,5) to remain opaque after erode=1, got %d", outErode.NRGBAAt(5, 5).A)
	}
	if repErode.OpaqueFraction >= repBase.OpaqueFraction {
		t.Fatalf("expected erode to reduce opaqueFraction: base=%v erode=%v", repBase.OpaqueFraction, repErode.OpaqueFraction)
	}

	// Invert keeps only the keyed blue backdrop.
	optsInv := optsBase
	optsInv.Invert = true
	outInv, repInv, err := KeyTexChroma(src, optsInv)
	if err != nil {
		t.Fatalf("invert: %v", err)
	}
	if !repInv.Invert {
		t.Fatalf("expected report Invert=true")
	}
	if outInv.NRGBAAt(0, 0).A != 255 || outInv.NRGBAAt(8, 8).A != 0 {
		t.Fatalf("expected invert to swap foreground and backdrop: corner=%d center=%d",
			outInv.NRGBAAt(0, 0).A, outInv.NRGBAAt(8, 8).A)
	}
	if math.Abs((repBase.OpaqueFraction+repInv.OpaqueFraction)-1.0) > 1e-5 {
		t.Fatalf("expected inverted opaque fractions to sum to 1: base=%v inv=%v", repBase.OpaqueFraction, repInv.OpaqueFraction)
	}
}

func TestTexChromaFileRoundTripAndValidation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	outPath := filepath.Join(dir, "clean.png")

	src := tchrSolidImage(16, 16, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	for y := 4; y < 12; y++ {
		for x := 4; x < 12; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}

	rep, err := KeyTexChromaFile(inPath, outPath, TexChromaOptions{})
	if err != nil {
		t.Fatalf("KeyTexChromaFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Key != "#00ff00" ||
		rep.Space != TexChromaSpaceYCbCr || rep.Tolerance != 0.15 || rep.Softness != 0.10 || rep.Despill != 0.75 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	if _, _, err := KeyTexChroma(nil, DefaultTexChromaOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, err := KeyTexChromaFile("", outPath, DefaultTexChromaOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := KeyTexChromaFile(inPath, "", DefaultTexChromaOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := KeyTexChromaFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexChromaOptions()); err == nil {
		t.Fatalf("expected error for unsupported extension")
	}

	badOpts := []TexChromaOptions{
		{Key: "purple"},
		{Key: "#12345"},
		{Key: "#zzzzzz"},
		{Space: "hsv"},
		{Tolerance: -0.1, ToleranceSet: true},
		{Tolerance: 1.1, ToleranceSet: true},
		{Tolerance: math.NaN(), ToleranceSet: true},
		{Softness: -0.1, SoftnessSet: true},
		{Softness: 1.1, SoftnessSet: true},
		{Despill: -0.1, DespillSet: true},
		{Despill: 1.1, DespillSet: true},
		{Erode: -1},
		{Erode: 5},
	}
	for i, opts := range badOpts {
		if _, _, err := KeyTexChroma(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error", i, opts)
		}
	}
}
