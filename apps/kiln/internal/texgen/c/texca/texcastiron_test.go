package texca

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCastIronCLIJSONAndAllStyles(t *testing.T) {
	baseDir := t.TempDir()
	lumaByStyle := make(map[string]float64, len(tcstiStyles))
	heightRangeByStyle := make(map[string]uint8, len(tcstiStyles))

	for _, style := range tcstiStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(baseDir, "castiron_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "castiron",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.25",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				OutDir           string  `json:"outDir"`
				Albedo           string  `json:"albedo"`
				Normal           string  `json:"normal"`
				Roughness        string  `json:"roughness"`
				AO               string  `json:"ao"`
				Height           string  `json:"height"`
				Size             int     `json:"size"`
				Style            string  `json:"style"`
				Repeat           int     `json:"repeat"`
				Tint             string  `json:"tint"`
				Wear             float64 `json:"wear"`
				Seed             int64   `json:"seed"`
				MeanLuminance    float64 `json:"meanLuminance"`
				MeanRoughness    float64 `json:"meanRoughness"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 3 || doc.Seed != 101 || doc.OutDir != outDir {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.03 || doc.MeanLuminance >= 0.70 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible iron range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.20 || doc.MeanRoughness >= 0.95 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			expectedNames := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, p := range expectedNames {
				if filepath.Base(p) != name {
					t.Fatalf("expected basename %s, got %s", name, p)
				}
				img := tcstiReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				minV, maxV := tcstiChannelRange(img)
				if maxV-minV < 15 {
					t.Fatalf("%s appears nearly flat (min=%d, max=%d)", p, minV, maxV)
				}
			}

			hImg := tcstiReadPNG(t, doc.Height)
			hMin, hMax := tcstiChannelRange(hImg)
			lumaByStyle[style] = doc.MeanLuminance
			heightRangeByStyle[style] = hMax - hMin
		})
	}

	// Forged wrought iron with worn silvery ridges should be brighter on average than charcoal seasoned cast iron.
	if lumaByStyle["forged"] <= lumaByStyle["seasoned"] {
		t.Fatalf("expected forged meanLuminance (%.4f) > seasoned (%.4f)", lumaByStyle["forged"], lumaByStyle["seasoned"])
	}
	// Victorian decorative relief panel should have strong height relief range.
	if heightRangeByStyle["victorian"] < 120 {
		t.Fatalf("expected victorian height range >= 120, got %d", heightRangeByStyle["victorian"])
	}
}

func TestTexCastIronTextOutput(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "seasoned_dir")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "castiron",
		"-o", outDir,
		"-style", "seasoned",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "albedo.png") {
		t.Fatalf("expected text output to mention albedo.png, got %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		p := filepath.Join(outDir, name)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected output file %s: %v", p, err)
		}
	}
}

func TestTexCastIronDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tcstiStyles {
		opts := tcstiOptions{
			Width:  64,
			Height: 64,
			Style:  style,
			Repeat: 3,
			Wear:   0.25,
			Seed:   777,
		}
		m1 := tcstiSynthesize(opts)
		m2 := tcstiSynthesize(opts)

		if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) {
			t.Fatalf("%s: albedo is not deterministic", style)
		}
		if !bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) {
			t.Fatalf("%s: normal is not deterministic", style)
		}
		if !bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) {
			t.Fatalf("%s: roughness is not deterministic", style)
		}
		if !bytes.Equal(m1.AO.Pix, m2.AO.Pix) {
			t.Fatalf("%s: ao is not deterministic", style)
		}
		if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
			t.Fatalf("%s: height is not deterministic", style)
		}

		optsDiff := opts
		optsDiff.Seed = 778
		m3 := tcstiSynthesize(optsDiff)
		if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
			t.Fatalf("%s: expected different seed to produce different albedo", style)
		}
	}
}

func TestTexCastIronWearAndTintVariations(t *testing.T) {
	// Higher wear on forged wrought iron polishes ridges brighter and lowers mean roughness.
	fresh := tcstiSynthesize(tcstiOptions{Width: 64, Height: 64, Style: "forged", Repeat: 3, Wear: 0.0, Seed: 42})
	worn := tcstiSynthesize(tcstiOptions{Width: 64, Height: 64, Style: "forged", Repeat: 3, Wear: 0.9, Seed: 42})
	if worn.MeanLuminance <= fresh.MeanLuminance+0.015 {
		t.Fatalf("expected worn forged luminance (%.4f) > fresh (%.4f) + 0.015", worn.MeanLuminance, fresh.MeanLuminance)
	}
	if worn.MeanRoughness >= fresh.MeanRoughness-0.015 {
		t.Fatalf("expected worn forged roughness (%.4f) < fresh (%.4f) - 0.015", worn.MeanRoughness, fresh.MeanRoughness)
	}

	// Hex tint override shifts albedo channel balance cleanly and normalizes in JSON output.
	outDir := filepath.Join(t.TempDir(), "tinted")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "castiron",
		"-o", outDir,
		"-style", "victorian",
		"-size", "64",
		"-repeat", "2",
		"-tint", "4A6B8A",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("tinted run failed: exit=%d stderr=%s", code, stderr.String())
	}

	var doc struct {
		OK     bool   `json:"ok"`
		Tint   string `json:"tint"`
		Albedo string `json:"albedo"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal tinted JSON: %v", err)
	}
	if !doc.OK || doc.Tint != "#4a6b8a" {
		t.Fatalf("expected normalized tint #4a6b8a, got %+v", doc)
	}

	tintedImg := tcstiReadPNG(t, doc.Albedo)
	untinted := tcstiSynthesize(tcstiOptions{Width: 64, Height: 64, Style: "victorian", Repeat: 2, Wear: tcstiDefaultWear, Seed: tcstiDefaultSeed})
	if bytes.Equal(tintedImg.Pix, untinted.Albedo.Pix) {
		t.Fatalf("expected -tint override to change albedo pixels")
	}

	meanR, _, meanB := tcstiMeanRGB(tintedImg)
	if meanB <= meanR {
		t.Fatalf("expected cool blue-steel tint #4a6b8a to yield meanB (%.4f) > meanR (%.4f)", meanB, meanR)
	}
}

