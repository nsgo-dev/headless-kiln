package mediatexmagic

import (
	"bytes"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexLensFlareAllPresets(t *testing.T) {
	for _, preset := range ListTexLensFlarePresets() {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultTexLensFlareOptions()
			opts.Size = 128
			opts.Preset = preset

			img, rep, err := TexLensFlare(opts)
			if err != nil {
				t.Fatalf("TexLensFlare(%s): %v", preset, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Preset != preset || rep.Size != 128 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.PeakLuma <= 0.5 {
				t.Fatalf("preset %s: PeakLuma=%.4f, want > 0.5", preset, rep.PeakLuma)
			}
			if rep.MeanLuma <= 0 || rep.MeanLuma >= rep.PeakLuma {
				t.Fatalf("preset %s: unexpected MeanLuma=%.4f (PeakLuma=%.4f)", preset, rep.MeanLuma, rep.PeakLuma)
			}

			// All 4 outer corners must be exact (0, 0, 0, 255) for additive-ready quads.
			corners := [][2]int{{0, 0}, {127, 0}, {0, 127}, {127, 127}}
			for _, c := range corners {
				px := img.NRGBAAt(c[0], c[1])
				if px.R != 0 || px.G != 0 || px.B != 0 || px.A != 255 {
					t.Fatalf("preset %s corner (%d,%d) = %+v, want (0,0,0,255)", preset, c[0], c[1], px)
				}
			}
		})
	}
}

func TestTexLensFlareAnamorphicHorizontalStreak(t *testing.T) {
	opts := DefaultTexLensFlareOptions()
	opts.Size = 128
	opts.Preset = "anamorphic"

	img, _, err := TexLensFlare(opts)
	if err != nil {
		t.Fatalf("TexLensFlare anamorphic: %v", err)
	}

	mid := 64
	var hSum, vSum float64
	for i := 0; i < 128; i++ {
		hp := img.NRGBAAt(i, mid)
		vp := img.NRGBAAt(mid, i)
		hSum += 0.2126*float64(hp.R) + 0.7152*float64(hp.G) + 0.0722*float64(hp.B)
		vSum += 0.2126*float64(vp.R) + 0.7152*float64(vp.G) + 0.0722*float64(vp.B)
	}
	if hSum <= vSum*1.5 {
		t.Fatalf("anamorphic horizontal midline (%.1f) should be strictly brighter than vertical midline (%.1f)", hSum, vSum)
	}
}

func TestTexLensFlareTransparentBg(t *testing.T) {
	opts := DefaultTexLensFlareOptions()
	opts.Size = 96
	opts.Preset = "sun"
	opts.TransparentBg = true

	img, rep, err := TexLensFlare(opts)
	if err != nil {
		t.Fatalf("TexLensFlare transparent: %v", err)
	}
	if !rep.TransparentBg {
		t.Fatalf("expected TransparentBg=true in report")
	}

	corners := [][2]int{{0, 0}, {95, 0}, {0, 95}, {95, 95}}
	for _, c := range corners {
		px := img.NRGBAAt(c[0], c[1])
		if px.A != 0 || px.R != 0 || px.G != 0 || px.B != 0 {
			t.Fatalf("transparent corner (%d,%d) = %+v, want (0,0,0,0)", c[0], c[1], px)
		}
	}

	var maxA uint8
	for y := 0; y < 96; y++ {
		for x := 0; x < 96; x++ {
			if a := img.NRGBAAt(x, y).A; a > maxA {
				maxA = a
			}
		}
	}
	if maxA <= 200 {
		t.Fatalf("transparent peak alpha = %d, want > 200", maxA)
	}
}

func TestTexLensFlareCustomColorShiftsHue(t *testing.T) {
	redOpts := DefaultTexLensFlareOptions()
	redOpts.Size = 96
	redOpts.Preset = "bokeh"
	redOpts.Color = "#FF2030"
	redImg, _, err := TexLensFlare(redOpts)
	if err != nil {
		t.Fatalf("red bokeh: %v", err)
	}

	blueOpts := redOpts
	blueOpts.Color = "#2040FF"
	blueImg, _, err := TexLensFlare(blueOpts)
	if err != nil {
		t.Fatalf("blue bokeh: %v", err)
	}

	var redR, redB, blueR, blueB uint64
	for y := 0; y < 96; y++ {
		for x := 0; x < 96; x++ {
			rp := redImg.NRGBAAt(x, y)
			bp := blueImg.NRGBAAt(x, y)
			redR += uint64(rp.R)
			redB += uint64(rp.B)
			blueR += uint64(bp.R)
			blueB += uint64(bp.B)
		}
	}
	if redR <= redB {
		t.Fatalf("red tint should have R > B: R=%d B=%d", redR, redB)
	}
	if blueB <= blueR {
		t.Fatalf("blue tint should have B > R: R=%d B=%d", blueR, blueB)
	}
}

func TestTexLensFlareDeterminismAndFileRoundTrip(t *testing.T) {
	opts := DefaultTexLensFlareOptions()
	opts.Size = 64
	opts.Preset = "sparkle"
	opts.Rays = 12
	opts.Chromatic = 0.5

	img1, rep1, err := TexLensFlare(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := TexLensFlare(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("TexLensFlare is not deterministic")
	}
	if rep1 != rep2 {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}

	outPath := filepath.Join(t.TempDir(), "sub", "flare.png")
	fileRep, err := TexLensFlareFile(outPath, opts)
	if err != nil {
		t.Fatalf("TexLensFlareFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected report output %q, want %q", fileRep.Output, outPath)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open PNG: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	if decoded.Bounds() != img1.Bounds() {
		t.Fatalf("round-tripped PNG bounds %v differ from %v", decoded.Bounds(), img1.Bounds())
	}
	for y := 0; y < opts.Size; y++ {
		for x := 0; x < opts.Size; x++ {
			gotPx := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			wantPx := img1.NRGBAAt(x, y)
			if gotPx != wantPx {
				t.Fatalf("round-tripped PNG pixel (%d,%d) = %+v, want %+v", x, y, gotPx, wantPx)
			}
		}
	}
}

func TestTexLensFlareInvalidOptions(t *testing.T) {
	base := DefaultTexLensFlareOptions()
	base.Size = 64

	cases := []struct {
		name   string
		mutate func(*TexLensFlareOptions)
	}{
		{"size too small", func(o *TexLensFlareOptions) { o.Size = 16 }},
		{"size too large", func(o *TexLensFlareOptions) { o.Size = 4096 }},
		{"unknown preset", func(o *TexLensFlareOptions) { o.Preset = "laser" }},
		{"rays too small", func(o *TexLensFlareOptions) { o.Rays = 1 }},
		{"rays too large", func(o *TexLensFlareOptions) { o.Rays = 64 }},
		{"blades too small", func(o *TexLensFlareOptions) { o.Blades = 2 }},
		{"blades too large", func(o *TexLensFlareOptions) { o.Blades = 20 }},
		{"intensity zero", func(o *TexLensFlareOptions) { o.Intensity = 0 }},
		{"intensity negative", func(o *TexLensFlareOptions) { o.Intensity = -0.5 }},
		{"intensity nan", func(o *TexLensFlareOptions) { o.Intensity = math.NaN() }},
		{"intensity inf", func(o *TexLensFlareOptions) { o.Intensity = math.Inf(1) }},
		{"chromatic negative", func(o *TexLensFlareOptions) { o.Chromatic = -0.1 }},
		{"chromatic too large", func(o *TexLensFlareOptions) { o.Chromatic = 1.2 }},
		{"chromatic nan", func(o *TexLensFlareOptions) { o.Chromatic = math.NaN() }},
		{"bad color", func(o *TexLensFlareOptions) { o.Color = "not-a-color" }},
		{"short color", func(o *TexLensFlareOptions) { o.Color = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mutate(&o)
			if _, _, err := TexLensFlare(o); err == nil {
				t.Fatalf("case %s: expected error, got nil", tc.name)
			}
		})
	}

	if _, err := TexLensFlareFile("   ", base); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
