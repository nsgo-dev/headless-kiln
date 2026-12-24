package texf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexForestFloorStylesAndJSON(t *testing.T) {
	dir := t.TempDir()
	lumaByStyle := make(map[string]float64, len(tfrflStyleNames))
	roughByStyle := make(map[string]float64, len(tfrflStyleNames))

	for _, style := range tfrflStyleNames {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "ff_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "forestfloor",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.35",
				"-seed", "42",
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
				Tint             string       `json:"tint"`
				Wear             float64      `json:"wear"`
				Seed             int64        `json:"seed"`
				Maps             tfrflOutputs `json:"maps"`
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
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.03 || doc.MeanLuminance >= 0.90 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible woodland range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.25 || doc.MeanRoughness >= 0.98 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.30 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}

			lumaByStyle[style] = doc.MeanLuminance
			roughByStyle[style] = doc.MeanRoughness

			allPaths := []string{
				doc.Maps.Albedo,
				doc.Maps.Normal,
				doc.Maps.Roughness,
				doc.Maps.AO,
				doc.Maps.Height,
			}
			for _, p := range allPaths {
				f, err := os.Open(p)
				if err != nil {
					t.Fatalf("open %s: %v", p, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s: %v", p, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
			}

			// Verify grayscale maps have equal RGB channels and non-trivial relief.
			for _, p := range []string{doc.Maps.Roughness, doc.Maps.AO, doc.Maps.Height} {
				img := clikittest.ReadNRGBA(t, p)
				var minV, maxV uint8 = 255, 0
				for i := 0; i < len(img.Pix); i += 4 {
					r, g, b := img.Pix[i], img.Pix[i+1], img.Pix[i+2]
					if r != g || g != b {
						t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", p, r, g, b)
					}
					if r < minV {
						minV = r
					}
					if r > maxV {
						maxV = r
					}
				}
				if p == doc.Maps.Height && maxV-minV < 120 {
					t.Fatalf("style %s height contrast too flat: min=%d max=%d", style, minV, maxV)
				}
			}

			// Verify tangent-space normals always point outward (B >= 128).
			normImg := clikittest.ReadNRGBA(t, doc.Maps.Normal)
			for i := 0; i < len(normImg.Pix); i += 4 {
				if normImg.Pix[i+2] < 128 {
					t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, normImg.Pix[i+2], i/4)
				}
			}
		})
	}

	if lumaByStyle["autumn"] <= lumaByStyle["humus"] {
		t.Fatalf("expected autumn leaf litter (%.4f) to be brighter than dark humus (%.4f)",
			lumaByStyle["autumn"], lumaByStyle["humus"])
	}
	if roughByStyle["needles"] <= roughByStyle["humus"] {
		t.Fatalf("expected dry pine-needle duff roughness (%.4f) > damp humus roughness (%.4f)",
			roughByStyle["needles"], roughByStyle["humus"])
	}
}

func tfrflInteriorStepDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var sum, count float64
	midX := w / 2
	midY := h / 2
	for y := 0; y < h; y++ {
		cA := img.NRGBAAt(midX, y)
		cB := img.NRGBAAt(midX+1, y)
		sum += math.Abs(float64(cA.R)-float64(cB.R)) +
			math.Abs(float64(cA.G)-float64(cB.G)) +
			math.Abs(float64(cA.B)-float64(cB.B))
		count += 3.0 * 255.0
	}
	for x := 0; x < w; x++ {
		cA := img.NRGBAAt(x, midY)
		cB := img.NRGBAAt(x, midY+1)
		sum += math.Abs(float64(cA.R)-float64(cB.R)) +
			math.Abs(float64(cA.G)-float64(cB.G)) +
			math.Abs(float64(cA.B)-float64(cB.B))
		count += 3.0 * 255.0
	}
	return sum / count
}

