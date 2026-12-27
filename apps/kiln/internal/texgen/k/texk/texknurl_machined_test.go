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

func TestTexKnurlingCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanHeightByStyle := make(map[string]float64, len(tknrlStyles))

	for _, style := range tknrlStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "knurl_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "knurl",
				"-o", prefix,
				"-pattern", style,
				"-size", "64",
				"-repeat", "8",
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
				Style            string  `json:"pattern"`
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 8 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if style == "annular" && doc.Tint != "anodized" {
				t.Fatalf("annular style should default tint to anodized, got %q", doc.Tint)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness >= 0.95 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.10 || doc.MeanAO >= 0.98 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanHeight <= 0.10 || doc.MeanHeight >= 0.95 {
				t.Fatalf("style %s: meanHeight=%.4f out of plausible range", style, doc.MeanHeight)
			}

			meanHeightByStyle[style] = doc.MeanHeight

			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range paths {
				img := tknrlDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if !tknrlHasNonTrivialVariance(img) {
					t.Fatalf("%s appears constant/trivial", p)
				}
			}
		})
	}

	if meanHeightByStyle["annular"] <= meanHeightByStyle["machined-diamond"] {
		t.Fatalf("expected flat-island annular height (%.4f) > pyramidal machined-diamond height (%.4f)",
			meanHeightByStyle["annular"], meanHeightByStyle["machined-diamond"])
	}
}

func TestTexKnurlingSeamlessTileability(t *testing.T) {
	for _, style := range tknrlStyles {
		t.Run(style, func(t *testing.T) {
			m := tknrlSynthesize(tknrlOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 8,
				Tint:   "steel",
				Wear:   0.35,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			if diff := tknrlSeamlessEdgeDiff(m.Normal); diff > 0.14 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, diff)
			}
			if diff := tknrlGraySeamlessEdgeDiff(m.Roughness); diff > 0.08 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			if diff := tknrlGraySeamlessEdgeDiff(m.AO); diff > 0.08 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			if diff := tknrlGraySeamlessEdgeDiff(m.Height); diff > 0.08 {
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

func TestTexKnurlingDeterminismAndSeedVariation(t *testing.T) {
	opts := tknrlOptions{
		Width:  64,
		Height: 64,
		Style:  "machined-diamond",
		Repeat: 8,
		Tint:   "gunmetal",
		Wear:   0.45,
		Seed:   777,
	}
	m1 := tknrlSynthesize(opts)
	m2 := tknrlSynthesize(opts)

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
	m3 := tknrlSynthesize(optsDiffSeed)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo")
	}
	if bytes.Equal(m1.Height.Pix, m3.Height.Pix) {
		t.Fatal("expected different seed to produce different height")
	}
}

func TestTexKnurlingTintsAndWear(t *testing.T) {
	for _, tint := range append(append([]string{}, tknrlTints...), "#3366cc") {
		m := tknrlSynthesize(tknrlOptions{
			Width:  32,
			Height: 32,
			Style:  "machined-diamond",
			Repeat: 4,
			Tint:   tint,
			Wear:   0.30,
			Seed:   42,
		})
		var sumR, sumG, sumB float64
		for i := 0; i < len(m.Albedo.Pix); i += 4 {
			sumR += float64(m.Albedo.Pix[i])
			sumG += float64(m.Albedo.Pix[i+1])
			sumB += float64(m.Albedo.Pix[i+2])
		}
		switch tint {
		case "brass":
			if sumR <= sumB*1.5 || sumG <= sumB*1.3 {
				t.Fatalf("brass tint did not show warm gold/yellow dominance: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		case "copper":
			if sumR <= sumG*1.25 || sumR <= sumB*1.6 {
				t.Fatalf("copper tint did not dominate R channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		case "#3366cc":
			if sumB <= sumR*1.4 {
				t.Fatalf("hex blue tint did not dominate B channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		}
	}

	fresh := tknrlSynthesize(tknrlOptions{Width: 64, Height: 64, Style: "annular", Repeat: 8, Tint: "anodized", Wear: 0.0, Seed: 42})
	worn := tknrlSynthesize(tknrlOptions{Width: 64, Height: 64, Style: "annular", Repeat: 8, Tint: "anodized", Wear: 0.9, Seed: 42})
	if worn.MeanLuminance <= fresh.MeanLuminance+0.03 {
		t.Fatalf("expected worn anodized knurling luminance (%.4f) > fresh (%.4f) from exposed edge wear",
			worn.MeanLuminance, fresh.MeanLuminance)
	}
}

func TestTexKnurlingOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "knurl",
		"-o", outDir,
		"-pattern", "straight",
		"-size", "32",
		"-repeat", "4",
		"-tint", "brass",
		"-wear", "0.25",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "pattern=straight") || !strings.Contains(stdout.String(), "tint=brass") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// The .png path of the albedo.
	pngPath := filepath.Join(dir, "grip.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "knurl", "-pattern", "machined-diamond",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	for _, suffix := range []string{".png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		if _, err := os.Stat(filepath.Join(dir, "grip"+suffix)); err != nil {
			t.Fatalf("expected grip%s: %v", suffix, err)
		}
	}
}

func TestTexKnurlingValidationErrors(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "bad")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing out", args: []string{"gen", "tex", "knurl", "-pattern", "machined-diamond"}},
		{name: "positional arg", args: []string{"gen", "tex", "knurl", "-pattern", "machined-diamond", "-o", prefix, "extra"}},
		{name: "invalid style", args: []string{"gen", "tex", "knurl", "-o", prefix, "-pattern", "spiral"}},
		{name: "invalid tint", args: []string{"gen", "tex", "knurl", "-pattern", "machined-diamond", "-o", prefix, "-tint", "neonpink"}},
		{name: "size too small", args: []string{"gen", "tex", "knurl", "-pattern", "machined-diamond", "-o", prefix, "-size", "8"}},
		{name: "size too large", args: []string{"gen", "tex", "knurl", "-pattern", "machined-diamond", "-o", prefix, "-size", "8192"}},
		{name: "repeat too small", args: []string{"gen", "tex", "knurl", "-pattern", "machined-diamond", "-o", prefix, "-repeat", "1"}},
		{name: "repeat too large", args: []string{"gen", "tex", "knurl", "-pattern", "machined-diamond", "-o", prefix, "-repeat", "256"}},
		{name: "wear negative", args: []string{"gen", "tex", "knurl", "-pattern", "machined-diamond", "-o", prefix, "-wear", "-0.1"}},
		{name: "wear above one", args: []string{"gen", "tex", "knurl", "-pattern", "machined-diamond", "-o", prefix, "-wear", "1.5"}},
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

func tknrlDecodePNG(t *testing.T, path string) image.Image {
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

func tknrlHasNonTrivialVariance(img image.Image) bool {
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
