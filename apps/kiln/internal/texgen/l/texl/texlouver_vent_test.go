package texl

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

func TestTexVentLouverCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanLumaByStyle := make(map[string]float64, len(tvntlStyles))

	for _, style := range tvntlStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "vent_"+style)
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "louver",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.35",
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 3 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.04 || doc.MeanLuminance >= 0.90 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.15 || doc.MeanRoughness >= 0.92 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.15 || doc.MeanAO >= 0.96 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanHeight <= 0.15 || doc.MeanHeight >= 0.92 {
				t.Fatalf("style %s: meanHeight=%.4f out of plausible range", style, doc.MeanHeight)
			}

			meanLumaByStyle[style] = doc.MeanLuminance

			expectedNames := []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"}
			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for i, p := range paths {
				if filepath.Base(p) != expectedNames[i] {
					t.Fatalf("expected %s, got %s", expectedNames[i], p)
				}
				img := tvntlDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if !tvntlHasNonTrivialVariance(img) {
					t.Fatalf("%s appears constant/trivial", p)
				}
			}
		})
	}

	if meanLumaByStyle["hvac"] <= meanLumaByStyle["scifi"] {
		t.Fatalf("expected galvanized hvac luminance (%.4f) > dark gunmetal scifi luminance (%.4f)",
			meanLumaByStyle["hvac"], meanLumaByStyle["scifi"])
	}
}

