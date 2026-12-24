package texf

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

func TestTexFleeceCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanLuma := make(map[string]float64, len(tflceStyles))
	meanRough := make(map[string]float64, len(tflceStyles))
	meanAO := make(map[string]float64, len(tflceStyles))

	for _, style := range tflceStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "fleece_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "fleece",
				"-o", prefix,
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
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Tint != "natural" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.96 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness < 0.72 || doc.MeanRoughness > 0.98 {
				t.Fatalf("style %s: meanRoughness=%.4f expected matte fabric range [0.72, 0.98]", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.35 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			meanLuma[style] = doc.MeanLuminance
			meanRough[style] = doc.MeanRoughness
			meanAO[style] = doc.MeanAO

			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range paths {
				f, err := os.Open(p)
				if err != nil {
					t.Fatalf("open %s: %v", p, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s: %v", p, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if tflceIsConstantImage(img) {
					t.Fatalf("%s is unexpectedly constant/flat", p)
				}
			}
		})
	}

	// Verify physically distinct style characteristics.
	if meanLuma[tflceStyleSherpa] <= meanLuma[tflceStyleFelt]+0.20 {
		t.Fatalf("expected warm cream sherpa luminance (%.4f) > charcoal wool felt (%.4f)",
			meanLuma[tflceStyleSherpa], meanLuma[tflceStyleFelt])
	}
	if meanRough[tflceStyleSherpa] <= meanRough[tflceStyleFelt] {
		t.Fatalf("expected plush sherpa roughness (%.4f) > dense pressed felt (%.4f)",
			meanRough[tflceStyleSherpa], meanRough[tflceStyleFelt])
	}
	if meanAO[tflceStyleSherpa] >= meanAO[tflceStyleFelt] {
		t.Fatalf("expected sherpa deep tuft pockets to yield lower mean AO (%.4f) than dense felt (%.4f)",
			meanAO[tflceStyleSherpa], meanAO[tflceStyleFelt])
	}
}

func TestTexFleeceDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tflceStyles {
		t.Run(style, func(t *testing.T) {
			opts := tflceOptions{
				Width:  48,
				Height: 48,
				Style:  style,
				Repeat: 3,
				Tint:   "natural",
				Wear:   0.3,
				Seed:   777,
			}
			m1 := tflceSynthesize(opts)
			m2 := tflceSynthesize(opts)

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
				t.Fatal("AO map is not deterministic for identical options")
			}
			if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
				t.Fatal("height map is not deterministic for identical options")
			}

			optsDiff := opts
			optsDiff.Seed = 778
			m3 := tflceSynthesize(optsDiff)
			if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
				t.Fatal("expected different seed to produce different albedo")
			}
			if bytes.Equal(m1.Height.Pix, m3.Height.Pix) {
				t.Fatal("expected different seed to produce different height map")
			}
		})
	}
}

