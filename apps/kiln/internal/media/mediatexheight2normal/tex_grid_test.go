package mediatexheight2normal

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexGridModes(t *testing.T) {
	modes := ListTexGridModes()
	if len(modes) != 5 {
		t.Fatalf("expected 5 gen tex grid modes, got %d (%v)", len(modes), modes)
	}

	for _, name := range modes {
		t.Run(name, func(t *testing.T) {
			mode, err := ParseTexGridMode(name)
			if err != nil {
				t.Fatalf("ParseTexGridMode(%q): %v", name, err)
			}
			opts := DefaultTexGridOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Cells = 4
			opts.Subdivisions = 4

			img, report, err := GenerateTexGrid(opts)
			if err != nil {
				t.Fatalf("GenerateTexGrid(%s): %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if report.Mode != name || report.Width != 128 || report.Height != 128 || report.Cells != 4 || report.Subdivisions != 4 {
				t.Fatalf("unexpected report: %+v", report)
			}
			if report.LineCoverage <= 0.01 || report.LineCoverage >= 0.99 {
				t.Fatalf("mode %s expected balanced LineCoverage in (0.01, 0.99), got %v", name, report.LineCoverage)
			}

			// Verify opaque background pixels have full alpha when Transparent is false.
			hasOpaque := false
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] == 255 {
					hasOpaque = true
					break
				}
			}
			if !hasOpaque {
				t.Fatalf("mode %s expected opaque pixels", name)
			}
		})
	}
}

func TestTexGridTransparentBackground(t *testing.T) {
	for _, mode := range []TexGridMode{TexGridModeCartesian, TexGridModePolar, TexGridModeReticle} {
		opts := DefaultTexGridOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Mode = mode
		opts.Cells = 4
		opts.Subdivisions = 2
		opts.Transparent = true

		img, report, err := GenerateTexGrid(opts)
		if err != nil {
			t.Fatalf("GenerateTexGrid(%s, transparent): %v", mode, err)
		}
		if !report.Transparent {
			t.Fatalf("expected report.Transparent=true")
		}

		transparentPx := 0
		opaquePx := 0
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] == 0 {
				transparentPx++
			} else if img.Pix[i] > 200 {
				opaquePx++
			}
		}
		if transparentPx == 0 {
			t.Fatalf("mode %s: expected transparent background pixels with alpha=0", mode)
		}
		if opaquePx == 0 {
			t.Fatalf("mode %s: expected visible line pixels with alpha>200", mode)
		}
	}
}

func TestTexGridGlowIncreasesCoverage(t *testing.T) {
	for _, mode := range []TexGridMode{TexGridModeCartesian, TexGridModeBlueprint, TexGridModePolar, TexGridModeIsometric, TexGridModeReticle} {
		base := DefaultTexGridOptions()
		base.Width = 128
		base.Height = 128
		base.Mode = mode
		base.Cells = 4
		base.Subdivisions = 2
		base.Glow = 0

		_, repNoGlow, err := GenerateTexGrid(base)
		if err != nil {
			t.Fatalf("base %s: %v", mode, err)
		}

		withGlow := base
		withGlow.Glow = 6.0
		_, repGlow, err := GenerateTexGrid(withGlow)
		if err != nil {
			t.Fatalf("glow %s: %v", mode, err)
		}

		if repGlow.LineCoverage <= repNoGlow.LineCoverage {
			t.Fatalf("mode %s: expected glow to increase LineCoverage (noGlow=%.6f, glow=%.6f)",
				mode, repNoGlow.LineCoverage, repGlow.LineCoverage)
		}
	}
}

