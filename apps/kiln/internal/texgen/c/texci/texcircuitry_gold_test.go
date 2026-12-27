package texci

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

func tcrglDecodePNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	img, err := png.Decode(f)
	_ = f.Close()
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

func tcrglHasNonTrivialVariance(img *image.NRGBA) bool {
	if len(img.Pix) < 8 {
		return false
	}
	r0, g0, b0 := img.Pix[0], img.Pix[1], img.Pix[2]
	diffCount := 0
	for i := 4; i < len(img.Pix); i += 4 {
		if img.Pix[i] != r0 || img.Pix[i+1] != g0 || img.Pix[i+2] != b0 {
			diffCount++
			if diffCount >= 16 {
				return true
			}
		}
	}
	return false
}

func TestTexCircuitGoldCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	albedoByStyle := make(map[string][]byte, len(tcrglStyleNames))

	for _, style := range tcrglStyleNames {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "circuit_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "circuitry",
				"-o", outDir,
				"-style", style,
				"-size", "96",
				"-repeat", "3",
				"-wear", "0.15",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool         `json:"ok"`
				Command          string       `json:"command"`
				Out              string       `json:"out"`
				Style            string       `json:"style"`
				Size             int          `json:"size"`
				Repeat           int          `json:"repeat"`
				Wear             float64      `json:"wear"`
				Seed             int64        `json:"seed"`
				Maps             tcrglOutputs `json:"maps"`
				MeanLuminance    float64      `json:"meanLuminance"`
				MeanRoughness    float64      `json:"meanRoughness"`
				MeanAO           float64      `json:"meanAO"`
				SeamlessEdgeDiff float64      `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 96 || doc.Style != style || doc.Repeat != 3 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if filepath.Base(doc.Maps.Albedo) != "albedo.png" ||
				filepath.Base(doc.Maps.Normal) != "normal.png" ||
				filepath.Base(doc.Maps.Roughness) != "roughness.png" ||
				filepath.Base(doc.Maps.AO) != "ao.png" ||
				filepath.Base(doc.Maps.Height) != "height.png" {
				t.Fatalf("unexpected map filenames: %+v", doc.Maps)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness >= 0.92 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.20 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			albedo := tcrglDecodePNG(t, doc.Maps.Albedo)
			normal := tcrglDecodePNG(t, doc.Maps.Normal)
			rough := tcrglDecodePNG(t, doc.Maps.Roughness)
			ao := tcrglDecodePNG(t, doc.Maps.AO)
			height := tcrglDecodePNG(t, doc.Maps.Height)

			for name, img := range map[string]*image.NRGBA{
				"albedo":    albedo,
				"normal":    normal,
				"roughness": rough,
				"ao":        ao,
				"height":    height,
			} {
				if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
					t.Fatalf("%s/%s bounds = %v, want 96x96", style, name, img.Bounds())
				}
				if !tcrglHasNonTrivialVariance(img) {
					t.Fatalf("%s/%s appears flat / trivial", style, name)
				}
			}

			// Verify grayscale maps have R==G==B.
			for name, img := range map[string]*image.NRGBA{
				"roughness": rough,
				"ao":        ao,
				"height":    height,
			} {
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s/%s pixel %d not grayscale: (%d,%d,%d)", style, name, i/4, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}

			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("%s: inverted normal Z=%d at pixel %d", style, normal.Pix[i+2], i/4)
				}
			}

			albedoByStyle[style] = append([]byte(nil), albedo.Pix...)
		})
	}

	if bytes.Equal(albedoByStyle["emerald-pcb"], albedoByStyle["server"]) {
		t.Fatal("pcb and server styles produced identical albedo")
	}
	if bytes.Equal(albedoByStyle["emerald-pcb"], albedoByStyle["neon-wafer"]) {
		t.Fatal("pcb and cyber styles produced identical albedo")
	}
	if bytes.Equal(albedoByStyle["server"], albedoByStyle["neon-wafer"]) {
		t.Fatal("server and cyber styles produced identical albedo")
	}
}

func TestTexCircuitGoldSeamlessTileability(t *testing.T) {
	for _, style := range tcrglStyleNames {
		t.Run(style, func(t *testing.T) {
			m := tcrglSynthesize(tcrglOptions{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: 3,
				Wear:   0.18,
				Seed:   42,
			})
			if m.report.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.14", style, m.report.SeamlessEdgeDiff)
			}
			if hSeam := tcrglSeamlessEdgeDiff(m.height); hSeam > 0.14 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.14", style, hSeam)
			}
			if aoSeam := tcrglSeamlessEdgeDiff(m.ao); aoSeam > 0.14 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.14", style, aoSeam)
			}
			if rSeam := tcrglSeamlessEdgeDiff(m.roughness); rSeam > 0.14 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.14", style, rSeam)
			}
		})
	}
}

func TestTexCircuitGoldDeterminismAndSeedVariation(t *testing.T) {
	opts := tcrglOptions{
		Style:  "emerald-pcb",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.20,
		Seed:   777,
	}
	m1 := tcrglSynthesize(opts)
	m2 := tcrglSynthesize(opts)

	if !bytes.Equal(m1.albedo.Pix, m2.albedo.Pix) {
		t.Fatal("albedo is not deterministic for identical options")
	}
	if !bytes.Equal(m1.normal.Pix, m2.normal.Pix) {
		t.Fatal("normal map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.roughness.Pix, m2.roughness.Pix) {
		t.Fatal("roughness map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.ao.Pix, m2.ao.Pix) {
		t.Fatal("ao map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.height.Pix, m2.height.Pix) {
		t.Fatal("height map is not deterministic for identical options")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 778
	m3 := tcrglSynthesize(optsDiffSeed)
	if bytes.Equal(m1.albedo.Pix, m3.albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo")
	}
	if bytes.Equal(m1.height.Pix, m3.height.Pix) {
		t.Fatal("expected different seed to produce different height map")
	}
}

func TestTexCircuitGoldWearAndTintVariations(t *testing.T) {
	baseOpts := tcrglOptions{
		Style:  "emerald-pcb",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.0,
		Seed:   42,
	}
	clean := tcrglSynthesize(baseOpts)

	wornOpts := baseOpts
	wornOpts.Wear = 0.85
	worn := tcrglSynthesize(wornOpts)

	if bytes.Equal(clean.albedo.Pix, worn.albedo.Pix) {
		t.Fatal("expected -wear to modify albedo")
	}
	if worn.report.MeanRoughness <= clean.report.MeanRoughness {
		t.Fatalf("expected worn roughness (%.4f) > clean roughness (%.4f)", worn.report.MeanRoughness, clean.report.MeanRoughness)
	}

	// Test hex tint override via CLI on all styles.
	dir := t.TempDir()
	for _, style := range tcrglStyleNames {
		outDir := filepath.Join(dir, "tinted_"+style)
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "circuitry",
			"-o", outDir,
			"-style", style,
			"-size", "64",
			"-repeat", "2",
			"-tint", "#8b1e3f",
			"-wear", "0.1",
			"-seed", "42",
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("tinted %s: exit=%d, stderr=%s", style, code, stderr.String())
		}
		var doc struct {
			OK   bool   `json:"ok"`
			Tint string `json:"tint"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal tinted %s: %v", style, err)
		}
		if !doc.OK || doc.Tint != "#8b1e3f" {
			t.Fatalf("tinted %s: unexpected doc %+v", style, doc)
		}

		untinted := tcrglSynthesize(tcrglOptions{Style: style, Width: 64, Height: 64, Repeat: 2, Wear: 0.1, Seed: 42})
		tintedImg := tcrglDecodePNG(t, filepath.Join(outDir, "albedo.png"))
		if bytes.Equal(untinted.albedo.Pix, tintedImg.Pix) {
			t.Fatalf("style %s: -tint #8b1e3f did not alter albedo", style)
		}
	}
}

