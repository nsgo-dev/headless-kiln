package texh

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

func TestTexHerringboneStylesAndMetrics(t *testing.T) {
	lumaByStyle := make(map[string]float64, len(thrrgStyleNames))
	roughByStyle := make(map[string]float64, len(thrrgStyleNames))

	for _, style := range thrrgStyleNames {
		t.Run(style, func(t *testing.T) {
			maps, err := thrrgSynthesize(thrrgConfig{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: 3,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("thrrgSynthesize(%s): %v", style, err)
			}
			if maps.albedo.Bounds().Dx() != 64 || maps.albedo.Bounds().Dy() != 64 {
				t.Fatalf("unexpected albedo bounds: %v", maps.albedo.Bounds())
			}
			if maps.normal.Bounds().Dx() != 64 || maps.roughness.Bounds().Dx() != 64 ||
				maps.ao.Bounds().Dx() != 64 || maps.height.Bounds().Dx() != 64 {
				t.Fatalf("missing or mis-sized PBR maps for style %s", style)
			}
			if maps.report.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style %s seamlessEdgeDiff=%.4f exceeds threshold 0.12", style, maps.report.SeamlessEdgeDiff)
			}
			if maps.report.MeanLuminance <= 0.05 || maps.report.MeanLuminance >= 0.96 {
				t.Fatalf("style %s meanLuminance=%.4f out of plausible range", style, maps.report.MeanLuminance)
			}
			if maps.report.MeanAO <= 0.30 || maps.report.MeanAO >= 0.99 {
				t.Fatalf("style %s meanAO=%.4f out of plausible range", style, maps.report.MeanAO)
			}

			// Verify height map has real relief variation.
			var minH, maxH uint8 = 255, 0
			var sumNormalZ float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					v := maps.height.GrayAt(x, y).Y
					if v < minH {
						minH = v
					}
					if v > maxH {
						maxH = v
					}
					sumNormalZ += float64(maps.normal.NRGBAAt(x, y).B)
				}
			}
			if maxH-minH < 60 {
				t.Fatalf("style %s height contrast too flat: min=%d max=%d", style, minH, maxH)
			}
			meanNormalZ := sumNormalZ / (64.0 * 64.0)
			if meanNormalZ < 160 {
				t.Fatalf("style %s normal map Z channel mean=%.1f too low", style, meanNormalZ)
			}

			lumaByStyle[style] = maps.report.MeanLuminance
			roughByStyle[style] = maps.report.MeanRoughness
		})
	}

	if roughByStyle["tile"] >= roughByStyle["brick"] {
		t.Fatalf("expected glazed tile roughness (%.4f) < brick roughness (%.4f)", roughByStyle["tile"], roughByStyle["brick"])
	}
	if roughByStyle["tile"] >= roughByStyle["tweed"] {
		t.Fatalf("expected glazed tile roughness (%.4f) < tweed roughness (%.4f)", roughByStyle["tile"], roughByStyle["tweed"])
	}
	if lumaByStyle["tile"] <= lumaByStyle["brick"] {
		t.Fatalf("expected glazed tile luminance (%.4f) > brick luminance (%.4f)", lumaByStyle["tile"], lumaByStyle["brick"])
	}
}

func TestTexHerringboneLatticePeriodicity(t *testing.T) {
	seed := uint64(0x123456789abcdef)
	for _, aspect := range []int{2, 3, 4} {
		for _, repeat := range []int{1, 2, 5} {
			for i := 0; i < 16; i++ {
				u := (float64(i) + 0.37) / 16.0
				v := (float64((i*7)%16) + 0.23) / 16.0
				c0 := thrrgSampleHerringbone(u, v, repeat, aspect, seed)
				cu := thrrgSampleHerringbone(u+1.0, v, repeat, aspect, seed)
				cv := thrrgSampleHerringbone(u, v+1.0, repeat, aspect, seed)
				for _, other := range []thrrgCell{cu, cv} {
					if c0.orient != other.orient || c0.idS != other.idS || c0.idT != other.idT || c0.brickHash != other.brickHash {
						t.Fatalf("aspect=%d repeat=%d (%.3f,%.3f): lattice wrap mismatch: %+v vs %+v", aspect, repeat, u, v, c0, other)
					}
					if math.Abs(c0.along-other.along) > 1e-9 || math.Abs(c0.across-other.across) > 1e-9 {
						t.Fatalf("aspect=%d repeat=%d: local coords wrap mismatch: (%.6f,%.6f) vs (%.6f,%.6f)",
							aspect, repeat, c0.along, c0.across, other.along, other.across)
					}
				}
			}
		}
	}
}

