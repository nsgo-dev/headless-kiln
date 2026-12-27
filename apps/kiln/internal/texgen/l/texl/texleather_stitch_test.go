package texl

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexLeatherStitchStylesAndMetrics(t *testing.T) {
	lumaByStyle := make(map[string]float64, len(tlthsStyleNames))
	roughByStyle := make(map[string]float64, len(tlthsStyleNames))
	stitchByStyle := make(map[string]float64, len(tlthsStyleNames))

	for _, style := range tlthsStyleNames {
		t.Run(style, func(t *testing.T) {
			maps := tlthsSynthesize(tlthsConfig{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: 2,
				Wear:   tlthsStyleDefaultWear(style),
				Seed:   42,
			})
			for name, img := range map[string]struct {
				w, h int
				pix  []uint8
			}{
				"albedo":    {maps.albedo.Bounds().Dx(), maps.albedo.Bounds().Dy(), maps.albedo.Pix},
				"normal":    {maps.normal.Bounds().Dx(), maps.normal.Bounds().Dy(), maps.normal.Pix},
				"roughness": {maps.roughness.Bounds().Dx(), maps.roughness.Bounds().Dy(), maps.roughness.Pix},
				"ao":        {maps.ao.Bounds().Dx(), maps.ao.Bounds().Dy(), maps.ao.Pix},
				"height":    {maps.height.Bounds().Dx(), maps.height.Bounds().Dy(), maps.height.Pix},
			} {
				if img.w != 64 || img.h != 64 {
					t.Fatalf("style %s %s bounds = %dx%d, want 64x64", style, name, img.w, img.h)
				}
			}

			if maps.report.MeanLuminance <= 0.02 || maps.report.MeanLuminance >= 0.90 {
				t.Fatalf("style %s meanLuminance=%.4f out of plausible range", style, maps.report.MeanLuminance)
			}
			if maps.report.MeanRoughness <= 0.20 || maps.report.MeanRoughness >= 0.98 {
				t.Fatalf("style %s meanRoughness=%.4f out of plausible range", style, maps.report.MeanRoughness)
			}
			if maps.report.MeanAO <= 0.25 || maps.report.MeanAO >= 1.0 {
				t.Fatalf("style %s meanAO=%.4f out of plausible range", style, maps.report.MeanAO)
			}
			if maps.report.StitchCoverage <= 0.01 {
				t.Fatalf("style %s stitchCoverage=%.4f unexpectedly low", style, maps.report.StitchCoverage)
			}

			// Verify height map has meaningful relief variation.
			var minH, maxH uint8 = 255, 0
			for i := 0; i < len(maps.height.Pix); i += 4 {
				v := maps.height.Pix[i]
				if v != maps.height.Pix[i+1] || v != maps.height.Pix[i+2] {
					t.Fatalf("style %s height pixel %d is not grayscale", style, i/4)
				}
				if v < minH {
					minH = v
				}
				if v > maxH {
					maxH = v
				}
			}
			if maxH-minH < 60 {
				t.Fatalf("style %s height contrast too flat: min=%d max=%d", style, minH, maxH)
			}

			// Verify roughness and AO are grayscale and normals point outward (Z >= 128).
			for i := 0; i < len(maps.roughness.Pix); i += 4 {
				if maps.roughness.Pix[i] != maps.roughness.Pix[i+1] || maps.roughness.Pix[i] != maps.roughness.Pix[i+2] {
					t.Fatalf("style %s roughness pixel %d is not grayscale", style, i/4)
				}
				if maps.ao.Pix[i] != maps.ao.Pix[i+1] || maps.ao.Pix[i] != maps.ao.Pix[i+2] {
					t.Fatalf("style %s ao pixel %d is not grayscale", style, i/4)
				}
				if maps.normal.Pix[i+2] < 128 {
					t.Fatalf("style %s inverted normal Z=%d at pixel %d", style, maps.normal.Pix[i+2], i/4)
				}
			}

			lumaByStyle[style] = maps.report.MeanLuminance
			roughByStyle[style] = maps.report.MeanRoughness
			stitchByStyle[style] = maps.report.StitchCoverage
		})
	}

	// Saddle tan should be brighter than black pebbled leather.
	if lumaByStyle["stitched-saddle"] <= lumaByStyle["stitched-pebbled"]+0.08 {
		t.Fatalf("expected stitched-saddle luminance (%.4f) > stitched-pebbled luminance (%.4f)",
			lumaByStyle["stitched-saddle"], lumaByStyle["stitched-pebbled"])
	}
	// Vintage distressed leather should be rougher than fresh saddle leather.
	if roughByStyle["stitched-vintage"] <= roughByStyle["stitched-saddle"]+0.04 {
		t.Fatalf("expected stitched-vintage roughness (%.4f) > stitched-saddle roughness (%.4f)",
			roughByStyle["stitched-vintage"], roughByStyle["stitched-saddle"])
	}
	// Double-row pebbled stitching should have more stitch coverage than single-row saddle.
	if stitchByStyle["stitched-pebbled"] <= stitchByStyle["stitched-saddle"] {
		t.Fatalf("expected stitched-pebbled double-row stitchCoverage (%.4f) > stitched-saddle (%.4f)",
			stitchByStyle["stitched-pebbled"], stitchByStyle["stitched-saddle"])
	}
}