func TestTexVentLouverSeamlessTileability(t *testing.T) {
	for _, style := range tvntlStyles {
		t.Run(style, func(t *testing.T) {
			m := tvntlSynthesize(tvntlOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 3,
				Wear:   0.40,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			if diff := tvntlSeamlessEdgeDiff(m.Normal); diff > 0.14 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, diff)
			}
			if diff := tvntlGraySeamlessEdgeDiff(m.Roughness); diff > 0.08 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			if diff := tvntlGraySeamlessEdgeDiff(m.AO); diff > 0.08 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			if diff := tvntlGraySeamlessEdgeDiff(m.Height); diff > 0.08 {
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

func TestTexVentLouverDeterminismAndSeedVariation(t *testing.T) {
	opts := tvntlOptions{
		Width:  64,
		Height: 64,
		Style:  "factory",
		Repeat: 3,
		Wear:   0.50,
		Seed:   777,
	}
	m1 := tvntlSynthesize(opts)
	m2 := tvntlSynthesize(opts)

	if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) {
		t.Fatal("albedo is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) {
		t.Fatal("normal map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) {
		t.Fatal("roughness map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.AO.Pix, m2.AO.Pix) {
		t.Fatal("ao map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
		t.Fatal("height map is not deterministic for identical options")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 778
	m3 := tvntlSynthesize(optsDiffSeed)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo")
	}
	if bytes.Equal(m1.Roughness.Pix, m3.Roughness.Pix) {
		t.Fatal("expected different seed to produce different roughness")
	}
}

func TestTexVentLouverTintWearAndSciFiIndicators(t *testing.T) {
	// Hex tint override shifts color channel dominance cleanly.
	blueTint := tvntlSynthesize(tvntlOptions{
		Width:  64,
		Height: 64,
		Style:  "hvac",
		Repeat: 3,
		Tint:   "#2255cc",
		Wear:   0.20,
		Seed:   42,
	})
	var sumR, sumG, sumB float64
	for i := 0; i < len(blueTint.Albedo.Pix); i += 4 {
		sumR += float64(blueTint.Albedo.Pix[i])
		sumG += float64(blueTint.Albedo.Pix[i+1])
		sumB += float64(blueTint.Albedo.Pix[i+2])
	}
	if sumB <= sumR*1.5 || sumB <= sumG*1.2 {
		t.Fatalf("hex blue tint did not dominate B channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}

	// Higher wear on factory storm louvers increases dust/rust/chipping differences.
	freshFactory := tvntlSynthesize(tvntlOptions{Width: 64, Height: 64, Style: "factory", Repeat: 3, Wear: 0.0, Seed: 42})
	wornFactory := tvntlSynthesize(tvntlOptions{Width: 64, Height: 64, Style: "factory", Repeat: 3, Wear: 0.95, Seed: 42})
	if bytes.Equal(freshFactory.Albedo.Pix, wornFactory.Albedo.Pix) {
		t.Fatal("expected factory wear=0.95 to differ from wear=0.0")
	}
	if wornFactory.MeanRoughness <= freshFactory.MeanRoughness {
		t.Fatalf("expected worn factory roughness (%.4f) > fresh (%.4f) from dust and rust streaks",
			wornFactory.MeanRoughness, freshFactory.MeanRoughness)
	}

	// Sci-fi style should contain glowing amber/cyan indicator micro-slit pixels.
	scifi := tvntlSynthesize(tvntlOptions{Width: 128, Height: 128, Style: "scifi", Repeat: 3, Wear: 0.30, Seed: 42})
	var glowCount int
	for i := 0; i < len(scifi.Albedo.Pix); i += 4 {
		r := scifi.Albedo.Pix[i]
		g := scifi.Albedo.Pix[i+1]
		b := scifi.Albedo.Pix[i+2]
		isAmber := r > 180 && g > 110 && b < 80
		isCyan := b > 180 && g > 150 && r < 90
		if isAmber || isCyan {
			glowCount++
		}
	}
	if glowCount == 0 {
		t.Fatal("expected scifi louver to include glowing amber/cyan indicator micro-slits")
	}
}

func TestTexVentLouverOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Prefix mode.
	prefix := filepath.Join(dir, "louver")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "louver",
		"-o", prefix,
		"-style", "scifi",
		"-size", "32",
		"-repeat", "2",
		"-tint", "#3a4552",
		"-wear", "0.25",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("prefix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=scifi") || !strings.Contains(stdout.String(), "tint=#3a4552") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, suffix := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(prefix, suffix)); err != nil {
			t.Fatalf("expected %s%s: %v", prefix, suffix, err)
		}
	}

	// Trailing-slash directory mode.
	outDir := filepath.Join(dir, "bank") + string(os.PathSeparator)
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "louver", "-style", "hvac",
		"-o", outDir,
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}
}

func TestTexVentLouverValidationErrors(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "bad")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing out", args: []string{"gen", "tex", "louver", "-style", "hvac"}},
		{name: "positional arg", args: []string{"gen", "tex", "louver", "-style", "hvac", "-o", prefix, "extra"}},
		{name: "invalid style", args: []string{"gen", "tex", "louver", "-o", prefix, "-style", "wood"}},
		{name: "invalid tint", args: []string{"gen", "tex", "louver", "-style", "hvac", "-o", prefix, "-tint", "nothex"}},
		{name: "short hex tint", args: []string{"gen", "tex", "louver", "-style", "hvac", "-o", prefix, "-tint", "#fff"}},
		{name: "size too small", args: []string{"gen", "tex", "louver", "-style", "hvac", "-o", prefix, "-size", "8"}},
		{name: "size too large", args: []string{"gen", "tex", "louver", "-style", "hvac", "-o", prefix, "-size", "8192"}},
		{name: "repeat too small", args: []string{"gen", "tex", "louver", "-style", "hvac", "-o", prefix, "-repeat", "0"}},
		{name: "repeat too large", args: []string{"gen", "tex", "louver", "-style", "hvac", "-o", prefix, "-repeat", "64"}},
		{name: "wear negative", args: []string{"gen", "tex", "louver", "-style", "hvac", "-o", prefix, "-wear", "-0.1"}},
		{name: "wear above one", args: []string{"gen", "tex", "louver", "-style", "hvac", "-o", prefix, "-wear", "1.5"}},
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

func tvntlDecodePNG(t *testing.T, path string) image.Image {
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

func tvntlHasNonTrivialVariance(img image.Image) bool {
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
