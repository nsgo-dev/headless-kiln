package text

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

func tttmiImageRange(img image.Image) (minV, maxV uint8) {
	minV = 255
	maxV = 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			for _, v16 := range [3]uint32{r, g, bl} {
				v := uint8(v16 >> 8)
				if v < minV {
					minV = v
				}
				if v > maxV {
					maxV = v
				}
			}
		}
	}
	return minV, maxV
}

func TestTexTatamiCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanLumaByStyle := make(map[string]float64, len(tttmiStyles))

	for _, style := range tttmiStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "tatami_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "tatami",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "1",
				"-tint", "fresh",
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
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 1 || doc.Tint != "fresh" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.92 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.25 || doc.MeanRoughness >= 0.95 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}

			meanLumaByStyle[style] = doc.MeanLuminance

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
				minV, maxV := tttmiImageRange(img)
				if maxV-minV < 16 {
					t.Fatalf("style %s map %s appears trivial (range %d..%d)", style, item.name, minV, maxV)
				}
			}
		})
	}

	// Ryukyu has no dark heri borders, so its fresh mean luminance should exceed classic with dark indigo heri.
	if meanLumaByStyle["ryukyu"] <= meanLumaByStyle["classic"]+0.02 {
		t.Fatalf("expected borderless ryukyu luminance (%.4f) to exceed heri-bordered classic (%.4f)",
			meanLumaByStyle["ryukyu"], meanLumaByStyle["classic"])
	}
}

func TestTexTatamiSeamlessTileability(t *testing.T) {
	for _, style := range tttmiStyles {
		t.Run(style, func(t *testing.T) {
			m := tttmiSynthesize(tttmiOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 2,
				Tint:   "fresh",
				Wear:   0.3,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			if diff := tttmiSeamlessEdgeDiff(m.Height); diff > 0.08 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			if diff := tttmiSeamlessEdgeDiff(m.Roughness); diff > 0.08 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			if diff := tttmiSeamlessEdgeDiff(m.AO); diff > 0.08 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			if diff := tttmiSeamlessEdgeDiff(m.Normal); diff > 0.14 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, diff)
			}
			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexTatamiDeterminismAndSeedVariation(t *testing.T) {
	opts := tttmiOptions{
		Width:  64,
		Height: 64,
		Style:  "classic",
		Repeat: 2,
		Tint:   "aged",
		Wear:   0.35,
		Seed:   777,
	}
	m1 := tttmiSynthesize(opts)
	m2 := tttmiSynthesize(opts)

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
	m3 := tttmiSynthesize(optsDiffSeed)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different tatami albedo")
	}
}

func TestTexTatamiTintsAndWear(t *testing.T) {
	fresh := tttmiSynthesize(tttmiOptions{Width: 64, Height: 64, Style: "ryukyu", Repeat: 1, Tint: "fresh", Wear: 0.2, Seed: 42})
	charcoal := tttmiSynthesize(tttmiOptions{Width: 64, Height: 64, Style: "ryukyu", Repeat: 1, Tint: "charcoal", Wear: 0.2, Seed: 42})
	amber := tttmiSynthesize(tttmiOptions{Width: 64, Height: 64, Style: "ryukyu", Repeat: 1, Tint: "amber", Wear: 0.2, Seed: 42})

	if fresh.MeanLuminance <= charcoal.MeanLuminance+0.15 {
		t.Fatalf("expected fresh luminance (%.4f) > charcoal luminance (%.4f)", fresh.MeanLuminance, charcoal.MeanLuminance)
	}
	if bytes.Equal(fresh.Albedo.Pix, amber.Albedo.Pix) {
		t.Fatal("expected amber tint to differ from fresh tint")
	}

	lowWear := tttmiSynthesize(tttmiOptions{Width: 64, Height: 64, Style: "dojo", Repeat: 1, Tint: "fresh", Wear: 0.0, Seed: 42})
	highWear := tttmiSynthesize(tttmiOptions{Width: 64, Height: 64, Style: "dojo", Repeat: 1, Tint: "fresh", Wear: 0.9, Seed: 42})
	if bytes.Equal(lowWear.Albedo.Pix, highWear.Albedo.Pix) {
		t.Fatal("expected high wear to visibly modify dojo albedo")
	}
	if highWear.MeanRoughness >= lowWear.MeanRoughness {
		t.Fatalf("expected barefoot traffic wear to burnish dojo roughness: low=%.4f high=%.4f",
			lowWear.MeanRoughness, highWear.MeanRoughness)
	}
}

func TestTexTatamiOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "tatami_maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "tatami",
		"-o", outDir,
		"-style", "dojo",
		"-size", "32",
		"-repeat", "1",
		"-tint", "aged",
		"-wear", "0.4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=dojo") || !strings.Contains(stdout.String(), "tint=aged") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "floor.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "tatami",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "1",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "floor_albedo.png")); err != nil {
		t.Fatalf("expected floor_albedo.png: %v", err)
	}
}

func TestTexTatamiCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "tt")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "tatami", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "tatami", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "tatami", "-o", out, "-style", "bamboo", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "tatami", "-o", out, "-tint", "purple", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "tatami", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "tatami", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "tatami", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "tatami", "-o", out, "-repeat", "32", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "tatami", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "tatami", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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
