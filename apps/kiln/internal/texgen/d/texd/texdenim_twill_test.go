package texd

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexDenimTwillAllStylesAndPBRMaps(t *testing.T) {
	meanLuma := make(map[string]float64, len(tdnmtStyleOrder))
	meanRough := make(map[string]float64, len(tdnmtStyleOrder))

	for _, style := range tdnmtStyleOrder {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "denim",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.35",
				"-seed", "42",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tdnmtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Style != style || doc.Size != 64 || doc.Repeat != 2 || doc.Seed != 42 {
				t.Fatalf("unexpected metadata: %+v", doc)
			}
			if doc.MeanRoughness < 0.72 || doc.MeanRoughness > 0.97 {
				t.Fatalf("style %s: meanRoughness=%.4f out of matte denim range [0.72, 0.97]", style, doc.MeanRoughness)
			}
			if doc.MeanAO < 0.35 || doc.MeanAO > 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of range [0.35, 0.99]", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.14", style, doc.SeamlessEdgeDiff)
			}

			meanLuma[style] = doc.MeanLuminance
			meanRough[style] = doc.MeanRoughness

			wantFiles := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, path := range wantFiles {
				if filepath.Base(path) != name {
					t.Fatalf("expected %s, got %s", name, path)
				}
				f, err := os.Open(path)
				if err != nil {
					t.Fatalf("open %s: %v", path, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s: %v", path, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds=%v, want 64x64", path, img.Bounds())
				}
			}

			// Verify tangent-space normals point outward (+Z >= 0) and have real relief.
			nImg := clikittest.ReadNRGBA(t, doc.Normal)
			nonFlat := 0
			for i := 0; i < len(nImg.Pix); i += 4 {
				if nImg.Pix[i+2] < 128 {
					t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, nImg.Pix[i+2], i/4)
				}
				if nImg.Pix[i] != 128 || nImg.Pix[i+1] != 128 {
					nonFlat++
				}
			}
			if nonFlat == 0 {
				t.Fatalf("style %s: normal map is completely flat", style)
			}
		})
	}

	if meanLuma["stonewash"] <= meanLuma["indigo"] {
		t.Fatalf("expected stonewash luminance (%.4f) > indigo luminance (%.4f)", meanLuma["stonewash"], meanLuma["indigo"])
	}
	if meanLuma["indigo"] <= meanLuma["charcoal"] {
		t.Fatalf("expected indigo luminance (%.4f) > charcoal luminance (%.4f)", meanLuma["indigo"], meanLuma["charcoal"])
	}
	if meanRough["charcoal"] <= meanRough["indigo"] {
		t.Fatalf("expected heavy charcoal roughness (%.4f) > indigo roughness (%.4f)", meanRough["charcoal"], meanRough["indigo"])
	}
}

func TestTexDenimTwillDeterminismAndSeamlessness(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "run1")
	dir2 := filepath.Join(t.TempDir(), "run2")
	dir3 := filepath.Join(t.TempDir(), "run3")

	tdnmtRunCLI := func(outDir, seed string) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "denim",
			"-o", outDir,
			"-style", "stonewash",
			"-size", "64",
			"-repeat", "2",
			"-wear", "0.5",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("gen tex denim failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=stonewash") || !strings.Contains(stdout.String(), "repeat=2") {
			t.Fatalf("unexpected text stdout: %q", stdout.String())
		}
	}

	tdnmtRunCLI(dir1, "77")
	tdnmtRunCLI(dir2, "77")
	tdnmtRunCLI(dir3, "88")

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		a, err := os.ReadFile(filepath.Join(dir1, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		b, err := os.ReadFile(filepath.Join(dir2, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("non-deterministic output for %s", name)
		}
	}

	a1, _ := os.ReadFile(filepath.Join(dir1, "albedo.png"))
	a3, _ := os.ReadFile(filepath.Join(dir3, "albedo.png"))
	if bytes.Equal(a1, a3) {
		t.Fatal("expected different seeds to produce different albedo PNG bytes")
	}

	// Verify seamless tiling at 128x128 across all styles.
	for _, style := range tdnmtStyleOrder {
		maps := tdnmtSynthesize(tdnmtOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 4,
			Wear:   0.4,
			Seed:   19,
		}, tdnmtStyles[style])
		if maps.SeamlessEdgeDiff > 0.12 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.12", style, maps.SeamlessEdgeDiff)
		}
		normalSeam := tdnmtSeamlessEdgeDiff(maps.Normal)
		if normalSeam > 0.22 {
			t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.22", style, normalSeam)
		}
	}
}

