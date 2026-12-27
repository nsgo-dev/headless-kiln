package texst

import (
	"bytes"
	"encoding/json"
	"flag"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestTexMosaicGlassStylesAndMetrics(t *testing.T) {
	lumaByStyle := make(map[string]float64, len(tmsglStyleNames))
	roughSpreadByStyle := make(map[string]uint8, len(tmsglStyleNames))

	for _, style := range tmsglStyleNames {
		t.Run(style, func(t *testing.T) {
			const sz = 128
			maps, err := tmsglSynthesize(tmsglConfig{
				Style:  style,
				Width:  sz,
				Height: sz,
				Repeat: 3,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("tmsglSynthesize(%s): %v", style, err)
			}
			if maps.albedo.Bounds().Dx() != sz || maps.albedo.Bounds().Dy() != sz {
				t.Fatalf("unexpected albedo bounds: %v", maps.albedo.Bounds())
			}
			if maps.normal.Bounds().Dx() != sz || maps.roughness.Bounds().Dx() != sz ||
				maps.ao.Bounds().Dx() != sz || maps.height.Bounds().Dx() != sz {
				t.Fatalf("missing or mis-sized PBR maps for style %s", style)
			}
			if maps.report.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style %s seamlessEdgeDiff=%.4f exceeds threshold 0.12", style, maps.report.SeamlessEdgeDiff)
			}
			if maps.report.MeanLuminance <= 0.08 || maps.report.MeanLuminance >= 0.96 {
				t.Fatalf("style %s meanLuminance=%.4f out of plausible range", style, maps.report.MeanLuminance)
			}
			if maps.report.MeanAO <= 0.30 || maps.report.MeanAO >= 0.99 {
				t.Fatalf("style %s meanAO=%.4f out of plausible range", style, maps.report.MeanAO)
			}

			var minH, maxH uint8 = 255, 0
			var minR, maxR uint8 = 255, 0
			var sumNormalZ float64
			for y := 0; y < sz; y++ {
				for x := 0; x < sz; x++ {
					hv := maps.height.GrayAt(x, y).Y
					if hv < minH {
						minH = hv
					}
					if hv > maxH {
						maxH = hv
					}
					rv := maps.roughness.GrayAt(x, y).Y
					if rv < minR {
						minR = rv
					}
					if rv > maxR {
						maxR = rv
					}
					sumNormalZ += float64(maps.normal.NRGBAAt(x, y).B)
				}
			}
			if maxH-minH < 60 {
				t.Fatalf("style %s height contrast too flat: min=%d max=%d", style, minH, maxH)
			}
			if maxR-minR < 70 {
				t.Fatalf("style %s roughness contrast too flat: min=%d max=%d", style, minR, maxR)
			}
			meanNormalZ := sumNormalZ / float64(sz*sz)
			if meanNormalZ < 160 {
				t.Fatalf("style %s normal map Z channel mean=%.1f too low", style, meanNormalZ)
			}

			lumaByStyle[style] = maps.report.MeanLuminance
			roughSpreadByStyle[style] = maxR - minR
		})
	}

	if lumaByStyle["glassblock"] <= lumaByStyle["cathedral"] {
		t.Fatalf("expected glassblock luminance (%.4f) > cathedral luminance (%.4f)", lumaByStyle["glassblock"], lumaByStyle["cathedral"])
	}
	if roughSpreadByStyle["cathedral"] < 120 {
		t.Fatalf("expected cathedral stark glossy-glass vs matte-lead roughness spread >= 120, got %d", roughSpreadByStyle["cathedral"])
	}
}

func TestTexMosaicGlassStrictPeriodicity(t *testing.T) {
	seed := uint64(0xabcdef1234567890)
	for _, style := range tmsglStyleNames {
		for _, repeat := range []int{1, 2, 3, 5} {
			cfg := tmsglConfig{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: repeat,
				Seed:   17,
			}
			for i := 0; i < 12; i++ {
				u := (float64(i) + 0.29) / 12.0
				v := (float64((i*5)%12) + 0.41) / 12.0
				c0, r0, h0, cr0 := tmsglEvalByStyle(style, u, v, cfg, 0.25, seed)
				cu, ru, hu, cru := tmsglEvalByStyle(style, u+1.0, v, cfg, 0.25, seed)
				cv, rv, hv, crv := tmsglEvalByStyle(style, u, v+1.0, cfg, 0.25, seed)

				for _, sample := range []struct {
					c tmsglRGB
					r float64
					h float64
					k float64
				}{{cu, ru, hu, cru}, {cv, rv, hv, crv}} {
					if math.Abs(c0.r-sample.c.r) > 1e-9 ||
						math.Abs(c0.g-sample.c.g) > 1e-9 ||
						math.Abs(c0.b-sample.c.b) > 1e-9 ||
						math.Abs(r0-sample.r) > 1e-9 ||
						math.Abs(h0-sample.h) > 1e-9 ||
						math.Abs(cr0-sample.k) > 1e-9 {
						t.Fatalf("style=%s repeat=%d (%.3f,%.3f): periodicity mismatch", style, repeat, u, v)
					}
				}
			}
		}
	}
}

func tmsglEvalByStyle(style string, u, v float64, cfg tmsglConfig, wear float64, seed uint64) (tmsglRGB, float64, float64, float64) {
	switch style {
	case "cathedral":
		return tmsglEvalCathedral(u, v, cfg, wear, seed)
	case "tiffany":
		return tmsglEvalTiffany(u, v, cfg, wear, seed)
	default:
		return tmsglEvalGlassBlock(u, v, cfg, wear, seed)
	}
}

func TestTexMosaicGlassDeterminismSeedWearAndTint(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "run1")
	dir2 := filepath.Join(t.TempDir(), "run2")
	dir3 := filepath.Join(t.TempDir(), "run3")
	dir4 := filepath.Join(t.TempDir(), "run4")
	dir5 := filepath.Join(t.TempDir(), "run5")

	cfg := tmsglConfig{
		Style:   "tiffany",
		Width:   64,
		Height:  64,
		Repeat:  3,
		Wear:    0.15,
		WearSet: true,
		Seed:    1337,
	}

	r1, err := tmsglGenerateFiles(dir1, cfg)
	if err != nil {
		t.Fatalf("run1: %v", err)
	}
	r2, err := tmsglGenerateFiles(dir2, cfg)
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
	r3, err := tmsglGenerateFiles(dir3, cfgDiffSeed)
	if err != nil {
		t.Fatalf("run3: %v", err)
	}
	a1, _ := os.ReadFile(r1.Maps.Albedo)
	a3, _ := os.ReadFile(r3.Maps.Albedo)
	if bytes.Equal(a1, a3) {
		t.Fatalf("expected different seeds to produce different albedo textures")
	}

	tintRGB, hexStr, err := tmsglParseHexColor("#3366cc")
	if err != nil {
		t.Fatalf("parse tint: %v", err)
	}
	cfgTinted := cfg
	cfgTinted.HasTint = true
	cfgTinted.Tint = hexStr
	cfgTinted.TintRGB = tintRGB
	r4, err := tmsglGenerateFiles(dir4, cfgTinted)
	if err != nil {
		t.Fatalf("run4: %v", err)
	}
	a4, _ := os.ReadFile(r4.Maps.Albedo)
	if bytes.Equal(a1, a4) {
		t.Fatalf("expected tinted albedo to differ from untinted albedo")
	}

	cfgHighWear := cfg
	cfgHighWear.Wear = 0.90
	r5, err := tmsglGenerateFiles(dir5, cfgHighWear)
	if err != nil {
		t.Fatalf("run5: %v", err)
	}
	if r5.MeanRoughness <= r1.MeanRoughness {
		t.Fatalf("expected higher -wear to increase mean roughness: low=%.4f high=%.4f", r1.MeanRoughness, r5.MeanRoughness)
	}
}