func TestTexLeatherStitchSeamlessTileability(t *testing.T) {
	for _, style := range tlthsStyleNames {
		t.Run(style, func(t *testing.T) {
			maps := tlthsSynthesize(tlthsConfig{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: 4,
				Wear:   tlthsStyleDefaultWear(style),
				Seed:   99,
			})
			if maps.report.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s albedo seamlessEdgeDiff=%.4f exceeds 0.08", style, maps.report.SeamlessEdgeDiff)
			}
			normalSeam := tlthsSeamlessEdgeDiff(maps.normal)
			if normalSeam > 0.14 {
				t.Fatalf("style %s normal seamlessEdgeDiff=%.4f exceeds 0.14", style, normalSeam)
			}
			heightSeam := tlthsSeamlessEdgeDiff(maps.height)
			if heightSeam > 0.08 {
				t.Fatalf("style %s height seamlessEdgeDiff=%.4f exceeds 0.08", style, heightSeam)
			}
		})
	}
}

func TestTexLeatherStitchDeterminismWearAndTint(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "run1")
	dir2 := filepath.Join(t.TempDir(), "run2")
	dir3 := filepath.Join(t.TempDir(), "run3")

	cfg := tlthsConfig{
		Style:   "stitched-saddle",
		Width:   64,
		Height:  64,
		Repeat:  4,
		Wear:    0.35,
		WearSet: true,
		Seed:    1337,
	}

	r1, err := tlthsGenerateFiles(dir1+"/", cfg)
	if err != nil {
		t.Fatalf("run1: %v", err)
	}
	r2, err := tlthsGenerateFiles(dir2+"/", cfg)
	if err != nil {
		t.Fatalf("run2: %v", err)
	}
	for _, pair := range [][2]string{
		{r1.Maps.Albedo, r2.Maps.Albedo},
		{r1.Maps.Normal, r2.Maps.Normal},
		{r1.Maps.Roughness, r2.Maps.Roughness},
		{r1.Maps.AO, r2.Maps.AO},
		{r1.Maps.Height, r2.Maps.Height},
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

	cfgDiffSeed := cfg
	cfgDiffSeed.Seed = 2026
	r3, err := tlthsGenerateFiles(dir3+"/", cfgDiffSeed)
	if err != nil {
		t.Fatalf("run3: %v", err)
	}
	a1, _ := os.ReadFile(r1.Maps.Albedo)
	a3, _ := os.ReadFile(r3.Maps.Albedo)
	if bytes.Equal(a1, a3) {
		t.Fatal("expected different seed to produce different albedo output")
	}

	// Higher wear should increase wear coverage and mean roughness on vintage flight jacket.
	lowWear := tlthsSynthesize(tlthsConfig{Style: "stitched-vintage", Width: 64, Height: 64, Repeat: 2, Wear: 0.10, WearSet: true, Seed: 7})
	highWear := tlthsSynthesize(tlthsConfig{Style: "stitched-vintage", Width: 64, Height: 64, Repeat: 2, Wear: 0.90, WearSet: true, Seed: 7})
	if highWear.report.WearCoverage <= lowWear.report.WearCoverage+0.20 {
		t.Fatalf("expected high wear wearCoverage (%.4f) > low wear (%.4f)", highWear.report.WearCoverage, lowWear.report.WearCoverage)
	}
	if highWear.report.MeanRoughness <= lowWear.report.MeanRoughness+0.06 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear (%.4f)", highWear.report.MeanRoughness, lowWear.report.MeanRoughness)
	}

	// Custom tint should shift hide color toward green on saddle leather.
	tintRGB, tintHex, err := tlthsParseHexColor("#2a7c4f")
	if err != nil {
		t.Fatalf("parse tint: %v", err)
	}
	tinted := tlthsSynthesize(tlthsConfig{
		Style:   "stitched-saddle",
		Width:   64,
		Height:  64,
		Repeat:  2,
		Tint:    tintHex,
		TintRGB: tintRGB,
		HasTint: true,
		Wear:    0.15,
		WearSet: true,
		Seed:    7,
	})
	var sumR, sumG float64
	for i := 0; i < len(tinted.albedo.Pix); i += 4 {
		sumR += float64(tinted.albedo.Pix[i])
		sumG += float64(tinted.albedo.Pix[i+1])
	}
	if sumG <= sumR*1.25 {
		t.Fatalf("expected green tint to make G dominate R: sumG=%.0f sumR=%.0f", sumG, sumR)
	}
}

