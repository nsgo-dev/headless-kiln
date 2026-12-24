package texsc

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSciFiPresetsAndMetrics(t *testing.T) {
	lumaByPreset := make(map[string]float64, len(txsfPresetNames))
	metalByPreset := make(map[string]float64, len(txsfPresetNames))

	for _, preset := range txsfPresetNames {
		t.Run(preset, func(t *testing.T) {
			maps, err := txsfSynthesize(txsfConfig{
				Preset:   preset,
				Width:    64,
				Height:   64,
				Panels:   4,
				Bevel:    0.04,
				Emissive: true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("txsfSynthesize(%s): %v", preset, err)
			}
			if maps.albedo.Bounds().Dx() != 64 || maps.albedo.Bounds().Dy() != 64 {
				t.Fatalf("unexpected albedo bounds: %v", maps.albedo.Bounds())
			}
			if maps.normal.Bounds().Dx() != 64 || maps.roughness.Bounds().Dx() != 64 ||
				maps.metallic.Bounds().Dx() != 64 || maps.height.Bounds().Dx() != 64 ||
				maps.ao.Bounds().Dx() != 64 || maps.emissive == nil {
				t.Fatalf("missing or mis-sized PBR maps for preset %s", preset)
			}
			if maps.report.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("preset %s seamlessEdgeDiff=%.4f exceeds threshold 0.12", preset, maps.report.SeamlessEdgeDiff)
			}
			if maps.report.MeanLuminance <= 0.02 || maps.report.MeanLuminance >= 0.98 {
				t.Fatalf("preset %s meanLuminance=%.4f out of plausible range", preset, maps.report.MeanLuminance)
			}
			if preset == "cyber" && maps.report.EmissiveFraction <= 0.001 {
				t.Fatalf("cyber preset expected non-zero emissive fraction, got %.4f", maps.report.EmissiveFraction)
			}
			if preset == "corridor" && maps.report.EmissiveFraction <= 0.001 {
				t.Fatalf("corridor preset expected non-zero emissive fraction, got %.4f", maps.report.EmissiveFraction)
			}

			// Verify height map has real relief variation (seams + panels).
			var minH, maxH uint8 = 255, 0
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					v := maps.height.GrayAt(x, y).Y
					if v < minH {
						minH = v
					}
					if v > maxH {
						maxH = v
					}
				}
			}
			if maxH-minH < 60 {
				t.Fatalf("preset %s height contrast too flat: min=%d max=%d", preset, minH, maxH)
			}

			lumaByPreset[preset] = maps.report.MeanLuminance
			metalByPreset[preset] = maps.report.MeanMetallic
		})
	}

	if lumaByPreset["corridor"] <= lumaByPreset["bulkhead"] {
		t.Fatalf("expected corridor (%.4f) to be brighter than bulkhead (%.4f)", lumaByPreset["corridor"], lumaByPreset["bulkhead"])
	}
	if metalByPreset["corridor"] >= metalByPreset["hull"] {
		t.Fatalf("expected corridor (%.4f) to be less metallic than hull (%.4f)", metalByPreset["corridor"], metalByPreset["hull"])
	}
}

func TestTexSciFiDeterminismAndSeedVariation(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "run1")
	dir2 := filepath.Join(t.TempDir(), "run2")
	dir3 := filepath.Join(t.TempDir(), "run3")

	cfg := txsfConfig{
		Preset:   "hull",
		Width:    64,
		Height:   64,
		Panels:   4,
		Bevel:    0.035,
		Wear:     0.35,
		WearSet:  true,
		Emissive: true,
		Seed:     1337,
	}

	r1, err := txsfGenerateFiles(dir1, cfg)
	if err != nil {
		t.Fatalf("run1: %v", err)
	}
	r2, err := txsfGenerateFiles(dir2, cfg)
	if err != nil {
		t.Fatalf("run2: %v", err)
	}

	for _, pair := range [][2]string{
		{r1.Maps.Albedo, r2.Maps.Albedo},
		{r1.Maps.Normal, r2.Maps.Normal},
		{r1.Maps.Roughness, r2.Maps.Roughness},
		{r1.Maps.Metallic, r2.Maps.Metallic},
		{r1.Maps.Height, r2.Maps.Height},
		{r1.Maps.AO, r2.Maps.AO},
		{r1.Maps.Emissive, r2.Maps.Emissive},
	} {
		b1, err := os.ReadFile(pair[0])
		if err != nil {
			t.Fatalf("read %s: %v", pair[0], err)
		}
		b2, err := os.ReadFile(pair[1])
		if err != nil {
			t.Fatalf("read %s: %v", pair[1], err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("non-deterministic output between %s and %s", pair[0], pair[1])
		}
	}

	cfg.Seed = 9999
	r3, err := txsfGenerateFiles(dir3, cfg)
	if err != nil {
		t.Fatalf("run3: %v", err)
	}
	a1, _ := os.ReadFile(r1.Maps.Albedo)
	a3, _ := os.ReadFile(r3.Maps.Albedo)
	if bytes.Equal(a1, a3) {
		t.Fatalf("expected different seeds to produce different albedo textures")
	}
}

