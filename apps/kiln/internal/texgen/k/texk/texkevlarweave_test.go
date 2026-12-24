package texk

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

func TestTexKevlarWeaveCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanRoughByStyle := make(map[string]float64, len(tkvlwStyles))
	meanLumaByStyle := make(map[string]float64, len(tkvlwStyles))

	for _, style := range tkvlwStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "kevlar_"+style)
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				t.Fatalf("mkdir %s: %v", outDir, err)
			}
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "kevlarweave",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 4 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.10 || doc.MeanRoughness >= 0.96 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.10 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanHeight <= 0.10 || doc.MeanHeight >= 0.95 {
				t.Fatalf("style %s: meanHeight=%.4f out of plausible range", style, doc.MeanHeight)
			}

			meanRoughByStyle[style] = doc.MeanRoughness
			meanLumaByStyle[style] = doc.MeanLuminance

			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			expectedNames := []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"}
			for i, p := range paths {
				if filepath.Base(p) != expectedNames[i] {
					t.Fatalf("expected filename %s, got %s", expectedNames[i], p)
				}
				img := tkvlwDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if !tkvlwHasNonTrivialVariance(img) {
					t.Fatalf("%s appears constant/trivial", p)
				}
			}
		})
	}

	// Glossy resin-coated aramid composite should be smoother than matte ballistic Kevlar and ripstop nylon.
	if meanRoughByStyle["aramid"] >= meanRoughByStyle["ballistic"] {
		t.Fatalf("expected resin-coated aramid roughness (%.4f) < matte ballistic roughness (%.4f)",
			meanRoughByStyle["aramid"], meanRoughByStyle["ballistic"])
	}
	if meanRoughByStyle["aramid"] >= meanRoughByStyle["ripstop"] {
		t.Fatalf("expected resin-coated aramid roughness (%.4f) < ripstop nylon roughness (%.4f)",
			meanRoughByStyle["aramid"], meanRoughByStyle["ripstop"])
	}
	// Matte-black ballistic should be darker than golden-amber aramid and olive-drab ripstop.
	if meanLumaByStyle["ballistic"] >= meanLumaByStyle["aramid"] {
		t.Fatalf("expected matte-black ballistic luminance (%.4f) < golden aramid luminance (%.4f)",
			meanLumaByStyle["ballistic"], meanLumaByStyle["aramid"])
	}
	if meanLumaByStyle["ballistic"] >= meanLumaByStyle["ripstop"] {
		t.Fatalf("expected matte-black ballistic luminance (%.4f) < olive-drab ripstop luminance (%.4f)",
			meanLumaByStyle["ballistic"], meanLumaByStyle["ripstop"])
	}
}