func TestTexCircuitGoldPlainTextOutput(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "plain_out")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "circuitry",
		"-o", outDir,
		"-style", "neon-wafer",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("plain text run failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "albedo.png") || !strings.Contains(stdout.String(), "style=neon-wafer") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestTexCircuitGoldCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "tex", "circuitry", "-style", "emerald-pcb"}},
		{"positional_arg", []string{"gen", "tex", "circuitry", "-style", "emerald-pcb", "-o", dir, "extra"}},
		{"bad_style", []string{"gen", "tex", "circuitry", "-o", dir, "-style", "wood"}},
		{"size_too_small", []string{"gen", "tex", "circuitry", "-style", "emerald-pcb", "-o", dir, "-size", "8"}},
		{"size_too_large", []string{"gen", "tex", "circuitry", "-style", "emerald-pcb", "-o", dir, "-size", "8192"}},
		{"repeat_too_small", []string{"gen", "tex", "circuitry", "-style", "emerald-pcb", "-o", dir, "-repeat", "0"}},
		{"repeat_too_large", []string{"gen", "tex", "circuitry", "-style", "emerald-pcb", "-o", dir, "-repeat", "64"}},
		{"wear_negative", []string{"gen", "tex", "circuitry", "-style", "emerald-pcb", "-o", dir, "-wear", "-0.1"}},
		{"wear_above_one", []string{"gen", "tex", "circuitry", "-style", "emerald-pcb", "-o", dir, "-wear", "1.5"}},
		{"bad_tint_short", []string{"gen", "tex", "circuitry", "-style", "emerald-pcb", "-o", dir, "-tint", "#fff"}},
		{"bad_tint_chars", []string{"gen", "tex", "circuitry", "-style", "emerald-pcb", "-o", dir, "-tint", "#zzzzzz"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d; stdout=%s stderr=%s", tc.name, code, ExitUsage, stdout.String(), stderr.String())
			}
		})
	}
}
