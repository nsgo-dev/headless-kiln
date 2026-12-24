package texd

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

func TestTexDenimFabricAllStylesAndPBRMaps(t *testing.T) {
	fadeByStyle := make(map[string]float64)
	weftByStyle := make(map[string]float64)
	lumaByStyle := make(map[string]float64)
	roughByStyle := make(map[string]float64)

	for _, style := range tdnmfStyleNames {
		t.Run(style, func(t *testing.T) {
			dir := t.TempDir()
			outPrefix := filepath.Join(dir, "denim_"+style)

			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "denimtwill", "-style", "selvedge",
				"-o", outPrefix,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style=%s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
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
				Style            string  `json:"style"`
				Repeat           int     `json:"repeat"`
				Tint             string  `json:"tint"`
				Wear             float64 `json:"wear"`
				Seed             int64   `json:"seed"`
				FadeCoverage     float64 `json:"fadeCoverage"`
				WeftExposure     float64 `json:"weftExposure"`
				MeanLuminance    float64 `json:"meanLuminance"`
				MeanRoughness    float64 `json:"meanRoughness"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("style=%s: unmarshal JSON: %v\nraw: %s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tdnmfStyleValues[style] || doc.Size != 64 || doc.Repeat != 2 || doc.Tint != "natural" || doc.Seed != 101 {
				t.Fatalf("style=%s: unexpected JSON report: %+v", style, doc)
			}
			if doc.MeanLuminance < 0.08 || doc.MeanLuminance > 0.80 {
				t.Fatalf("style=%s: meanLuminance=%.4f out of plausible denim fabric range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness < 0.60 || doc.MeanRoughness > 0.98 {
				t.Fatalf("style=%s: meanRoughness=%.4f out of plausible cotton fabric range", style, doc.MeanRoughness)
			}
			if doc.SeamlessEdgeDiff > 0.18 {
				t.Fatalf("style=%s: seamlessEdgeDiff=%.4f too high", style, doc.SeamlessEdgeDiff)
			}

			fadeByStyle[tdnmfStyleValues[style]] = doc.FadeCoverage
			weftByStyle[tdnmfStyleValues[style]] = doc.WeftExposure
			lumaByStyle[tdnmfStyleValues[style]] = doc.MeanLuminance
			roughByStyle[tdnmfStyleValues[style]] = doc.MeanRoughness

			paths := []string{doc.OutAlbedo, doc.OutNormal, doc.OutRoughness, doc.OutAO, doc.OutHeight}
			for _, p := range paths {
				f, err := os.Open(p)
				if err != nil {
					t.Fatalf("style=%s: open %s: %v", style, p, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("style=%s: decode %s: %v", style, p, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("style=%s: %s bounds = %v, want 64x64", style, p, img.Bounds())
				}
				if !tdnmfHasNonTrivialVariance(img) {
					t.Fatalf("style=%s: %s appears flat/trivial", style, p)
				}
			}
		})
	}

	if fadeByStyle["stonewash"] <= fadeByStyle["raw"]+0.15 {
		t.Fatalf("expected stonewash fade coverage (%.4f) clearly higher than raw (%.4f)",
			fadeByStyle["stonewash"], fadeByStyle["raw"])
	}
	if lumaByStyle["stonewash"] <= lumaByStyle["raw"]+0.10 {
		t.Fatalf("expected stonewash luminance (%.4f) clearly higher than raw (%.4f)",
			lumaByStyle["stonewash"], lumaByStyle["raw"])
	}
	if weftByStyle["workwear"] <= weftByStyle["raw"]+0.10 {
		t.Fatalf("expected workwear duck-canvas weft exposure (%.4f) clearly higher than raw 3x1 twill (%.4f)",
			weftByStyle["workwear"], weftByStyle["raw"])
	}
	if roughByStyle["workwear"] <= roughByStyle["raw"] {
		t.Fatalf("expected workwear roughness (%.4f) > raw denim roughness (%.4f)",
			roughByStyle["workwear"], roughByStyle["raw"])
	}
}

func tdnmfHasNonTrivialVariance(img image.Image) bool {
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
	return maxV-minV > 1200
}

func TestTexDenimFabricDeterminismAndSeedVariation(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	dir3 := t.TempDir()

	run := func(out string, seed string) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "denimtwill", "-style", "selvedge",
			"-o", out,
			"-style", "faded",
			"-size", "64",
			"-repeat", "2",
			"-wear", "0.60",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}

	out1 := filepath.Join(dir1, "denim.png")
	out2 := filepath.Join(dir2, "denim.png")
	out3 := filepath.Join(dir3, "denim.png")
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

func TestTexDenimFabricTileabilityContinuity(t *testing.T) {
	for _, style := range tdnmfStyleList {
		t.Run(style, func(t *testing.T) {
			spec, err := tdnmfLookupStyle(style)
			if err != nil {
				t.Fatalf("lookup style: %v", err)
			}
			maps, rep := tdnmfGenerate(tdnmfOptions{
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
				t.Fatalf("style=%s: seam discontinuity detected: seamDiff=%.4f interiorDiff=%.4f",
					style, rep.SeamlessEdgeDiff, interiorDiff)
			}
		})
	}
}

func TestTexDenimFabricTintAndWearParameters(t *testing.T) {
	stoneSpec, err := tdnmfLookupStyle("stonewash")
	if err != nil {
		t.Fatalf("lookup stonewash: %v", err)
	}
	_, repLowWear := tdnmfGenerate(tdnmfOptions{
		Style:  "stonewash",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Tint:   "natural",
		Wear:   0.05,
		Seed:   42,
	}, stoneSpec)
	_, repHighWear := tdnmfGenerate(tdnmfOptions{
		Style:  "stonewash",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Tint:   "natural",
		Wear:   0.95,
		Seed:   42,
	}, stoneSpec)

	if repHighWear.FadeCoverage <= repLowWear.FadeCoverage+0.25 {
		t.Fatalf("expected high wear fade coverage (%.4f) clearly above low wear (%.4f)",
			repHighWear.FadeCoverage, repLowWear.FadeCoverage)
	}

	mapsWarm, _ := tdnmfGenerate(tdnmfOptions{
		Style:  "stonewash",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Tint:   "warm",
		Wear:   0.55,
		Seed:   42,
	}, stoneSpec)
	mapsCool, _ := tdnmfGenerate(tdnmfOptions{
		Style:  "stonewash",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Tint:   "cool",
		Wear:   0.55,
		Seed:   42,
	}, stoneSpec)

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

func TestTexDenimFabricOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "denimtwill", "-style", "selvedge",
		"-o", dir,
		"-style", "duck-canvas",
		"-size", "32",
		"-repeat", "2",
		"-tint", "aged",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=duck-canvas") || !strings.Contains(stdout.String(), "wear=0.42") || !strings.Contains(stdout.String(), "tint=aged") {
		t.Fatalf("expected style=duck-canvas, default wear=0.42, tint=aged in text output, got: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}
}

func TestTexDenimFabricCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "denim.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "denimtwill", "-style", "selvedge", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "denimtwill", "-style", "selvedge", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "denimtwill", "-style", "selvedge", "-o", out, "-style", "silk", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "denimtwill", "-style", "selvedge", "-o", out, "-tint", "neon", "-json"}, ExitUsage},
		{"size-too-small", []string{"gen", "tex", "denimtwill", "-style", "selvedge", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"size-too-large", []string{"gen", "tex", "denimtwill", "-style", "selvedge", "-o", out, "-size", "4096", "-json"}, ExitUsage},
		{"repeat-too-small", []string{"gen", "tex", "denimtwill", "-style", "selvedge", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"repeat-too-large", []string{"gen", "tex", "denimtwill", "-style", "selvedge", "-o", out, "-repeat", "32", "-json"}, ExitUsage},
		{"wear-negative", []string{"gen", "tex", "denimtwill", "-style", "selvedge", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"wear-over-one", []string{"gen", "tex", "denimtwill", "-style", "selvedge", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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
