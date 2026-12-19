package mediaexr

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexCircuitryAllStylesAndModes(t *testing.T) {
	styles := ListTexCircuitryStyles()
	modes := ListTexCircuitryModes()
	if len(styles) != 5 {
		t.Fatalf("expected 5 styles, got %d (%v)", len(styles), styles)
	}
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d (%v)", len(modes), modes)
	}

	styleSignatures := make(map[string]float64, len(styles))
	for _, s := range styles {
		st, err := ParseTexCircuitryStyle(s)
		if err != nil {
			t.Fatalf("ParseTexCircuitryStyle(%q): %v", s, err)
		}
		for _, m := range modes {
			md, err := ParseTexCircuitryMode(m)
			if err != nil {
				t.Fatalf("ParseTexCircuitryMode(%q): %v", m, err)
			}
			opts := DefaultTexCircuitryOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Style = st
			opts.Mode = md
			opts.Grid = 16
			opts.Chips = 3
			opts.Seed = 77

			img, rep, err := TexCircuitry(opts)
			if err != nil {
				t.Fatalf("TexCircuitry(style=%s, mode=%s): %v", s, m, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v for style=%s mode=%s", img.Bounds(), s, m)
			}
			if rep.TraceSegments == 0 || rep.ViaCount == 0 {
				t.Fatalf("expected routed traces and vias for style=%s mode=%s, got segs=%d vias=%d", s, m, rep.TraceSegments, rep.ViaCount)
			}

			var minL, maxL uint8 = 255, 0
			var zeroPixels int
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if a != 255 {
					t.Fatalf("expected opaque alpha=255 for style=%s mode=%s, got %d", s, m, a)
				}
				if md == TexCircuitryModeHeight || md == TexCircuitryModeMetallic {
					if r != g || g != b {
						t.Fatalf("expected grayscale pixel for mode=%s, got (%d,%d,%d)", m, r, g, b)
					}
				}
				if r == 0 && g == 0 && b == 0 {
					zeroPixels++
				}
				luma := uint8(0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b))
				if luma < minL {
					minL = luma
				}
				if luma > maxL {
					maxL = luma
				}
			}
			if maxL <= minL+20 {
				t.Fatalf("expected non-flat contrast for style=%s mode=%s, got minL=%d maxL=%d", s, m, minL, maxL)
			}
			if md == TexCircuitryModeEmissive && zeroPixels < 128*128/10 {
				t.Fatalf("expected black substrate/chips in emissive mode for style=%s, got only %d black pixels", s, zeroPixels)
			}
			if md == TexCircuitryModeAlbedo {
				styleSignatures[s] = rep.MeanLuma
			}
		}
	}

	// Ensure styles produce visually distinct mean luminance values.
	if styleSignatures["pcb"] == styleSignatures["cyberpunk"] && styleSignatures["cyberpunk"] == styleSignatures["blueprint"] {
		t.Fatalf("expected distinct style palettes, got %v", styleSignatures)
	}
}

func TestTexCircuitrySeamlessWrap(t *testing.T) {
	for _, s := range ListTexCircuitryStyles() {
		st, _ := ParseTexCircuitryStyle(s)
		opts := DefaultTexCircuitryOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Style = st
		opts.Mode = TexCircuitryModeHeight
		opts.Grid = 16
		opts.Chips = 4
		opts.Seed = 1234

		img, _, err := TexCircuitry(opts)
		if err != nil {
			t.Fatalf("TexCircuitry(%s): %v", s, err)
		}

		// Compare wrap-edge MAE (x=0 vs x=W-1, y=0 vs y=H-1) against interior adjacent-pixel MAE.
		var seamX, seamY, interiorX, interiorY float64
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		for y := 0; y < h; y++ {
			oL := y*img.Stride + 0
			oR := y*img.Stride + (w-1)*4
			seamX += math.Abs(float64(img.Pix[oL]) - float64(img.Pix[oR]))
			oM1 := y*img.Stride + (w/2)*4
			oM2 := y*img.Stride + (w/2+1)*4
			interiorX += math.Abs(float64(img.Pix[oM1]) - float64(img.Pix[oM2]))
		}
		for x := 0; x < w; x++ {
			oT := 0*img.Stride + x*4
			oB := (h-1)*img.Stride + x*4
			seamY += math.Abs(float64(img.Pix[oT]) - float64(img.Pix[oB]))
			oM1 := (h/2)*img.Stride + x*4
			oM2 := (h/2+1)*img.Stride + x*4
			interiorY += math.Abs(float64(img.Pix[oM1]) - float64(img.Pix[oM2]))
		}
		seamX /= float64(h)
		seamY /= float64(w)
		interiorX /= float64(h)
		interiorY /= float64(w)

		// Seam discontinuity should stay small and comparable to normal adjacent-pixel differences.
		if seamX > math.Max(18.0, interiorX*2.8) {
			t.Errorf("style=%s horizontal seam discontinuity too high: seamX=%.2f vs interiorX=%.2f", s, seamX, interiorX)
		}
		if seamY > math.Max(18.0, interiorY*2.8) {
			t.Errorf("style=%s vertical seam discontinuity too high: seamY=%.2f vs interiorY=%.2f", s, seamY, interiorY)
		}
	}
}

