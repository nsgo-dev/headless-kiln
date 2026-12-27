package texr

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

func TestTexRubberGridCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	minAOByStyle := make(map[string]uint8, len(trbrgStyles))
	maxAOByStyle := make(map[string]uint8, len(trbrgStyles))

	for _, style := range trbrgStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "rubber_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "rubbermat",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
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
				MeanAO           float64 `json:"meanAO"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.03 || doc.MeanLuminance >= 0.65 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible dark rubber range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.20 || doc.MeanRoughness >= 0.96 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.06", style, doc.SeamlessEdgeDiff)
			}

			expectedNames := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for base, fullPath := range expectedNames {
				if filepath.Base(fullPath) != base {
					t.Fatalf("expected file base %s, got %s", base, fullPath)
				}
				img := trbrgReadPNG(t, fullPath)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", fullPath, img.Bounds())
				}
				minV, maxV := trbrgChannelRange(img)
				if maxV-minV < 12 {
					t.Fatalf("%s appears nearly flat (min=%d, max=%d)", fullPath, minV, maxV)
				}
			}

			aoImg := trbrgReadPNG(t, doc.AO)
			minAO, maxAO := trbrgChannelRange(aoImg)
			minAOByStyle[style] = minAO
			maxAOByStyle[style] = maxAO
		})
	}

	// Perforated drainage mat must have deep dark circular drain holes with strong AO contrast.
	if minAOByStyle["perforated"] > 55 {
		t.Fatalf("expected perforated style to have deep drain hole AO (<55), got minAO=%d", minAOByStyle["perforated"])
	}
	if int(maxAOByStyle["perforated"])-int(minAOByStyle["perforated"]) < 140 {
		t.Fatalf("expected perforated style to have strong AO contrast (>=140), got min=%d max=%d",
			minAOByStyle["perforated"], maxAOByStyle["perforated"])
	}
}

func TestTexRubberGridTextOutput(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "ribbed_out")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "rubbermat",
		"-o", outDir,
		"-style", "fine-ribbed",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "albedo.png") || !strings.Contains(stdout.String(), "style=fine-ribbed") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected output file %s: %v", name, err)
		}
	}
}

func TestTexRubberGridDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range trbrgStyles {
		opts := trbrgOptions{
			Width:  64,
			Height: 64,
			Style:  style,
			Repeat: 2,
			Wear:   0.3,
			Seed:   777,
		}
		m1 := trbrgSynthesize(opts)
		m2 := trbrgSynthesize(opts)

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
		m3 := trbrgSynthesize(optsDiff)
		if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
			t.Fatalf("%s: expected different seed to produce different albedo", style)
		}
	}
}

func TestTexRubberGridTintAndWearVariations(t *testing.T) {
	base := trbrgSynthesize(trbrgOptions{
		Width:  64,
		Height: 64,
		Style:  "coin",
		Repeat: 2,
		Wear:   0.2,
		Seed:   42,
	})
	redTinted := trbrgSynthesize(trbrgOptions{
		Width:  64,
		Height: 64,
		Style:  "coin",
		Repeat: 2,
		Tint:   "#882222",
		Wear:   0.2,
		Seed:   42,
	})
	blueShortHex := trbrgSynthesize(trbrgOptions{
		Width:  64,
		Height: 64,
		Style:  "coin",
		Repeat: 2,
		Tint:   "#248",
		Wear:   0.2,
		Seed:   42,
	})

	if bytes.Equal(base.Albedo.Pix, redTinted.Albedo.Pix) {
		t.Fatalf("expected -tint #882222 to change albedo")
	}
	rMean, gMean, bMean := trbrgMeanRGB(redTinted.Albedo)
	if rMean <= gMean*1.5 || rMean <= bMean*1.5 {
		t.Fatalf("expected red tint to dominate R channel, got R=%.3f G=%.3f B=%.3f", rMean, gMean, bMean)
	}
	rB, _, bB := trbrgMeanRGB(blueShortHex.Albedo)
	if bB <= rB*1.4 {
		t.Fatalf("expected short hex #248 blue tint to dominate B channel, got R=%.3f B=%.3f", rB, bB)
	}

	// Higher wear should add dusty/scuffed brightness and shift roughness across styles.
	for _, style := range trbrgStyles {
		fresh := trbrgSynthesize(trbrgOptions{Width: 64, Height: 64, Style: style, Repeat: 2, Wear: 0.0, Seed: 42})
		worn := trbrgSynthesize(trbrgOptions{Width: 64, Height: 64, Style: style, Repeat: 2, Wear: 0.95, Seed: 42})
		if worn.MeanLuminance <= fresh.MeanLuminance+0.015 {
			t.Fatalf("%s: expected worn luminance (%.4f) > fresh (%.4f) + 0.015", style, worn.MeanLuminance, fresh.MeanLuminance)
		}
		if bytes.Equal(fresh.Roughness.Pix, worn.Roughness.Pix) {
			t.Fatalf("%s: expected wear to change roughness map", style)
		}
	}
}

func TestTexRubberGridSeamlessTileability(t *testing.T) {
	for _, style := range trbrgStyles {
		t.Run(style, func(t *testing.T) {
			m := trbrgSynthesize(trbrgOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 4,
				Wear:   0.3,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.05 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.05", style, m.SeamlessEdgeDiff)
			}
			if d := trbrgSeamlessEdgeDiff(m.Height); d > 0.06 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.06", style, d)
			}
			if d := trbrgSeamlessEdgeDiff(m.AO); d > 0.06 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.06", style, d)
			}
			if d := trbrgSeamlessEdgeDiff(m.Roughness); d > 0.06 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.06", style, d)
			}
			if d := trbrgSeamlessEdgeDiff(m.Normal); d > 0.12 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.12", style, d)
			}

			// Tangent-space normals must always point outward (B > 127).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] <= 127 {
					t.Fatalf("style %s: invalid normal Z byte %d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexRubberGridValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "rubbermat", "-style", "coin"}},
		{"positional arg", []string{"gen", "tex", "rubbermat", "-style", "coin", "-o", "foo", "extra"}},
		{"bad style", []string{"gen", "tex", "rubbermat", "-o", "foo", "-style", "diamond"}},
		{"bad tint chars", []string{"gen", "tex", "rubbermat", "-style", "coin", "-o", "foo", "-tint", "#ZZZZZZ"}},
		{"bad tint length", []string{"gen", "tex", "rubbermat", "-style", "coin", "-o", "foo", "-tint", "#1234"}},
		{"size too small", []string{"gen", "tex", "rubbermat", "-style", "coin", "-o", "foo", "-size", "8"}},
		{"size too large", []string{"gen", "tex", "rubbermat", "-style", "coin", "-o", "foo", "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "rubbermat", "-style", "coin", "-o", "foo", "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "rubbermat", "-style", "coin", "-o", "foo", "-repeat", "64"}},
		{"wear negative", []string{"gen", "tex", "rubbermat", "-style", "coin", "-o", "foo", "-wear", "-0.1"}},
		{"wear over one", []string{"gen", "tex", "rubbermat", "-style", "coin", "-o", "foo", "-wear", "1.5"}},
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

func trbrgReadPNG(t *testing.T, path string) *image.NRGBA {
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

func trbrgChannelRange(img *image.NRGBA) (minV, maxV uint8) {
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

func trbrgMeanRGB(img *image.NRGBA) (r, g, b float64) {
	n := float64(len(img.Pix) / 4)
	if n == 0 {
		return 0, 0, 0
	}
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i]) / 255.0
		g += float64(img.Pix[i+1]) / 255.0
		b += float64(img.Pix[i+2]) / 255.0
	}
	return r / n, g / n, b / n
}
