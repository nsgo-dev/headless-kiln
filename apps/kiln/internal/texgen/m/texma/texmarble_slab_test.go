package texma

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

func tmrbsImageChannelVariance(img *image.NRGBA) float64 {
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

func tmrbsMeanRGB(img *image.NRGBA) (r, g, b float64) {
	n := len(img.Pix) / 4
	if n == 0 {
		return 0, 0, 0
	}
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i]) / 255.0
		g += float64(img.Pix[i+1]) / 255.0
		b += float64(img.Pix[i+2]) / 255.0
	}
	inv := 1.0 / float64(n)
	return r * inv, g * inv, b * inv
}

func tmrbsEdgeSeamDiff(img *image.NRGBA) float64 {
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

func tmrbsInteriorStepDiff(img *image.NRGBA) float64 {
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

func tmrbsDecodeNRGBA(t *testing.T, path string) *image.NRGBA {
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

func TestTexMarbleSlabCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanLumaByStyle := make(map[string]float64, len(tmrbsStyles))
	meanAOByStyle := make(map[string]float64, len(tmrbsStyles))

	for _, style := range tmrbsStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "marble_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "marble",
				"-o", prefix,
				"-pattern", style,
				"-size", "64",
				"-repeat", "4",
				"-tint", "natural",
				"-wear", "0.25",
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
				Style            string  `json:"pattern"`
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 4 || doc.Tint != "natural" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.06", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.98 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness >= 0.95 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}

			meanLumaByStyle[style] = doc.MeanLuminance
			meanAOByStyle[style] = doc.MeanAO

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
				img := tmrbsDecodeNRGBA(t, mf.path)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", mf.name, img.Bounds())
				}
				if tmrbsImageChannelVariance(img) <= 1e-6 {
					t.Fatalf("style %s %s map is flat/trivial", style, mf.name)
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
				if mf.name == "albedo" && style == "verde" {
					r, g, b := tmrbsMeanRGB(img)
					if g <= r || g <= b {
						t.Fatalf("expected verde albedo green channel (%.4f) to dominate red (%.4f) and blue (%.4f)", g, r, b)
					}
				}
			}
		})
	}

	if meanLumaByStyle["carrara"] <= meanLumaByStyle["nero"]+0.35 {
		t.Fatalf("expected carrara luminance (%.4f) to be much brighter than nero (%.4f)",
			meanLumaByStyle["carrara"], meanLumaByStyle["nero"])
	}
	if meanAOByStyle["verde"] >= meanAOByStyle["carrara"] {
		t.Fatalf("expected verde antique tiles AO (%.4f) to be darker than polished carrara AO (%.4f)",
			meanAOByStyle["verde"], meanAOByStyle["carrara"])
	}
}

func TestTexMarbleSlabSeamlessTiling(t *testing.T) {
	for _, style := range tmrbsStyles {
		for _, rep := range []int{3, 4} {
			t.Run(style, func(t *testing.T) {
				opts := tmrbsOptions{
					Width:  96,
					Height: 96,
					Style:  style,
					Repeat: rep,
					Tint:   tmrbsTintSpec{name: "natural"},
					Wear:   0.30,
					Seed:   42,
				}
				seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
				for _, p := range [][2]float64{{0.0, 0.23}, {0.37, 0.0}, {0.13, 0.71}, {0.89, 0.44}} {
					s0 := tmrbsEvalSurface(p[0], p[1], opts, seed)
					su := tmrbsEvalSurface(p[0]+1.0, p[1], opts, seed)
					sv := tmrbsEvalSurface(p[0], p[1]+1.0, opts, seed)
					if math.Abs(s0.height-su.height) > 1e-9 || math.Abs(s0.height-sv.height) > 1e-9 {
						t.Fatalf("style %s repeat=%d: non-periodic height at (%.2f, %.2f): %.9f vs u+1=%.9f v+1=%.9f",
							style, rep, p[0], p[1], s0.height, su.height, sv.height)
					}
					if math.Abs(s0.albedo.r-su.albedo.r) > 1e-9 || math.Abs(s0.albedo.r-sv.albedo.r) > 1e-9 {
						t.Fatalf("style %s repeat=%d: non-periodic albedo at (%.2f, %.2f)", style, rep, p[0], p[1])
					}
					if math.Abs(s0.roughness-su.roughness) > 1e-9 || math.Abs(s0.roughness-sv.roughness) > 1e-9 {
						t.Fatalf("style %s repeat=%d: non-periodic roughness at (%.2f, %.2f)", style, rep, p[0], p[1])
					}
				}

				if rep == 4 {
					m := tmrbsSynthesize(opts)
					if m.SeamlessEdgeDiff > 0.05 {
						t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.05", style, m.SeamlessEdgeDiff)
					}
					hSeam := tmrbsEdgeSeamDiff(m.Height)
					hInterior := tmrbsInteriorStepDiff(m.Height)
					if hSeam > hInterior*1.5+0.02 {
						t.Fatalf("style %s: height edge seam diff=%.4f exceeds interior step=%.4f", style, hSeam, hInterior)
					}
					nSeam := tmrbsEdgeSeamDiff(m.Normal)
					nInterior := tmrbsInteriorStepDiff(m.Normal)
					if nSeam > nInterior*1.6+0.035 {
						t.Fatalf("style %s: normal edge seam diff=%.4f exceeds interior step=%.4f", style, nSeam, nInterior)
					}
				}
			})
		}
	}
}

func TestTexMarbleSlabDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tmrbsStyles {
		t.Run(style, func(t *testing.T) {
			opts := tmrbsOptions{
				Width:  64,
				Height: 64,
				Style:  style,
				Repeat: 4,
				Tint:   tmrbsTintSpec{name: "natural"},
				Wear:   0.35,
				Seed:   777,
			}
			m1 := tmrbsSynthesize(opts)
			m2 := tmrbsSynthesize(opts)

			if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) {
				t.Fatalf("style %s: albedo is not deterministic", style)
			}
			if !bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) {
				t.Fatalf("style %s: normal is not deterministic", style)
			}
			if !bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) {
				t.Fatalf("style %s: roughness is not deterministic", style)
			}
			if !bytes.Equal(m1.AO.Pix, m2.AO.Pix) {
				t.Fatalf("style %s: ao is not deterministic", style)
			}
			if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
				t.Fatalf("style %s: height is not deterministic", style)
			}

			optsDiff := opts
			optsDiff.Seed = 778
			m3 := tmrbsSynthesize(optsDiff)
			if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
				t.Fatalf("style %s: expected different seed to vary albedo", style)
			}
		})
	}
}

func TestTexMarbleSlabTintsAndWear(t *testing.T) {
	allTints := append(append([]string{}, tmrbsTints...), "#c8a97e")
	for _, tintStr := range allTints {
		tintSpec, err := tmrbsParseTint(tintStr)
		if err != nil {
			t.Fatalf("parse tint %q: %v", tintStr, err)
		}
		m := tmrbsSynthesize(tmrbsOptions{
			Width:  32,
			Height: 32,
			Style:  "carrara",
			Repeat: 2,
			Tint:   tintSpec,
			Wear:   0.30,
			Seed:   42,
		})
		if tmrbsImageChannelVariance(m.Albedo) <= 1e-6 {
			t.Fatalf("tint %s produced flat albedo", tintStr)
		}
	}

	for _, style := range tmrbsStyles {
		lowWear := tmrbsSynthesize(tmrbsOptions{
			Width:  48,
			Height: 48,
			Style:  style,
			Repeat: 4,
			Tint:   tmrbsTintSpec{name: "natural"},
			Wear:   0.0,
			Seed:   42,
		})
		highWear := tmrbsSynthesize(tmrbsOptions{
			Width:  48,
			Height: 48,
			Style:  style,
			Repeat: 4,
			Tint:   tmrbsTintSpec{name: "natural"},
			Wear:   0.9,
			Seed:   42,
		})
		if bytes.Equal(lowWear.Albedo.Pix, highWear.Albedo.Pix) {
			t.Fatalf("style %s: expected high wear to visibly change albedo", style)
		}
		if highWear.MeanRoughness <= lowWear.MeanRoughness+0.05 {
			t.Fatalf("style %s: expected high wear roughness (%.4f) > low wear roughness (%.4f) + 0.05",
				style, highWear.MeanRoughness, lowWear.MeanRoughness)
		}
	}
}

func TestTexMarbleSlabOutputModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "marble_maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "marble",
		"-o", outDir,
		"-pattern", "nero",
		"-size", "32",
		"-repeat", "2",
		"-tint", "champagne",
		"-wear", "0.20",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "pattern=nero") || !strings.Contains(stdout.String(), "tint=champagne") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// The .png path of the albedo.
	pngPath := filepath.Join(dir, "slab.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "marble",
		"-o", pngPath,
		"-pattern", "verde",
		"-size", "32",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "slab.png")); err != nil {
		t.Fatalf("expected slab.png: %v", err)
	}
}

func TestTexMarbleSlabCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "ms")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "marble", "-pattern", "carrara", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "marble", "-pattern", "carrara", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "marble", "-o", out, "-pattern", "unknown", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "marble", "-pattern", "carrara", "-o", out, "-tint", "magenta", "-json"}, ExitUsage},
		{"bad-hex-tint", []string{"gen", "tex", "marble", "-pattern", "carrara", "-o", out, "-tint", "#zzzzzz", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "marble", "-pattern", "carrara", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "marble", "-pattern", "carrara", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"zero-repeat", []string{"gen", "tex", "marble", "-pattern", "carrara", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "marble", "-pattern", "carrara", "-o", out, "-repeat", "32", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "marble", "-pattern", "carrara", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "marble", "-pattern", "carrara", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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