func TestTexCircuitryDeterminismAndOptions(t *testing.T) {
	opts := DefaultTexCircuitryOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Style = TexCircuitryStyleCyberpunk
	opts.Grid = 16
	opts.Seed = 999

	img1, rep1, err := TexCircuitry(opts)
	if err != nil {
		t.Fatalf("first TexCircuitry: %v", err)
	}
	img2, rep2, err := TexCircuitry(opts)
	if err != nil {
		t.Fatalf("second TexCircuitry: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("expected byte-identical output for identical seed")
	}
	if rep1 != rep2 {
		t.Fatalf("expected identical reports, got %+v vs %+v", rep1, rep2)
	}

	// Different seed changes layout.
	optsDiff := opts
	optsDiff.Seed = 1000
	img3, _, err := TexCircuitry(optsDiff)
	if err != nil {
		t.Fatalf("different seed TexCircuitry: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different pixels for different seeds")
	}

	// Density controls trace segment count.
	lowD := opts
	lowD.Density = 0.25
	lowD.Chips = 0
	_, repLow, err := TexCircuitry(lowD)
	if err != nil {
		t.Fatalf("low density: %v", err)
	}
	highD := opts
	highD.Density = 0.95
	highD.Chips = 0
	_, repHigh, err := TexCircuitry(highD)
	if err != nil {
		t.Fatalf("high density: %v", err)
	}
	if repHigh.TraceSegments <= repLow.TraceSegments {
		t.Fatalf("expected higher density to produce more segments: low=%d high=%d", repLow.TraceSegments, repHigh.TraceSegments)
	}
	if repLow.PlacedChips != 0 {
		t.Fatalf("expected 0 placed chips when Chips=0, got %d", repLow.PlacedChips)
	}

	// Color overrides change pixels.
	optsCol := opts
	optsCol.BgColor = "#220033"
	optsCol.TraceColor = "#FFEE00"
	optsCol.PadColor = "#FF5500"
	imgCol, _, err := TexCircuitry(optsCol)
	if err != nil {
		t.Fatalf("color override: %v", err)
	}
	if bytes.Equal(img1.Pix, imgCol.Pix) {
		t.Fatalf("expected color overrides to modify output pixels")
	}
}

func TestTexCircuitryFilesMultiMap(t *testing.T) {
	dir := t.TempDir()
	outs := TexCircuitryOutputs{
		Primary:  filepath.Join(dir, "albedo.png"),
		Emissive: filepath.Join(dir, "emissive.png"),
		Height:   filepath.Join(dir, "height.png"),
		Metallic: filepath.Join(dir, "metallic.png"),
	}
	opts := DefaultTexCircuitryOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexCircuitryStyleGold
	opts.Grid = 12
	opts.Chips = 2

	rep, err := TexCircuitryFiles(outs, opts)
	if err != nil {
		t.Fatalf("TexCircuitryFiles: %v", err)
	}
	if rep.Output != outs.Primary || rep.OutEmissive != outs.Emissive || rep.OutHeight != outs.Height || rep.OutMetallic != outs.Metallic {
		t.Fatalf("unexpected report output paths: %+v", rep)
	}

	for _, p := range []string{outs.Primary, outs.Emissive, outs.Height, outs.Metallic} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if img.Bounds() != image.Rect(0, 0, 64, 64) {
			t.Fatalf("unexpected bounds for %s: %v", p, img.Bounds())
		}
	}
}

func TestTexCircuitryValidation(t *testing.T) {
	valid := DefaultTexCircuitryOptions()
	valid.Width = 64
	valid.Height = 64

	cases := []struct {
		name string
		mut  func(o *TexCircuitryOptions)
	}{
		{"zero width", func(o *TexCircuitryOptions) { o.Width = 0 }},
		{"negative height", func(o *TexCircuitryOptions) { o.Height = -10 }},
		{"bad style", func(o *TexCircuitryOptions) { o.Style = "steampunk" }},
		{"bad mode", func(o *TexCircuitryOptions) { o.Mode = "roughness" }},
		{"grid too low", func(o *TexCircuitryOptions) { o.Grid = 4 }},
		{"grid too high", func(o *TexCircuitryOptions) { o.Grid = 128 }},
		{"density too low", func(o *TexCircuitryOptions) { o.Density = 0.1 }},
		{"density too high", func(o *TexCircuitryOptions) { o.Density = 1.5 }},
		{"density NaN", func(o *TexCircuitryOptions) { o.Density = math.NaN() }},
		{"chips negative", func(o *TexCircuitryOptions) { o.Chips = -1 }},
		{"chips too high", func(o *TexCircuitryOptions) { o.Chips = 32 }},
		{"bad bg hex", func(o *TexCircuitryOptions) { o.BgColor = "nothex" }},
		{"bad trace hex", func(o *TexCircuitryOptions) { o.TraceColor = "#123" }},
		{"bad pad hex", func(o *TexCircuitryOptions) { o.PadColor = "#ZZZZZZ" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := valid
			tc.mut(&o)
			if _, _, err := TexCircuitry(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := TexCircuitryFile("", valid); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
