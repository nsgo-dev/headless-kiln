package texst

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexStainedWoodCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()

	for _, style := range tstnwValidStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "wood_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "stainedwood",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-tint", "espresso",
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
				Out              string  `json:"out"`
				Albedo           string  `json:"albedo"`
				Normal           string  `json:"normal"`
				Roughness        string  `json:"roughness"`
				AO               string  `json:"ao"`
				Height           string  `json:"height"`
				Style            string  `json:"style"`
				Size             int     `json:"size"`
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
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Tint != "espresso" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance < 0.04 || doc.MeanLuminance > 0.75 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible wood range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness < 0.18 || doc.MeanRoughness > 0.96 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO < 0.30 || doc.MeanAO > 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			paths := []struct {
				name string
				path string
			}{
				{"albedo", doc.Albedo},
				{"normal", doc.Normal},
				{"roughness", doc.Roughness},
				{"ao", doc.AO},
				{"height", doc.Height},
			}
			for _, item := range paths {
				f, err := os.Open(item.path)
				if err != nil {
					t.Fatalf("open %s (%s): %v", item.name, item.path, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s (%s): %v", item.name, item.path, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", item.name, img.Bounds())
				}
				if !tstnwHasNonTrivialVariance(img) {
					t.Fatalf("style %s: %s map is flat/trivial", style, item.name)
				}
			}
		})
	}
}

func TestTexStainedWoodSeamlessTileability(t *testing.T) {
	for _, style := range tstnwValidStyles {
		t.Run(style, func(t *testing.T) {
			m := tstnwSynthesize(tstnwOptions{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: 2,
				Tint:   "espresso",
				Wear:   0.4,
				Seed:   42,
			})
			if m.seamDiff > 0.05 {
				t.Fatalf("style %s: albedo seamDiff=%.4f > 0.05", style, m.seamDiff)
			}
			if normalSeam := tstnwComputeSeamDiff(m.normal); normalSeam > 0.14 {
				t.Fatalf("style %s: normal seamDiff=%.4f > 0.14", style, normalSeam)
			}
			if heightSeam := tstnwGraySeamDiff(m.height); heightSeam > 0.06 {
				t.Fatalf("style %s: height seamDiff=%.4f > 0.06", style, heightSeam)
			}
			if roughSeam := tstnwGraySeamDiff(m.roughness); roughSeam > 0.08 {
				t.Fatalf("style %s: roughness seamDiff=%.4f > 0.08", style, roughSeam)
			}
			if aoSeam := tstnwGraySeamDiff(m.ao); aoSeam > 0.06 {
				t.Fatalf("style %s: ao seamDiff=%.4f > 0.06", style, aoSeam)
			}
			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(m.normal.Pix); i += 4 {
				if m.normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: found inverted normal Z=%d at pixel %d", style, m.normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexStainedWoodDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tstnwValidStyles {
		t.Run(style, func(t *testing.T) {
			opts := tstnwOptions{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: 4,
				Tint:   "amber",
				Wear:   0.5,
				Seed:   777,
			}
			m1 := tstnwSynthesize(opts)
			m2 := tstnwSynthesize(opts)

			if !bytes.Equal(m1.albedo.Pix, m2.albedo.Pix) {
				t.Fatalf("style %s: albedo is not deterministic", style)
			}
			if !bytes.Equal(m1.normal.Pix, m2.normal.Pix) {
				t.Fatalf("style %s: normal is not deterministic", style)
			}
			if !bytes.Equal(m1.roughness.Pix, m2.roughness.Pix) {
				t.Fatalf("style %s: roughness is not deterministic", style)
			}
			if !bytes.Equal(m1.ao.Pix, m2.ao.Pix) {
				t.Fatalf("style %s: ao is not deterministic", style)
			}
			if !bytes.Equal(m1.height.Pix, m2.height.Pix) {
				t.Fatalf("style %s: height is not deterministic", style)
			}

			optsDiff := opts
			optsDiff.Seed = 778
			m3 := tstnwSynthesize(optsDiff)
			if bytes.Equal(m1.albedo.Pix, m3.albedo.Pix) && bytes.Equal(m1.height.Pix, m3.height.Pix) {
				t.Fatalf("style %s: expected different seed to produce different output", style)
			}
		})
	}
}

func TestTexStainedWoodStyleContrastTintsAndWear(t *testing.T) {
	walnut := tstnwSynthesize(tstnwOptions{Style: "walnut", Width: 64, Height: 64, Repeat: 4, Tint: "espresso", Wear: 0.25, Seed: 42})
	charred := tstnwSynthesize(tstnwOptions{Style: "charred", Width: 64, Height: 64, Repeat: 4, Tint: "espresso", Wear: 0.25, Seed: 42})
	barn := tstnwSynthesize(tstnwOptions{Style: "barnwood", Width: 64, Height: 64, Repeat: 4, Tint: "espresso", Wear: 0.25, Seed: 42})

	// Varnished walnut should be noticeably smoother (lower roughness) than rough-sawn barnwood.
	if walnut.meanRough >= barn.meanRough-0.25 {
		t.Fatalf("expected varnished walnut roughness (%.4f) << weathered barnwood roughness (%.4f)", walnut.meanRough, barn.meanRough)
	}
	// Charred Shou-Sugi-Ban should be significantly darker than sun-bleached barnwood.
	if charred.meanLuma >= barn.meanLuma-0.15 {
		t.Fatalf("expected charred luminance (%.4f) << barnwood luminance (%.4f)", charred.meanLuma, barn.meanLuma)
	}

	// Tints: amber walnut should be brighter than espresso walnut.
	amberWalnut := tstnwSynthesize(tstnwOptions{Style: "walnut", Width: 64, Height: 64, Repeat: 4, Tint: "amber", Wear: 0.25, Seed: 42})
	if amberWalnut.meanLuma <= walnut.meanLuma+0.03 {
		t.Fatalf("expected amber walnut luminance (%.4f) > espresso walnut luminance (%.4f)", amberWalnut.meanLuma, walnut.meanLuma)
	}

	// Wear: scuffing/scratching varnished walnut should raise mean roughness.
	freshWalnut := tstnwSynthesize(tstnwOptions{Style: "walnut", Width: 64, Height: 64, Repeat: 4, Tint: "espresso", Wear: 0.0, Seed: 42})
	wornWalnut := tstnwSynthesize(tstnwOptions{Style: "walnut", Width: 64, Height: 64, Repeat: 4, Tint: "espresso", Wear: 1.0, Seed: 42})
	if wornWalnut.meanRough <= freshWalnut.meanRough+0.05 {
		t.Fatalf("expected worn walnut roughness (%.4f) > fresh walnut roughness (%.4f)", wornWalnut.meanRough, freshWalnut.meanRough)
	}
}

func TestTexStainedWoodOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "stainedwood",
		"-o", outDir,
		"-style", "charred",
		"-size", "32",
		"-repeat", "4",
		"-tint", "ash",
		"-wear", "0.2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=charred") || !strings.Contains(stdout.String(), "tint=ash") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "timber.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "stainedwood",
		"-o", pngPath,
		"-style", "barnwood",
		"-size", "32",
		"-repeat", "3",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	for _, suffix := range []string{"_albedo.png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		p := filepath.Join(dir, "timber"+suffix)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected %s: %v", p, err)
		}
	}
}

func TestTexStainedWoodCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "wood")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "stainedwood", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "stainedwood", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "stainedwood", "-o", out, "-style", "bamboo", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "stainedwood", "-o", out, "-tint", "neon", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "stainedwood", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "stainedwood", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "stainedwood", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "stainedwood", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "stainedwood", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "stainedwood", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s stdout=%s)", tc.name, code, tc.wantCode, stderr.String(), stdout.String())
			}
			var doc struct {
				OK      bool   `json:"ok"`
				Command string `json:"command"`
				Error   string `json:"error"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("%s: invalid JSON error envelope: %v\nraw: %s", tc.name, err, stdout.String())
			}
			if doc.OK || doc.Command != "gen" || doc.Error == "" {
				t.Fatalf("%s: unexpected JSON error envelope: %+v", tc.name, doc)
			}
		})
	}
}

func tstnwHasNonTrivialVariance(img image.Image) bool {
	b := img.Bounds()
	var minV, maxV uint32 = math.MaxUint32, 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			l := (r + g + bl) / 3
			if l < minV {
				minV = l
			}
			if l > maxV {
				maxV = l
			}
		}
	}
	return maxV-minV > 512
}

func tstnwGraySeamDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		sum += math.Abs(float64(img.GrayAt(0, y).Y) - float64(img.GrayAt(w-1, y).Y))
		count++
	}
	for x := 0; x < w; x++ {
		sum += math.Abs(float64(img.GrayAt(x, 0).Y) - float64(img.GrayAt(x, h-1).Y))
		count++
	}
	return sum / (float64(count) * 255.0)
}