func TestTexFleeceSeamlessTileabilityAndNormals(t *testing.T) {
	for _, style := range tflceStyles {
		t.Run(style, func(t *testing.T) {
			m := tflceSynthesize(tflceOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 3,
				Tint:   "natural",
				Wear:   0.35,
				Seed:   42,
			})
			checkSeam := func(name string, img *image.NRGBA, maxAbs float64) {
				t.Helper()
				edge := tflceSeamlessEdgeDiff(img)
				interior := tflceInteriorStepDiff(img)
				if edge > maxAbs {
					t.Fatalf("style %s: %s seamlessEdgeDiff=%.4f > %.4f", style, name, edge, maxAbs)
				}
				if edge > interior*1.35+0.01 {
					t.Fatalf("style %s: %s seam jump detected: edge=%.4f vs interior=%.4f", style, name, edge, interior)
				}
			}
			checkSeam("albedo", m.Albedo, 0.08)
			checkSeam("height", m.Height, 0.09)
			checkSeam("normal", m.Normal, 0.16)
			checkSeam("roughness", m.Roughness, 0.06)
			checkSeam("ao", m.AO, 0.09)
			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: found inverted normal Z=%d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexFleeceTintsAndWear(t *testing.T) {
	// Named tints and custom hex tint should dominate their respective color channels.
	checkTint := func(tint string, check func(r, g, b float64) bool) {
		t.Helper()
		norm, rgb, custom, err := tflceParseTint(tint)
		if err != nil {
			t.Fatalf("parse tint %q: %v", tint, err)
		}
		m := tflceSynthesize(tflceOptions{
			Width:     32,
			Height:    32,
			Style:     tflceStyleFelt,
			Repeat:    2,
			Tint:      norm,
			TintRGB:   rgb,
			HasCustom: custom,
			Wear:      0.15,
			Seed:      42,
		})
		var sumR, sumG, sumB float64
		for i := 0; i < len(m.Albedo.Pix); i += 4 {
			sumR += float64(m.Albedo.Pix[i])
			sumG += float64(m.Albedo.Pix[i+1])
			sumB += float64(m.Albedo.Pix[i+2])
		}
		if !check(sumR, sumG, sumB) {
			t.Fatalf("tint %q failed channel expectation: R=%.0f G=%.0f B=%.0f", tint, sumR, sumG, sumB)
		}
	}

	checkTint("burgundy", func(r, g, b float64) bool { return r > g*1.4 && r > b*1.3 })
	checkTint("forest", func(r, g, b float64) bool { return g > r*1.15 && g > b*1.1 })
	checkTint("navy", func(r, g, b float64) bool { return b > r*1.3 && b > g*1.1 })
	checkTint("#d94a2b", func(r, g, b float64) bool { return r > g*1.4 && r > b*1.6 })

	// Wear should visibly alter polar microfleece height/albedo via pilling and wear patches.
	fresh := tflceSynthesize(tflceOptions{Width: 48, Height: 48, Style: tflceStylePolar, Repeat: 3, Tint: "natural", Wear: 0.0, Seed: 42})
	worn := tflceSynthesize(tflceOptions{Width: 48, Height: 48, Style: tflceStylePolar, Repeat: 3, Tint: "natural", Wear: 0.95, Seed: 42})
	if bytes.Equal(fresh.Albedo.Pix, worn.Albedo.Pix) || bytes.Equal(fresh.Height.Pix, worn.Height.Pix) {
		t.Fatal("expected -wear to visibly change polar fleece albedo and height")
	}
}

func TestTexFleeceOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "fleece",
		"-o", outDir,
		"-style", "polar",
		"-size", "32",
		"-repeat", "2",
		"-tint", "navy",
		"-wear", "0.4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=polar") || !strings.Contains(stdout.String(), "tint=navy") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "coat.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "fleece",
		"-o", pngPath,
		"-style", "sherpa",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "coat_albedo.png")); err != nil {
		t.Fatalf("expected coat_albedo.png: %v", err)
	}
}

func TestTexFleeceCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "flc")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "fleece", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "fleece", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "fleece", "-o", out, "-style", "denim", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "fleece", "-o", out, "-tint", "magenta", "-json"}, ExitUsage},
		{"bad-hex-tint", []string{"gen", "tex", "fleece", "-o", out, "-tint", "#12345", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "fleece", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "fleece", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "fleece", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "fleece", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "fleece", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "fleece", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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

func tflceIsConstantImage(img image.Image) bool {
	b := img.Bounds()
	if b.Empty() {
		return true
	}
	r0, g0, b0, a0 := img.At(b.Min.X, b.Min.Y).RGBA()
	var maxDiff float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			d := math.Abs(float64(r)-float64(r0)) +
				math.Abs(float64(g)-float64(g0)) +
				math.Abs(float64(bl)-float64(b0)) +
				math.Abs(float64(a)-float64(a0))
			if d > maxDiff {
				maxDiff = d
			}
		}
	}
	return maxDiff == 0
}

func tflceInteriorStepDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 4 || h < 4 {
		return 0
	}
	midX := w / 2
	midY := h / 2
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		l := img.NRGBAAt(midX-1, y)
		r := img.NRGBAAt(midX, y)
		sum += math.Abs(float64(l.R)-float64(r.R)) +
			math.Abs(float64(l.G)-float64(r.G)) +
			math.Abs(float64(l.B)-float64(r.B))
		count += 3
	}
	for x := 0; x < w; x++ {
		t := img.NRGBAAt(x, midY-1)
		bt := img.NRGBAAt(x, midY)
		sum += math.Abs(float64(t.R)-float64(bt.R)) +
			math.Abs(float64(t.G)-float64(bt.G)) +
			math.Abs(float64(t.B)-float64(bt.B))
		count += 3
	}
	return sum / (float64(count) * 255.0)
}
