package text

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

func TestTexTerracottaTileStylesAndMetrics(t *testing.T) {
	lumaByStyle := make(map[string]float64, len(ttrctxStyleNames))
	roughByStyle := make(map[string]float64, len(ttrctxStyleNames))

	for _, style := range ttrctxStyleNames {
		t.Run(style, func(t *testing.T) {
			maps, err := ttrctxSynthesize(ttrctxConfig{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: 4,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("ttrctxSynthesize(%s): %v", style, err)
			}
			if maps.albedo.Bounds().Dx() != 64 || maps.albedo.Bounds().Dy() != 64 {
				t.Fatalf("unexpected albedo bounds: %v", maps.albedo.Bounds())
			}
			if maps.normal.Bounds().Dx() != 64 || maps.roughness.Bounds().Dx() != 64 ||
				maps.ao.Bounds().Dx() != 64 || maps.height.Bounds().Dx() != 64 {
				t.Fatalf("missing or mis-sized PBR maps for style %s", style)
			}
			if maps.report.SeamlessEdgeDiff > 0.10 {
				t.Fatalf("style %s seamlessEdgeDiff=%.4f exceeds threshold 0.10", style, maps.report.SeamlessEdgeDiff)
			}
			if maps.report.MeanLuminance <= 0.08 || maps.report.MeanLuminance >= 0.92 {
				t.Fatalf("style %s meanLuminance=%.4f out of plausible range", style, maps.report.MeanLuminance)
			}
			if maps.report.MeanAO <= 0.30 || maps.report.MeanAO >= 0.99 {
				t.Fatalf("style %s meanAO=%.4f out of plausible range", style, maps.report.MeanAO)
			}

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
			if maxH-minH < 80 {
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

	if roughByStyle["saltillo"] >= roughByStyle["quarry"] {
		t.Fatalf("expected satin-waxed saltillo roughness (%.4f) < unglazed quarry roughness (%.4f)",
			roughByStyle["saltillo"], roughByStyle["quarry"])
	}
	if roughByStyle["hexagonal"] >= roughByStyle["quarry"] {
		t.Fatalf("expected satin tomette hexagonal roughness (%.4f) < unglazed quarry roughness (%.4f)",
			roughByStyle["hexagonal"], roughByStyle["quarry"])
	}
	if lumaByStyle["quarry"] >= lumaByStyle["saltillo"] {
		t.Fatalf("expected dark russet quarry luminance (%.4f) < warm saltillo luminance (%.4f)",
			lumaByStyle["quarry"], lumaByStyle["saltillo"])
	}
}

func TestTexTerracottaTileLatticePeriodicity(t *testing.T) {
	seed := uint64(0x123456789abcdef)
	for _, repeat := range []int{1, 2, 3, 4, 5, 7} {
		for i := 0; i < 16; i++ {
			u := (float64(i) + 0.37) / 16.0
			v := (float64((i*7)%16) + 0.23) / 16.0

			s0 := ttrctxSampleSquareGrid(u, v, repeat, seed)
			su := ttrctxSampleSquareGrid(u+1.0, v, repeat, seed)
			sv := ttrctxSampleSquareGrid(u, v+1.0, repeat, seed)
			for _, other := range []ttrctxSquareCell{su, sv} {
				if s0.idX != other.idX || s0.idY != other.idY || s0.tileHash != other.tileHash {
					t.Fatalf("square repeat=%d (%.3f,%.3f): wrap mismatch: %+v vs %+v", repeat, u, v, s0, other)
				}
				if math.Abs(s0.edgeDist-other.edgeDist) > 1e-9 {
					t.Fatalf("square repeat=%d: edgeDist wrap mismatch: %.6f vs %.6f", repeat, s0.edgeDist, other.edgeDist)
				}
			}

			h0 := ttrctxSampleHexGrid(u, v, repeat, seed)
			hu := ttrctxSampleHexGrid(u+1.0, v, repeat, seed)
			hv := ttrctxSampleHexGrid(u, v+1.0, repeat, seed)
			for _, other := range []ttrctxHexCell{hu, hv} {
				if h0.idC != other.idC || h0.idR != other.idR || h0.tileHash != other.tileHash {
					t.Fatalf("hex repeat=%d (%.3f,%.3f): wrap mismatch: %+v vs %+v", repeat, u, v, h0, other)
				}
				if math.Abs(h0.edgeDist-other.edgeDist) > 1e-9 {
					t.Fatalf("hex repeat=%d: edgeDist wrap mismatch: %.6f vs %.6f", repeat, h0.edgeDist, other.edgeDist)
				}
			}
		}
	}
}

func TestTexTerracottaTileDeterminismSeedWearAndTint(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "run1")
	dir2 := filepath.Join(t.TempDir(), "run2")
	dir3 := filepath.Join(t.TempDir(), "run3")
	dir4 := filepath.Join(t.TempDir(), "run4")
	dir5 := filepath.Join(t.TempDir(), "run5")

	cfg := ttrctxConfig{
		Style:   "saltillo",
		Width:   64,
		Height:  64,
		Repeat:  4,
		Wear:    0.20,
		WearSet: true,
		Seed:    1337,
	}

	r1, err := ttrctxGenerateFiles(dir1, cfg)
	if err != nil {
		t.Fatalf("run1: %v", err)
	}
	r2, err := ttrctxGenerateFiles(dir2, cfg)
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
	r3, err := ttrctxGenerateFiles(dir3, cfgDiffSeed)
	if err != nil {
		t.Fatalf("run3: %v", err)
	}
	a1, _ := os.ReadFile(r1.Maps.Albedo)
	a3, _ := os.ReadFile(r3.Maps.Albedo)
	if bytes.Equal(a1, a3) {
		t.Fatalf("expected different seeds to produce different albedo textures")
	}

	tintRGB, hexStr, err := ttrctxParseHexColor("#c85a32")
	if err != nil {
		t.Fatalf("parse tint: %v", err)
	}
	cfgTinted := cfg
	cfgTinted.HasTint = true
	cfgTinted.Tint = hexStr
	cfgTinted.TintRGB = tintRGB
	r4, err := ttrctxGenerateFiles(dir4, cfgTinted)
	if err != nil {
		t.Fatalf("run4: %v", err)
	}
	a4, _ := os.ReadFile(r4.Maps.Albedo)
	if bytes.Equal(a1, a4) {
		t.Fatalf("expected tinted albedo to differ from untinted albedo")
	}

	cfgHighWear := cfg
	cfgHighWear.Wear = 0.95
	cfgHighWear.WearSet = true
	r5, err := ttrctxGenerateFiles(dir5, cfgHighWear)
	if err != nil {
		t.Fatalf("run5: %v", err)
	}
	if r5.MeanRoughness <= r1.MeanRoughness {
		t.Fatalf("expected higher wear (0.95) to increase roughness: %.4f <= %.4f", r5.MeanRoughness, r1.MeanRoughness)
	}
}

func TestTexTerracottaTileCLIDirectoryAndJSON(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "tomette_hex")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "terracotta",
		"-o", outDir,
		"-style", "tomette",
		"-size", "64",
		"-repeat", "4",
		"-tint", "#b84f32",
		"-wear", "0.35",
		"-seed", "77",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s stdout=%s", code, ExitOK, stderr.String(), stdout.String())
	}

	var doc ttrctxResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected JSON envelope: %+v", doc)
	}
	if doc.Style != "hexagonal" || doc.Size != 64 || doc.Repeat != 4 || doc.Tint != "#b84f32" || doc.Seed != 77 {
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

func TestTexTerracottaTileCLIPrefixAndTextOutput(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "courtyard_quarry.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "terracotta",
		"-o", outFile,
		"-style", "quarry",
		"-size", "64",
		"-repeat", "4",
		"-seed", "12",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s stdout=%s", code, ExitOK, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "style=quarry") {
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

func TestTexTerracottaTileCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := [][]string{
		{"gen", "tex", "terracotta", "-style", "mexican-saltillo"},
		{"gen", "tex", "terracotta", "-style", "mexican-saltillo", "extra-arg", "-o", outDir},
		{"gen", "tex", "terracotta", "-style", "mexican-saltillo", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "terracotta", "-style", "mexican-saltillo", "-o", outDir, "-size", "8"},
		{"gen", "tex", "terracotta", "-style", "mexican-saltillo", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "terracotta", "-style", "mexican-saltillo", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "terracotta", "-style", "mexican-saltillo", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "terracotta", "-style", "mexican-saltillo", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "terracotta", "-style", "mexican-saltillo", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "terracotta", "-style", "mexican-saltillo", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "terracotta", "-style", "mexican-saltillo", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
