package texsl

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

func tsltfImageChannelVariance(img *image.NRGBA) float64 {
	var sum, sumSq float64
	n := len(img.Pix) / 4
	if n == 0 {
		return 0
	}
	for i := 0; i < len(img.Pix); i += 4 {
		v := (0.2126*float64(img.Pix[i]) + 0.7152*float64(img.Pix[i+1]) + 0.0722*float64(img.Pix[i+2])) / 255.0
		sum += v
		sumSq += v * v
	}
	mean := sum / float64(n)
	return math.Max(0, sumSq/float64(n)-mean*mean)
}

func tsltfMeanChroma(img *image.NRGBA) float64 {
	n := len(img.Pix) / 4
	if n == 0 {
		return 0
	}
	var sum float64
	for i := 0; i < len(img.Pix); i += 4 {
		r := float64(img.Pix[i]) / 255.0
		g := float64(img.Pix[i+1]) / 255.0
		b := float64(img.Pix[i+2]) / 255.0
		hi := math.Max(r, math.Max(g, b))
		lo := math.Min(r, math.Min(g, b))
		sum += hi - lo
	}
	return sum / float64(n)
}

func tsltfEdgeSeamDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var diff float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		diff += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		diff += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	return diff / float64(w+h)
}

func tsltfInteriorStepDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var diff float64
	midX := w / 2
	midY := h / 2
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(midX, y)
		c1 := img.NRGBAAt(midX-1, y)
		diff += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, midY)
		c1 := img.NRGBAAt(x, midY-1)
		diff += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	return diff / float64(w+h)
}

func tsltfDecodeNRGBA(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.Set(x-b.Min.X, y-b.Min.Y, img.At(x, y))
		}
	}
	return out
}

func TestTexSlateFloorCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanRoughByStyle := make(map[string]float64, len(tsltfStyles))
	chromaByStyle := make(map[string]float64, len(tsltfStyles))

	for _, style := range tsltfStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "slate_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "slate",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-tint", "charcoal",
				"-wear", "0.35",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				OutPrefix        string  `json:"outPrefix"`
				Albedo           string  `json:"albedo"`
				Normal           string  `json:"normal"`
				Roughness        string  `json:"roughness"`
				AO               string  `json:"ao"`
				Height           string  `json:"height"`
				Size             int     `json:"size"`
				Style            string  `json:"style"`
				Repeat           int     `json:"repeat"`
				Tint             string  `json:"tint"`
				Wear             float64 `json:"wear"`
				Seed             int64   `json:"seed"`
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 4 || doc.Tint != "charcoal" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.06", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.04 || doc.MeanLuminance >= 0.80 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.20 || doc.MeanRoughness >= 0.96 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			meanRoughByStyle[style] = doc.MeanRoughness

			mapFiles := []struct {
				name      string
				path      string
				grayscale bool
			}{
				{"albedo", doc.Albedo, false},
				{"normal", doc.Normal, false},
				{"roughness", doc.Roughness, true},
				{"ao", doc.AO, true},
				{"height", doc.Height, true},
			}
			for _, mf := range mapFiles {
				img := tsltfDecodeNRGBA(t, mf.path)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", mf.name, img.Bounds())
				}
				if tsltfImageChannelVariance(img) <= 1e-6 {
					t.Fatalf("style %s %s map is flat/trivial", style, mf.name)
				}
				if mf.name == "albedo" {
					chromaByStyle[style] = tsltfMeanChroma(img)
				}
				if mf.grayscale {
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
							t.Fatalf("style %s %s map not grayscale at pixel %d", style, mf.name, i/4)
						}
					}
				}
				if mf.name == "normal" {
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i+2] < 128 {
							t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, img.Pix[i+2], i/4)
						}
					}
				}
			}
		})
	}

	if meanRoughByStyle["honed"] >= meanRoughByStyle["ashlar"] {
		t.Fatalf("expected honed roughness (%.4f) to be smoother than ashlar cleft slate (%.4f)",
			meanRoughByStyle["honed"], meanRoughByStyle["ashlar"])
	}
	if chromaByStyle["multicolor"] <= chromaByStyle["ashlar"] {
		t.Fatalf("expected multicolor slate chroma (%.4f) to exceed monochrome charcoal ashlar (%.4f)",
			chromaByStyle["multicolor"], chromaByStyle["ashlar"])
	}
}

