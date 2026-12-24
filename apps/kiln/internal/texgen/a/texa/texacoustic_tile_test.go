package texa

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

func TestTexAcousticTileCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanLumaByStyle := make(map[string]float64, len(tacstxStyles))
	meanRoughByStyle := make(map[string]float64, len(tacstxStyles))

	for _, style := range tacstxStyleNames {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "tile_"+style)
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				t.Fatalf("mkdir %s: %v", outDir, err)
			}

			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "acoustic", "-style", "foam-tile",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.30",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				OutPrefix        string  `json:"outPrefix"`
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
				MeanHeight       float64 `json:"meanHeight"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != tacstxStyleValues[style] || doc.Repeat != 4 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Tint != "" {
				t.Fatalf("expected empty default tint, got %q", doc.Tint)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.96 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.20 || doc.MeanRoughness >= 0.99 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.15 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanHeight <= 0.10 || doc.MeanHeight >= 0.96 {
				t.Fatalf("style %s: meanHeight=%.4f out of plausible range", style, doc.MeanHeight)
			}

			meanLumaByStyle[tacstxStyleValues[style]] = doc.MeanLuminance
			meanRoughByStyle[tacstxStyleValues[style]] = doc.MeanRoughness

			expectedFiles := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for base, p := range expectedFiles {
				if filepath.Base(p) != base {
					t.Fatalf("expected output basename %s, got %s", base, p)
				}
				img := tacstxDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if !tacstxHasNonTrivialVariance(img) {
					t.Fatalf("%s appears constant/trivial", p)
				}
			}
		})
	}

	// Ceiling mineral tile should be much brighter than charcoal acoustic foam.
	if meanLumaByStyle["ceiling"] <= meanLumaByStyle["foam"]+0.45 {
		t.Fatalf("expected ceiling luminance (%.4f) >> foam luminance (%.4f)",
			meanLumaByStyle["ceiling"], meanLumaByStyle["foam"])
	}
	// Open-cell studio foam should be more matte than satin-oiled slatted oak panel.
	if meanRoughByStyle["foam"] <= meanRoughByStyle["slat"]+0.12 {
		t.Fatalf("expected foam roughness (%.4f) > slat roughness (%.4f)",
			meanRoughByStyle["foam"], meanRoughByStyle["slat"])
	}
}

func TestTexAcousticTileSeamlessTileability(t *testing.T) {
	for _, style := range tacstxStyles {
		t.Run(style, func(t *testing.T) {
			m := tacstxSynthesize(tacstxOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 4,
				Wear:   0.35,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			if diff := tacstxSeamlessEdgeDiff(m.Normal); diff > 0.14 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, diff)
			}
			if diff := tacstxGraySeamlessEdgeDiff(m.Roughness); diff > 0.08 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			if diff := tacstxGraySeamlessEdgeDiff(m.AO); diff > 0.08 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			if diff := tacstxGraySeamlessEdgeDiff(m.Height); diff > 0.08 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: found inverted normal Z=%d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexAcousticTileDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tacstxStyles {
		t.Run(style, func(t *testing.T) {
			opts := tacstxOptions{
				Width:  64,
				Height: 64,
				Style:  style,
				Repeat: 4,
				Wear:   0.35,
				Seed:   777,
			}
			m1 := tacstxSynthesize(opts)
			m2 := tacstxSynthesize(opts)

			if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) {
				t.Fatalf("style %s: albedo is not deterministic", style)
			}
			if !bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) {
				t.Fatalf("style %s: normal map is not deterministic", style)
			}
			if !bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) {
				t.Fatalf("style %s: roughness map is not deterministic", style)
			}
			if !bytes.Equal(m1.AO.Pix, m2.AO.Pix) {
				t.Fatalf("style %s: ao map is not deterministic", style)
			}
			if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
				t.Fatalf("style %s: height map is not deterministic", style)
			}

			optsDiffSeed := opts
			optsDiffSeed.Seed = 778
			m3 := tacstxSynthesize(optsDiffSeed)
			if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
				t.Fatalf("style %s: expected different seed to produce different albedo", style)
			}
			if bytes.Equal(m1.Height.Pix, m3.Height.Pix) {
				t.Fatalf("style %s: expected different seed to produce different height", style)
			}
		})
	}
}

func TestTexAcousticTileTintAndWearVariations(t *testing.T) {
	// Hex tint override shifts channel dominance on all 3 styles.
	for _, style := range tacstxStyles {
		t.Run("tint_"+style, func(t *testing.T) {
			m := tacstxSynthesize(tacstxOptions{
				Width:  64,
				Height: 64,
				Style:  style,
				Repeat: 4,
				Tint:   "#2255cc",
				Wear:   0.15,
				Seed:   42,
			})
			var sumR, sumG, sumB float64
			for i := 0; i < len(m.Albedo.Pix); i += 4 {
				sumR += float64(m.Albedo.Pix[i])
				sumG += float64(m.Albedo.Pix[i+1])
				sumB += float64(m.Albedo.Pix[i+2])
			}
			if sumB <= sumR*1.25 {
				t.Fatalf("style %s: #2255cc tint did not dominate B channel: R=%.0f G=%.0f B=%.0f", style, sumR, sumG, sumB)
			}
		})
	}

	// Wear on ceiling tile introduces yellowing/aging (lowers luminance and blue channel relative to red).
	freshCeiling := tacstxSynthesize(tacstxOptions{Width: 64, Height: 64, Style: "ceiling", Repeat: 4, Wear: 0.0, Seed: 42})
	wornCeiling := tacstxSynthesize(tacstxOptions{Width: 64, Height: 64, Style: "ceiling", Repeat: 4, Wear: 0.9, Seed: 42})
	if wornCeiling.MeanLuminance >= freshCeiling.MeanLuminance-0.02 {
		t.Fatalf("expected worn ceiling luminance (%.4f) < fresh ceiling luminance (%.4f)",
			wornCeiling.MeanLuminance, freshCeiling.MeanLuminance)
	}

	// Wear on foam introduces settled dust and rubbed crest highlights (raises luminance slightly).
	freshFoam := tacstxSynthesize(tacstxOptions{Width: 64, Height: 64, Style: "foam", Repeat: 4, Wear: 0.0, Seed: 42})
	wornFoam := tacstxSynthesize(tacstxOptions{Width: 64, Height: 64, Style: "foam", Repeat: 4, Wear: 0.9, Seed: 42})
	if wornFoam.MeanLuminance <= freshFoam.MeanLuminance+0.01 {
		t.Fatalf("expected worn dusty foam luminance (%.4f) > fresh foam luminance (%.4f)",
			wornFoam.MeanLuminance, freshFoam.MeanLuminance)
	}

	// Wear on slatted oak increases surface roughness from dry-grain scuffing.
	freshSlat := tacstxSynthesize(tacstxOptions{Width: 64, Height: 64, Style: "slat", Repeat: 4, Wear: 0.0, Seed: 42})
	wornSlat := tacstxSynthesize(tacstxOptions{Width: 64, Height: 64, Style: "slat", Repeat: 4, Wear: 0.9, Seed: 42})
	if wornSlat.MeanRoughness <= freshSlat.MeanRoughness+0.01 {
		t.Fatalf("expected worn slat roughness (%.4f) > fresh slat roughness (%.4f)",
			wornSlat.MeanRoughness, freshSlat.MeanRoughness)
	}
}

func TestTexAcousticTileOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode with trailing slash (creates directory automatically).
	outDir := filepath.Join(dir, "studio_foam") + string(os.PathSeparator)
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "acoustic", "-style", "foam-tile",
		"-o", outDir,
		"-style", "slat",
		"-size", "32",
		"-repeat", "2",
		"-tint", "#a06838",
		"-wear", "0.20",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=slat") || !strings.Contains(stdout.String(), "tint=#a06838") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// Prefix output mode with .png suffix stripping.
	pngPath := filepath.Join(dir, "office.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "acoustic", "-style", "foam-tile",
		"-o", pngPath,
		"-style", "ceiling",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	for _, suffix := range []string{"_albedo.png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		if _, err := os.Stat(filepath.Join(dir, "office"+suffix)); err != nil {
			t.Fatalf("expected office%s: %v", suffix, err)
		}
	}
}

func TestTexAcousticTileValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "bad")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing out", args: []string{"gen", "tex", "acoustic", "-style", "foam-tile"}},
		{name: "positional arg", args: []string{"gen", "tex", "acoustic", "-style", "foam-tile", "-o", outDir, "extra"}},
		{name: "invalid style", args: []string{"gen", "tex", "acoustic", "-style", "foam-tile", "-o", outDir, "-style", "baffle"}},
		{name: "invalid tint", args: []string{"gen", "tex", "acoustic", "-style", "foam-tile", "-o", outDir, "-tint", "notacolor"}},
		{name: "short hex tint", args: []string{"gen", "tex", "acoustic", "-style", "foam-tile", "-o", outDir, "-tint", "#fff"}},
		{name: "size too small", args: []string{"gen", "tex", "acoustic", "-style", "foam-tile", "-o", outDir, "-size", "8"}},
		{name: "size too large", args: []string{"gen", "tex", "acoustic", "-style", "foam-tile", "-o", outDir, "-size", "8192"}},
		{name: "repeat too small", args: []string{"gen", "tex", "acoustic", "-style", "foam-tile", "-o", outDir, "-repeat", "0"}},
		{name: "repeat too large", args: []string{"gen", "tex", "acoustic", "-style", "foam-tile", "-o", outDir, "-repeat", "128"}},
		{name: "wear negative", args: []string{"gen", "tex", "acoustic", "-style", "foam-tile", "-o", outDir, "-wear", "-0.1"}},
		{name: "wear above one", args: []string{"gen", "tex", "acoustic", "-style", "foam-tile", "-o", outDir, "-wear", "1.5"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d; stdout=%s stderr=%s", tc.name, code, ExitUsage, stdout.String(), stderr.String())
			}
		})
	}
}

func tacstxDecodePNG(t *testing.T, path string) image.Image {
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
	return img
}

func tacstxHasNonTrivialVariance(img image.Image) bool {
	b := img.Bounds()
	var minV, maxV uint32
	first := true
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			v := (r + g + bl) / 3
			if first {
				minV, maxV = v, v
				first = false
			} else {
				if v < minV {
					minV = v
				}
				if v > maxV {
					maxV = v
				}
			}
		}
	}
	return maxV-minV > 1024
}