func TestTexDenimTwillWearAndTintVariations(t *testing.T) {
	// Wear variation: higher wear fades warp ridges and increases mean luminance.
	lowWear := tdnmtSynthesize(tdnmtOptions{
		Style:  "stonewash",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   0.0,
		Seed:   42,
	}, tdnmtStyles["stonewash"])
	highWear := tdnmtSynthesize(tdnmtOptions{
		Style:  "stonewash",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   1.0,
		Seed:   42,
	}, tdnmtStyles["stonewash"])
	if highWear.MeanLuminance <= lowWear.MeanLuminance+0.02 {
		t.Fatalf("expected high wear luminance (%.4f) > low wear luminance (%.4f) + 0.02",
			highWear.MeanLuminance, lowWear.MeanLuminance)
	}
	if bytes.Equal(lowWear.Albedo.Pix, highWear.Albedo.Pix) {
		t.Fatal("expected wear=1.0 to differ from wear=0.0")
	}

	// Tint variation via CLI: warm crimson tint should make R dominate B.
	outDir := filepath.Join(t.TempDir(), "tinted")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "denim",
		"-o", outDir,
		"-style", "indigo",
		"-size", "64",
		"-repeat", "2",
		"-tint", "#9A2233",
		"-wear", "0.15",
		"-seed", "42",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("tinted run failed: exit=%d stderr=%s", code, stderr.String())
	}
	var doc tdnmtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal tinted json: %v", err)
	}
	if doc.Tint != "#9a2233" {
		t.Fatalf("expected normalized tint #9a2233, got %q", doc.Tint)
	}
	albedo := clikittest.ReadNRGBA(t, doc.Albedo)
	var sumR, sumB float64
	for i := 0; i < len(albedo.Pix); i += 4 {
		sumR += float64(albedo.Pix[i])
		sumB += float64(albedo.Pix[i+2])
	}
	if sumR <= sumB*1.35 {
		t.Fatalf("expected crimson -tint to make R (%.0f) dominate B (%.0f)", sumR, sumB)
	}
}

func TestTexDenimTwillCLIUsageErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "err")

	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "denim", "-style", "indigo", "-json"}},
		{"positional-arg", []string{"gen", "tex", "denim", "-style", "indigo", "-o", outDir, "extra", "-json"}},
		{"unknown-style", []string{"gen", "tex", "denim", "-o", outDir, "-style", "corduroy", "-json"}},
		{"size-too-small", []string{"gen", "tex", "denim", "-style", "indigo", "-o", outDir, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "denim", "-style", "indigo", "-o", outDir, "-size", "8192", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "denim", "-style", "indigo", "-o", outDir, "-repeat", "0", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "denim", "-style", "indigo", "-o", outDir, "-repeat", "99", "-json"}},
		{"wear-negative", []string{"gen", "tex", "denim", "-style", "indigo", "-o", outDir, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "denim", "-style", "indigo", "-o", outDir, "-wear", "1.5", "-json"}},
		{"invalid-tint-short", []string{"gen", "tex", "denim", "-style", "indigo", "-o", outDir, "-tint", "#123", "-json"}},
		{"invalid-tint-chars", []string{"gen", "tex", "denim", "-style", "indigo", "-o", outDir, "-tint", "#ZZZZZZ", "-json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d want %d (stderr=%s stdout=%s)", tc.name, code, ExitUsage, stderr.String(), stdout.String())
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
