package texmo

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

func TestTexMossyRockCLIAllStylesAndMaps(t *testing.T) {
	roughByStyle := make(map[string]float64, len(tmsrkValidStyles))
	lumaByStyle := make(map[string]float64, len(tmsrkValidStyles))

	for _, style := range tmsrkValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "mossyrock",
				"-out", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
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
				Tint             string  `json:"tint"`
				Wear             float64 `json:"wear"`
				Seed             int64   `json:"seed"`
				MossCoverage     float64 `json:"mossCoverage"`
				MeanLuminance    float64 `json:"meanLuminance"`
				MeanRoughness    float64 `json:"meanRoughness"`
				MeanAO           float64 `json:"meanAO"`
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
			if doc.MossCoverage <= 0.05 || doc.MossCoverage >= 0.98 {
				t.Fatalf("style=%s mossCoverage=%.4f out of plausible range", style, doc.MossCoverage)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanAO <= 0.1 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanRoughness <= 0.1 || doc.MeanRoughness > 1.0 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style=%s meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}

			roughByStyle[style] = doc.MeanRoughness
			lumaByStyle[style] = doc.MeanLuminance

			for _, p := range []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height} {
				img := tmsrkTestDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if !tmsrkTestHasNonTrivialVariance(img) {
					t.Fatalf("%s appears flat / constant", p)
				}
			}

			// Tangent-space normal map must point predominantly +Z (B > 128).
			normImg := tmsrkTestDecodePNG(t, doc.Normal)
			var sumB float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					_, _, b, _ := normImg.At(x, y).RGBA()
					b8 := b >> 8
					if b8 < 128 {
						t.Fatalf("style=%s inverted normal Z=%d at (%d,%d)", style, b8, x, y)
					}
					sumB += float64(b8)
				}
			}
			meanB := sumB / (64 * 64)
			if meanB < 180 {
				t.Fatalf("style=%s normal map mean B=%.2f, want >= 180 (+Z facing)", style, meanB)
			}
		})
	}

	// Wet creek river stones must be significantly glossier (lower roughness) than dry forest/ruin rock.
	if roughByStyle["creek"] >= roughByStyle["forest"]-0.15 {
		t.Fatalf("expected creek roughness (%.4f) to be clearly lower than forest (%.4f)", roughByStyle["creek"], roughByStyle["forest"])
	}
	if roughByStyle["creek"] >= roughByStyle["ruin"]-0.20 {
		t.Fatalf("expected creek roughness (%.4f) to be clearly lower than ruin (%.4f)", roughByStyle["creek"], roughByStyle["ruin"])
	}
	if lumaByStyle["creek"] >= lumaByStyle["ruin"] {
		t.Fatalf("expected wet dark creek slate (%.4f) to be darker than ruin limestone (%.4f)", lumaByStyle["creek"], lumaByStyle["ruin"])
	}
}

func TestTexMossyRockCLIFilePrefixTintAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	outPNG := filepath.Join(dir, "cliff.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "mossyrock",
		"-out", outPNG,
		"-style", "ruin",
		"-size", "48",
		"-repeat", "3",
		"-tint", "#88cc99",
		"-wear", "0.75",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, "style=ruin") || !strings.Contains(text, "repeat=3") || !strings.Contains(text, "wear=0.75") {
		t.Fatalf("unexpected text output: %s", text)
	}

	expected := []string{
		outPNG,
		filepath.Join(dir, "cliff_normal.png"),
		filepath.Join(dir, "cliff_roughness.png"),
		filepath.Join(dir, "cliff_ao.png"),
		filepath.Join(dir, "cliff_height.png"),
	}
	for _, p := range expected {
		img := tmsrkTestDecodePNG(t, p)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s bounds = %v, want 48x48", p, img.Bounds())
		}
	}
}

func TestTexMossyRockDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(outDir, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "mossyrock",
			"-out", outDir,
			"-style", "forest",
			"-size", "48",
			"-repeat", "4",
			"-wear", "0.45",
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

func TestTexMossyRockExactPeriodicity(t *testing.T) {
	for _, style := range tmsrkValidStyles {
		spec, err := tmsrkResolveStyle(style)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}
		opts := tmsrkOptions{
			Style:  style,
			Size:   64,
			Repeat: 4,
			Wear:   0.50,
			Seed:   123,
		}
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			p0 := tmsrkEvaluatePixel(0.0, coord, opts, spec)
			p1 := tmsrkEvaluatePixel(1.0, coord, opts, spec)
			if math.Abs(p0.height-p1.height) > 1e-9 || math.Abs(p0.rough-p1.rough) > 1e-9 ||
				math.Abs(p0.cavity-p1.cavity) > 1e-9 || math.Abs(p0.mossMask-p1.mossMask) > 1e-9 ||
				math.Abs(p0.col.r-p1.col.r) > 1e-9 || math.Abs(p0.col.g-p1.col.g) > 1e-9 || math.Abs(p0.col.b-p1.col.b) > 1e-9 {
				t.Fatalf("style=%s X seam mismatch at v=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", style, coord, p0.height, p1.height, p0.rough, p1.rough)
			}

			q0 := tmsrkEvaluatePixel(coord, 0.0, opts, spec)
			q1 := tmsrkEvaluatePixel(coord, 1.0, opts, spec)
			if math.Abs(q0.height-q1.height) > 1e-9 || math.Abs(q0.rough-q1.rough) > 1e-9 ||
				math.Abs(q0.cavity-q1.cavity) > 1e-9 || math.Abs(q0.mossMask-q1.mossMask) > 1e-9 ||
				math.Abs(q0.col.r-q1.col.r) > 1e-9 || math.Abs(q0.col.g-q1.col.g) > 1e-9 || math.Abs(q0.col.b-q1.col.b) > 1e-9 {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", style, coord, q0.height, q1.height, q0.rough, q1.rough)
			}
		}
	}
}

func TestTexMossyRockCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "mossyrock", "-json"}},
		{"positional-arg", []string{"gen", "tex", "mossyrock", "-out", outDir, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "mossyrock", "-out", outDir, "-style", "lava", "-json"}},
		{"size-too-small", []string{"gen", "tex", "mossyrock", "-out", outDir, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "mossyrock", "-out", outDir, "-size", "4096", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "mossyrock", "-out", outDir, "-repeat", "0", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "mossyrock", "-out", outDir, "-repeat", "32", "-json"}},
		{"bad-tint", []string{"gen", "tex", "mossyrock", "-out", outDir, "-tint", "not-a-color", "-json"}},
		{"wear-negative", []string{"gen", "tex", "mossyrock", "-out", outDir, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "mossyrock", "-out", outDir, "-wear", "1.5", "-json"}},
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

func tmsrkTestDecodePNG(t *testing.T, path string) image.Image {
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

func tmsrkTestHasNonTrivialVariance(img image.Image) bool {
	b := img.Bounds()
	var minV, maxV uint32 = 0xffff, 0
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
	return (maxV - minV) > 512
}
