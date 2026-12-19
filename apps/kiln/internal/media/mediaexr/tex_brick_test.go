package mediaexr

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexBrickModesParsing(t *testing.T) {
	modes := ListTexBrickModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d: %v", len(modes), modes)
	}
	for _, name := range modes {
		parsed, err := ParseTexBrickMode("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexBrickMode(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexBrickMode(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexBrickMode("albedo"); err == nil {
		t.Fatalf("expected error for unknown mode")
	}
}

func TestTexBrickAllModesAndSeamlessness(t *testing.T) {
	for _, name := range ListTexBrickModes() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexBrickOptions()
			opts.Mode = TexBrickMode(name)
			opts.Width = 128
			opts.Height = 128
			opts.Cols = 4
			opts.Rows = 8
			opts.Mortar = 0.08
			opts.Seed = 11

			img, report, err := GenerateTexBrick(opts)
			if err != nil {
				t.Fatalf("GenerateTexBrick(%s) failed: %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected image size: %v", img.Bounds())
			}
			if report.Mode != name || report.Width != 128 || report.Height != 128 || report.Cols != 4 || report.Rows != 8 {
				t.Fatalf("unexpected report: %+v", report)
			}
			if report.MortarFraction <= 0.02 || report.MortarFraction >= 0.60 {
				t.Fatalf("%s unexpected mortar fraction: %.4f", name, report.MortarFraction)
			}
			expectedSeam := 0.5 * (report.HorizSeamMAE + report.VertSeamMAE)
			if math.Abs(report.SeamMAE-expectedSeam) > 1e-12 {
				t.Fatalf("unexpected SeamMAE: got %v, want %v", report.SeamMAE, expectedSeam)
			}

			// Verify strict mathematical 2D toroidal periodicity across u+1 and v+1.
			col1, _ := tbrkParseHexRGB(opts.Color1)
			col2, _ := tbrkParseHexRGB(opts.Color2)
			mCol, _ := tbrkParseHexRGB(opts.MortarColor)
			for _, squash := range []float64{1.0, 1.5, 2.0} {
				p := tbrkParams{
					mode:         opts.Mode,
					cols:         opts.Cols,
					rows:         opts.Rows,
					offset:       opts.Offset,
					offsetFreq:   opts.OffsetFreq,
					squash:       squash,
					squashFreq:   opts.SquashFreq,
					mortar:       opts.Mortar,
					mortarSmooth: opts.MortarSmooth,
					bias:         opts.Bias,
					color1:       col1,
					color2:       col2,
					mortarColor:  mCol,
					wear:         opts.Wear,
					seed:         opts.Seed,
				}
				for _, u := range []float64{0.003, 0.19, 0.5, 0.81, 0.997} {
					for _, v := range []float64{0.004, 0.23, 0.51, 0.77, 0.996} {
						s0 := tbrkEval(p, u, v)
						su := tbrkEval(p, u+1.0, v)
						sv := tbrkEval(p, u, v+1.0)
						if math.Abs(s0.mortarFac-su.mortarFac) > 1e-9 || s0.colNum != su.colNum || s0.rowNum != su.rowNum ||
							math.Abs(s0.rgb[0]-su.rgb[0]) > 1e-9 || math.Abs(s0.rgb[1]-su.rgb[1]) > 1e-9 || math.Abs(s0.rgb[2]-su.rgb[2]) > 1e-9 {
							t.Fatalf("%s horizontal periodicity mismatch (squash=%.1f) at (%.3f,%.3f): %+v vs %+v", name, squash, u, v, s0, su)
						}
						if math.Abs(s0.mortarFac-sv.mortarFac) > 1e-9 || s0.colNum != sv.colNum || s0.rowNum != sv.rowNum ||
							math.Abs(s0.rgb[0]-sv.rgb[0]) > 1e-9 || math.Abs(s0.rgb[1]-sv.rgb[1]) > 1e-9 || math.Abs(s0.rgb[2]-sv.rgb[2]) > 1e-9 {
							t.Fatalf("%s vertical periodicity mismatch (squash=%.1f) at (%.3f,%.3f): %+v vs %+v", name, squash, u, v, s0, sv)
						}
					}
				}
			}

			// Border seam MAE should remain small across wrapped edges.
			if report.SeamMAE > 0.12 {
				t.Fatalf("%s seam MAE too large: horiz=%.4f vert=%.4f seam=%.4f", name, report.HorizSeamMAE, report.VertSeamMAE, report.SeamMAE)
			}

			// Verify opaque alpha and mode-specific color properties.
			minR, maxR := uint8(255), uint8(0)
			hasColor := false
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if a != 255 {
					t.Fatalf("%s pixel alpha not opaque: %d", name, a)
				}
				if r < minR {
					minR = r
				}
				if r > maxR {
					maxR = r
				}
				if r != g || g != b {
					hasColor = true
				}
			}
			if maxR-minR < 60 {
				t.Fatalf("%s dynamic range too narrow: min=%d max=%d", name, minR, maxR)
			}
			switch opts.Mode {
			case TexBrickHeight, TexBrickMortar:
				if hasColor {
					t.Fatalf("%s expected grayscale output", name)
				}
			case TexBrickColor, TexBrickID:
				if !hasColor {
					t.Fatalf("%s expected chromatic RGB output", name)
				}
			}
		})
	}
}

