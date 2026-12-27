package texba

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexBasaltColumnCLIAndMaps(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "causeway_pbr")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "basalt",
		"-o", outDir,
		"-style", "causeway",
		"-size", "96",
		"-repeat", "4",
		"-wear", "0.4",
		"-seed", "17",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex basalt exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tbsclResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.OutDir != outDir || doc.Style != "causeway" ||
		doc.Size != 96 || doc.Repeat != 4 || doc.Wear != 0.4 || doc.Seed != 17 {
		t.Fatalf("unexpected json result: %+v", doc)
	}

	expectedPaths := map[string]string{
		"albedo":    filepath.Join(outDir, "albedo.png"),
		"normal":    filepath.Join(outDir, "normal.png"),
		"roughness": filepath.Join(outDir, "roughness.png"),
		"ao":        filepath.Join(outDir, "ao.png"),
		"height":    filepath.Join(outDir, "height.png"),
	}
	if doc.Albedo != expectedPaths["albedo"] ||
		doc.Normal != expectedPaths["normal"] ||
		doc.Roughness != expectedPaths["roughness"] ||
		doc.AO != expectedPaths["ao"] ||
		doc.Height != expectedPaths["height"] {
		t.Fatalf("unexpected map paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0.01 ||
		doc.MeanHeight <= 0 || doc.MeanRoughness <= 0 || doc.MeanAO <= 0 {
		t.Fatalf("expected meaningful PBR metrics, got %+v", doc)
	}

	albedo := clikittest.ReadNRGBA(t, expectedPaths["albedo"])
	if albedo.Bounds().Dx() != 96 || albedo.Bounds().Dy() != 96 {
		t.Fatalf("albedo unexpected bounds: %v", albedo.Bounds())
	}

	normal := clikittest.ReadNRGBA(t, expectedPaths["normal"])
	if normal.Bounds().Dx() != 96 || normal.Bounds().Dy() != 96 {
		t.Fatalf("normal unexpected bounds: %v", normal.Bounds())
	}
	for i := 0; i < len(normal.Pix); i += 4 {
		if normal.Pix[i+2] < 128 {
			t.Fatalf("expected positive tangent-space normal Z (B>=128), got B=%d", normal.Pix[i+2])
		}
	}

	for _, name := range []string{"roughness", "ao", "height"} {
		img := clikittest.ReadNRGBA(t, expectedPaths[name])
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("%s unexpected bounds: %v", name, img.Bounds())
		}
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Verify human-readable text mode.
	textDir := filepath.Join(t.TempDir(), "text_out")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "basalt",
		"-o", textDir,
		"-style", "coastal",
		"-size", "64",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) || !strings.Contains(stdout.String(), "style=coastal") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexBasaltColumnAllStylesAndPhysicalContrast(t *testing.T) {
	reports := make(map[string]tbsclReport, len(tbsclStyles))
	mapsByStyle := make(map[string]tbsclMaps, len(tbsclStyles))

	for _, style := range tbsclStyles {
		m, err := tbsclSynthesize(tbsclOptions{
			Style:  style,
			Width:  96,
			Height: 96,
			Repeat: 4,
			Wear:   0.45,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("tbsclSynthesize(%s): %v", style, err)
		}
		reports[style] = m.report
		mapsByStyle[style] = m
		if m.report.ContrastStdDev <= 0.01 {
			t.Fatalf("style %s has unexpectedly flat contrast: %.4f", style, m.report.ContrastStdDev)
		}
	}

	// Coastal wet sea-stack basalt should have significantly lower roughness than matte causeway basalt.
	if reports["coastal"].MeanRoughness >= reports["causeway"].MeanRoughness-0.18 {
		t.Fatalf("expected coastal meanRoughness (%.4f) < causeway (%.4f) - 0.18",
			reports["coastal"].MeanRoughness, reports["causeway"].MeanRoughness)
	}

	// Rift style should contain incandescent warm amber-orange seam pixels, whereas causeway should not.
	riftGlow := tbsclCountWarmGlowPixels(mapsByStyle["rift"].albedo.Pix)
	causewayGlow := tbsclCountWarmGlowPixels(mapsByStyle["causeway"].albedo.Pix)
	if riftGlow < 20 {
		t.Fatalf("expected incandescent magma seam pixels in rift style, got %d", riftGlow)
	}
	if causewayGlow != 0 {
		t.Fatalf("expected 0 magma glow pixels in causeway style, got %d", causewayGlow)
	}

	// Coastal style should contain olive algae pixels in joints (G noticeably > R and B).
	coastalAlgae := tbsclCountOlivePixels(mapsByStyle["coastal"].albedo.Pix)
	if coastalAlgae < 10 {
		t.Fatalf("expected olive algae pixels in coastal joints, got %d", coastalAlgae)
	}
}

func TestTexBasaltColumnDeterministicAndSeamless(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "a")
	dirB := filepath.Join(t.TempDir(), "b")
	dirC := filepath.Join(t.TempDir(), "c")

	for _, tc := range []struct {
		dir  string
		seed string
	}{
		{dirA, "99"},
		{dirB, "99"},
		{dirC, "100"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "basalt",
			"-o", tc.dir,
			"-style", "rift",
			"-size", "64",
			"-repeat", "4",
			"-wear", "0.5",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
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
		cBytes, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatalf("read C/%s: %v", name, err)
		}
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("expected byte-identical %s for same seed", name)
		}
		if bytes.Equal(aBytes, cBytes) {
			t.Fatalf("expected different %s for different seed", name)
		}
	}

	// Verify seamless tiling across opposite edges for all 3 styles and repeat=1..4.
	for _, style := range tbsclStyles {
		for _, rep := range []int{1, 4} {
			m, err := tbsclSynthesize(tbsclOptions{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: rep,
				Wear:   0.35,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("synthesize(%s, repeat=%d): %v", style, rep, err)
			}
			if m.report.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style=%s repeat=%d seamlessEdgeDiff too high: %.4f", style, rep, m.report.SeamlessEdgeDiff)
			}
		}
	}
}

