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

func TestTexCobbleStreetCLIAllStylesAndMaps(t *testing.T) {
	roughByStyle := make(map[string]float64, len(tcbstValidStyles))
	puddleByStyle := make(map[string]float64, len(tcbstValidStyles))

	for _, style := range tcbstValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "cobblestone",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.45",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("Run(%s) exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				Output           string  `json:"output"`
				Albedo           string  `json:"albedo"`
				Normal           string  `json:"normal"`
				Roughness        string  `json:"roughness"`
				AO               string  `json:"ao"`
				Height           string  `json:"height"`
				Style            string  `json:"style"`
				Size             int     `json:"size"`
				Repeat           int     `json:"repeat"`
				Wear             float64 `json:"wear"`
				Seed             int64   `json:"seed"`
				MeanLuminance    float64 `json:"meanLuminance"`
				MeanRoughness    float64 `json:"meanRoughness"`
				MeanAO           float64 `json:"meanAO"`
				PuddleFraction   float64 `json:"puddleFraction"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Output != doc.Albedo {
				t.Fatalf("output=%q, want albedo=%q", doc.Output, doc.Albedo)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.85 {
				t.Fatalf("style=%s meanLuminance=%.4f out of plausible stone range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness >= 0.92 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible roughness range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.15 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if style == "wet" {
				if doc.PuddleFraction <= 0.01 || doc.PuddleFraction >= 0.90 {
					t.Fatalf("style=wet puddleFraction=%.4f out of plausible range", doc.PuddleFraction)
				}
			} else if doc.PuddleFraction != 0 {
				t.Fatalf("style=%s puddleFraction=%.4f, want 0", style, doc.PuddleFraction)
			}
			roughByStyle[style] = doc.MeanRoughness
			puddleByStyle[style] = doc.PuddleFraction

			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range paths {
				img := tcbstTestDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if !tcbstTestHasVariation(img) {
					t.Fatalf("%s appears uniform/trivial", p)
				}
			}

			// Verify tangent-space normal map faces predominantly +Z (B > 180).
			normImg := tcbstTestDecodePNG(t, doc.Normal)
			var sumB float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					_, _, b, _ := normImg.At(x, y).RGBA()
					sumB += float64(b >> 8)
				}
			}
			meanB := sumB / (64 * 64)
			if meanB < 180 {
				t.Fatalf("style=%s normal map mean B=%.2f, want >= 180 (+Z facing)", style, meanB)
			}
		})
	}

	if roughByStyle["wet"] >= roughByStyle["granite-fan"] || roughByStyle["wet"] >= roughByStyle["medieval"] {
		t.Fatalf("expected wet style roughness (%.4f) to be glossier than fan (%.4f) and medieval (%.4f)",
			roughByStyle["wet"], roughByStyle["granite-fan"], roughByStyle["medieval"])
	}
	if puddleByStyle["wet"] <= 0 {
		t.Fatalf("expected wet style to have standing puddles, got %.4f", puddleByStyle["wet"])
	}
}

func TestTexCobbleStreetCLIFilePrefixTintAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	outPNG := filepath.Join(dir, "boulevard.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "cobblestone",
		"-o", outPNG,
		"-style", "granite-fan",
		"-size", "48",
		"-repeat", "3",
		"-tint", "#7a6658",
		"-wear", "0.55",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, "style=granite-fan") || !strings.Contains(text, "repeat=3") || !strings.Contains(text, "wear=0.55") {
		t.Fatalf("unexpected text output: %s", text)
	}

	expected := []string{
		outPNG,
		filepath.Join(dir, "boulevard_normal.png"),
		filepath.Join(dir, "boulevard_roughness.png"),
		filepath.Join(dir, "boulevard_ao.png"),
		filepath.Join(dir, "boulevard_height.png"),
	}
	for _, p := range expected {
		img := tcbstTestDecodePNG(t, p)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s bounds = %v, want 48x48", p, img.Bounds())
		}
	}
}

func TestTexCobbleStreetDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(outDir string, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "cobblestone",
			"-o", outDir,
			"-style", "medieval",
			"-size", "48",
			"-repeat", "4",
			"-wear", "0.4",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(seed=%s) exit=%d; stderr=%s", seed, code, stderr.String())
		}
		files := []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"}
		out := make(map[string][]byte, len(files))
		for _, f := range files {
			b, err := os.ReadFile(filepath.Join(outDir, f))
			if err != nil {
				t.Fatalf("read %s: %v", f, err)
			}
			out[f] = b
		}
		return out
	}

	a := runOnce(filepath.Join(t.TempDir(), "runA"), "42")
	b := runOnce(filepath.Join(t.TempDir(), "runB"), "42")
	c := runOnce(filepath.Join(t.TempDir(), "runC"), "999")

	for name, ba := range a {
		if !bytes.Equal(ba, b[name]) {
			t.Fatalf("non-deterministic output for %s with identical seed", name)
		}
	}
	if bytes.Equal(a["albedo.png"], c["albedo.png"]) {
		t.Fatalf("expected different seeds to produce different albedo maps")
	}
}

func TestTexCobbleStreetExactPeriodicity(t *testing.T) {
	for _, style := range tcbstValidStyles {
		spec, err := tcbstResolveStyle(style)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}
		opts := tcbstOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.45,
			Seed:   123,
		}
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			p0 := tcbstEvaluatePixel(0.0, coord, opts, spec)
			p1 := tcbstEvaluatePixel(1.0, coord, opts, spec)
			if math.Abs(p0.height-p1.height) > 1e-9 || math.Abs(p0.roughness-p1.roughness) > 1e-9 ||
				math.Abs(p0.stoneMask-p1.stoneMask) > 1e-9 || math.Abs(p0.puddleMask-p1.puddleMask) > 1e-9 ||
				math.Abs(p0.col.r-p1.col.r) > 1e-9 || math.Abs(p0.col.g-p1.col.g) > 1e-9 || math.Abs(p0.col.b-p1.col.b) > 1e-9 {
				t.Fatalf("style=%s X seam mismatch at v=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", style, coord, p0.height, p1.height, p0.roughness, p1.roughness)
			}

			pv0 := tcbstEvaluatePixel(coord, 0.0, opts, spec)
			pv1 := tcbstEvaluatePixel(coord, 1.0, opts, spec)
			if math.Abs(pv0.height-pv1.height) > 1e-9 || math.Abs(pv0.roughness-pv1.roughness) > 1e-9 ||
				math.Abs(pv0.stoneMask-pv1.stoneMask) > 1e-9 || math.Abs(pv0.puddleMask-pv1.puddleMask) > 1e-9 ||
				math.Abs(pv0.col.r-pv1.col.r) > 1e-9 || math.Abs(pv0.col.g-pv1.col.g) > 1e-9 || math.Abs(pv0.col.b-pv1.col.b) > 1e-9 {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", style, coord, pv0.height, pv1.height, pv0.roughness, pv1.roughness)
			}
		}
	}
}

func TestTexCobbleStreetCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "cobblestone", "-style", "granite-fan", "-json"}},
		{"positional-arg", []string{"gen", "tex", "cobblestone", "-style", "granite-fan", "-o", outDir, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "cobblestone", "-o", outDir, "-style", "hex", "-json"}},
		{"size-too-small", []string{"gen", "tex", "cobblestone", "-style", "granite-fan", "-o", outDir, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "cobblestone", "-style", "granite-fan", "-o", outDir, "-size", "4096", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "cobblestone", "-style", "granite-fan", "-o", outDir, "-repeat", "1", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "cobblestone", "-style", "granite-fan", "-o", outDir, "-repeat", "32", "-json"}},
		{"bad-tint", []string{"gen", "tex", "cobblestone", "-style", "granite-fan", "-o", outDir, "-tint", "nothex", "-json"}},
		{"wear-negative", []string{"gen", "tex", "cobblestone", "-style", "granite-fan", "-o", outDir, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "cobblestone", "-style", "granite-fan", "-o", outDir, "-wear", "1.5", "-json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s stdout=%s)", tc.name, code, ExitUsage, stderr.String(), stdout.String())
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

func tcbstTestDecodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return img
}

func tcbstTestHasVariation(img image.Image) bool {
	b := img.Bounds()
	firstR, firstG, firstB, _ := img.At(b.Min.X, b.Min.Y).RGBA()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r != firstR || g != firstG || bl != firstB {
				return true
			}
		}
	}
	return false
}
