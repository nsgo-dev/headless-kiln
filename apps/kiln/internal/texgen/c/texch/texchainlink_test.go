package texch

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

func TestTexChainlinkCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	covByStyle := make(map[string]float64, len(tchlkStyles))

	for _, style := range tchlkStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "cl_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "chainlink",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-tint", "galvanized",
				"-wear", "0.35",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tchlkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 4 || doc.Tint != "galvanized" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.WireCoverage <= 0.08 || doc.WireCoverage >= 0.85 {
				t.Fatalf("style %s: wireCoverage=%.4f out of plausible mesh range", style, doc.WireCoverage)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.90 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.15 || doc.MeanRoughness >= 0.95 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.10 || doc.MeanAO >= 0.95 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			covByStyle[style] = doc.WireCoverage

			// Verify all 5 PBR maps exist, decode cleanly, and have non-trivial content.
			albedo := tchlkDecodeNRGBA(t, doc.Albedo, 64)
			normal := tchlkDecodeNRGBA(t, doc.Normal, 64)
			rough := tchlkDecodeNRGBA(t, doc.Roughness, 64)
			ao := tchlkDecodeNRGBA(t, doc.AO, 64)
			height := tchlkDecodeNRGBA(t, doc.Height, 64)

			if tchlkImageStdDev(albedo) < 10.0 {
				t.Fatalf("style %s: albedo looks unexpectedly flat", style)
			}
			if tchlkImageStdDev(height) < 15.0 {
				t.Fatalf("style %s: height map looks unexpectedly flat", style)
			}
			if tchlkImageStdDev(ao) < 10.0 {
				t.Fatalf("style %s: AO map looks unexpectedly flat", style)
			}

			// Normal map must have positive Z (B >= 128) everywhere and non-trivial XY relief.
			var minNX, maxNX uint8 = 255, 0
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: tangent-space normal Z < 128: B=%d", style, normal.Pix[i+2])
				}
				if normal.Pix[i] < minNX {
					minNX = normal.Pix[i]
				}
				if normal.Pix[i] > maxNX {
					maxNX = normal.Pix[i]
				}
			}
			if maxNX-minNX < 40 {
				t.Fatalf("style %s: normal map X range too narrow: [%d..%d]", style, minNX, maxNX)
			}

			// Roughness, AO, Height must be grayscale.
			for name, img := range map[string]*image.NRGBA{
				"roughness": rough,
				"ao":        ao,
				"height":    height,
			} {
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("style %s %s expected grayscale pixel, got (%d,%d,%d)",
							style, name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}

			// Seamless edge continuity across height map as well.
			if diff := tchlkComputeSeamlessEdgeDiff(height); diff > 0.09 {
				t.Fatalf("style %s: height seamless edge diff=%.4f exceeds 0.09", style, diff)
			}
		})
	}

	// Chicken wire uses thinner wire than welded cage mesh.
	if covByStyle["chicken"] >= covByStyle["welded"] {
		t.Fatalf("expected thinner chicken wire coverage (%.4f) < welded coverage (%.4f)",
			covByStyle["chicken"], covByStyle["welded"])
	}
}

func TestTexChainlinkDirectoryOutputAndTextMode(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "fence_maps")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "chainlink",
		"-o", outDir + string(os.PathSeparator),
		"-style", "welded",
		"-size", "32",
		"-repeat", "2",
		"-tint", "black",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=welded") || !strings.Contains(stdout.String(), "tint=black") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	for _, fname := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		p := filepath.Join(outDir, fname)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected %s to exist: %v", p, err)
		}
	}
}

func TestTexChainlinkDeterminismAndSeedVariation(t *testing.T) {
	opts := tchlkOptions{
		Width:  64,
		Height: 64,
		Style:  "diamond",
		Repeat: 4,
		Tint:   "galvanized",
		Wear:   0.5,
		Seed:   777,
	}
	m1 := tchlkSynthesize(opts)
	m2 := tchlkSynthesize(opts)

	if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) {
		t.Fatal("albedo is not deterministic for identical seed")
	}
	if !bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) {
		t.Fatal("normal map is not deterministic for identical seed")
	}
	if !bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) {
		t.Fatal("roughness map is not deterministic for identical seed")
	}
	if !bytes.Equal(m1.AO.Pix, m2.AO.Pix) {
		t.Fatal("AO map is not deterministic for identical seed")
	}
	if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
		t.Fatal("height map is not deterministic for identical seed")
	}

	optsDiff := opts
	optsDiff.Seed = 778
	m3 := tchlkSynthesize(optsDiff)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo")
	}
}