func TestTexCastIronSeamlessTileability(t *testing.T) {
	for _, style := range tcstiStyles {
		t.Run(style, func(t *testing.T) {
			m := tcstiSynthesize(tcstiOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 3,
				Wear:   0.25,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			if d := tcstiSeamlessEdgeDiff(m.Height); d > 0.08 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := tcstiSeamlessEdgeDiff(m.AO); d > 0.08 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := tcstiSeamlessEdgeDiff(m.Roughness); d > 0.08 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := tcstiSeamlessEdgeDiff(m.Normal); d > 0.14 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, d)
			}

			// Verify tangent-space normals always point outward (B > 127).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] <= 127 {
					t.Fatalf("style %s: invalid normal Z byte %d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexCastIronValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "castiron"}},
		{"positional arg", []string{"gen", "tex", "castiron", "-o", "foo", "extra"}},
		{"bad style", []string{"gen", "tex", "castiron", "-o", "foo", "-style", "brass"}},
		{"bad tint short", []string{"gen", "tex", "castiron", "-o", "foo", "-tint", "#fff"}},
		{"bad tint chars", []string{"gen", "tex", "castiron", "-o", "foo", "-tint", "#zzzzzz"}},
		{"size too small", []string{"gen", "tex", "castiron", "-o", "foo", "-size", "8"}},
		{"size too large", []string{"gen", "tex", "castiron", "-o", "foo", "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "castiron", "-o", "foo", "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "castiron", "-o", "foo", "-repeat", "64"}},
		{"wear negative", []string{"gen", "tex", "castiron", "-o", "foo", "-wear", "-0.1"}},
		{"wear over one", []string{"gen", "tex", "castiron", "-o", "foo", "-wear", "1.5"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d; stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}

func tcstiReadPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	nrgba, ok := img.(*image.NRGBA)
	if !ok {
		b := img.Bounds()
		nrgba = image.NewNRGBA(b)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				nrgba.Set(x, y, img.At(x, y))
			}
		}
	}
	return nrgba
}

func tcstiChannelRange(img *image.NRGBA) (minV, maxV uint8) {
	minV = 255
	maxV = 0
	for i := 0; i < len(img.Pix); i += 4 {
		for c := 0; c < 3; c++ {
			v := img.Pix[i+c]
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	return minV, maxV
}

func tcstiMeanRGB(img *image.NRGBA) (r, g, b float64) {
	n := len(img.Pix) / 4
	if n == 0 {
		return 0, 0, 0
	}
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i]) / 255.0
		g += float64(img.Pix[i+1]) / 255.0
		b += float64(img.Pix[i+2]) / 255.0
	}
	inv := 1.0 / float64(n)
	return r * inv, g * inv, b * inv
}