func TestTexSciFiCLIDirectoryAndJSON(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "scifi_bulkhead")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "scifi",
		"-o", outDir,
		"-preset", "bulkhead",
		"-size", "64",
		"-panels", "3",
		"-bevel", "0.04",
		"-wear", "0.45",
		"-emissive=true",
		"-seed", "77",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s stdout=%s", code, ExitOK, stderr.String(), stdout.String())
	}

	var doc struct {
		OK               bool        `json:"ok"`
		Command          string      `json:"command"`
		Out              string      `json:"out"`
		Preset           string      `json:"preset"`
		Size             int         `json:"size"`
		Panels           int         `json:"panels"`
		Bevel            float64     `json:"bevel"`
		Wear             float64     `json:"wear"`
		Emissive         bool        `json:"emissive"`
		Seed             int64       `json:"seed"`
		Maps             txsfOutputs `json:"maps"`
		SeamlessEdgeDiff float64     `json:"seamlessEdgeDiff"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected JSON envelope: %+v", doc)
	}
	if doc.Preset != "bulkhead" || doc.Size != 64 || doc.Panels != 3 || doc.Seed != 77 || !doc.Emissive {
		t.Fatalf("unexpected report fields: %+v", doc)
	}

	for _, p := range []string{
		doc.Maps.Albedo,
		doc.Maps.Normal,
		doc.Maps.Roughness,
		doc.Maps.Metallic,
		doc.Maps.Height,
		doc.Maps.AO,
		doc.Maps.Emissive,
	} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("decode PNG %s: %v", p, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
		}
	}
}

func TestTexSciFiCLIPrefixAndNoEmissive(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "deck_plate.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "scifi",
		"-o", outFile,
		"-preset", "deck",
		"-size", "64",
		"-panels", "4",
		"-emissive=false",
		"-seed", "12",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s stdout=%s", code, ExitOK, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "preset=deck") {
		t.Fatalf("expected human-readable summary on stdout, got: %q", stdout.String())
	}

	stem := strings.TrimSuffix(outFile, ".png")
	for _, p := range []string{
		outFile,
		stem + "_normal.png",
		stem + "_roughness.png",
		stem + "_metallic.png",
		stem + "_height.png",
		stem + "_ao.png",
	} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected output file %s: %v", p, err)
		}
	}
	if _, err := os.Stat(stem + "_emissive.png"); !os.IsNotExist(err) {
		t.Fatalf("expected no emissive PNG when -emissive=false")
	}
}

func TestTexSciFiCLIValidationErrors(t *testing.T) {
	tmp := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "scifi"}},
		{"unknown preset", []string{"gen", "tex", "scifi", "-o", tmp, "-preset", "wood"}},
		{"size too small", []string{"gen", "tex", "scifi", "-o", tmp, "-size", "16"}},
		{"panels zero", []string{"gen", "tex", "scifi", "-o", tmp, "-panels", "0"}},
		{"bevel negative", []string{"gen", "tex", "scifi", "-o", tmp, "-bevel", "-0.1"}},
		{"wear over one", []string{"gen", "tex", "scifi", "-o", tmp, "-wear", "1.5"}},
		{"extra positional", []string{"gen", "tex", "scifi", "-o", tmp, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("Run(%v) exit=%d, want %d; stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
