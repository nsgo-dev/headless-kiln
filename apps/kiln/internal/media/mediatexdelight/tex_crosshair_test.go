package mediatexdelight

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func TestTexCrosshairAllStyles(t *testing.T) {
	styles := ListTexCrosshairStyles()
	if len(styles) != 6 {
		t.Fatalf("expected 6 styles, got %d (%v)", len(styles), styles)
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultTexCrosshairOptions()
			opts.Style = style

			img, rep, err := TexCrosshair(opts)
			if err != nil {
				t.Fatalf("TexCrosshair(%q) failed: %v", style, err)
			}
			if img.Bounds().Dx() != opts.Size || img.Bounds().Dy() != opts.Size {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Style != style || rep.Size != opts.Size {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.OpaquePixels <= 0 {
				t.Fatalf("expected OpaquePixels > 0 for style %q, got %d", style, rep.OpaquePixels)
			}

			// Verify all 4 outer corners are fully transparent (0, 0, 0, 0).
			last := opts.Size - 1
			corners := [4][2]int{{0, 0}, {last, 0}, {0, last}, {last, last}}
			for _, c := range corners {
				px := img.NRGBAAt(c[0], c[1])
				if px.R != 0 || px.G != 0 || px.B != 0 || px.A != 0 {
					t.Fatalf("style %q corner (%d,%d) = %+v, want (0,0,0,0)", style, c[0], c[1], px)
				}
			}
		})
	}
}

func TestTexCrosshairCenterDotToggle(t *testing.T) {
	// CenterDot=false: exact center pixel must be transparent.
	optsNoDot := DefaultTexCrosshairOptions()
	optsNoDot.Style = TexCrosshairStyleCross
	optsNoDot.CenterDot = false
	imgNoDot, repNoDot, err := TexCrosshair(optsNoDot)
	if err != nil {
		t.Fatalf("TexCrosshair(CenterDot=false): %v", err)
	}
	cx, cy := optsNoDot.Size/2, optsNoDot.Size/2
	centerNoDot := imgNoDot.NRGBAAt(cx, cy)
	if centerNoDot.A != 0 {
		t.Fatalf("expected transparent center pixel when CenterDot=false, got %+v", centerNoDot)
	}
	if repNoDot.CenterDot {
		t.Fatalf("expected report.CenterDot=false")
	}

	// CenterDot=true: exact center pixel must be filled with Color (#00ff66).
	optsDot := DefaultTexCrosshairOptions()
	optsDot.Style = TexCrosshairStyleCross
	optsDot.CenterDot = true
	optsDot.Color = "#00ff66"
	imgDot, repDot, err := TexCrosshair(optsDot)
	if err != nil {
		t.Fatalf("TexCrosshair(CenterDot=true): %v", err)
	}
	centerDot := imgDot.NRGBAAt(cx, cy)
	if centerDot.R != 0x00 || centerDot.G != 0xff || centerDot.B != 0x66 || centerDot.A != 255 {
		t.Fatalf("expected center pixel (#00ff66, A=255) when CenterDot=true, got %+v", centerDot)
	}
	if !repDot.CenterDot || repDot.OpaquePixels <= repNoDot.OpaquePixels {
		t.Fatalf("expected more opaque pixels with CenterDot=true: with=%d without=%d", repDot.OpaquePixels, repNoDot.OpaquePixels)
	}
}

