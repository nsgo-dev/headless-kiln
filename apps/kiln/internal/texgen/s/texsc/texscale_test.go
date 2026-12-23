package texsc

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexScaleCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "dragon_albedo.png")
	albedoPath := filepath.Join(dir, "dragon_albedo_copy.png")
	normalPath := filepath.Join(dir, "dragon_normal.png")
	roughPath := filepath.Join(dir, "dragon_roughness.png")
	metalPath := filepath.Join(dir, "dragon_metallic.png")
	aoPath := filepath.Join(dir, "dragon_ao.png")
	heightPath := filepath.Join(dir, "dragon_height.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "scale",
		"-style", "dragon",
		"-mode", "albedo",
		"-width", "96",
		"-height", "96",
		"-cols", "6",
		"-rows", "8",
		"-overlap", "0.60",
		"-wear", "0.40",
		"-seed", "17",
		"-o", outPath,
		"-out-albedo", albedoPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-metallic", metalPath,
		"-out-ao", aoPath,
		"-out-height", heightPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex scale dragon exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc txscResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Style != "dragon" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Cols != 6 || doc.Rows != 8 ||
		doc.Seed != 17 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath || doc.AlbedoOutput != albedoPath ||
		doc.NormalOutput != normalPath || doc.RoughnessOutput != roughPath ||
		doc.MetallicOutput != metalPath || doc.AOOutput != aoPath || doc.HeightOutput != heightPath {
		t.Fatalf("unexpected output paths in doc: %+v", doc)
	}
	if doc.ScaleCoverage <= 0.5 || doc.MeanHeight <= 0 || doc.MeanRoughness <= 0 ||
		doc.MeanAO <= 0 || doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive non-trivial metrics, got %+v", doc)
	}

	for _, p := range []string{outPath, albedoPath, normalPath, roughPath, metalPath, aoPath, heightPath} {
		got := clikittest.ReadNRGBA(t, p)
		if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 96 {
			t.Fatalf("%s unexpected size: %v", p, got.Bounds())
		}
	}

	// Verify grayscale maps have R==G==B.
	for _, p := range []string{roughPath, metalPath, aoPath, heightPath} {
		img := clikittest.ReadNRGBA(t, p)
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Verify normal map has positive Z (B channel > 127).
	normImg := clikittest.ReadNRGBA(t, normalPath)
	for i := 0; i < len(normImg.Pix); i += 4 {
		if normImg.Pix[i+2] < 128 {
			t.Fatalf("normal map expected +Z blue channel >= 128, got %d", normImg.Pix[i+2])
		}
	}

	// Armor style: text mode + high metallic mean.
	armorOut := filepath.Join(dir, "armor_metallic.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "scale",
		"-style", "armor",
		"-mode", "metallic",
		"-size", "64",
		"-cols", "6",
		"-rows", "8",
		"-o", armorOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex scale armor exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), armorOut) || !strings.Contains(stdout.String(), "style=armor") || !strings.Contains(stdout.String(), "mode=metallic") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	// Koi style: glossy low roughness and low metallic.
	koiOut := filepath.Join(dir, "koi_albedo.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "scale",
		"-style", "koi",
		"-mode", "albedo",
		"-size", "64",
		"-cols", "6",
		"-rows", "8",
		"-o", koiOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex scale koi exit %d, stderr=%s", code, stderr.String())
	}
	var koiDoc txscResult
	if err := json.Unmarshal(stdout.Bytes(), &koiDoc); err != nil {
		t.Fatalf("unmarshal koi json: %v", err)
	}
	if koiDoc.MeanRoughness >= doc.MeanRoughness {
		t.Fatalf("expected koi scales to be glossier (lower roughness) than dragon: koi=%.4f dragon=%.4f", koiDoc.MeanRoughness, doc.MeanRoughness)
	}

	// Compare armor metallic against dragon and koi directly via generator.
	armorMaps := txscGenerate(txscOptions{
		Width: 64, Height: 64, Style: txscStyleArmor, Mode: txscModeAlbedo,
		Cols: 6, Rows: 8, Overlap: 0.55, Wear: 0.35, Seed: 42,
	})
	if armorMaps.report.MeanMetallic <= 0.55 {
		t.Fatalf("expected armor scale-mail mean metallic > 0.55, got %.4f", armorMaps.report.MeanMetallic)
	}
	if armorMaps.report.MeanMetallic <= doc.MeanMetallic || armorMaps.report.MeanMetallic <= koiDoc.MeanMetallic {
		t.Fatalf("expected armor metallic (%.4f) > dragon (%.4f) and koi (%.4f)",
			armorMaps.report.MeanMetallic, doc.MeanMetallic, koiDoc.MeanMetallic)
	}
}

