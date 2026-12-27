package texsn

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

func tsndfReadNRGBA(t *testing.T, path string) *image.NRGBA {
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
	nrgba, ok := img.(*image.NRGBA)
	if !ok {
		b := img.Bounds()
		nrgba = image.NewNRGBA(b)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				nrgba.Set(x, y, img.At(x, y))
			}
		}
	}
	return nrgba
}

func TestTexSnowDriftAllStylesAndMaps(t *testing.T) {
	baseDir := t.TempDir()
	reports := make(map[string]tsndfReport, len(tsndfStyles))

	for _, style := range tsndfStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(baseDir, "snow_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "snow",
				"-o", outDir,
				"-mode", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.45",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc tsndfResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Style != style || doc.Size != 64 || doc.Repeat != 3 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc.tsndfReport)
			}
			if doc.MeanLuminance <= 0 || doc.MeanRoughness <= 0 || doc.MeanHeight <= 0 || doc.MeanAO <= 0 {
				t.Fatalf("expected positive PBR metrics, got %+v", doc.tsndfReport)
			}

			expectedFiles := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, gotPath := range expectedFiles {
				wantPath := filepath.Join(outDir, name)
				if gotPath != wantPath {
					t.Fatalf("%s path = %q, want %q", name, gotPath, wantPath)
				}
				img := tsndfReadNRGBA(t, gotPath)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", name, img.Bounds())
				}
				switch name {
				case "normal.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i+2] < 128 {
							t.Fatalf("style %s normal map has non-positive Z: B=%d", style, img.Pix[i+2])
						}
					}
				case "roughness.png", "ao.png", "height.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
							t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
						}
					}
				}
			}

			reports[style] = doc.tsndfReport
		})
	}

	// Physical contrast assertions across styles:
	// Powder snowdrifts should be brighter than trodden slush.
	if reports["windblown"].MeanLuminance <= reports["trodden-slush"].MeanLuminance+0.20 {
		t.Fatalf("expected windblown luminance (%.4f) > trodden-slush (%.4f) + 0.20",
			reports["windblown"].MeanLuminance, reports["trodden-slush"].MeanLuminance)
	}
	// Crust snowpack should be brighter than trodden slush.
	if reports["crust"].MeanLuminance <= reports["trodden-slush"].MeanLuminance+0.15 {
		t.Fatalf("expected crust luminance (%.4f) > trodden-slush (%.4f) + 0.15",
			reports["crust"].MeanLuminance, reports["trodden-slush"].MeanLuminance)
	}
	// Soft powder snow should be rougher on average than glazed crust or wet slush.
	if reports["windblown"].MeanRoughness <= reports["crust"].MeanRoughness+0.10 {
		t.Fatalf("expected windblown roughness (%.4f) > crust (%.4f) + 0.10",
			reports["windblown"].MeanRoughness, reports["crust"].MeanRoughness)
	}
	if reports["windblown"].MeanRoughness <= reports["trodden-slush"].MeanRoughness+0.10 {
		t.Fatalf("expected windblown roughness (%.4f) > trodden-slush (%.4f) + 0.10",
			reports["windblown"].MeanRoughness, reports["trodden-slush"].MeanRoughness)
	}

	// Verify human-readable text output mode.
	textDir := filepath.Join(baseDir, "text_out")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "snow",
		"-o", textDir,
		"-mode", "crust",
		"-size", "32",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) || !strings.Contains(stdout.String(), "mode=crust") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexSnowDriftDeterminismAndSeamless(t *testing.T) {
	baseDir := t.TempDir()
	dirA := filepath.Join(baseDir, "run_a")
	dirB := filepath.Join(baseDir, "run_b")
	dirC := filepath.Join(baseDir, "run_c")

	for _, tc := range []struct {
		dir  string
		seed string
	}{
		{dirA, "77"},
		{dirB, "77"},
		{dirC, "78"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "snow",
			"-o", tc.dir,
			"-mode", "windblown",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.4",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed=%s exit=%d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		aBytes, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A/%s: %v", name, err)
		}
		bBytes, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B/%s: %v", name, err)
		}
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("%s is not byte-identical across identical runs", name)
		}
	}

	aAlbedo, err := os.ReadFile(filepath.Join(dirA, "albedo.png"))
	if err != nil {
		t.Fatalf("read A/albedo.png: %v", err)
	}
	cAlbedo, err := os.ReadFile(filepath.Join(dirC, "albedo.png"))
	if err != nil {
		t.Fatalf("read C/albedo.png: %v", err)
	}
	if bytes.Equal(aAlbedo, cAlbedo) {
		t.Fatal("expected different seeds to produce different albedo maps")
	}

	// Check seamless tileability across all 3 styles with odd repeat count.
	for _, style := range tsndfStyles {
		maps, err := tsndfSynthesize(tsndfOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 3,
			Wear:   0.5,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("tsndfSynthesize(%s): %v", style, err)
		}
		if maps.seamlessEdgeDiff > 0.06 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f exceeds 0.06", style, maps.seamlessEdgeDiff)
		}
		normalSeam := tsndfSeamlessEdgeDiff(maps.normal)
		if normalSeam > 0.10 {
			t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f exceeds 0.10", style, normalSeam)
		}
		heightSeam := tsndfSeamlessEdgeDiff(maps.height)
		if heightSeam > 0.06 {
			t.Fatalf("style %s: height seamlessEdgeDiff=%.4f exceeds 0.06", style, heightSeam)
		}
	}
}