func TestTexCrosshairOutline(t *testing.T) {
	optsNoOut := DefaultTexCrosshairOptions()
	optsNoOut.Style = TexCrosshairStyleCross
	optsNoOut.Color = "#00ff66"
	optsNoOut.Outline = 0
	imgNoOut, repNoOut, err := TexCrosshair(optsNoOut)
	if err != nil {
		t.Fatalf("TexCrosshair(Outline=0): %v", err)
	}

	optsWithOut := DefaultTexCrosshairOptions()
	optsWithOut.Style = TexCrosshairStyleCross
	optsWithOut.Color = "#00ff66"
	optsWithOut.OutlineColor = "#000000"
	optsWithOut.Outline = 2.0
	imgWithOut, repWithOut, err := TexCrosshair(optsWithOut)
	if err != nil {
		t.Fatalf("TexCrosshair(Outline=2): %v", err)
	}

	if repWithOut.OpaquePixels <= repNoOut.OpaquePixels {
		t.Fatalf("expected Outline>0 to add opaque pixels: with=%d without=%d", repWithOut.OpaquePixels, repNoOut.OpaquePixels)
	}

	// Verify dark outline pixels exist in imgWithOut and not in imgNoOut.
	darkCountWith := 0
	darkCountWithout := 0
	for y := range optsWithOut.Size {
		for x := range optsWithOut.Size {
			p1 := imgWithOut.NRGBAAt(x, y)
			if p1.A > 200 && p1.R < 20 && p1.G < 20 && p1.B < 20 {
				darkCountWith++
			}
			p0 := imgNoOut.NRGBAAt(x, y)
			if p0.A > 200 && p0.R < 20 && p0.G < 20 && p0.B < 20 {
				darkCountWithout++
			}
		}
	}
	if darkCountWith == 0 {
		t.Fatalf("expected dark outline pixels when Outline=2.0, found 0")
	}
	if darkCountWithout != 0 {
		t.Fatalf("expected no dark outline pixels when Outline=0, found %d", darkCountWithout)
	}
}

func TestTexCrosshairDeterminismAndFileRoundTrip(t *testing.T) {
	opts := DefaultTexCrosshairOptions()
	opts.Style = TexCrosshairStyleChevron
	opts.Size = 96
	opts.Color = "#ff3344"

	img1, rep1, err := TexCrosshair(opts)
	if err != nil {
		t.Fatalf("TexCrosshair run 1: %v", err)
	}
	img2, rep2, err := TexCrosshair(opts)
	if err != nil {
		t.Fatalf("TexCrosshair run 2: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("TexCrosshair is not deterministic")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "reticle.png")
	fileRep, err := TexCrosshairFile(outPath, opts)
	if err != nil {
		t.Fatalf("TexCrosshairFile: %v", err)
	}
	if fileRep.Output != outPath || fileRep.OpaquePixels != rep1.OpaquePixels {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output PNG: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode output PNG: %v", err)
	}
	got := mediatexpack.InternalToNRGBA(decoded)
	if !bytes.Equal(got.Pix, img1.Pix) {
		t.Fatalf("decoded PNG pixels differ from in-memory image")
	}
}

func TestTexCrosshairInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexCrosshairOptions)
	}{
		{"size too small", func(o *TexCrosshairOptions) { o.Size = 8 }},
		{"size too large", func(o *TexCrosshairOptions) { o.Size = 2048 }},
		{"unknown style", func(o *TexCrosshairOptions) { o.Style = "laser" }},
		{"bad color", func(o *TexCrosshairOptions) { o.Color = "not-a-color" }},
		{"bad outline color", func(o *TexCrosshairOptions) { o.OutlineColor = "#12345" }},
		{"zero thickness", func(o *TexCrosshairOptions) { o.Thickness = 0 }},
		{"negative thickness", func(o *TexCrosshairOptions) { o.Thickness = -1 }},
		{"nan thickness", func(o *TexCrosshairOptions) { o.Thickness = math.NaN() }},
		{"negative outline", func(o *TexCrosshairOptions) { o.Outline = -0.5 }},
		{"negative gap", func(o *TexCrosshairOptions) { o.Gap = -2 }},
		{"zero length", func(o *TexCrosshairOptions) { o.Length = 0 }},
		{"inf length", func(o *TexCrosshairOptions) { o.Length = math.Inf(1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexCrosshairOptions()
			tc.mutate(&opts)
			if _, _, err := TexCrosshair(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := TexCrosshairFile("", DefaultTexCrosshairOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