func TestTexGridDeterminism(t *testing.T) {
	opts := DefaultTexGridOptions()
	opts.Width = 128
	opts.Height = 96
	opts.Mode = TexGridModeReticle
	opts.Cells = 6
	opts.Subdivisions = 3
	opts.Glow = 3.5

	imgA, repA, err := GenerateTexGrid(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexGrid(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if repA != repB {
		t.Fatalf("reports differ: %+v vs %+v", repA, repB)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) {
		t.Fatalf("pixels are not deterministic across runs")
	}
}

func TestTexGridHexColorParsing(t *testing.T) {
	valid := []struct {
		in   string
		want tgrdGridRGBA
	}{
		{"#141923FF", tgrdGridRGBA{20.0 / 255.0, 25.0 / 255.0, 35.0 / 255.0, 1.0}},
		{"#38BDF8", tgrdGridRGBA{56.0 / 255.0, 189.0 / 255.0, 248.0 / 255.0, 1.0}},
		{"#00FF8080", tgrdGridRGBA{0.0, 1.0, 128.0 / 255.0, 128.0 / 255.0}},
		{"#F0A", tgrdGridRGBA{1.0, 0.0, 170.0 / 255.0, 1.0}},
		{"0F8C", tgrdGridRGBA{0.0, 1.0, 136.0 / 255.0, 204.0 / 255.0}},
	}
	for _, tc := range valid {
		got, err := tgrdGridParseHex(tc.in)
		if err != nil {
			t.Fatalf("tgrdGridParseHex(%q) unexpected error: %v", tc.in, err)
		}
		if math.Abs(got.r-tc.want.r) > 1e-6 || math.Abs(got.g-tc.want.g) > 1e-6 ||
			math.Abs(got.b-tc.want.b) > 1e-6 || math.Abs(got.a-tc.want.a) > 1e-6 {
			t.Fatalf("tgrdGridParseHex(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}

	invalid := []string{"", "#12", "#12345", "#1234567", "#123456789", "#GGGGGG", "notacolor"}
	for _, s := range invalid {
		if _, err := tgrdGridParseHex(s); err == nil {
			t.Fatalf("tgrdGridParseHex(%q) expected error, got nil", s)
		}
	}
}

func TestTexGridInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexGridOptions)
	}{
		{"unknown mode", func(o *TexGridOptions) { o.Mode = "hexagonal" }},
		{"width too small", func(o *TexGridOptions) { o.Width = 8 }},
		{"width too large", func(o *TexGridOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexGridOptions) { o.Height = 4 }},
		{"height too large", func(o *TexGridOptions) { o.Height = 5000 }},
		{"cells negative", func(o *TexGridOptions) { o.Cells = -1 }},
		{"cells too large", func(o *TexGridOptions) { o.Cells = 256 }},
		{"subdivisions negative", func(o *TexGridOptions) { o.Subdivisions = -2 }},
		{"subdivisions too large", func(o *TexGridOptions) { o.Subdivisions = 64 }},
		{"line width negative", func(o *TexGridOptions) { o.LineWidth = -1 }},
		{"line width too large", func(o *TexGridOptions) { o.LineWidth = 100 }},
		{"line width NaN", func(o *TexGridOptions) { o.LineWidth = math.NaN() }},
		{"minor width negative", func(o *TexGridOptions) { o.MinorWidth = -0.5; o.MinorWidthSet = true }},
		{"minor width too large", func(o *TexGridOptions) { o.MinorWidth = 64; o.MinorWidthSet = true }},
		{"glow negative", func(o *TexGridOptions) { o.Glow = -1 }},
		{"glow too large", func(o *TexGridOptions) { o.Glow = 32 }},
		{"glow Inf", func(o *TexGridOptions) { o.Glow = math.Inf(1) }},
		{"bad bg color", func(o *TexGridOptions) { o.BgColor = "#ZZZZZZ" }},
		{"bad major color", func(o *TexGridOptions) { o.MajorColor = "#12345" }},
		{"bad minor color", func(o *TexGridOptions) { o.MinorColor = "xyz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexGridOptions()
			opts.Width = 64
			opts.Height = 64
			tc.mod(&opts)
			if _, _, err := GenerateTexGrid(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexGridFile("", DefaultTexGridOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func TestTexGridFileOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "blueprint.png")

	opts := DefaultTexGridOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Mode = TexGridModeBlueprint
	opts.BgColor = "#0B2545FF"
	opts.MajorColor = "#E2F1FFFF"
	opts.MinorColor = "#2B5B8AFF"

	report, err := GenerateTexGridFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexGridFile: %v", err)
	}
	if report.Output != outPath {
		t.Fatalf("expected report.Output=%q, got %q", outPath, report.Output)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output PNG: %v", err)
	}
	defer f.Close()

	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	if decoded.Bounds().Dx() != 64 || decoded.Bounds().Dy() != 64 {
		t.Fatalf("unexpected decoded PNG bounds: %v", decoded.Bounds())
	}
}
