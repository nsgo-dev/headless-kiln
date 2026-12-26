package mediatexheight2normal

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexGradientTypeAndRepeatParsing(t *testing.T) {
	types := ListTexGradientTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 gradient types, got %d: %v", len(types), types)
	}
	for _, name := range types {
		parsed, err := ParseTexGradientType("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexGradientType(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexGradientType(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexGradientType("conical"); err == nil {
		t.Fatalf("expected error for unknown gradient type")
	}

	repeats := ListTexGradientRepeatModes()
	if len(repeats) != 3 {
		t.Fatalf("expected 3 repeat modes, got %d: %v", len(repeats), repeats)
	}
	for _, name := range repeats {
		parsed, err := ParseTexGradientRepeat(" " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexGradientRepeat(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexGradientRepeat(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexGradientRepeat("mirror"); err == nil {
		t.Fatalf("expected error for unknown repeat mode")
	}
}

func TestTexGradientAllTypesAndGeometry(t *testing.T) {
	meanByType := make(map[TexGradientType]float64)

	for _, name := range ListTexGradientTypes() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexGradientOptions()
			opts.Type = TexGradientType(name)
			opts.Width = 64
			opts.Height = 64

			img, report, err := GenerateTexGradient(opts)
			if err != nil {
				t.Fatalf("GenerateTexGradient(%s) failed: %v", name, err)
			}
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if report.Type != name || report.Repeat != string(TexGradientRepeatClamp) || report.StopCount != 2 {
				t.Fatalf("unexpected report: %+v", report)
			}
			if report.MaxLuma-report.MinLuma < 0.75 {
				t.Fatalf("%s dynamic range too narrow: min=%.3f max=%.3f", name, report.MinLuma, report.MaxLuma)
			}
			meanByType[opts.Type] = report.MeanLuma

			// Verify opaque alpha when alpha-from-fac is off and stops are #RRGGBB.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s expected opaque alpha 255, got %d", name, img.Pix[i])
				}
			}

			switch opts.Type {
			case TexGradientLinear:
				// Left edge dark (u=0.5/64 in linear RGB encodes to sRGB ~22), right edge bright.
				left := img.NRGBAAt(0, 32).R
				right := img.NRGBAAt(63, 32).R
				if left >= 30 || right <= 235 {
					t.Fatalf("linear expected dark left and bright right, got left=%d right=%d", left, right)
				}
			case TexGradientDiagonal:
				tl := img.NRGBAAt(0, 0).R
				br := img.NRGBAAt(63, 63).R
				if tl >= 30 || br <= 235 {
					t.Fatalf("diagonal expected dark top-left and bright bottom-right, got tl=%d br=%d", tl, br)
				}
			case TexGradientRadial, TexGradientQuadraticRadial, TexGradientDiamond:
				center := img.NRGBAAt(32, 32).R
				corner := img.NRGBAAt(0, 0).R
				if center >= 70 || corner != 255 {
					t.Fatalf("%s expected dark center and white corner, got center=%d corner=%d", name, center, corner)
				}
			case TexGradientAngular:
				// The sweep starts at +X and brightens toward +Y, which points down.
				q1 := img.NRGBAAt(48, 48).R
				q2 := img.NRGBAAt(16, 48).R
				q3 := img.NRGBAAt(16, 16).R
				q4 := img.NRGBAAt(48, 16).R
				if q1 >= q2 || q2 >= q3 || q3 >= q4 {
					t.Fatalf("angular expected rising quadrants, got %d,%d,%d,%d", q1, q2, q3, q4)
				}
			}
		})
	}

	if meanByType[TexGradientQuadraticRadial] <= meanByType[TexGradientRadial] {
		t.Fatalf("expected quadratic-radial mean luma (%.4f) > radial mean luma (%.4f)",
			meanByType[TexGradientQuadraticRadial], meanByType[TexGradientRadial])
	}
	if meanByType[TexGradientQuadratic] >= meanByType[TexGradientLinear] {
		t.Fatalf("expected quadratic mean luma (%.4f) < linear mean luma (%.4f)",
			meanByType[TexGradientQuadratic], meanByType[TexGradientLinear])
	}
}

