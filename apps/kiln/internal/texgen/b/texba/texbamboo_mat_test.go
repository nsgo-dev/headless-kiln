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

func TestTexBambooMatAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		wantRoughMin float64
		wantRoughMax float64
		wantLumaMin  float64
		wantLumaMax  float64
	}{
		{
			name:         "woven-mat",
			wantRoughMin: 0.30,
			wantRoughMax: 0.72,
			wantLumaMin:  0.25,
			wantLumaMax:  0.75,
		},
		{
			name:         "charred",
			wantRoughMin: 0.30,
			wantRoughMax: 0.65,
			wantLumaMin:  0.04,
			wantLumaMax:  0.30,
		},
		{
			name:         "reed",
			wantRoughMin: 0.78,
			wantRoughMax: 0.98,
			wantLumaMin:  0.20,
			wantLumaMax:  0.72,
		},
	}

	meanLuma := make(map[string]float64, len(styles))
	meanRough := make(map[string]float64, len(styles))

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outDir := filepath.Join(dir, tc.name)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "bamboo",
				"-o", outDir,
				"-style", tc.name,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.2",
				"-seed", "101",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen tex bamboo %s exit=%d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc tbmbmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tc.name ||
				doc.Size != 64 || doc.Repeat != 3 || doc.Seed != 101 || doc.OutDir != outDir {
				t.Fatalf("unexpected JSON doc: %+v", doc)
			}
			if doc.MeanRoughness < tc.wantRoughMin || doc.MeanRoughness > tc.wantRoughMax {
				t.Fatalf("%s mean roughness %.4f out of [%g, %g]", tc.name, doc.MeanRoughness, tc.wantRoughMin, tc.wantRoughMax)
			}
			if doc.MeanLuminance < tc.wantLumaMin || doc.MeanLuminance > tc.wantLumaMax {
				t.Fatalf("%s mean luminance %.4f out of [%g, %g]", tc.name, doc.MeanLuminance, tc.wantLumaMin, tc.wantLumaMax)
			}
			if doc.MeanHeight <= 0.10 || doc.MeanHeight >= 0.95 {
				t.Fatalf("%s unexpected mean height %.4f", tc.name, doc.MeanHeight)
			}
			if doc.MeanAO <= 0.20 || doc.MeanAO >= 0.99 {
				t.Fatalf("%s unexpected mean ao %.4f", tc.name, doc.MeanAO)
			}
			if doc.ContrastStdDev <= 0.02 {
				t.Fatalf("%s contrast too flat: %.4f", tc.name, doc.ContrastStdDev)
			}

			meanLuma[tc.name] = doc.MeanLuminance
			meanRough[tc.name] = doc.MeanRoughness

			expectedFiles := []string{
				filepath.Join(outDir, "albedo.png"),
				filepath.Join(outDir, "normal.png"),
				filepath.Join(outDir, "roughness.png"),
				filepath.Join(outDir, "ao.png"),
				filepath.Join(outDir, "height.png"),
			}
			if doc.Albedo != expectedFiles[0] || doc.Normal != expectedFiles[1] ||
				doc.Roughness != expectedFiles[2] || doc.AO != expectedFiles[3] || doc.Height != expectedFiles[4] {
				t.Fatalf("%s unexpected output paths in JSON: %+v", tc.name, doc)
			}

			for _, p := range expectedFiles {
				img := tbmbmReadNRGBA(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
			}

			// Verify grayscale maps have R==G==B and A==255.
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := tbmbmReadNRGBA(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] || img.Pix[i+3] != 255 {
						t.Fatalf("%s non-grayscale pixel (%d,%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3])
					}
				}
			}

			// Verify tangent-space normal map points outward (+Z > 0) and has non-trivial relief.
			nImg := tbmbmReadNRGBA(t, doc.Normal)
			nonFlat := 0
			for i := 0; i < len(nImg.Pix); i += 4 {
				if nImg.Pix[i+2] < 128 {
					t.Fatalf("%s normal Z < 0 (blue=%d)", tc.name, nImg.Pix[i+2])
				}
				if nImg.Pix[i] != 128 || nImg.Pix[i+1] != 128 {
					nonFlat++
				}
			}
			if nonFlat == 0 {
				t.Fatalf("%s normal map is completely flat", tc.name)
			}
		})
	}

	if meanLuma["charred"] >= meanLuma["woven-mat"] {
		t.Fatalf("expected charred luminance (%.4f) < woven-mat luminance (%.4f)", meanLuma["charred"], meanLuma["woven-mat"])
	}
	if meanRough["reed"] <= meanRough["woven-mat"]+0.15 {
		t.Fatalf("expected reed roughness (%.4f) clearly higher than woven-mat (%.4f)", meanRough["reed"], meanRough["woven-mat"])
	}
}