func TestTexBrickParametersAndBias(t *testing.T) {
	base := DefaultTexBrickOptions()
	base.Width = 96
	base.Height = 96
	base.Cols = 4
	base.Rows = 8
	base.Mortar = 0.06
	base.Seed = 7

	baseImg, baseRep, err := GenerateTexBrick(base)
	if err != nil {
		t.Fatalf("base failed: %v", err)
	}

	// Offset=0 (stacked bond) differs from running bond.
	stackOpts := base
	stackOpts.Offset = 0.0
	stackImg, _, err := GenerateTexBrick(stackOpts)
	if err != nil {
		t.Fatalf("stacked bond failed: %v", err)
	}
	if bytes.Equal(baseImg.Pix, stackImg.Pix) {
		t.Fatalf("expected offset=0 to differ from offset=0.5")
	}

	// Squash=2.0 widens bricks on squashed rows.
	squashOpts := base
	squashOpts.Squash = 2.0
	squashImg, _, err := GenerateTexBrick(squashOpts)
	if err != nil {
		t.Fatalf("squash=2 failed: %v", err)
	}
	if bytes.Equal(baseImg.Pix, squashImg.Pix) {
		t.Fatalf("expected squash=2.0 to differ from squash=1.0")
	}

	// Mortar=0 produces zero mortar fraction; larger mortar increases mortar fraction.
	noMortarOpts := base
	noMortarOpts.Mortar = 0.0
	_, noMortarRep, err := GenerateTexBrick(noMortarOpts)
	if err != nil {
		t.Fatalf("mortar=0 failed: %v", err)
	}
	if noMortarRep.MortarFraction != 0.0 {
		t.Fatalf("expected 0 mortar fraction when mortar=0, got %v", noMortarRep.MortarFraction)
	}
	thickMortarOpts := base
	thickMortarOpts.Mortar = 0.25
	_, thickMortarRep, err := GenerateTexBrick(thickMortarOpts)
	if err != nil {
		t.Fatalf("mortar=0.25 failed: %v", err)
	}
	if thickMortarRep.MortarFraction <= baseRep.MortarFraction {
		t.Fatalf("expected thicker mortar to increase mortarFraction: %.4f <= %.4f", thickMortarRep.MortarFraction, baseRep.MortarFraction)
	}

	// Bias=-1 pushes bricks toward Color1; Bias=+1 pushes bricks toward Color2.
	biasNeg := base
	biasNeg.Mortar = 0.0
	biasNeg.Wear = 0.0
	biasNeg.Color1 = "#ff0000"
	biasNeg.Color2 = "#0000ff"
	biasNeg.Bias = -1.0
	negImg, _, err := GenerateTexBrick(biasNeg)
	if err != nil {
		t.Fatalf("bias=-1 failed: %v", err)
	}
	if negImg.Pix[0] != 255 || negImg.Pix[1] != 0 || negImg.Pix[2] != 0 {
		t.Fatalf("expected pure Color1 (#ff0000) with bias=-1, got (%d,%d,%d)", negImg.Pix[0], negImg.Pix[1], negImg.Pix[2])
	}

	biasPos := biasNeg
	biasPos.Bias = 1.0
	posImg, _, err := GenerateTexBrick(biasPos)
	if err != nil {
		t.Fatalf("bias=+1 failed: %v", err)
	}
	if posImg.Pix[0] != 0 || posImg.Pix[1] != 0 || posImg.Pix[2] != 255 {
		t.Fatalf("expected pure Color2 (#0000ff) with bias=+1, got (%d,%d,%d)", posImg.Pix[0], posImg.Pix[1], posImg.Pix[2])
	}

	// Wear=0 differs from wear=0.5.
	noWearOpts := base
	noWearOpts.Wear = 0.0
	noWearImg, _, err := GenerateTexBrick(noWearOpts)
	if err != nil {
		t.Fatalf("wear=0 failed: %v", err)
	}
	highWearOpts := base
	highWearOpts.Wear = 0.5
	highWearImg, _, err := GenerateTexBrick(highWearOpts)
	if err != nil {
		t.Fatalf("wear=0.5 failed: %v", err)
	}
	if bytes.Equal(noWearImg.Pix, highWearImg.Pix) {
		t.Fatalf("expected wear=0.5 to differ from wear=0")
	}

	// Different seeds produce different textures.
	seed2Opts := base
	seed2Opts.Seed = 99
	seed2Img, _, err := GenerateTexBrick(seed2Opts)
	if err != nil {
		t.Fatalf("seed=99 failed: %v", err)
	}
	if bytes.Equal(baseImg.Pix, seed2Img.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}
}

