package texco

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

func TestTexAgedConcreteAllStylesAndPBRMaps(t *testing.T) {
	spallByStyle := make(map[string]float64)
	stainByStyle := make(map[string]float64)
	crackByStyle := make(map[string]float64)
	roughByStyle := make(map[string]float64)

	for _, style := range tagcnStyleList {
		t.Run(style, func(t *testing.T) {
			dir := t.TempDir()
			outPrefix := filepath.Join(dir, "concrete_"+style)

			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "concrete",
				"-o", outPrefix,
				"-mode", style,
				"-size", "64",
				"-repeat", "4",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("mode=%s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				Output           string  `json:"output"`
				OutAlbedo        string  `json:"outAlbedo"`
				OutNormal        string  `json:"outNormal"`
				OutRoughness     string  `json:"outRoughness"`
				OutAO            string  `json:"outAO"`
				OutHeight        string  `json:"outHeight"`
				Size             int     `json:"size"`
				Style            string  `json:"mode"`
				Repeat           int     `json:"repeat"`
				Tint             string  `json:"tint"`
				Wear             float64 `json:"wear"`
				Seed             int64   `json:"seed"`
				SpallCoverage    float64 `json:"spallCoverage"`
				StainCoverage    float64 `json:"stainCoverage"`
				CrackCoverage    float64 `json:"crackCoverage"`
				MeanLuminance    float64 `json:"meanLuminance"`
				MeanRoughness    float64 `json:"meanRoughness"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("mode=%s: unmarshal JSON: %v\nraw: %s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Tint != "natural" || doc.Seed != 101 {
				t.Fatalf("mode=%s: unexpected JSON report: %+v", style, doc)
			}
			if doc.MeanLuminance < 0.18 || doc.MeanLuminance > 0.80 {
				t.Fatalf("mode=%s: meanLuminance=%.4f out of plausible concrete range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness < 0.25 || doc.MeanRoughness > 0.96 {
				t.Fatalf("mode=%s: meanRoughness=%.4f out of plausible concrete roughness range", style, doc.MeanRoughness)
			}
			if doc.SeamlessEdgeDiff > 0.18 {
				t.Fatalf("mode=%s: seamlessEdgeDiff=%.4f too high", style, doc.SeamlessEdgeDiff)
			}

			spallByStyle[style] = doc.SpallCoverage
			stainByStyle[style] = doc.StainCoverage
			crackByStyle[style] = doc.CrackCoverage
			roughByStyle[style] = doc.MeanRoughness

			paths := []string{doc.OutAlbedo, doc.OutNormal, doc.OutRoughness, doc.OutAO, doc.OutHeight}
			for _, p := range paths {
				f, err := os.Open(p)
				if err != nil {
					t.Fatalf("mode=%s: open %s: %v", style, p, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("mode=%s: decode %s: %v", style, p, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("mode=%s: %s bounds = %v, want 64x64", style, p, img.Bounds())
				}
				if !tagcnHasNonTrivialVariance(img) {
					t.Fatalf("mode=%s: %s appears flat/trivial", style, p)
				}
			}
		})
	}

	if spallByStyle["bunker"] <= spallByStyle["aged-formwork"]+0.08 || spallByStyle["bunker"] <= spallByStyle["warehouse"]+0.08 {
		t.Fatalf("expected bunker spall coverage (%.4f) clearly higher than aged-formwork (%.4f) and warehouse (%.4f)",
			spallByStyle["bunker"], spallByStyle["aged-formwork"], spallByStyle["warehouse"])
	}
	if crackByStyle["bunker"] <= crackByStyle["aged-formwork"]+0.03 {
		t.Fatalf("expected bunker crack coverage (%.4f) clearly higher than aged-formwork (%.4f)",
			crackByStyle["bunker"], crackByStyle["aged-formwork"])
	}
	if roughByStyle["warehouse"] >= roughByStyle["aged-formwork"]-0.10 {
		t.Fatalf("expected warehouse roughness (%.4f) clearly lower than aged-formwork (%.4f)",
			roughByStyle["warehouse"], roughByStyle["aged-formwork"])
	}
	if roughByStyle["bunker"] <= roughByStyle["aged-formwork"] {
		t.Fatalf("expected bunker roughness (%.4f) > aged-formwork (%.4f)",
			roughByStyle["bunker"], roughByStyle["aged-formwork"])
	}
	if stainByStyle["warehouse"] <= stainByStyle["aged-formwork"] {
		t.Fatalf("expected warehouse stain coverage (%.4f) > aged-formwork (%.4f)",
			stainByStyle["warehouse"], stainByStyle["aged-formwork"])
	}
}

func tagcnHasNonTrivialVariance(img image.Image) bool {
	b := img.Bounds()
	minV := uint32(0xffff)
	maxV := uint32(0)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			v := (r + g + bl) / 3
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	return maxV-minV > 1500
}

func TestTexAgedConcreteDeterminismAndSeedVariation(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	dir3 := t.TempDir()

	run := func(out string, seed string) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "concrete",
			"-o", out,
			"-mode", "aged-formwork",
			"-size", "64",
			"-repeat", "4",
			"-wear", "0.50",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}

	out1 := filepath.Join(dir1, "concrete.png")
	out2 := filepath.Join(dir2, "concrete.png")
	out3 := filepath.Join(dir3, "concrete.png")
	run(out1, "77")
	run(out2, "77")
	run(out3, "78")

	suffixes := []string{"", "_normal", "_roughness", "_ao", "_height"}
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

func TestTexAgedConcreteTileabilityContinuity(t *testing.T) {
	for _, style := range tagcnStyleList {
		t.Run(style, func(t *testing.T) {
			spec, err := tagcnLookupStyle(style)
			if err != nil {
				t.Fatalf("lookup style: %v", err)
			}
			maps, rep := tagcnGenerate(tagcnOptions{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: 4,
				Tint:   "natural",
				Wear:   spec.defaultWear,
				Seed:   55,
			}, spec)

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

			if rep.SeamlessEdgeDiff > interiorDiff*1.6+0.015 {
				t.Fatalf("mode=%s: seam discontinuity detected: seamDiff=%.4f interiorDiff=%.4f",
					style, rep.SeamlessEdgeDiff, interiorDiff)
			}
		})
	}
}

func TestTexAgedConcreteTintAndWearParameters(t *testing.T) {
	bunkerSpec, err := tagcnLookupStyle("bunker")
	if err != nil {
		t.Fatalf("lookup bunker: %v", err)
	}
	_, repLowWear := tagcnGenerate(tagcnOptions{
		Style:  "bunker",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   "natural",
		Wear:   0.05,
		Seed:   42,
	}, bunkerSpec)
	_, repHighWear := tagcnGenerate(tagcnOptions{
		Style:  "bunker",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   "natural",
		Wear:   0.95,
		Seed:   42,
	}, bunkerSpec)

	if repHighWear.SpallCoverage <= repLowWear.SpallCoverage+0.15 {
		t.Fatalf("expected high wear spall coverage (%.4f) clearly above low wear (%.4f)",
			repHighWear.SpallCoverage, repLowWear.SpallCoverage)
	}
	if repHighWear.CrackCoverage <= repLowWear.CrackCoverage+0.05 {
		t.Fatalf("expected high wear crack coverage (%.4f) clearly above low wear (%.4f)",
			repHighWear.CrackCoverage, repLowWear.CrackCoverage)
	}

	mapsWarm, _ := tagcnGenerate(tagcnOptions{
		Style:  "aged-formwork",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   "warm",
		Wear:   0.45,
		Seed:   42,
	}, bunkerSpec)
	mapsCool, _ := tagcnGenerate(tagcnOptions{
		Style:  "aged-formwork",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   "cool",
		Wear:   0.45,
		Seed:   42,
	}, bunkerSpec)

	meanRB := func(img *image.NRGBA) float64 {
		b := img.Bounds()
		var sumR, sumB float64
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				c := img.NRGBAAt(x, y)
				sumR += float64(c.R)
				sumB += float64(c.B)
			}
		}
		return sumR / math.Max(1, sumB)
	}

	if meanRB(mapsWarm.albedo) <= meanRB(mapsCool.albedo)+0.10 {
		t.Fatalf("expected warm tint R/B ratio (%.4f) > cool tint R/B ratio (%.4f)",
			meanRB(mapsWarm.albedo), meanRB(mapsCool.albedo))
	}
}

func TestTexAgedConcreteOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "concrete",
		"-o", dir,
		"-mode", "bunker",
		"-size", "32",
		"-repeat", "4",
		"-tint", "aged",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mode=bunker") || !strings.Contains(stdout.String(), "wear=0.64") || !strings.Contains(stdout.String(), "tint=aged") {
		t.Fatalf("expected mode=bunker, default wear=0.64, tint=aged in text output, got: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}
}

func TestTexAgedConcreteCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "concrete.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "concrete", "-mode", "aged-formwork", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "concrete", "-mode", "aged-formwork", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "concrete", "-o", out, "-mode", "stucco", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "concrete", "-mode", "aged-formwork", "-o", out, "-tint", "neon", "-json"}, ExitUsage},
		{"size-too-small", []string{"gen", "tex", "concrete", "-mode", "aged-formwork", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"size-too-large", []string{"gen", "tex", "concrete", "-mode", "aged-formwork", "-o", out, "-size", "4096", "-json"}, ExitUsage},
		{"repeat-too-small", []string{"gen", "tex", "concrete", "-mode", "aged-formwork", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"repeat-too-large", []string{"gen", "tex", "concrete", "-mode", "aged-formwork", "-o", out, "-repeat", "16", "-json"}, ExitUsage},
		{"wear-negative", []string{"gen", "tex", "concrete", "-mode", "aged-formwork", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"wear-over-one", []string{"gen", "tex", "concrete", "-mode", "aged-formwork", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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