func TestTexGradientColorRampAndLinearInterpolation(t *testing.T) {
	// Test unsorted pos:#RRGGBBAA stops and linear RGB midpoint.
	opts := DefaultTexGradientOptions()
	opts.Type = TexGradientLinear
	opts.Width = 101
	opts.Height = 4
	opts.Stops = "1.0:#ffffff80,0.0:#000000ff,0.5:#ff0000c0"

	img, report, err := GenerateTexGradient(opts)
	if err != nil {
		t.Fatalf("GenerateTexGradient failed: %v", err)
	}
	if report.StopCount != 3 {
		t.Fatalf("expected 3 stops, got %d", report.StopCount)
	}

	left := img.NRGBAAt(0, 0)
	mid := img.NRGBAAt(50, 0)
	right := img.NRGBAAt(100, 0)

	if left.R > 30 || left.G > 5 || left.B > 5 || left.A < 250 {
		t.Fatalf("unexpected left stop pixel: %+v", left)
	}
	if mid.R < 250 || mid.G > 5 || mid.B > 5 || math.Abs(float64(mid.A)-192) > 4 {
		t.Fatalf("unexpected mid stop pixel: %+v", mid)
	}
	if right.R < 250 || right.G < 240 || right.B < 240 || math.Abs(float64(right.A)-128) > 4 {
		t.Fatalf("unexpected right stop pixel: %+v", right)
	}

	// Verify linear RGB interpolation between black (#000000) and white (#ffffff) at fac=0.5:
	// linear 0.5 converts to sRGB ~0.7354 -> ~188 (not sRGB 128).
	bw := DefaultTexGradientOptions()
	bw.Width = 101
	bw.Height = 1
	bwImg, _, err := GenerateTexGradient(bw)
	if err != nil {
		t.Fatalf("GenerateTexGradient bw failed: %v", err)
	}
	midBW := bwImg.NRGBAAt(50, 0).R
	if midBW < 184 || midBW > 192 {
		t.Fatalf("expected linear RGB midpoint ~188 in sRGB, got %d", midBW)
	}
}

func TestTexGradientTransformsRepeatInvertAlphaDither(t *testing.T) {
	// 90-degree rotation turns horizontal linear gradient into vertical gradient.
	rotOpts := DefaultTexGradientOptions()
	rotOpts.Width = 64
	rotOpts.Height = 64
	rotOpts.Angle = 90
	rotImg, _, err := GenerateTexGradient(rotOpts)
	if err != nil {
		t.Fatalf("rotated gradient failed: %v", err)
	}
	top := rotImg.NRGBAAt(32, 0).R
	bot := rotImg.NRGBAAt(32, 63).R
	if top >= 30 || bot <= 235 {
		t.Fatalf("expected 90-deg linear gradient dark top to bright bottom, got top=%d bot=%d", top, bot)
	}

	// Repeat & PingPong with scale=2.
	for _, rep := range []TexGradientRepeat{TexGradientRepeatLoop, TexGradientRepeatPingPong} {
		o := DefaultTexGradientOptions()
		o.Width = 64
		o.Height = 16
		o.Scale = 2.0
		o.Repeat = rep
		img, rpt, err := GenerateTexGradient(o)
		if err != nil {
			t.Fatalf("repeat %s failed: %v", rep, err)
		}
		if rpt.Repeat != string(rep) || img.Bounds().Dx() != 64 {
			t.Fatalf("unexpected report/bounds for %s: %+v", rep, rpt)
		}
	}

	// Invert + AlphaFromFac on a radial particle mask.
	maskOpts := DefaultTexGradientOptions()
	maskOpts.Type = TexGradientRadial
	maskOpts.Invert = true
	maskOpts.Width = 64
	maskOpts.Height = 64
	maskOpts.Stops = "#ffffff,#ffffff"
	maskOpts.AlphaFromFac = true
	maskImg, maskRpt, err := GenerateTexGradient(maskOpts)
	if err != nil {
		t.Fatalf("alpha-from-fac failed: %v", err)
	}
	if !maskRpt.AlphaFromFac {
		t.Fatalf("expected AlphaFromFac=true in report")
	}
	if maskImg.NRGBAAt(32, 32).A < 235 || maskImg.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("unexpected inverted radial alpha mask: center=%d corner=%d",
			maskImg.NRGBAAt(32, 32).A, maskImg.NRGBAAt(0, 0).A)
	}

	invOpts := maskOpts
	invOpts.Invert = false
	invImg, invRpt, err := GenerateTexGradient(invOpts)
	if err != nil {
		t.Fatalf("invert failed: %v", err)
	}
	if !maskRpt.Invert || invRpt.Invert {
		t.Fatalf("expected Invert in the report of the mask alone")
	}
	if invImg.NRGBAAt(32, 32).A > 20 || invImg.NRGBAAt(0, 0).A != 255 {
		t.Fatalf("unexpected radial alpha mask: center=%d corner=%d",
			invImg.NRGBAAt(32, 32).A, invImg.NRGBAAt(0, 0).A)
	}

	// Dithering: deterministic and subtly differs from undithered on shallow ramp.
	baseOpts := DefaultTexGradientOptions()
	baseOpts.Width = 64
	baseOpts.Height = 64
	baseOpts.Stops = "#101010,#181818"
	undith, _, err := GenerateTexGradient(baseOpts)
	if err != nil {
		t.Fatalf("undithered failed: %v", err)
	}
	dithOpts := baseOpts
	dithOpts.Dither = true
	dith1, dithRpt, err := GenerateTexGradient(dithOpts)
	if err != nil {
		t.Fatalf("dithered 1 failed: %v", err)
	}
	dith2, _, err := GenerateTexGradient(dithOpts)
	if err != nil {
		t.Fatalf("dithered 2 failed: %v", err)
	}
	if !dithRpt.Dither {
		t.Fatalf("expected Dither=true in report")
	}
	if !bytes.Equal(dith1.Pix, dith2.Pix) {
		t.Fatalf("dithered output not deterministic")
	}
	if bytes.Equal(undith.Pix, dith1.Pix) {
		t.Fatalf("expected Bayer 4x4 dithering to modify shallow ramp pixels")
	}
}