func TestTexMosaicGlassCLIDirectoryAndJSON(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "cathedral_window")

	var stdout, stderr bytes.Buffer
	code := runMosaicglass([]string{
		"gen", "tex", "mosaicglass",
		"-o", outDir,
		"-style", "cathedral",
		"-size", "64",
		"-repeat", "3",
		"-tint", "#cc4422",
		"-wear", "0.35",
		"-seed", "77",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s stdout=%s", code, ExitOK, stderr.String(), stdout.String())
	}

	var doc tmsglResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected JSON envelope: %+v", doc)
	}
	if doc.Style != "cathedral" || doc.Size != 64 || doc.Repeat != 3 || doc.Tint != "#cc4422" || doc.Seed != 77 {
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

func TestTexMosaicGlassCLIPrefixAndTextOutput(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "glassblock_wall.png")

	var stdout, stderr bytes.Buffer
	code := runMosaicglass([]string{
		"gen", "tex", "mosaicglass",
		"-o", outFile,
		"-style", "glassblock",
		"-size", "64",
		"-repeat", "4",
		"-seed", "12",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s stdout=%s", code, ExitOK, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "style=glassblock") {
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

func TestTexMosaicGlassCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := [][]string{
		{"gen", "tex", "mosaicglass"},
		{"gen", "tex", "mosaicglass", "extra-arg", "-o", outDir},
		{"gen", "tex", "mosaicglass", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "mosaicglass", "-o", outDir, "-size", "8"},
		{"gen", "tex", "mosaicglass", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "mosaicglass", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "mosaicglass", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "mosaicglass", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "mosaicglass", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "mosaicglass", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "mosaicglass", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := runMosaicglass(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

var tmsglStyleNames = []string{"cathedral", "tiffany", "glassblock"}

// runMosaicglass runs the leaded windows and the glass blocks as one generator, kiln gen tex mosaicglass, which is what they were.
func runMosaicglass(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return clikit.Run([]*clikit.Command{{Name: "texmosaicglass", Out: clikit.OutMaps, Define: func(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
		return tmsglDefine(a, fs, "mosaicglass", "style", tmsglStyleNames...)
	}}}, args, stdin, stdout, stderr)
}
