package texba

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

func TestTexBambooFloorCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	albedoByStyle := make(map[string][]byte, len(tbmbpStyles))

	for _, style := range tbmbpStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "bamboo_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "bamboofloor",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.3",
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 4 || doc.Seed != 101 || doc.Tint != "default" {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.92 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.10 || doc.MeanRoughness >= 0.95 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.20 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range paths {
				img := tbmbpReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if tbmbpImageStdDev(img) < 0.01 {
					t.Fatalf("%s appears nearly constant (stddev=%.6f)", p, tbmbpImageStdDev(img))
				}
			}

			raw, err := os.ReadFile(doc.Albedo)
			if err != nil {
				t.Fatalf("read albedo %s: %v", doc.Albedo, err)
			}
			albedoByStyle[style] = raw
		})
	}

	if bytes.Equal(albedoByStyle["plank"], albedoByStyle["parquet"]) ||
		bytes.Equal(albedoByStyle["plank"], albedoByStyle["woven"]) ||
		bytes.Equal(albedoByStyle["parquet"], albedoByStyle["woven"]) {
		t.Fatal("expected plank, parquet, and woven styles to produce distinct albedo textures")
	}
}

func TestTexBambooFloorSeamlessTileability(t *testing.T) {
	for _, style := range tbmbpStyles {
		t.Run(style, func(t *testing.T) {
			m := tbmbpSynthesize(tbmbpOptions{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: 5,
				Wear:   0.25,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			normalSeam := tbmbpSeamlessEdgeDiff(m.Normal)
			if normalSeam > 0.12 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.12", style, normalSeam)
			}
			heightSeam := tbmbpGraySeamlessEdgeDiff(m.Height)
			if heightSeam > 0.08 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, heightSeam)
			}
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexBambooFloorDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tbmbpStyles {
		opts := tbmbpOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.35,
			Seed:   777,
		}
		m1 := tbmbpSynthesize(opts)
		m2 := tbmbpSynthesize(opts)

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

		optsDiff := opts
		optsDiff.Seed = 778
		m3 := tbmbpSynthesize(optsDiff)
		if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
			t.Fatalf("style %s: expected different seed to produce different albedo", style)
		}
	}
}

func TestTexBambooFloorTintAndWear(t *testing.T) {
	_, redRGB, hasRed, err := tbmbpParseTint("#b83024")
	if err != nil || !hasRed {
		t.Fatalf("parse hex tint failed: err=%v has=%v", err, hasRed)
	}
	redMap := tbmbpSynthesize(tbmbpOptions{
		Style:   "plank",
		Width:   64,
		Height:  64,
		Repeat:  4,
		Tint:    "#b83024",
		TintRGB: redRGB,
		HasTint: true,
		Wear:    0.1,
		Seed:    42,
	})
	var sumR, sumG, sumB float64
	for i := 0; i < len(redMap.Albedo.Pix); i += 4 {
		sumR += float64(redMap.Albedo.Pix[i])
		sumG += float64(redMap.Albedo.Pix[i+1])
		sumB += float64(redMap.Albedo.Pix[i+2])
	}
	if sumR <= sumG*1.4 || sumR <= sumB*1.4 {
		t.Fatalf("red hex tint did not dominate R channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}

	_, sageRGB, hasSage, err := tbmbpParseTint("sage")
	if err != nil || !hasSage {
		t.Fatalf("parse named tint sage failed: err=%v has=%v", err, hasSage)
	}
	sageMap := tbmbpSynthesize(tbmbpOptions{
		Style:   "woven",
		Width:   64,
		Height:  64,
		Repeat:  4,
		Tint:    "sage",
		TintRGB: sageRGB,
		HasTint: true,
		Wear:    0.1,
		Seed:    42,
	})
	sumR, sumG, sumB = 0, 0, 0
	for i := 0; i < len(sageMap.Albedo.Pix); i += 4 {
		sumR += float64(sageMap.Albedo.Pix[i])
		sumG += float64(sageMap.Albedo.Pix[i+1])
		sumB += float64(sageMap.Albedo.Pix[i+2])
	}
	if sumG <= sumB*1.2 {
		t.Fatalf("sage tint did not boost G over B: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}

	cleanPlank := tbmbpSynthesize(tbmbpOptions{Style: "plank", Width: 64, Height: 64, Repeat: 4, Wear: 0.0, Seed: 42})
	wornPlank := tbmbpSynthesize(tbmbpOptions{Style: "plank", Width: 64, Height: 64, Repeat: 4, Wear: 0.9, Seed: 42})
	if wornPlank.MeanRoughness <= cleanPlank.MeanRoughness+0.04 {
		t.Fatalf("expected worn plank roughness (%.4f) > clean plank roughness (%.4f)", wornPlank.MeanRoughness, cleanPlank.MeanRoughness)
	}
	if wornPlank.MeanLuminance >= cleanPlank.MeanLuminance-0.02 {
		t.Fatalf("expected worn plank luminance (%.4f) < clean plank luminance (%.4f)", wornPlank.MeanLuminance, cleanPlank.MeanLuminance)
	}
}

func TestTexBambooFloorOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "bamboofloor",
		"-o", outDir,
		"-style", "parquet",
		"-size", "32",
		"-repeat", "4",
		"-tint", "carbonized",
		"-wear", "0.2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=parquet") || !strings.Contains(stdout.String(), "tint=carbonized") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	pngPath := filepath.Join(dir, "floor.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "bamboofloor",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "floor_albedo.png")); err != nil {
		t.Fatalf("expected floor_albedo.png: %v", err)
	}
}

func TestTexBambooFloorCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bamboo")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "bamboofloor", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "bamboofloor", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "bamboofloor", "-o", out, "-style", "marble", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "bamboofloor", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "bamboofloor", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "bamboofloor", "-o", out, "-repeat", "1", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "bamboofloor", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "bamboofloor", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "bamboofloor", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "bamboofloor", "-o", out, "-tint", "chartreuse-ish", "-json"}, ExitUsage},
		{"bad-hex-tint", []string{"gen", "tex", "bamboofloor", "-o", out, "-tint", "#zzzzzz", "-json"}, ExitUsage},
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

func tbmbpReadPNG(t *testing.T, path string) image.Image {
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

func tbmbpImageStdDev(img image.Image) float64 {
	b := img.Bounds()
	var sum, sumSq float64
	n := float64(b.Dx() * b.Dy())
	if n == 0 {
		return 0
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			v := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(bl)) / 65535.0
			sum += v
			sumSq += v * v
		}
	}
	mean := sum / n
	variance := sumSq/n - mean*mean
	if variance < 0 {
		return 0
	}
	return math.Sqrt(variance)
}

func tbmbpGraySeamlessEdgeDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		sum += math.Abs(float64(img.GrayAt(0, y).Y)-float64(img.GrayAt(w-1, y).Y)) / 255.0
		count++
	}
	for x := 0; x < w; x++ {
		sum += math.Abs(float64(img.GrayAt(x, 0).Y)-float64(img.GrayAt(x, h-1).Y)) / 255.0
		count++
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}
