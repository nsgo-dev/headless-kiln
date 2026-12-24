package texl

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

func TestTexLeafAllPresetsAndPBRMaps(t *testing.T) {
	meanRoughByPreset := make(map[string]float64)

	for _, preset := range txlfPresetList {
		t.Run(preset, func(t *testing.T) {
			dir := t.TempDir()
			outPrefix := filepath.Join(dir, preset)

			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "leaf",
				"-o", outPrefix,
				"-preset", preset,
				"-size", "64",
				"-density", "80",
				"-veins", "0.75",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("preset=%s: exit=%d, want %d; stderr=%s stdout=%s", preset, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				Output           string  `json:"output"`
				OutAlbedo        string  `json:"outAlbedo"`
				OutNormal        string  `json:"outNormal"`
				OutRoughness     string  `json:"outRoughness"`
				OutHeight        string  `json:"outHeight"`
				OutAO            string  `json:"outAO"`
				Size             int     `json:"size"`
				Preset           string  `json:"preset"`
				Density          int     `json:"density"`
				Wet              float64 `json:"wet"`
				Veins            float64 `json:"veins"`
				Seed             int64   `json:"seed"`
				LeafCount        int     `json:"leafCount"`
				LeafCoverage     float64 `json:"leafCoverage"`
				MeanLuminance    float64 `json:"meanLuminance"`
				MeanRoughness    float64 `json:"meanRoughness"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("preset=%s: unmarshal JSON: %v\nraw: %s", preset, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != preset || doc.Size != 64 || doc.Density != 80 || doc.Seed != 101 {
				t.Fatalf("preset=%s: unexpected JSON report: %+v", preset, doc)
			}
			if doc.LeafCount < 10 || doc.LeafCoverage < 0.25 {
				t.Fatalf("preset=%s: expected substantial leaf coverage, got count=%d coverage=%.4f", preset, doc.LeafCount, doc.LeafCoverage)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("preset=%s: seam edge diff too high: %.4f", preset, doc.SeamlessEdgeDiff)
			}

			meanRoughByPreset[preset] = doc.MeanRoughness

			for _, p := range []string{doc.OutAlbedo, doc.OutNormal, doc.OutRoughness, doc.OutHeight, doc.OutAO} {
				f, err := os.Open(p)
				if err != nil {
					t.Fatalf("preset=%s: open %s: %v", preset, p, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("preset=%s: decode %s: %v", preset, p, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("preset=%s: %s bounds = %v, want 64x64", preset, p, img.Bounds())
				}
			}
		})
	}

	if meanRoughByPreset["dead"] <= meanRoughByPreset["tropical"] {
		t.Fatalf("expected dead litter roughness (%.4f) > tropical glossy roughness (%.4f)",
			meanRoughByPreset["dead"], meanRoughByPreset["tropical"])
	}
}

func TestTexLeafDeterminismAndSeedVariation(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	dir3 := t.TempDir()

	run := func(out string, seed string) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "leaf",
			"-o", out,
			"-preset", "autumn",
			"-size", "64",
			"-density", "90",
			"-wet", "0.35",
			"-veins", "0.8",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}

	out1 := filepath.Join(dir1, "leaf.png")
	out2 := filepath.Join(dir2, "leaf.png")
	out3 := filepath.Join(dir3, "leaf.png")
	run(out1, "77")
	run(out2, "77")
	run(out3, "78")

	suffixes := []string{"", "_normal", "_roughness", "_height", "_ao"}
	for _, suf := range suffixes {
		p1 := strings.TrimSuffix(out1, ".png") + suf + ".png"
		p2 := strings.TrimSuffix(out2, ".png") + suf + ".png"
		b1, err := os.ReadFile(p1)
		if err != nil {
			t.Fatalf("read %s: %v", p1, err)
		}
		b2, err := os.ReadFile(p2)
		if err != nil {
			t.Fatalf("read %s: %v", p2, err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("non-deterministic output for suffix %q", suf)
		}
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read %s: %v", out1, err)
	}
	b3, err := os.ReadFile(out3)
	if err != nil {
		t.Fatalf("read %s: %v", out3, err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seeds to produce different albedo PNGs")
	}
}

func TestTexLeafTileabilityContinuity(t *testing.T) {
	spec, err := txlfLookupPreset("hedge")
	if err != nil {
		t.Fatalf("lookup preset: %v", err)
	}
	maps, rep := txlfGenerate(txlfOptions{
		Preset:  "hedge",
		Width:   128,
		Height:  128,
		Density: 120,
		Wet:     0.2,
		Veins:   0.7,
		Seed:    55,
	}, spec)

	// Compute average interior adjacent-pixel difference as a baseline.
	var interiorSum float64
	var interiorCnt float64
	for y := 1; y < 127; y++ {
		for x := 1; x < 127; x++ {
			c := maps.albedo.NRGBAAt(x, y)
			r := maps.albedo.NRGBAAt(x+1, y)
			d := maps.albedo.NRGBAAt(x, y+1)
			interiorSum += math.Abs(float64(c.R)-float64(r.R)) +
				math.Abs(float64(c.G)-float64(r.G)) +
				math.Abs(float64(c.B)-float64(r.B)) +
				math.Abs(float64(c.R)-float64(d.R)) +
				math.Abs(float64(c.G)-float64(d.G)) +
				math.Abs(float64(c.B)-float64(d.B))
			interiorCnt += 6
		}
	}
	interiorDiff := interiorSum / (interiorCnt * 255.0)

	// Seam edge difference should be in the same ballpark as interior pixel-to-pixel difference.
	if rep.SeamlessEdgeDiff > interiorDiff*1.5+0.015 {
		t.Fatalf("seam discontinuity detected: seamDiff=%.4f interiorDiff=%.4f", rep.SeamlessEdgeDiff, interiorDiff)
	}
}

func TestTexLeafWetAndVeinsParameters(t *testing.T) {
	spec, err := txlfLookupPreset("autumn")
	if err != nil {
		t.Fatalf("lookup preset: %v", err)
	}
	_, repDry := txlfGenerate(txlfOptions{
		Preset:  "autumn",
		Width:   64,
		Height:  64,
		Density: 80,
		Wet:     0.0,
		Veins:   0.7,
		Seed:    42,
	}, spec)
	_, repWet := txlfGenerate(txlfOptions{
		Preset:  "autumn",
		Width:   64,
		Height:  64,
		Density: 80,
		Wet:     0.9,
		Veins:   0.7,
		Seed:    42,
	}, spec)

	if repWet.MeanRoughness >= repDry.MeanRoughness-0.10 {
		t.Fatalf("expected wet roughness (%.4f) noticeably lower than dry (%.4f)", repWet.MeanRoughness, repDry.MeanRoughness)
	}
	if repWet.MeanLuminance >= repDry.MeanLuminance {
		t.Fatalf("expected wet albedo luminance (%.4f) darker than dry (%.4f)", repWet.MeanLuminance, repDry.MeanLuminance)
	}

	tropSpec, err := txlfLookupPreset("tropical")
	if err != nil {
		t.Fatalf("lookup tropical preset: %v", err)
	}
	mapsNoVeins, _ := txlfGenerate(txlfOptions{
		Preset:  "tropical",
		Width:   64,
		Height:  64,
		Density: 80,
		Wet:     0.4,
		Veins:   0.0,
		Seed:    42,
	}, tropSpec)
	mapsStrongVeins, _ := txlfGenerate(txlfOptions{
		Preset:  "tropical",
		Width:   64,
		Height:  64,
		Density: 80,
		Wet:     0.4,
		Veins:   1.0,
		Seed:    42,
	}, tropSpec)

	normalTilt := func(img *txlfMaps) float64 {
		var sum float64
		b := img.normal.Bounds()
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				c := img.normal.NRGBAAt(x, y)
				dx := float64(c.R) - 127.5
				dy := float64(c.G) - 127.5
				sum += math.Hypot(dx, dy)
			}
		}
		return sum / float64(b.Dx()*b.Dy())
	}

	tilt0 := normalTilt(&mapsNoVeins)
	tilt1 := normalTilt(&mapsStrongVeins)
	if tilt1 <= tilt0 {
		t.Fatalf("expected -veins 1.0 normal relief (%.4f) > -veins 0.0 (%.4f)", tilt1, tilt0)
	}
}

func TestTexLeafOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory mode: -o <existing-dir>
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "leaf",
		"-o", dir,
		"-preset", "tropical",
		"-size", "32",
		"-density", "40",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=tropical") || !strings.Contains(stdout.String(), "wet=0.60") {
		t.Fatalf("expected preset default wet=0.60 in text output, got: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "height.png", "ao.png"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}
}

func TestTexLeafCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "leaf.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "leaf", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "leaf", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-preset", []string{"gen", "tex", "leaf", "-o", out, "-preset", "cactus", "-json"}, ExitUsage},
		{"size-too-small", []string{"gen", "tex", "leaf", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"size-too-large", []string{"gen", "tex", "leaf", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"density-too-small", []string{"gen", "tex", "leaf", "-o", out, "-density", "2", "-json"}, ExitUsage},
		{"density-too-large", []string{"gen", "tex", "leaf", "-o", out, "-density", "5000", "-json"}, ExitUsage},
		{"wet-negative", []string{"gen", "tex", "leaf", "-o", out, "-wet", "-0.1", "-json"}, ExitUsage},
		{"wet-over-one", []string{"gen", "tex", "leaf", "-o", out, "-wet", "1.5", "-json"}, ExitUsage},
		{"veins-negative", []string{"gen", "tex", "leaf", "-o", out, "-veins", "-0.2", "-json"}, ExitUsage},
		{"veins-over-one", []string{"gen", "tex", "leaf", "-o", out, "-veins", "1.2", "-json"}, ExitUsage},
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