func TestTexLeatherStitchCLIDirectoryPrefixAndJSON(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "saddle_maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "leather",
		"-o", outDir,
		"-style", "stitched-pebbled",
		"-size", "64",
		"-repeat", "4",
		"-tint", "#20242c",
		"-wear", "0.40",
		"-seed", "77",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s stdout=%s", code, ExitOK, stderr.String(), stdout.String())
	}

	var doc struct {
		OK               bool         `json:"ok"`
		Command          string       `json:"command"`
		Out              string       `json:"out"`
		Style            string       `json:"style"`
		Size             int          `json:"size"`
		Repeat           int          `json:"repeat"`
		Tint             string       `json:"tint"`
		Wear             float64      `json:"wear"`
		Seed             int64        `json:"seed"`
		Maps             tlthsOutputs `json:"maps"`
		StitchCoverage   float64      `json:"stitchCoverage"`
		WearCoverage     float64      `json:"wearCoverage"`
		SeamlessEdgeDiff float64      `json:"seamlessEdgeDiff"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected JSON envelope: %+v", doc)
	}
	if doc.Style != "stitched-pebbled" || doc.Size != 64 || doc.Repeat != 4 || doc.Tint != "#20242c" || doc.Seed != 77 {
		t.Fatalf("unexpected report fields: %+v", doc)
	}

	for _, p := range []string{
		doc.Maps.Albedo,
		doc.Maps.Normal,
		doc.Maps.Roughness,
		doc.Maps.AO,
		doc.Maps.Height,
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

	// Prefix (the .png path of the albedo) and plain text output.
	pngPrefix := filepath.Join(dir, "holster.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "leather",
		"-o", pngPrefix,
		"-style", "stitched-vintage",
		"-size", "32",
		"-repeat", "2",
		"-seed", "11",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("prefix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=stitched-vintage") {
		t.Fatalf("expected human-readable summary on stdout, got: %q", stdout.String())
	}
	stem := strings.TrimSuffix(pngPrefix, ".png")
	for _, p := range []string{
		stem + ".png",
		stem + "_normal.png",
		stem + "_roughness.png",
		stem + "_ao.png",
		stem + "_height.png",
	} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected output file %s: %v", p, err)
		}
	}
}

func TestTexLeatherStitchCLIValidationErrors(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "leather")
	cases := [][]string{
		{"gen", "tex", "leather", "-style", "stitched-saddle"},
		{"gen", "tex", "leather", "-style", "stitched-saddle", "extra", "-o", outPath},
		{"gen", "tex", "leather", "-o", outPath, "-style", "unknown"},
		{"gen", "tex", "leather", "-style", "stitched-saddle", "-o", outPath, "-size", "16"},
		{"gen", "tex", "leather", "-style", "stitched-saddle", "-o", outPath, "-size", "4096"},
		{"gen", "tex", "leather", "-style", "stitched-saddle", "-o", outPath, "-repeat", "0"},
		{"gen", "tex", "leather", "-style", "stitched-saddle", "-o", outPath, "-repeat", "32"},
		{"gen", "tex", "leather", "-style", "stitched-saddle", "-o", outPath, "-wear", "-0.1"},
		{"gen", "tex", "leather", "-style", "stitched-saddle", "-o", outPath, "-wear", "1.5"},
		{"gen", "tex", "leather", "-style", "stitched-saddle", "-o", outPath, "-tint", "not-a-hex"},
		{"gen", "tex", "leather", "-style", "stitched-saddle", "-o", outPath, "-tint", "#12345"},
		{"gen", "tex", "leather", "-style", "stitched-saddle", "-o", outPath, "-tint", "#zzzzzz"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