func TestTexScaleDeterminismAndSeamless(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.png")
	outB := filepath.Join(dir, "b.png")
	outC := filepath.Join(dir, "c.png")

	txscRunOK(t, []string{"gen", "tex", "scale", "-style", "dragon", "-size", "64", "-seed", "99", "-o", outA})
	txscRunOK(t, []string{"gen", "tex", "scale", "-style", "dragon", "-size", "64", "-seed", "99", "-o", outB})
	txscRunOK(t, []string{"gen", "tex", "scale", "-style", "dragon", "-size", "64", "-seed", "100", "-o", outC})

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read %s: %v", outA, err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read %s: %v", outB, err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read %s: %v", outC, err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected identical output for identical seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different output for different seeds")
	}

	// Verify exact toroidal periodicity at u=0 vs u=1 and v=0 vs v=1 for every style.
	for _, style := range []txscStyle{txscStyleDragon, txscStyleArmor, txscStyleKoi} {
		opts := txscOptions{
			Width: 64, Height: 64, Style: style, Mode: txscModeAlbedo,
			Cols: 6, Rows: 8, Overlap: 0.55, Wear: 0.35, Seed: 42,
		}
		for i := 0; i < 16; i++ {
			coord := float64(i) / 16.0
			sX0 := txscEvalPixel(0.0, coord, opts)
			sX1 := txscEvalPixel(1.0, coord, opts)
			if !txscSamplesClose(sX0, sX1, 1e-9) {
				t.Fatalf("style=%s X seam mismatch at v=%.4f: %+v vs %+v", style, coord, sX0, sX1)
			}
			sY0 := txscEvalPixel(coord, 0.0, opts)
			sY1 := txscEvalPixel(coord, 1.0, opts)
			if !txscSamplesClose(sY0, sY1, 1e-9) {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f: %+v vs %+v", style, coord, sY0, sY1)
			}
		}
	}
}

func TestTexScaleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "scale"},
		{"gen", "tex", "scale", "extra-arg", "-o", outPath},
		{"gen", "tex", "scale", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "scale", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "scale", "-size", "8", "-o", outPath},
		{"gen", "tex", "scale", "-size", "8192", "-o", outPath},
		{"gen", "tex", "scale", "-width", "8", "-o", outPath},
		{"gen", "tex", "scale", "-width", "8192", "-o", outPath},
		{"gen", "tex", "scale", "-height", "8", "-o", outPath},
		{"gen", "tex", "scale", "-height", "8192", "-o", outPath},
		{"gen", "tex", "scale", "-cols", "1", "-o", outPath},
		{"gen", "tex", "scale", "-cols", "128", "-o", outPath},
		{"gen", "tex", "scale", "-rows", "1", "-o", outPath},
		{"gen", "tex", "scale", "-rows", "128", "-o", outPath},
		{"gen", "tex", "scale", "-overlap", "0.05", "-o", outPath},
		{"gen", "tex", "scale", "-overlap", "0.95", "-o", outPath},
		{"gen", "tex", "scale", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "scale", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func txscRunOK(t *testing.T, args []string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("args %v failed with exit %d, stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
}

func txscSamplesClose(a, b txscSample, eps float64) bool {
	return math.Abs(a.r-b.r) <= eps &&
		math.Abs(a.g-b.g) <= eps &&
		math.Abs(a.b-b.b) <= eps &&
		math.Abs(a.height-b.height) <= eps &&
		math.Abs(a.roughness-b.roughness) <= eps &&
		math.Abs(a.metallic-b.metallic) <= eps &&
		math.Abs(a.ao-b.ao) <= eps
}
