package texd

import (
	"bytes"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexDiamondPresetsAndMaps(t *testing.T) {
	dir := t.TempDir()
	presets := txdmListPresets()
	if len(presets) != 6 {
		t.Fatalf("expected 6 presets, got %d: %v", len(presets), presets)
	}

	reports := make(map[string]txdmReport, len(presets))
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPrefix := filepath.Join(dir, "plate_"+preset)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "diamond",
				"-o", outPrefix,
				"-preset", preset,
				"-size", "64",
				"-cells", "4",
				"-wear", "0.5",
				"-relief", "1.1",
				"-seed", "123",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit=%d, want %d; stderr=%s stdout=%s", code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK      bool   `json:"ok"`
				Command string `json:"command"`
				txdmReport
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Preset != preset || doc.Size != 64 || doc.Cells != 4 || doc.Seed != 123 {
				t.Fatalf("unexpected report parameters: %+v", doc.txdmReport)
			}
			if doc.LugCoverage <= 0.05 || doc.LugCoverage >= 0.90 {
				t.Fatalf("unexpected lug coverage for %s: %.4f", preset, doc.LugCoverage)
			}
			if doc.SeamlessEdgeDiff > 0.05 {
				t.Fatalf("preset %s seam diff too high: %.4f", preset, doc.SeamlessEdgeDiff)
			}

			mapPaths := []string{
				doc.Maps.Albedo,
				doc.Maps.Normal,
				doc.Maps.Roughness,
				doc.Maps.Metallic,
				doc.Maps.Height,
				doc.Maps.AO,
			}
			for _, p := range mapPaths {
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
			}
			reports[preset] = doc.txdmReport
		})
	}

	// Verify physically distinct preset characteristics.
	if reports["rubber"].MeanMetallic > 0.01 {
		t.Fatalf("rubber should be non-metallic, got %.4f", reports["rubber"].MeanMetallic)
	}
	if reports["rubber"].MeanRoughness < 0.70 {
		t.Fatalf("rubber should be matte/high-roughness, got %.4f", reports["rubber"].MeanRoughness)
	}
	if reports["aluminum"].MeanMetallic < 0.85 {
		t.Fatalf("aluminum should be highly metallic, got %.4f", reports["aluminum"].MeanMetallic)
	}
	if reports["aluminum"].MeanLuminance <= reports["steel"].MeanLuminance {
		t.Fatalf("aluminum (%.4f) should be brighter than dark carbon steel (%.4f)",
			reports["aluminum"].MeanLuminance, reports["steel"].MeanLuminance)
	}
	if reports["rusted"].MeanRoughness <= reports["aluminum"].MeanRoughness {
		t.Fatalf("rusted (%.4f) should be rougher than aluminum (%.4f)",
			reports["rusted"].MeanRoughness, reports["aluminum"].MeanRoughness)
	}
	if reports["painted"].MeanMetallic >= reports["aluminum"].MeanMetallic {
		t.Fatalf("painted (%.4f) should have lower mean metallic than bare aluminum (%.4f)",
			reports["painted"].MeanMetallic, reports["aluminum"].MeanMetallic)
	}
}

func TestTexDiamondDeterminismAndSeed(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "runA.png")
	outB := filepath.Join(dir, "runB.png")
	outC := filepath.Join(dir, "runC.png")

	run := func(out string, seed string) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "diamond",
			"-o", out,
			"-preset", "rusted",
			"-size", "48",
			"-cells", "3",
			"-wear", "0.6",
			"-relief", "1.2",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(%s) failed: exit=%d stderr=%s", out, code, stderr.String())
		}
	}

	run(outA, "99")
	run(outB, "99")
	run(outC, "100")

	suffixes := []string{"", "_normal", "_roughness", "_metallic", "_height", "_ao"}
	for _, suf := range suffixes {
		pathA := strings.TrimSuffix(outA, ".png") + suf + ".png"
		pathB := strings.TrimSuffix(outB, ".png") + suf + ".png"
		bytesA, err := os.ReadFile(pathA)
		if err != nil {
			t.Fatalf("read %s: %v", pathA, err)
		}
		bytesB, err := os.ReadFile(pathB)
		if err != nil {
			t.Fatalf("read %s: %v", pathB, err)
		}
		if !bytes.Equal(bytesA, bytesB) {
			t.Fatalf("map %q is not deterministic across identical runs", suf)
		}
	}

	bytesA, _ := os.ReadFile(outA)
	bytesC, _ := os.ReadFile(outC)
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical albedo PNGs")
	}
}