func TestTexHerringboneDeterminismSeedAndTint(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "run1")
	dir2 := filepath.Join(t.TempDir(), "run2")
	dir3 := filepath.Join(t.TempDir(), "run3")
	dir4 := filepath.Join(t.TempDir(), "run4")

	cfg := thrrgConfig{
		Style:   "parquet",
		Width:   64,
		Height:  64,
		Repeat:  4,
		Wear:    0.30,
		WearSet: true,
		Seed:    1337,
	}

	r1, err := thrrgGenerateFiles(dir1, cfg)
	if err != nil {
		t.Fatalf("run1: %v", err)
	}
	r2, err := thrrgGenerateFiles(dir2, cfg)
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
	cfgDiffSeed.Seed = 9999
	r3, err := thrrgGenerateFiles(dir3, cfgDiffSeed)
	if err != nil {
		t.Fatalf("run3: %v", err)
	}
	a1, _ := os.ReadFile(r1.Maps.Albedo)
	a3, _ := os.ReadFile(r3.Maps.Albedo)
	if bytes.Equal(a1, a3) {
		t.Fatalf("expected different seeds to produce different albedo textures")
	}

	tintRGB, hexStr, err := thrrgParseHexColor("#2266aa")
	if err != nil {
		t.Fatalf("parse tint: %v", err)
	}
	cfgTinted := cfg
	cfgTinted.HasTint = true
	cfgTinted.Tint = hexStr
	cfgTinted.TintRGB = tintRGB
	r4, err := thrrgGenerateFiles(dir4, cfgTinted)
	if err != nil {
		t.Fatalf("run4: %v", err)
	}
	a4, _ := os.ReadFile(r4.Maps.Albedo)
	if bytes.Equal(a1, a4) {
		t.Fatalf("expected tinted albedo to differ from untinted albedo")
	}
}

func TestTexHerringboneCLIDirectoryAndJSON(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "herringbone_brick")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "herringbone",
		"-o", outDir,
		"-style", "brick",
		"-size", "64",
		"-repeat", "3",
		"-tint", "#a84a2e",
		"-wear", "0.45",
		"-seed", "77",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s stdout=%s", code, ExitOK, stderr.String(), stdout.String())
	}

	var doc thrrgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected JSON envelope: %+v", doc)
	}
	if doc.Style != "brick" || doc.Size != 64 || doc.Repeat != 3 || doc.Tint != "#a84a2e" || doc.Seed != 77 {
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
}

func TestTexHerringboneCLIPrefixAndTextOutput(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "oak_parquet.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "herringbone",
		"-o", outFile,
		"-style", "parquet",
		"-size", "64",
		"-repeat", "4",
		"-seed", "12",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s stdout=%s", code, ExitOK, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "style=parquet") {
		t.Fatalf("expected human-readable summary on stdout, got: %q", stdout.String())
	}

	stem := strings.TrimSuffix(outFile, ".png")
	for _, p := range []string{
		outFile,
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

func TestTexHerringboneCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := [][]string{
		{"gen", "tex", "herringbone"},
		{"gen", "tex", "herringbone", "extra-arg", "-o", outDir},
		{"gen", "tex", "herringbone", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "herringbone", "-o", outDir, "-size", "8"},
		{"gen", "tex", "herringbone", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "herringbone", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "herringbone", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "herringbone", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "herringbone", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "herringbone", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "herringbone", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