func TestTexForestFloorSeamlessTiling(t *testing.T) {
	for _, style := range tfrflStyleNames {
		t.Run(style, func(t *testing.T) {
			maps, err := tfrflSynthesize(tfrflConfig{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: 4,
				Wear:   0.35,
				Seed:   108,
			})
			if err != nil {
				t.Fatalf("tfrflSynthesize(%s): %v", style, err)
			}
			albedoInterior := tfrflInteriorStepDiff(maps.albedo)
			if maps.report.SeamlessEdgeDiff > 0.09 || maps.report.SeamlessEdgeDiff > albedoInterior*1.6+0.02 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f vs interior=%.4f", style, maps.report.SeamlessEdgeDiff, albedoInterior)
			}
			heightSeam := tfrflSeamlessEdgeDiff(maps.height)
			heightInterior := tfrflInteriorStepDiff(maps.height)
			if heightSeam > heightInterior*1.6+0.02 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f vs interior=%.4f", style, heightSeam, heightInterior)
			}
			normalSeam := tfrflSeamlessEdgeDiff(maps.normal)
			normalInterior := tfrflInteriorStepDiff(maps.normal)
			if normalSeam > normalInterior*1.6+0.03 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f vs interior=%.4f", style, normalSeam, normalInterior)
			}
		})
	}
}

func TestTexForestFloorDeterminismAndSeedVariation(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "run1")
	dir2 := filepath.Join(t.TempDir(), "run2")
	dir3 := filepath.Join(t.TempDir(), "run3")

	cfg := tfrflConfig{
		Style:  "autumn",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.40,
		Seed:   2026,
	}

	r1, err := tfrflGenerateFiles(dir1, cfg)
	if err != nil {
		t.Fatalf("run1: %v", err)
	}
	r2, err := tfrflGenerateFiles(dir2, cfg)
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

	cfg.Seed = 9999
	r3, err := tfrflGenerateFiles(dir3, cfg)
	if err != nil {
		t.Fatalf("run3: %v", err)
	}
	a1, _ := os.ReadFile(r1.Maps.Albedo)
	a3, _ := os.ReadFile(r3.Maps.Albedo)
	if bytes.Equal(a1, a3) {
		t.Fatal("expected different seeds to produce different albedo output")
	}
}

func TestTexForestFloorOutputModesTintAndWear(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode + text output.
	outDir := filepath.Join(dir, "woodland_maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "forestfloor",
		"-o", outDir,
		"-style", "needles",
		"-size", "32",
		"-repeat", "3",
		"-tint", "#33aa44",
		"-wear", "0.5",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=needles") || !strings.Contains(stdout.String(), "repeat=3") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "floor.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "forestfloor",
		"-o", pngPath,
		"-style", "humus",
		"-size", "32",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "floor_albedo.png")); err != nil {
		t.Fatalf("expected floor_albedo.png: %v", err)
	}

	// Higher wear on humus should expand damp wet pockets and lower mean roughness.
	dryHumus, err := tfrflSynthesize(tfrflConfig{Style: "humus", Width: 64, Height: 64, Repeat: 4, Wear: 0.05, Seed: 42})
	if err != nil {
		t.Fatalf("dry humus: %v", err)
	}
	wetHumus, err := tfrflSynthesize(tfrflConfig{Style: "humus", Width: 64, Height: 64, Repeat: 4, Wear: 0.90, Seed: 42})
	if err != nil {
		t.Fatalf("wet humus: %v", err)
	}
	if wetHumus.report.MeanRoughness >= dryHumus.report.MeanRoughness-0.05 {
		t.Fatalf("expected high-wear wet humus roughness (%.4f) to be clearly lower than low-wear humus (%.4f)",
			wetHumus.report.MeanRoughness, dryHumus.report.MeanRoughness)
	}
}

func TestTexForestFloorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "ff")

	cases := [][]string{
		{"gen", "tex", "forestfloor"},
		{"gen", "tex", "forestfloor", "extra-arg", "-o", out},
		{"gen", "tex", "forestfloor", "-o", out, "-style", "desert"},
		{"gen", "tex", "forestfloor", "-o", out, "-size", "16"},
		{"gen", "tex", "forestfloor", "-o", out, "-size", "8192"},
		{"gen", "tex", "forestfloor", "-o", out, "-repeat", "0"},
		{"gen", "tex", "forestfloor", "-o", out, "-repeat", "64"},
		{"gen", "tex", "forestfloor", "-o", out, "-wear", "-0.1"},
		{"gen", "tex", "forestfloor", "-o", out, "-wear", "1.5"},
		{"gen", "tex", "forestfloor", "-o", out, "-tint", "not-a-color"},
		{"gen", "tex", "forestfloor", "-o", out, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
