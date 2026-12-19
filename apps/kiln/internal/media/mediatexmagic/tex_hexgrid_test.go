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

func TestTexHexGridAllStylesSeamless(t *testing.T) {
	styles := ListTexHexGridStyles()
	if len(styles) != 5 {
		t.Fatalf("expected 5 styles, got %d (%v)", len(styles), styles)
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultTexHexGridOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Style = style
			opts.Cols = 6
			opts.Rows = 6
			opts.Seed = 42

			img, rep, err := TexHexGrid(opts)
			if err != nil {
				t.Fatalf("TexHexGrid(%s): %v", style, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Width != 128 || rep.Height != 128 || rep.Style != style || rep.Cols != 6 || rep.Rows != 6 || rep.Seed != 42 {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			if rep.SeamError >= 0.05 {
				t.Fatalf("style %s seamError too high: %.6f (want < 0.05)", style, rep.SeamError)
			}
			if rep.MeanLuma <= 0.01 || rep.MeanLuma >= 0.99 {
				t.Fatalf("style %s appears trivial/flat: meanLuma=%.6f", style, rep.MeanLuma)
			}

			minVal, maxVal := uint8(255), uint8(0)
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if a != 255 {
					t.Fatalf("expected opaque pixel A=255, got %d", a)
				}
				if style == "height" || style == "mask" {
					if r != g || g != b {
						t.Fatalf("style %s expected pure grayscale, got (%d,%d,%d)", style, r, g, b)
					}
				}
				if r < minVal {
					minVal = r
				}
				if r > maxVal {
					maxVal = r
				}
			}
			if maxVal-minVal < 80 {
				t.Fatalf("style %s dynamic range too narrow: min=%d max=%d", style, minVal, maxVal)
			}
		})
	}
}

func TestTexHexGridVariationZeroUniform(t *testing.T) {
	// With Cols=4, Rows=4 and Width=128, Height=128, shifting by half the image
	// (dx=64, dy=64) shifts by exactly 2 columns and 2 rows, so every cell maps
	// to a distinct cell at the exact same local hex offset.
	for _, style := range []string{"shield", "armor", "honeycomb", "height"} {
		opts := DefaultTexHexGridOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Style = style
		opts.Cols = 4
		opts.Rows = 4
		opts.Variation = 0
		opts.Seed = 99

		img, _, err := TexHexGrid(opts)
		if err != nil {
			t.Fatalf("TexHexGrid(%s, variation=0): %v", style, err)
		}

		for y := range 64 {
			for x := range 64 {
				o1 := y*img.Stride + x*4
				o2 := (y+64)*img.Stride + (x+64)*4
				if img.Pix[o1] != img.Pix[o2] || img.Pix[o1+1] != img.Pix[o2+1] || img.Pix[o1+2] != img.Pix[o2+2] {
					t.Fatalf("style %s variation=0 not uniform across cells at (%d,%d): (%d,%d,%d) vs (%d,%d,%d)",
						style, x, y,
						img.Pix[o1], img.Pix[o1+1], img.Pix[o1+2],
						img.Pix[o2], img.Pix[o2+1], img.Pix[o2+2])
				}
			}
		}
	}
}

func TestTexHexGridCustomColorOverrides(t *testing.T) {
	baseOpts := DefaultTexHexGridOptions()
	baseOpts.Width = 64
	baseOpts.Height = 64
	baseOpts.Style = "shield"
	baseImg, _, err := TexHexGrid(baseOpts)
	if err != nil {
		t.Fatalf("base TexHexGrid: %v", err)
	}

	customOpts := baseOpts
	customOpts.LineColor = "#FF2244"
	customOpts.CellColor = "#102008"
	customImg, _, err := TexHexGrid(customOpts)
	if err != nil {
		t.Fatalf("custom TexHexGrid: %v", err)
	}

	if bytes.Equal(baseImg.Pix, customImg.Pix) {
		t.Fatalf("expected custom line-color/cell-color to alter output pixels")
	}

	// Custom red line color should push red channel higher than blue channel on average.
	var rSum, bSum int64
	for i := 0; i < len(customImg.Pix); i += 4 {
		rSum += int64(customImg.Pix[i])
		bSum += int64(customImg.Pix[i+2])
	}
	if rSum <= bSum {
		t.Fatalf("expected red line override to yield R > B sum, got R=%d B=%d", rSum, bSum)
	}
}