func TestTexChainlinkTintsAndWearProgression(t *testing.T) {
	// Named tints + custom hex tint.
	for _, tint := range append(append([]string{}, tchlkTints...), "#2255AA") {
		m := tchlkSynthesize(tchlkOptions{
			Width:  32,
			Height: 32,
			Style:  "welded",
			Repeat: 2,
			Tint:   tint,
			Wear:   0.0,
			Seed:   42,
		})
		var sumR, sumG, sumB float64
		for i := 0; i < len(m.Albedo.Pix); i += 4 {
			sumR += float64(m.Albedo.Pix[i])
			sumG += float64(m.Albedo.Pix[i+1])
			sumB += float64(m.Albedo.Pix[i+2])
		}
		switch tint {
		case "green":
			if sumG <= sumR*1.25 || sumG <= sumB*1.15 {
				t.Fatalf("green tint did not dominate G: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		case "rust":
			if sumR <= sumB*1.6 {
				t.Fatalf("rust tint did not dominate R over B: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		case "#2255AA":
			if sumB <= sumR*1.5 || sumB <= sumG*1.2 {
				t.Fatalf("custom blue hex tint did not dominate B: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		}
	}

	// Higher wear should increase roughness due to rust and grime.
	clean := tchlkSynthesize(tchlkOptions{Width: 48, Height: 48, Style: "diamond", Repeat: 4, Tint: "galvanized", Wear: 0.0, Seed: 42})
	weathered := tchlkSynthesize(tchlkOptions{Width: 48, Height: 48, Style: "diamond", Repeat: 4, Tint: "galvanized", Wear: 0.95, Seed: 42})
	if weathered.MeanRoughness <= clean.MeanRoughness+0.05 {
		t.Fatalf("expected weathered roughness (%.4f) > clean roughness (%.4f) + 0.05",
			weathered.MeanRoughness, clean.MeanRoughness)
	}
}

func TestTexChainlinkValidationErrors(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "err")

	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "chainlink"}},
		{"positional arg", []string{"gen", "tex", "chainlink", "-o", prefix, "extra"}},
		{"bad style", []string{"gen", "tex", "chainlink", "-o", prefix, "-style", "barbed"}},
		{"bad tint", []string{"gen", "tex", "chainlink", "-o", prefix, "-tint", "magenta"}},
		{"size too small", []string{"gen", "tex", "chainlink", "-o", prefix, "-size", "8"}},
		{"size too large", []string{"gen", "tex", "chainlink", "-o", prefix, "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "chainlink", "-o", prefix, "-repeat", "1"}},
		{"repeat too large", []string{"gen", "tex", "chainlink", "-o", prefix, "-repeat", "64"}},
		{"wear negative", []string{"gen", "tex", "chainlink", "-o", prefix, "-wear", "-0.1"}},
		{"wear over one", []string{"gen", "tex", "chainlink", "-o", prefix, "-wear", "1.5"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d; stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}

func tchlkDecodeNRGBA(t *testing.T, path string, wantSize int) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	img, err := png.Decode(f)
	_ = f.Close()
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if img.Bounds().Dx() != wantSize || img.Bounds().Dy() != wantSize {
		t.Fatalf("%s bounds = %v, want %dx%d", path, img.Bounds(), wantSize, wantSize)
	}
	nrgba, ok := img.(*image.NRGBA)
	if !ok {
		b := img.Bounds()
		nrgba = image.NewNRGBA(b)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				nrgba.Set(x, y, img.At(x, y))
			}
		}
	}
	return nrgba
}

func tchlkImageStdDev(img *image.NRGBA) float64 {
	n := float64(len(img.Pix) / 4)
	if n == 0 {
		return 0
	}
	var sum, sum2 float64
	for i := 0; i < len(img.Pix); i += 4 {
		l := 0.2126*float64(img.Pix[i]) + 0.7152*float64(img.Pix[i+1]) + 0.0722*float64(img.Pix[i+2])
		sum += l
		sum2 += l * l
	}
	mean := sum / n
	variance := sum2/n - mean*mean
	if variance < 0 {
		variance = 0
	}
	return math.Sqrt(variance)
}