func TestTexGradientFileAnd1DLUT(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "lut", "sky_ramp.png")

	opts := DefaultTexGradientOptions()
	opts.Width = 256
	opts.Height = 1
	opts.Stops = "#0b132b,#1c2541,#3a506b,#ff9f1c"
	opts.Dither = true

	report, err := GenerateTexGradientFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexGradientFile failed: %v", err)
	}
	if report.Output != outPath || report.Width != 256 || report.Height != 1 || report.StopCount != 4 {
		t.Fatalf("unexpected report: %+v", report)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read written png: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if decoded.Bounds().Dx() != 256 || decoded.Bounds().Dy() != 1 {
		t.Fatalf("unexpected decoded bounds: %v", decoded.Bounds())
	}
}

func TestTexGradientValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexGradientOptions)
	}{
		{"bad type", func(o *TexGradientOptions) { o.Type = "spiral" }},
		{"bad repeat", func(o *TexGradientOptions) { o.Repeat = "mirror" }},
		{"width too large", func(o *TexGradientOptions) { o.Width = MaxTexGradientDim + 1 }},
		{"height negative", func(o *TexGradientOptions) { o.Height = -4 }},
		{"angle NaN", func(o *TexGradientOptions) { o.Angle = math.NaN() }},
		{"center-x out of range", func(o *TexGradientOptions) { o.CenterX = 1.2 }},
		{"center-y negative", func(o *TexGradientOptions) { o.CenterY = -0.1 }},
		{"scale negative", func(o *TexGradientOptions) { o.Scale = -1 }},
		{"scale too large", func(o *TexGradientOptions) { o.Scale = MaxTexGradientScale + 1 }},
		{"bad stop hex", func(o *TexGradientOptions) { o.Stops = "#000000,#zzzzzz" }},
		{"bad stop pos", func(o *TexGradientOptions) { o.Stops = "1.5:#ffffff" }},
		{"empty stop entry", func(o *TexGradientOptions) { o.Stops = "#000000,,#ffffff" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultTexGradientOptions()
			o.Width = 32
			o.Height = 32
			tc.mutate(&o)
			if _, _, err := GenerateTexGradient(o); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexGradientFile("", DefaultTexGradientOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