func TestTexBrickDeterminismAndFileRoundTrip(t *testing.T) {
	opts := DefaultTexBrickOptions()
	opts.Mode = TexBrickHeight
	opts.Width = 96
	opts.Height = 64
	opts.Cols = 5
	opts.Rows = 10
	opts.Seed = 42

	img1, _, err := GenerateTexBrick(opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	img2, _, err := GenerateTexBrick(opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("output is not byte-deterministic")
	}

	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "brick.png")
	rep, err := GenerateTexBrickFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexBrickFile failed: %v", err)
	}
	if rep.Output != outPath || rep.Width != 96 || rep.Height != 64 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open %s: %v", outPath, err)
	}
	decoded, err := png.Decode(f)
	_ = f.Close()
	if err != nil {
		t.Fatalf("decode %s: %v", outPath, err)
	}
	if decoded.Bounds().Dx() != 96 || decoded.Bounds().Dy() != 64 {
		t.Fatalf("decoded size mismatch: %v", decoded.Bounds())
	}
}

func TestTexBrickValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexBrickOptions)
	}{
		{"bad mode", func(o *TexBrickOptions) { o.Mode = "albedo" }},
		{"width too small", func(o *TexBrickOptions) { o.Width = 8 }},
		{"width too large", func(o *TexBrickOptions) { o.Width = 4096 }},
		{"height too small", func(o *TexBrickOptions) { o.Height = 8 }},
		{"height too large", func(o *TexBrickOptions) { o.Height = 4096 }},
		{"cols negative", func(o *TexBrickOptions) { o.Cols = -1 }},
		{"cols too large", func(o *TexBrickOptions) { o.Cols = 256 }},
		{"rows negative", func(o *TexBrickOptions) { o.Rows = -1 }},
		{"rows too large", func(o *TexBrickOptions) { o.Rows = 256 }},
		{"offset negative", func(o *TexBrickOptions) { o.Offset = -0.1 }},
		{"offset too large", func(o *TexBrickOptions) { o.Offset = 1.5 }},
		{"offset NaN", func(o *TexBrickOptions) { o.Offset = math.NaN() }},
		{"offset-freq negative", func(o *TexBrickOptions) { o.OffsetFreq = -1 }},
		{"offset-freq too large", func(o *TexBrickOptions) { o.OffsetFreq = 128 }},
		{"squash too small", func(o *TexBrickOptions) { o.Squash = 0.01 }},
		{"squash too large", func(o *TexBrickOptions) { o.Squash = 32.0 }},
		{"squash-freq negative", func(o *TexBrickOptions) { o.SquashFreq = -1 }},
		{"mortar negative", func(o *TexBrickOptions) { o.Mortar = -0.05 }},
		{"mortar too large", func(o *TexBrickOptions) { o.Mortar = 0.5 }},
		{"mortar-smooth negative", func(o *TexBrickOptions) { o.MortarSmooth = -0.1 }},
		{"mortar-smooth too large", func(o *TexBrickOptions) { o.MortarSmooth = 1.5 }},
		{"bias too low", func(o *TexBrickOptions) { o.Bias = -1.5 }},
		{"bias too high", func(o *TexBrickOptions) { o.Bias = 1.5 }},
		{"wear negative", func(o *TexBrickOptions) { o.Wear = -0.1 }},
		{"wear too large", func(o *TexBrickOptions) { o.Wear = 1.5 }},
		{"bad color-1", func(o *TexBrickOptions) { o.Color1 = "not-a-color" }},
		{"bad color-2", func(o *TexBrickOptions) { o.Color2 = "#12345" }},
		{"bad mortar-color", func(o *TexBrickOptions) { o.MortarColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexBrickOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexBrick(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexBrickFile("", DefaultTexBrickOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