func TestTexBasaltColumnWearAndTintVariations(t *testing.T) {
	base, err := tbsclSynthesize(tbsclOptions{
		Style:  "causeway",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.0,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("base synthesize: %v", err)
	}
	worn, err := tbsclSynthesize(tbsclOptions{
		Style:  "causeway",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   1.0,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("worn synthesize: %v", err)
	}
	if bytes.Equal(base.albedo.Pix, worn.albedo.Pix) {
		t.Fatalf("expected -wear 0.0 and 1.0 to produce different albedo")
	}
	if bytes.Equal(base.height.Pix, worn.height.Pix) {
		t.Fatalf("expected -wear 0.0 and 1.0 to produce different height")
	}

	tinted, err := tbsclSynthesize(tbsclOptions{
		Style:  "causeway",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   "#2E6699",
		Wear:   0.0,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("tinted synthesize: %v", err)
	}
	if bytes.Equal(base.albedo.Pix, tinted.albedo.Pix) {
		t.Fatalf("expected -tint to modify albedo")
	}
	baseMeanR, _, baseMeanB := tbsclMeanRGB(base.albedo.Pix)
	tintMeanR, _, tintMeanB := tbsclMeanRGB(tinted.albedo.Pix)
	if (tintMeanB - tintMeanR) <= (baseMeanB-baseMeanR)+0.02 {
		t.Fatalf("expected blue tint to shift B-R balance: base=(R=%.4f,B=%.4f) tinted=(R=%.4f,B=%.4f)",
			baseMeanR, baseMeanB, tintMeanR, tintMeanB)
	}
}

func TestTexBasaltColumnUsageErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "err_out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "basalt", "-style", "causeway"}},
		{"positional arg", []string{"gen", "tex", "basalt", "-style", "causeway", "-o", outDir, "extra"}},
		{"invalid style", []string{"gen", "tex", "basalt", "-o", outDir, "-style", "marble"}},
		{"size too small", []string{"gen", "tex", "basalt", "-style", "causeway", "-o", outDir, "-size", "8"}},
		{"size too large", []string{"gen", "tex", "basalt", "-style", "causeway", "-o", outDir, "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "basalt", "-style", "causeway", "-o", outDir, "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "basalt", "-style", "causeway", "-o", outDir, "-repeat", "64"}},
		{"wear negative", []string{"gen", "tex", "basalt", "-style", "causeway", "-o", outDir, "-wear", "-0.1"}},
		{"wear above 1", []string{"gen", "tex", "basalt", "-style", "causeway", "-o", outDir, "-wear", "1.5"}},
		{"invalid tint", []string{"gen", "tex", "basalt", "-style", "causeway", "-o", outDir, "-tint", "#12345"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%q)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}

func tbsclCountWarmGlowPixels(pix []uint8) int {
	n := 0
	for i := 0; i < len(pix); i += 4 {
		r, g, b := int(pix[i]), int(pix[i+1]), int(pix[i+2])
		if r >= 140 && r-b >= 70 && r >= g {
			n++
		}
	}
	return n
}

func tbsclCountOlivePixels(pix []uint8) int {
	n := 0
	for i := 0; i < len(pix); i += 4 {
		r, g, b := int(pix[i]), int(pix[i+1]), int(pix[i+2])
		if g >= 45 && g-b >= 15 && g > r {
			n++
		}
	}
	return n
}

func tbsclMeanRGB(pix []uint8) (float64, float64, float64) {
	var sr, sg, sb float64
	n := float64(len(pix) / 4)
	for i := 0; i < len(pix); i += 4 {
		sr += float64(pix[i]) / 255.0
		sg += float64(pix[i+1]) / 255.0
		sb += float64(pix[i+2]) / 255.0
	}
	return sr / n, sg / n, sb / n
}