func TestTexSnowDriftWearAndTintVariations(t *testing.T) {
	// Wear variation in slush should darken snowpack and increase low-roughness meltwater fraction.
	lowWear, err := tsndfSynthesize(tsndfOptions{
		Style:  "trodden-slush",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.05,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("lowWear: %v", err)
	}
	highWear, err := tsndfSynthesize(tsndfOptions{
		Style:  "trodden-slush",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.95,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("highWear: %v", err)
	}
	if highWear.meanLuminance >= lowWear.meanLuminance-0.05 {
		t.Fatalf("expected high wear trodden-slush luminance (%.4f) < low wear (%.4f) - 0.05",
			highWear.meanLuminance, lowWear.meanLuminance)
	}
	if highWear.glazeFraction <= lowWear.glazeFraction+0.05 {
		t.Fatalf("expected high wear trodden-slush glazeFraction (%.4f) > low wear (%.4f) + 0.05",
			highWear.glazeFraction, lowWear.glazeFraction)
	}

	// Tint variation via CLI with warm rose tint vs cool blue tint.
	dir := t.TempDir()
	warmDir := filepath.Join(dir, "warm")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "snow",
		"-o", warmDir,
		"-mode", "windblown",
		"-size", "32",
		"-tint", "#f8a",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("tinted run exit=%d stderr=%s", code, stderr.String())
	}
	var doc tsndfResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal tinted json: %v", err)
	}
	if doc.Tint != "#FF88AA" {
		t.Fatalf("expected normalized tint #FF88AA, got %q", doc.Tint)
	}

	warmImg := tsndfReadNRGBA(t, doc.Albedo)
	var sumR, sumG, sumB float64
	for i := 0; i < len(warmImg.Pix); i += 4 {
		sumR += float64(warmImg.Pix[i])
		sumG += float64(warmImg.Pix[i+1])
		sumB += float64(warmImg.Pix[i+2])
	}
	if sumR <= sumG*1.08 {
		t.Fatalf("expected warm rose tint to lift R over G: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}
}

func TestTexSnowDriftCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "snow", "-mode", "windblown"}},
		{"positional arg", []string{"gen", "tex", "snow", "-mode", "windblown", "-o", dir, "extra"}},
		{"invalid style", []string{"gen", "tex", "snow", "-o", dir, "-mode", "lava"}},
		{"size too small", []string{"gen", "tex", "snow", "-mode", "windblown", "-o", dir, "-size", "8"}},
		{"size too large", []string{"gen", "tex", "snow", "-mode", "windblown", "-o", dir, "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "snow", "-mode", "windblown", "-o", dir, "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "snow", "-mode", "windblown", "-o", dir, "-repeat", "64"}},
		{"wear negative", []string{"gen", "tex", "snow", "-mode", "windblown", "-o", dir, "-wear", "-0.1"}},
		{"wear above one", []string{"gen", "tex", "snow", "-mode", "windblown", "-o", dir, "-wear", "1.5"}},
		{"invalid tint", []string{"gen", "tex", "snow", "-mode", "windblown", "-o", dir, "-tint", "not-a-hex"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: exit=%d, want %d; stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}

	// Verify -json failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "tex", "snow", "-o", dir, "-mode", "invalid", "-json"}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json usage error exit=%d, want %d", code, ExitUsage)
	}
	var errDoc struct {
		OK      bool   `json:"ok"`
		Command string `json:"command"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal json error: %v\nraw=%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "gen" || errDoc.Error == "" {
		t.Fatalf("unexpected json error envelope: %+v", errDoc)
	}
}