func TestTexBambooMatExactToroidalPeriodicity(t *testing.T) {
	for _, style := range []tbmbmStyle{tbmbmStyleWoven, tbmbmStyleCharred, tbmbmStyleReed} {
		for _, repeat := range []int{1, 2, 3} {
			opts := tbmbmOptions{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: repeat,
				Wear:   0.35,
				Seed:   77,
			}
			for _, uv := range [][2]float64{{0.0, 0.25}, {0.37, 0.0}, {0.13, 0.89}, {0.5, 0.5}} {
				a := tbmbmEvalStyle(uv[0], uv[1], opts)
				b := tbmbmEvalStyle(uv[0]+1.0, uv[1], opts)
				c := tbmbmEvalStyle(uv[0], uv[1]+1.0, opts)
				tbmbmAssertSampleClose(t, string(style)+"/u+1", a, b)
				tbmbmAssertSampleClose(t, string(style)+"/v+1", a, c)
			}
		}
	}
}

func TestTexBambooMatDeterminismAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, run := range []struct {
		out  string
		seed string
	}{
		{dirA, "42"},
		{dirB, "42"},
		{dirC, "99"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "bamboo",
			"-o", run.out,
			"-style", "woven-mat",
			"-size", "48",
			"-repeat", "2",
			"-seed", run.seed,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("gen tex bamboo failed: %d %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), run.out) || !strings.Contains(stdout.String(), "style=woven-mat") {
			t.Fatalf("unexpected text output: %q", stdout.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		rawA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatal(err)
		}
		rawB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(rawA, rawB) {
			t.Fatalf("%s differs for identical seed", name)
		}
	}

	albedoA, _ := os.ReadFile(filepath.Join(dirA, "albedo.png"))
	albedoC, _ := os.ReadFile(filepath.Join(dirC, "albedo.png"))
	if bytes.Equal(albedoA, albedoC) {
		t.Fatal("different seeds produced identical albedo.png")
	}
}

func TestTexBambooMatWearAndTintVariations(t *testing.T) {
	// Higher wear increases roughness on woven and charred bamboo.
	for _, style := range []tbmbmStyle{tbmbmStyleWoven, tbmbmStyleCharred} {
		_, fresh := tbmbmSynthesize(tbmbmOptions{Style: style, Width: 64, Height: 64, Repeat: 3, Wear: 0.0, Seed: 42})
		_, worn := tbmbmSynthesize(tbmbmOptions{Style: style, Width: 64, Height: 64, Repeat: 3, Wear: 1.0, Seed: 42})
		if worn.MeanRoughness <= fresh.MeanRoughness+0.02 {
			t.Fatalf("%s: expected worn roughness (%.4f) > fresh roughness (%.4f)", style, worn.MeanRoughness, fresh.MeanRoughness)
		}
	}

	// Hex tint override shifts dominant channel as requested.
	dir := t.TempDir()
	outDir := filepath.Join(dir, "tinted")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "bamboo",
		"-o", outDir,
		"-style", "woven-mat",
		"-size", "48",
		"-tint", "#22a855",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("tinted run exit=%d stderr=%s", code, stderr.String())
	}
	var doc tbmbmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.Tint != "#22a855" {
		t.Fatalf("expected tint #22a855, got %q", doc.Tint)
	}

	img := tbmbmReadNRGBA(t, doc.Albedo)
	var sumR, sumG, sumB float64
	for i := 0; i < len(img.Pix); i += 4 {
		sumR += float64(img.Pix[i])
		sumG += float64(img.Pix[i+1])
		sumB += float64(img.Pix[i+2])
	}
	if sumG <= sumR || sumG <= sumB {
		t.Fatalf("green hex tint did not make G dominant: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}
}

func TestTexBambooMatUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "err")

	cases := [][]string{
		{"gen", "tex", "bamboo", "-style", "woven-mat"},
		{"gen", "tex", "bamboo", "-style", "woven-mat", "-o", outDir, "extra-arg"},
		{"gen", "tex", "bamboo", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "bamboo", "-style", "woven-mat", "-o", outDir, "-size", "8"},
		{"gen", "tex", "bamboo", "-style", "woven-mat", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "bamboo", "-style", "woven-mat", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "bamboo", "-style", "woven-mat", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "bamboo", "-style", "woven-mat", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "bamboo", "-style", "woven-mat", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "bamboo", "-style", "woven-mat", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "bamboo", "-style", "woven-mat", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tbmbmReadNRGBA(t *testing.T, path string) *image.NRGBA {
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
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba
	}
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.Set(x-b.Min.X, y-b.Min.Y, img.At(x, y))
		}
	}
	return dst
}

func tbmbmAssertSampleClose(t *testing.T, label string, a, b tbmbmSample) {
	t.Helper()
	const eps = 1e-9
	if math.Abs(a.albedo.r-b.albedo.r) > eps ||
		math.Abs(a.albedo.g-b.albedo.g) > eps ||
		math.Abs(a.albedo.b-b.albedo.b) > eps ||
		math.Abs(a.height-b.height) > eps ||
		math.Abs(a.roughness-b.roughness) > eps ||
		math.Abs(a.creviceAO-b.creviceAO) > eps {
		t.Fatalf("%s periodicity mismatch: a=%+v b=%+v", label, a, b)
	}
}
