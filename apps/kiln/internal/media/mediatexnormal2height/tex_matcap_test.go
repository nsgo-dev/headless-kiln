package mediatexnormal2height

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexMatcapAllPresets(t *testing.T) {
	presets := ListTexMatcapPresets()
	if len(presets) != 7 {
		t.Fatalf("expected 7 presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultTexMatcapOptions()
			opts.Size = 64
			opts.Preset = preset

			img, report, err := TexMatcap(opts)
			if err != nil {
				t.Fatalf("TexMatcap(%s) failed: %v", preset, err)
			}
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if report.Size != 64 || report.Preset != preset {
				t.Fatalf("unexpected report header: %+v", report)
			}
			if report.MeanLuma <= 0 || report.PeakLuma <= report.MeanLuma {
				t.Fatalf("preset %s lacks contrast: meanLuma=%.4f peakLuma=%.4f", preset, report.MeanLuma, report.PeakLuma)
			}
			// Every pixel must be fully opaque (A == 255).
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("preset %s has non-opaque alpha %d at byte %d", preset, img.Pix[i], i)
				}
			}
		})
	}
}

func TestTexMatcapNormalCenter(t *testing.T) {
	opts := DefaultTexMatcapOptions()
	opts.Size = 128
	opts.Preset = "normal"

	img, _, err := TexMatcap(opts)
	if err != nil {
		t.Fatalf("TexMatcap(normal) failed: %v", err)
	}

	c := img.NRGBAAt(64, 64)
	absDiff := func(a, b uint8) int {
		d := int(a) - int(b)
		if d < 0 {
			return -d
		}
		return d
	}
	if absDiff(c.R, 128) > 1 || absDiff(c.G, 128) > 1 || absDiff(c.B, 255) > 1 || c.A != 255 {
		t.Fatalf("normal center pixel = (%d,%d,%d,%d), want (128,128,255,255) +-1", c.R, c.G, c.B, c.A)
	}
}

func TestTexMatcapBorderExtensionNotBlack(t *testing.T) {
	for _, preset := range []string{"studio-chrome", "studio-jade", "pearl", "studio-gold", "studio-clay", "toon"} {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultTexMatcapOptions()
			opts.Size = 64
			opts.Preset = preset

			img, _, err := TexMatcap(opts)
			if err != nil {
				t.Fatalf("TexMatcap(%s) failed: %v", preset, err)
			}

			corner := img.NRGBAAt(0, 0)
			if corner.R == 0 && corner.G == 0 && corner.B == 0 {
				t.Fatalf("preset %s corner (0,0) is pure black; border extension failed", preset)
			}
			// Verify corner (0,0) matches a pixel along the same diagonal ray just outside r=1,
			// confirming radial rim extension.
			alongRay := img.NRGBAAt(4, 4)
			if corner != alongRay {
				t.Fatalf("preset %s corner %v != diagonal rim extension %v", preset, corner, alongRay)
			}
		})
	}
}

func TestTexMatcapOverrides(t *testing.T) {
	baseOpts := DefaultTexMatcapOptions()
	baseOpts.Size = 64
	baseOpts.Preset = "studio-clay"
	baseImg, baseRep, err := TexMatcap(baseOpts)
	if err != nil {
		t.Fatalf("base TexMatcap failed: %v", err)
	}

	// Base color override
	colOpts := baseOpts
	colOpts.BaseColor = "#2060E0"
	colImg, _, err := TexMatcap(colOpts)
	if err != nil {
		t.Fatalf("base-color override failed: %v", err)
	}
	if bytes.Equal(baseImg.Pix, colImg.Pix) {
		t.Fatalf("expected -base-color override to change pixels")
	}
	centerCol := colImg.NRGBAAt(32, 32)
	if centerCol.B <= centerCol.R {
		t.Fatalf("expected blue-dominant center for #2060E0, got %+v", centerCol)
	}

	// Roughness, metallic, rim-strength, toon-steps overrides
	modOpts := baseOpts
	modOpts.Roughness = 0.08
	modOpts.Metallic = 0.9
	modOpts.RimStrength = 1.4
	modOpts.RimColor = "#00FFAA"
	modOpts.ToonSteps = 4
	modImg, modRep, err := TexMatcap(modOpts)
	if err != nil {
		t.Fatalf("overrides failed: %v", err)
	}
	if modRep.Roughness != 0.08 || modRep.Metallic != 0.9 || modRep.RimStrength != 1.4 || modRep.ToonSteps != 4 {
		t.Fatalf("unexpected override report: %+v (base %+v)", modRep, baseRep)
	}
	if bytes.Equal(baseImg.Pix, modImg.Pix) {
		t.Fatalf("expected roughness/metallic/toon overrides to change pixels")
	}
}

func TestTexMatcapDeterminismAndFileRoundTrip(t *testing.T) {
	opts := DefaultTexMatcapOptions()
	opts.Size = 64
	opts.Preset = "pearl"

	img1, rep1, err := TexMatcap(opts)
	if err != nil {
		t.Fatalf("first TexMatcap failed: %v", err)
	}
	img2, rep2, err := TexMatcap(opts)
	if err != nil {
		t.Fatalf("second TexMatcap failed: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("TexMatcap output is not deterministic")
	}
	if rep1 != rep2 {
		t.Fatalf("TexMatcap reports differ: %+v vs %+v", rep1, rep2)
	}

	outPath := filepath.Join(t.TempDir(), "nested", "matcap.png")
	fileRep, err := TexMatcapFile(outPath, opts)
	if err != nil {
		t.Fatalf("TexMatcapFile failed: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("report.Output = %q, want %q", fileRep.Output, outPath)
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
	if decoded.Bounds() != img1.Bounds() {
		t.Fatalf("decoded bounds %v != %v", decoded.Bounds(), img1.Bounds())
	}
}

func TestTexMatcapInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexMatcapOptions)
	}{
		{"size-too-small", func(o *TexMatcapOptions) { o.Size = 16 }},
		{"size-too-large", func(o *TexMatcapOptions) { o.Size = 4096 }},
		{"unknown-preset", func(o *TexMatcapOptions) { o.Preset = "obsidian" }},
		{"bad-base-color", func(o *TexMatcapOptions) { o.BaseColor = "#ZZZZZZ" }},
		{"bad-rim-color", func(o *TexMatcapOptions) { o.RimColor = "123" }},
		{"roughness-too-low", func(o *TexMatcapOptions) { o.Roughness = 0.001 }},
		{"roughness-too-high", func(o *TexMatcapOptions) { o.Roughness = 1.5 }},
		{"roughness-nan", func(o *TexMatcapOptions) { o.Roughness = math.NaN() }},
		{"metallic-negative", func(o *TexMatcapOptions) { o.Metallic = -0.5 }},
		{"metallic-too-high", func(o *TexMatcapOptions) { o.Metallic = 1.2 }},
		{"rim-strength-negative", func(o *TexMatcapOptions) { o.RimStrength = -0.2 }},
		{"rim-strength-too-high", func(o *TexMatcapOptions) { o.RimStrength = 2.5 }},
		{"toon-steps-one", func(o *TexMatcapOptions) { o.ToonSteps = 1 }},
		{"toon-steps-too-high", func(o *TexMatcapOptions) { o.ToonSteps = 9 }},
		{"azimuth-inf", func(o *TexMatcapOptions) { o.KeyAzimuth = math.Inf(1) }},
		{"elevation-nan", func(o *TexMatcapOptions) { o.KeyElevation = math.NaN() }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexMatcapOptions()
			tc.mutate(&opts)
			if _, _, err := TexMatcap(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := TexMatcapFile("", DefaultTexMatcapOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