func TestTexKevlarWeaveSeamlessTileability(t *testing.T) {
	for _, style := range tkvlwStyles {
		t.Run(style, func(t *testing.T) {
			m := tkvlwSynthesize(tkvlwOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 4,
				Tint:   "",
				Wear:   0.35,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			if diff := tkvlwSeamlessEdgeDiff(m.Normal); diff > 0.14 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, diff)
			}
			if diff := tkvlwGraySeamlessEdgeDiff(m.Roughness); diff > 0.08 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			if diff := tkvlwGraySeamlessEdgeDiff(m.AO); diff > 0.08 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			if diff := tkvlwGraySeamlessEdgeDiff(m.Height); diff > 0.08 {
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

func TestTexKevlarWeaveDeterminismAndSeedVariation(t *testing.T) {
	opts := tkvlwOptions{
		Width:  64,
		Height: 64,
		Style:  "ballistic",
		Repeat: 4,
		Tint:   "",
		Wear:   0.30,
		Seed:   777,
	}
	m1 := tkvlwSynthesize(opts)
	m2 := tkvlwSynthesize(opts)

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
	m3 := tkvlwSynthesize(optsDiffSeed)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo")
	}
	if bytes.Equal(m1.Height.Pix, m3.Height.Pix) {
		t.Fatal("expected different seed to produce different height")
	}
}

func TestTexKevlarWeaveTintAndWearVariations(t *testing.T) {
	// Default palettes: aramid should show warm golden dominance (R, G > B), ripstop should show olive green (G > B).
	aramid := tkvlwSynthesize(tkvlwOptions{Width: 64, Height: 64, Style: "aramid", Repeat: 4, Wear: 0.1, Seed: 42})
	var aR, aG, aB float64
	for i := 0; i < len(aramid.Albedo.Pix); i += 4 {
		aR += float64(aramid.Albedo.Pix[i])
		aG += float64(aramid.Albedo.Pix[i+1])
		aB += float64(aramid.Albedo.Pix[i+2])
	}
	if aR <= aB*1.8 || aG <= aB*1.4 {
		t.Fatalf("aramid default palette did not show golden-amber warmth: R=%.0f G=%.0f B=%.0f", aR, aG, aB)
	}

	ripstop := tkvlwSynthesize(tkvlwOptions{Width: 64, Height: 64, Style: "ripstop", Repeat: 4, Wear: 0.1, Seed: 42})
	var rR, rG, rB float64
	for i := 0; i < len(ripstop.Albedo.Pix); i += 4 {
		rR += float64(ripstop.Albedo.Pix[i])
		rG += float64(ripstop.Albedo.Pix[i+1])
		rB += float64(ripstop.Albedo.Pix[i+2])
	}
	if rG <= rR || rG <= rB*1.25 {
		t.Fatalf("ripstop default palette did not show olive-drab green dominance: R=%.0f G=%.0f B=%.0f", rR, rG, rB)
	}

	// Hex tint override should visibly shift channel dominance across all styles.
	for _, style := range tkvlwStyles {
		tinted := tkvlwSynthesize(tkvlwOptions{Width: 64, Height: 64, Style: style, Repeat: 4, Tint: "#2255cc", Wear: 0.1, Seed: 42})
		var sumR, sumB float64
		for i := 0; i < len(tinted.Albedo.Pix); i += 4 {
			sumR += float64(tinted.Albedo.Pix[i])
			sumB += float64(tinted.Albedo.Pix[i+2])
		}
		if sumB <= sumR*1.4 {
			t.Fatalf("style %s with #2255cc tint did not dominate B channel: R=%.0f B=%.0f", style, sumR, sumB)
		}
	}

	// Wear should increase roughness on glossy aramid and lift scuff luminance on matte-black ballistic.
	freshAramid := tkvlwSynthesize(tkvlwOptions{Width: 64, Height: 64, Style: "aramid", Repeat: 4, Wear: 0.0, Seed: 42})
	wornAramid := tkvlwSynthesize(tkvlwOptions{Width: 64, Height: 64, Style: "aramid", Repeat: 4, Wear: 0.9, Seed: 42})
	if wornAramid.MeanRoughness <= freshAramid.MeanRoughness+0.03 {
		t.Fatalf("expected worn aramid roughness (%.4f) > fresh (%.4f)", wornAramid.MeanRoughness, freshAramid.MeanRoughness)
	}

	freshBallistic := tkvlwSynthesize(tkvlwOptions{Width: 64, Height: 64, Style: "ballistic", Repeat: 4, Wear: 0.0, Seed: 42})
	wornBallistic := tkvlwSynthesize(tkvlwOptions{Width: 64, Height: 64, Style: "ballistic", Repeat: 4, Wear: 0.9, Seed: 42})
	if wornBallistic.MeanLuminance <= freshBallistic.MeanLuminance+0.01 {
		t.Fatalf("expected worn ballistic luminance (%.4f) > fresh (%.4f) from crest scuffing",
			wornBallistic.MeanLuminance, freshBallistic.MeanLuminance)
	}
}

func TestTexKevlarWeaveOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode (trailing separator auto-creates dir).
	outDir := filepath.Join(dir, "tactical_maps") + string(os.PathSeparator)
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "kevlarweave",
		"-o", outDir,
		"-style", "ripstop",
		"-size", "32",
		"-repeat", "4",
		"-tint", "#4a5d3b",
		"-wear", "0.25",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=ripstop") || !strings.Contains(stdout.String(), "tint=#4a5d3b") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// Prefix output mode with .png suffix stripping.
	pngPath := filepath.Join(dir, "vest.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "kevlarweave",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	for _, suffix := range []string{"_albedo.png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		if _, err := os.Stat(filepath.Join(dir, "vest"+suffix)); err != nil {
			t.Fatalf("expected vest%s: %v", suffix, err)
		}
	}
}

func TestTexKevlarWeaveValidationErrors(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "bad")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing out", args: []string{"gen", "tex", "kevlarweave"}},
		{name: "positional arg", args: []string{"gen", "tex", "kevlarweave", "-o", prefix, "extra"}},
		{name: "invalid style", args: []string{"gen", "tex", "kevlarweave", "-o", prefix, "-style", "chainmail"}},
		{name: "invalid tint", args: []string{"gen", "tex", "kevlarweave", "-o", prefix, "-tint", "notacolor"}},
		{name: "size too small", args: []string{"gen", "tex", "kevlarweave", "-o", prefix, "-size", "8"}},
		{name: "size too large", args: []string{"gen", "tex", "kevlarweave", "-o", prefix, "-size", "8192"}},
		{name: "repeat too small", args: []string{"gen", "tex", "kevlarweave", "-o", prefix, "-repeat", "0"}},
		{name: "repeat too large", args: []string{"gen", "tex", "kevlarweave", "-o", prefix, "-repeat", "128"}},
		{name: "wear negative", args: []string{"gen", "tex", "kevlarweave", "-o", prefix, "-wear", "-0.1"}},
		{name: "wear above one", args: []string{"gen", "tex", "kevlarweave", "-o", prefix, "-wear", "1.5"}},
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

func tkvlwDecodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return img
}

func tkvlwHasNonTrivialVariance(img image.Image) bool {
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
	return maxV-minV > 256
}
