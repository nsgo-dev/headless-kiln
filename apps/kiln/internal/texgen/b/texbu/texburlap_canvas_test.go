package texbu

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

func twvbrImageChannelVariance(img *image.NRGBA) float64 {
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

func twvbrEdgeSeamDiff(img *image.NRGBA) float64 {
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

func twvbrInteriorStepDiff(img *image.NRGBA) float64 {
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

func twvbrDecodeNRGBA(t *testing.T, path string) *image.NRGBA {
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

func TestTexWovenBurlapCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanAOByStyle := make(map[string]float64, len(twvbrStyles))

	for _, style := range twvbrStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "burlap_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "burlap",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-tint", "natural",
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 4 || doc.Tint != "natural" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.85 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.55 || doc.MeanRoughness >= 0.99 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible textile range", style, doc.MeanRoughness)
			}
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
				img := twvbrDecodeNRGBA(t, mf.path)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", mf.name, img.Bounds())
				}
				if twvbrImageChannelVariance(img) <= 1e-6 {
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
			}
		})
	}

	if meanAOByStyle["jute"] >= meanAOByStyle["canvas-sandbag"] {
		t.Fatalf("expected loose-weave jute AO (%.4f) to be darker than tight sandbag weave AO (%.4f)",
			meanAOByStyle["jute"], meanAOByStyle["canvas-sandbag"])
	}
}

func TestTexWovenBurlapSeamlessTiling(t *testing.T) {
	for _, style := range twvbrStyles {
		t.Run(style, func(t *testing.T) {
			opts := twvbrOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 4,
				Tint:   "natural",
				Wear:   0.30,
				Seed:   42,
			}
			pal := twvbrLookupPalette(opts.Tint)
			spec := twvbrLookupSpec(opts)
			seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
			for _, p := range [][2]float64{{0.0, 0.23}, {0.37, 0.0}, {0.13, 0.71}, {0.89, 0.44}} {
				s0 := twvbrEvalSurface(p[0], p[1], opts, pal, spec, seed)
				su := twvbrEvalSurface(p[0]+1.0, p[1], opts, pal, spec, seed)
				sv := twvbrEvalSurface(p[0], p[1]+1.0, opts, pal, spec, seed)
				if math.Abs(s0.height-su.height) > 1e-9 || math.Abs(s0.height-sv.height) > 1e-9 {
					t.Fatalf("style %s: non-periodic height at (%.2f, %.2f): %.9f vs u+1=%.9f v+1=%.9f",
						style, p[0], p[1], s0.height, su.height, sv.height)
				}
				if math.Abs(s0.albedo.r-su.albedo.r) > 1e-9 || math.Abs(s0.albedo.r-sv.albedo.r) > 1e-9 {
					t.Fatalf("style %s: non-periodic albedo at (%.2f, %.2f)", style, p[0], p[1])
				}
			}

			m := twvbrSynthesize(opts)
			aSeam := twvbrEdgeSeamDiff(m.Albedo)
			aInterior := twvbrInteriorStepDiff(m.Albedo)
			if aSeam > aInterior*1.6+0.025 {
				t.Fatalf("style %s: albedo edge seam diff=%.4f exceeds interior step=%.4f", style, aSeam, aInterior)
			}
			hSeam := twvbrEdgeSeamDiff(m.Height)
			hInterior := twvbrInteriorStepDiff(m.Height)
			if hSeam > hInterior*1.6+0.025 {
				t.Fatalf("style %s: height edge seam diff=%.4f exceeds interior step=%.4f", style, hSeam, hInterior)
			}
			nSeam := twvbrEdgeSeamDiff(m.Normal)
			nInterior := twvbrInteriorStepDiff(m.Normal)
			if nSeam > nInterior*1.6+0.035 {
				t.Fatalf("style %s: normal edge seam diff=%.4f exceeds interior step=%.4f", style, nSeam, nInterior)
			}
		})
	}
}

func TestTexWovenBurlapDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range twvbrStyles {
		t.Run(style, func(t *testing.T) {
			opts := twvbrOptions{
				Width:  64,
				Height: 64,
				Style:  style,
				Repeat: 4,
				Tint:   "khaki",
				Wear:   0.40,
				Seed:   777,
			}
			m1 := twvbrSynthesize(opts)
			m2 := twvbrSynthesize(opts)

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
			m3 := twvbrSynthesize(optsDiff)
			if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
				t.Fatalf("style %s: expected different seed to vary albedo", style)
			}
		})
	}
}

func TestTexWovenBurlapTintsAndWear(t *testing.T) {
	for _, tint := range twvbrTints {
		m := twvbrSynthesize(twvbrOptions{
			Width:  32,
			Height: 32,
			Style:  "jute",
			Repeat: 2,
			Tint:   tint,
			Wear:   0.4,
			Seed:   42,
		})
		if twvbrImageChannelVariance(m.Albedo) <= 1e-6 {
			t.Fatalf("tint %s produced flat albedo", tint)
		}
	}

	lowWear := twvbrSynthesize(twvbrOptions{Width: 48, Height: 48, Style: "hemp", Repeat: 4, Tint: "oatmeal", Wear: 0.0, Seed: 42})
	highWear := twvbrSynthesize(twvbrOptions{Width: 48, Height: 48, Style: "hemp", Repeat: 4, Tint: "oatmeal", Wear: 0.95, Seed: 42})
	if bytes.Equal(lowWear.Albedo.Pix, highWear.Albedo.Pix) {
		t.Fatal("expected high wear to visibly change hemp albedo")
	}
	if highWear.MeanRoughness <= lowWear.MeanRoughness {
		t.Fatalf("expected high wear roughness (%.4f) > low wear roughness (%.4f)", highWear.MeanRoughness, lowWear.MeanRoughness)
	}
}

func TestTexWovenBurlapOutputModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "burlap_maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "burlap",
		"-o", outDir,
		"-style", "canvas-sandbag",
		"-size", "32",
		"-repeat", "2",
		"-tint", "olive",
		"-wear", "0.25",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=canvas-sandbag") || !strings.Contains(stdout.String(), "tint=olive") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// The .png path of the albedo.
	pngPath := filepath.Join(dir, "sack.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "burlap",
		"-o", pngPath,
		"-style", "hemp",
		"-size", "32",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "sack.png")); err != nil {
		t.Fatalf("expected sack.png: %v", err)
	}
}

func TestTexWovenBurlapCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "burlap")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "burlap", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "burlap", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "burlap", "-o", out, "-style", "silk", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "burlap", "-style", "jute", "-o", out, "-tint", "magenta", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "burlap", "-style", "jute", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "burlap", "-style", "jute", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"zero-repeat", []string{"gen", "tex", "burlap", "-style", "jute", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "burlap", "-style", "jute", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "burlap", "-style", "jute", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "burlap", "-style", "jute", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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