func TestTexHexGridOddColsRoundedSeamless(t *testing.T) {
	opts := DefaultTexHexGridOptions()
	opts.Width = 128
	opts.Height = 128
	opts.Cols = 7
	opts.Rows = 5

	_, rep, err := TexHexGrid(opts)
	if err != nil {
		t.Fatalf("TexHexGrid odd cols: %v", err)
	}
	if rep.Cols != 8 {
		t.Fatalf("expected odd cols=7 rounded to even 8, got %d", rep.Cols)
	}
	if rep.SeamError >= 0.05 {
		t.Fatalf("expected seamless output after rounding cols, got seamError=%.6f", rep.SeamError)
	}
}

func TestTexHexGridDeterminismAndFileRoundTrip(t *testing.T) {
	opts := DefaultTexHexGridOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = "armor"
	opts.Seed = 77

	img1, rep1, err := TexHexGrid(opts)
	if err != nil {
		t.Fatalf("first TexHexGrid: %v", err)
	}
	img2, rep2, err := TexHexGrid(opts)
	if err != nil {
		t.Fatalf("second TexHexGrid: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("TexHexGrid is not deterministic")
	}

	optsDiff := opts
	optsDiff.Seed = 78
	img3, _, err := TexHexGrid(optsDiff)
	if err != nil {
		t.Fatalf("different seed TexHexGrid: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce different pixels when variation > 0")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "hex_armor.png")
	fileRep, err := TexHexGridFile(outPath, opts)
	if err != nil {
		t.Fatalf("TexHexGridFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected report output: %q", fileRep.Output)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open %s: %v", outPath, err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	if decoded.Bounds() != img1.Bounds() {
		t.Fatalf("file round-trip bounds differ: got %v want %v", decoded.Bounds(), img1.Bounds())
	}
	for y := range opts.Height {
		for x := range opts.Width {
			got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			want := img1.NRGBAAt(x, y)
			if got != want {
				t.Fatalf("file round-trip pixel (%d,%d) differs: got %+v want %+v", x, y, got, want)
			}
		}
	}
}

func TestTexHexGridInvalidOptions(t *testing.T) {
	mutate := func(fn func(*TexHexGridOptions)) TexHexGridOptions {
		o := DefaultTexHexGridOptions()
		fn(&o)
		return o
	}

	cases := []struct {
		name string
		opts TexHexGridOptions
	}{
		{"width-too-small", mutate(func(o *TexHexGridOptions) { o.Width = 16 })},
		{"width-too-large", mutate(func(o *TexHexGridOptions) { o.Width = 8192 })},
		{"height-too-small", mutate(func(o *TexHexGridOptions) { o.Height = 16 })},
		{"height-too-large", mutate(func(o *TexHexGridOptions) { o.Height = 8192 })},
		{"bad-style", mutate(func(o *TexHexGridOptions) { o.Style = "plasma" })},
		{"cols-too-small", mutate(func(o *TexHexGridOptions) { o.Cols = 1 })},
		{"cols-too-large", mutate(func(o *TexHexGridOptions) { o.Cols = 65 })},
		{"rows-too-small", mutate(func(o *TexHexGridOptions) { o.Rows = 1 })},
		{"rows-too-large", mutate(func(o *TexHexGridOptions) { o.Rows = 65 })},
		{"line-width-zero", mutate(func(o *TexHexGridOptions) { o.LineWidth = 0 })},
		{"line-width-half", mutate(func(o *TexHexGridOptions) { o.LineWidth = 0.5 })},
		{"line-width-nan", mutate(func(o *TexHexGridOptions) { o.LineWidth = math.NaN() })},
		{"bevel-neg", mutate(func(o *TexHexGridOptions) { o.Bevel = -0.1 })},
		{"bevel-too-large", mutate(func(o *TexHexGridOptions) { o.Bevel = 0.6 })},
		{"bevel-inf", mutate(func(o *TexHexGridOptions) { o.Bevel = math.Inf(1) })},
		{"variation-neg", mutate(func(o *TexHexGridOptions) { o.Variation = -0.01 })},
		{"variation-too-large", mutate(func(o *TexHexGridOptions) { o.Variation = 1.1 })},
		{"bad-line-color", mutate(func(o *TexHexGridOptions) { o.LineColor = "cyan" })},
		{"bad-cell-color", mutate(func(o *TexHexGridOptions) { o.CellColor = "#12345" })},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := TexHexGrid(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := TexHexGridFile("", DefaultTexHexGridOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