func TestTexSlateFloorSeamlessTiling(t *testing.T) {
	for _, style := range tsltfStyles {
		t.Run(style, func(t *testing.T) {
			opts := tsltfOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 4,
				Tint:   "charcoal",
				Wear:   0.30,
				Seed:   42,
			}
			pal := tsltfLookupPalette(opts.Tint)
			seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
			for _, p := range [][2]float64{{0.0, 0.23}, {0.37, 0.0}, {0.13, 0.71}, {0.89, 0.44}} {
				s0 := tsltfEvalSurface(p[0], p[1], opts, pal, seed)
				su := tsltfEvalSurface(p[0]+1.0, p[1], opts, pal, seed)
				sv := tsltfEvalSurface(p[0], p[1]+1.0, opts, pal, seed)
				if math.Abs(s0.height-su.height) > 1e-9 || math.Abs(s0.height-sv.height) > 1e-9 {
					t.Fatalf("style %s: non-periodic height at (%.2f, %.2f): %.9f vs u+1=%.9f v+1=%.9f",
						style, p[0], p[1], s0.height, su.height, sv.height)
				}
				if math.Abs(s0.albedo.r-su.albedo.r) > 1e-9 || math.Abs(s0.albedo.r-sv.albedo.r) > 1e-9 {
					t.Fatalf("style %s: non-periodic albedo at (%.2f, %.2f)", style, p[0], p[1])
				}
			}

			m := tsltfSynthesize(opts)
			if m.SeamlessEdgeDiff > 0.05 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.05", style, m.SeamlessEdgeDiff)
			}
			hSeam := tsltfEdgeSeamDiff(m.Height)
			hInterior := tsltfInteriorStepDiff(m.Height)
			if hSeam > hInterior*1.5+0.02 {
				t.Fatalf("style %s: height edge seam diff=%.4f exceeds interior step=%.4f", style, hSeam, hInterior)
			}
			nSeam := tsltfEdgeSeamDiff(m.Normal)
			nInterior := tsltfInteriorStepDiff(m.Normal)
			if nSeam > nInterior*1.6+0.03 {
				t.Fatalf("style %s: normal edge seam diff=%.4f exceeds interior step=%.4f", style, nSeam, nInterior)
			}
		})
	}
}

func TestTexSlateFloorDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tsltfStyles {
		t.Run(style, func(t *testing.T) {
			optsA := tsltfOptions{Width: 64, Height: 64, Style: style, Repeat: 3, Tint: "bluegrey", Wear: 0.3, Seed: 77}
			optsB := optsA
			optsC := optsA
			optsC.Seed = 888

			mA := tsltfSynthesize(optsA)
			mB := tsltfSynthesize(optsB)
			mC := tsltfSynthesize(optsC)

			if !bytes.Equal(mA.Albedo.Pix, mB.Albedo.Pix) || !bytes.Equal(mA.Normal.Pix, mB.Normal.Pix) || !bytes.Equal(mA.Height.Pix, mB.Height.Pix) {
				t.Fatalf("style %s: identical options produced non-deterministic output", style)
			}
			if bytes.Equal(mA.Albedo.Pix, mC.Albedo.Pix) {
				t.Fatalf("style %s: different seeds produced identical albedo", style)
			}
		})
	}
}

func TestTexSlateFloorWearAndTintVariation(t *testing.T) {
	clean := tsltfSynthesize(tsltfOptions{Width: 64, Height: 64, Style: "ashlar", Repeat: 4, Tint: "charcoal", Wear: 0.0, Seed: 42})
	worn := tsltfSynthesize(tsltfOptions{Width: 64, Height: 64, Style: "ashlar", Repeat: 4, Tint: "charcoal", Wear: 0.9, Seed: 42})
	if bytes.Equal(clean.Albedo.Pix, worn.Albedo.Pix) {
		t.Fatalf("expected wear=0.9 to alter albedo relative to wear=0.0")
	}
	if bytes.Equal(clean.Roughness.Pix, worn.Roughness.Pix) {
		t.Fatalf("expected wear=0.9 to alter roughness relative to wear=0.0")
	}

	seen := make([][]byte, 0, len(tsltfTints))
	for _, tint := range tsltfTints {
		m := tsltfSynthesize(tsltfOptions{Width: 32, Height: 32, Style: "ashlar", Repeat: 2, Tint: tint, Wear: 0.25, Seed: 42})
		for i, prev := range seen {
			if bytes.Equal(prev, m.Albedo.Pix) {
				t.Fatalf("tint %s produced identical albedo to tint %s", tint, tsltfTints[i])
			}
		}
		seen = append(seen, m.Albedo.Pix)
	}
}

func TestTexSlateFloorDirectoryOutputAndTextMode(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "slate_dir")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "slate",
		"-o", outDir + string(os.PathSeparator),
		"-style", "honed",
		"-size", "32",
		"-repeat", "2",
		"-tint", "graphite",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=honed") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		p := filepath.Join(outDir, name)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected file %s: %v", p, err)
		}
	}
}

func TestTexSlateFloorInvalidFlagsAndHelp(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing out", []string{"gen", "tex", "slate", "-style", "ashlar"}, ExitUsage},
		{"bad style", []string{"gen", "tex", "slate", "-o", "/tmp/x", "-style", "marble"}, ExitUsage},
		{"bad tint", []string{"gen", "tex", "slate", "-style", "ashlar", "-o", "/tmp/x", "-tint", "magenta"}, ExitUsage},
		{"size too small", []string{"gen", "tex", "slate", "-style", "ashlar", "-o", "/tmp/x", "-size", "8"}, ExitUsage},
		{"repeat too large", []string{"gen", "tex", "slate", "-style", "ashlar", "-o", "/tmp/x", "-repeat", "32"}, ExitUsage},
		{"wear out of range", []string{"gen", "tex", "slate", "-style", "ashlar", "-o", "/tmp/x", "-wear", "1.5"}, ExitUsage},
		{"positional arg", []string{"gen", "tex", "slate", "-style", "ashlar", "-o", "/tmp/x", "extra"}, ExitUsage},
		{"help flag", []string{"gen", "tex", "slate", "-style", "ashlar", "-h"}, ExitOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != tc.want {
				t.Fatalf("%s: exit=%d, want %d; stdout=%q stderr=%q", tc.name, code, tc.want, stdout.String(), stderr.String())
			}
		})
	}
}