func TestTexDiamondTileabilityAndRelief(t *testing.T) {
	// Odd cell count must still tile seamlessly because each cell contains a full 2x2 alternating unit.
	for _, preset := range []txdmPreset{txdmPresetAluminum, txdmPresetFivebar, txdmPresetPainted} {
		maps := txdmSynthesize(txdmOptions{
			Width:  64,
			Height: 64,
			Cells:  3,
			Preset: preset,
			Wear:   0.45,
			Relief: 1.0,
			Seed:   7,
		})
		if maps.report.SeamlessEdgeDiff > 0.05 {
			t.Fatalf("preset %s odd cells=3 seam diff=%.4f, want <= 0.05", preset, maps.report.SeamlessEdgeDiff)
		}
		normalSeam := txdmComputeSeamlessEdgeDiff(maps.normal)
		if normalSeam > 0.08 {
			t.Fatalf("preset %s normal map seam diff=%.4f, want <= 0.08", preset, normalSeam)
		}
	}

	// Relief=0 should produce a flat tangent-space normal map (128, 128, 255).
	flat := txdmSynthesize(txdmOptions{
		Width:  32,
		Height: 32,
		Cells:  4,
		Preset: txdmPresetSteel,
		Wear:   0.3,
		Relief: 0.0,
		Seed:   42,
	})
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			c := flat.normal.NRGBAAt(x, y)
			if math.Abs(float64(c.R)-128) > 1 || math.Abs(float64(c.G)-128) > 1 || c.B != 255 {
				t.Fatalf("relief=0 normal at (%d,%d) = %+v, want ~(128,128,255)", x, y, c)
			}
		}
	}

	// Relief=1.5 should produce strong non-flat normal vectors.
	bumpy := txdmSynthesize(txdmOptions{
		Width:  64,
		Height: 64,
		Cells:  4,
		Preset: txdmPresetFivebar,
		Wear:   0.3,
		Relief: 1.5,
		Seed:   42,
	})
	var maxDev float64
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			c := bumpy.normal.NRGBAAt(x, y)
			dev := math.Abs(float64(c.R)-128) + math.Abs(float64(c.G)-128)
			if dev > maxDev {
				maxDev = dev
			}
		}
	}
	if maxDev < 40 {
		t.Fatalf("relief=1.5 normal deviation too weak: %.1f", maxDev)
	}
}

func TestTexDiamondDirectoryOutputAndTextMode(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "diamond",
		"-o", dir,
		"-preset", "fivebar",
		"-size", "32",
		"-cells", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=fivebar") || !strings.Contains(stdout.String(), "cells=2") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "metallic.png", "height.png", "ao.png"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected %s in output directory: %v", name, err)
		}
	}
}

func TestTexDiamondValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "plate")

	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "diamond", "-json"}},
		{"positional-arg", []string{"gen", "tex", "diamond", "-o", out, "extra", "-json"}},
		{"bad-preset", []string{"gen", "tex", "diamond", "-o", out, "-preset", "wood", "-json"}},
		{"small-size", []string{"gen", "tex", "diamond", "-o", out, "-size", "8", "-json"}},
		{"large-size", []string{"gen", "tex", "diamond", "-o", out, "-size", "8192", "-json"}},
		{"zero-cells", []string{"gen", "tex", "diamond", "-o", out, "-cells", "0", "-json"}},
		{"large-cells", []string{"gen", "tex", "diamond", "-o", out, "-cells", "100", "-json"}},
		{"neg-wear", []string{"gen", "tex", "diamond", "-o", out, "-wear", "-0.1", "-json"}},
		{"high-wear", []string{"gen", "tex", "diamond", "-o", out, "-wear", "1.5", "-json"}},
		{"neg-relief", []string{"gen", "tex", "diamond", "-o", out, "-relief", "-0.1", "-json"}},
		{"high-relief", []string{"gen", "tex", "diamond", "-o", out, "-relief", "2.5", "-json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s stdout=%s)", tc.name, code, ExitUsage, stderr.String(), stdout.String())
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
