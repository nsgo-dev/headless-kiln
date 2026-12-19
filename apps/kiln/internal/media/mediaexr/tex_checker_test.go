package mediaexr

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexCheckerStylesAndModesParsing(t *testing.T) {
	styles := ListTexCheckerStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 styles, got %d: %v", len(styles), styles)
	}
	for _, name := range styles {
		parsed, err := ParseTexCheckerStyle("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexCheckerStyle(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexCheckerStyle(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexCheckerStyle("hex"); err == nil {
		t.Fatalf("expected error for unknown style")
	}

	modes := ListTexCheckerModes()
	if len(modes) != 3 {
		t.Fatalf("expected 3 modes, got %d: %v", len(modes), modes)
	}
	for _, name := range modes {
		parsed, err := ParseTexCheckerMode("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexCheckerMode(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexCheckerMode(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexCheckerMode("albedo"); err == nil {
		t.Fatalf("expected error for unknown mode")
	}
}

func TestTexCheckerAllStylesModesAndPeriodicity(t *testing.T) {
	for _, styleName := range ListTexCheckerStyles() {
		for _, modeName := range ListTexCheckerModes() {
			t.Run(styleName+"/"+modeName, func(t *testing.T) {
				opts := DefaultTexCheckerOptions()
				opts.Style = TexCheckerStyle(styleName)
				opts.Mode = TexCheckerMode(modeName)
				opts.Width = 128
				opts.Height = 128
				opts.Cols = 8
				opts.Rows = 6
				opts.Grout = 0.08
				opts.Softness = 0.02
				opts.Wear = 0.25
				opts.Seed = 11

				img, report, err := GenerateTexChecker(opts)
				if err != nil {
					t.Fatalf("GenerateTexChecker(%s,%s) failed: %v", styleName, modeName, err)
				}
				if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
					t.Fatalf("unexpected image size: %v", img.Bounds())
				}
				if report.Style != styleName || report.Mode != modeName ||
					report.Width != 128 || report.Height != 128 ||
					report.Cols != 8 || report.Rows != 6 {
					t.Fatalf("unexpected report: %+v", report)
				}
				if report.GroutFraction <= 0.01 || report.GroutFraction >= 0.60 {
					t.Fatalf("unexpected grout fraction: %.4f", report.GroutFraction)
				}
				expectedSeam := 0.5 * (report.HorizSeamMAE + report.VertSeamMAE)
				if math.Abs(report.SeamMAE-expectedSeam) > 1e-12 {
					t.Fatalf("unexpected SeamMAE: got %v, want %v", report.SeamMAE, expectedSeam)
				}

				// Verify strict 2D toroidal periodicity across u+1 and v+1.
				col1, _ := tchkParseHexRGB(opts.Color1)
				col2, _ := tchkParseHexRGB(opts.Color2)
				gCol, _ := tchkParseHexRGB(opts.GroutColor)
				p := tchkParams{
					style:      opts.Style,
					mode:       opts.Mode,
					cols:       opts.Cols,
					rows:       opts.Rows,
					color1:     col1,
					color2:     col2,
					groutColor: gCol,
					grout:      opts.Grout,
					softness:   opts.Softness,
					wear:       opts.Wear,
					seed:       opts.Seed,
				}
				for _, u := range []float64{0.002, 0.17, 0.5, 0.83, 0.998} {
					for _, v := range []float64{0.003, 0.23, 0.51, 0.77, 0.997} {
						s0 := tchkEval(p, u, v)
						su := tchkEval(p, u+1.0, v)
						sv := tchkEval(p, u, v+1.0)
						if math.Abs(s0.fac-su.fac) > 1e-9 || math.Abs(s0.groutFac-su.groutFac) > 1e-9 ||
							s0.idX != su.idX || s0.idY != su.idY ||
							math.Abs(s0.rgb[0]-su.rgb[0]) > 1e-9 || math.Abs(s0.rgb[1]-su.rgb[1]) > 1e-9 || math.Abs(s0.rgb[2]-su.rgb[2]) > 1e-9 {
							t.Fatalf("horizontal periodicity mismatch at (%.3f,%.3f): %+v vs %+v", u, v, s0, su)
						}
						if math.Abs(s0.fac-sv.fac) > 1e-9 || math.Abs(s0.groutFac-sv.groutFac) > 1e-9 ||
							s0.idX != sv.idX || s0.idY != sv.idY ||
							math.Abs(s0.rgb[0]-sv.rgb[0]) > 1e-9 || math.Abs(s0.rgb[1]-sv.rgb[1]) > 1e-9 || math.Abs(s0.rgb[2]-sv.rgb[2]) > 1e-9 {
							t.Fatalf("vertical periodicity mismatch at (%.3f,%.3f): %+v vs %+v", u, v, s0, sv)
						}
					}
				}

				// With grout > 0, border seam MAE is small for color and height modes.
				if opts.Mode != TexCheckerMask && report.SeamMAE > 0.12 {
					t.Fatalf("seam MAE too large: horiz=%.4f vert=%.4f seam=%.4f", report.HorizSeamMAE, report.VertSeamMAE, report.SeamMAE)
				}

				// Verify opaque alpha, dynamic range, and grayscale vs chromatic output.
				minR, maxR := uint8(255), uint8(0)
				hasColor := false
				for i := 0; i < len(img.Pix); i += 4 {
					r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
					if a != 255 {
						t.Fatalf("pixel alpha not opaque: %d", a)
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
				if maxR-minR < 100 {
					t.Fatalf("dynamic range too narrow: min=%d max=%d", minR, maxR)
				}
				switch opts.Mode {
				case TexCheckerMask, TexCheckerHeight:
					if hasColor {
						t.Fatalf("expected grayscale output for mode %s", modeName)
					}
				case TexCheckerColor:
					if !hasColor {
						t.Fatalf("expected chromatic RGB output for color mode")
					}
				}
			})
		}
	}
}

func TestTexCheckerParametersAndStylesDistinct(t *testing.T) {
	base := DefaultTexCheckerOptions()
	base.Width = 96
	base.Height = 96
	base.Cols = 8
	base.Rows = 8
	base.Seed = 7

	// All four styles produce distinct images.
	imgs := make(map[string][]byte, 4)
	for _, s := range ListTexCheckerStyles() {
		o := base
		o.Style = TexCheckerStyle(s)
		img, rep, err := GenerateTexChecker(o)
		if err != nil {
			t.Fatalf("style %s failed: %v", s, err)
		}
		if rep.GroutFraction != 0.0 {
			t.Fatalf("style %s expected 0 groutFraction when grout=0, got %v", s, rep.GroutFraction)
		}
		for prev, prevPix := range imgs {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("styles %s and %s produced identical images", prev, s)
			}
		}
		imgs[s] = img.Pix
	}

	// Larger grout increases GroutFraction.
	g1 := base
	g1.Grout = 0.04
	_, r1, err := GenerateTexChecker(g1)
	if err != nil {
		t.Fatalf("grout=0.04 failed: %v", err)
	}
	g2 := base
	g2.Grout = 0.16
	_, r2, err := GenerateTexChecker(g2)
	if err != nil {
		t.Fatalf("grout=0.16 failed: %v", err)
	}
	if r2.GroutFraction <= r1.GroutFraction {
		t.Fatalf("expected larger grout to increase GroutFraction: %.4f <= %.4f", r2.GroutFraction, r1.GroutFraction)
	}

	// Hard vs soft mask edge behavior.
	hardOpts := base
	hardOpts.Mode = TexCheckerMask
	hardOpts.Softness = 0.0
	hardImg, _, err := GenerateTexChecker(hardOpts)
	if err != nil {
		t.Fatalf("hard mask failed: %v", err)
	}
	for i := 0; i < len(hardImg.Pix); i += 4 {
		v := hardImg.Pix[i]
		if v != 0 && v != 255 {
			t.Fatalf("expected binary 0/255 mask when softness=0, got %d", v)
		}
	}

	softOpts := hardOpts
	softOpts.Softness = 0.12
	softImg, _, err := GenerateTexChecker(softOpts)
	if err != nil {
		t.Fatalf("soft mask failed: %v", err)
	}
	hasMidtone := false
	for i := 0; i < len(softImg.Pix); i += 4 {
		v := softImg.Pix[i]
		if v > 10 && v < 245 {
			hasMidtone = true
			break
		}
	}
	if !hasMidtone {
		t.Fatalf("expected anti-aliased midtones when softness=0.12")
	}

	// Wear=0 differs from wear=0.5, and different seeds differ when wear > 0.
	w0 := base
	w0.Wear = 0.0
	w0Img, _, _ := GenerateTexChecker(w0)
	w1 := base
	w1.Wear = 0.5
	w1.Seed = 1
	w1Img, _, _ := GenerateTexChecker(w1)
	w2 := w1
	w2.Seed = 99
	w2Img, _, _ := GenerateTexChecker(w2)
	if bytes.Equal(w0Img.Pix, w1Img.Pix) {
		t.Fatalf("expected wear=0.5 to differ from wear=0")
	}
	if bytes.Equal(w1Img.Pix, w2Img.Pix) {
		t.Fatalf("expected different seeds to produce different textures with wear>0")
	}
}

func TestTexCheckerDeterminismAndFileRoundTrip(t *testing.T) {
	opts := DefaultTexCheckerOptions()
	opts.Style = TexCheckerOctagonal
	opts.Mode = TexCheckerHeight
	opts.Width = 96
	opts.Height = 64
	opts.Cols = 6
	opts.Rows = 4
	opts.Grout = 0.05
	opts.Wear = 0.2
	opts.Seed = 42

	img1, _, err := GenerateTexChecker(opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	img2, _, err := GenerateTexChecker(opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("output is not byte-deterministic")
	}

	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "checker.png")
	rep, err := GenerateTexCheckerFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexCheckerFile failed: %v", err)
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

func TestTexCheckerValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexCheckerOptions)
	}{
		{"bad style", func(o *TexCheckerOptions) { o.Style = "hex" }},
		{"bad mode", func(o *TexCheckerOptions) { o.Mode = "albedo" }},
		{"width too small", func(o *TexCheckerOptions) { o.Width = 8 }},
		{"width too large", func(o *TexCheckerOptions) { o.Width = 4096 }},
		{"height too small", func(o *TexCheckerOptions) { o.Height = 8 }},
		{"height too large", func(o *TexCheckerOptions) { o.Height = 4096 }},
		{"cols odd", func(o *TexCheckerOptions) { o.Cols = 7 }},
		{"cols negative", func(o *TexCheckerOptions) { o.Cols = -2 }},
		{"cols too large", func(o *TexCheckerOptions) { o.Cols = 258 }},
		{"rows odd", func(o *TexCheckerOptions) { o.Rows = 5 }},
		{"rows negative", func(o *TexCheckerOptions) { o.Rows = -2 }},
		{"rows too large", func(o *TexCheckerOptions) { o.Rows = 258 }},
		{"grout negative", func(o *TexCheckerOptions) { o.Grout = -0.05 }},
		{"grout too large", func(o *TexCheckerOptions) { o.Grout = 0.3 }},
		{"grout NaN", func(o *TexCheckerOptions) { o.Grout = math.NaN() }},
		{"softness negative", func(o *TexCheckerOptions) { o.Softness = -0.01 }},
		{"softness too large", func(o *TexCheckerOptions) { o.Softness = 0.3 }},
		{"wear negative", func(o *TexCheckerOptions) { o.Wear = -0.1 }},
		{"wear too large", func(o *TexCheckerOptions) { o.Wear = 1.5 }},
		{"bad color-1", func(o *TexCheckerOptions) { o.Color1 = "not-a-color" }},
		{"bad color-2", func(o *TexCheckerOptions) { o.Color2 = "#12345" }},
		{"bad grout-color", func(o *TexCheckerOptions) { o.GroutColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexCheckerOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexChecker(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexCheckerFile("", DefaultTexCheckerOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
