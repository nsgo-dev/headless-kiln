package texo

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

func TestTexObsidianCLIAllStylesAndMaps(t *testing.T) {
	lumaByStyle := make(map[string]float64, len(tobsnValidStyles))
	roughByStyle := make(map[string]float64, len(tobsnValidStyles))
	aoByStyle := make(map[string]float64, len(tobsnValidStyles))

	for _, style := range tobsnValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style) + string(os.PathSeparator)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "obsidian",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-tint", "jet",
				"-wear", "0.25",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("Run(%s) exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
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
				Style            string  `json:"style"`
				Size             int     `json:"size"`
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
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Tint != "jet" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.005 || doc.MeanLuminance >= 0.90 {
				t.Fatalf("style=%s meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.04 || doc.MeanRoughness >= 0.95 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.20 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			lumaByStyle[style] = doc.MeanLuminance
			roughByStyle[style] = doc.MeanRoughness
			aoByStyle[style] = doc.MeanAO

			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range paths {
				img := tobsnTestDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if tobsnTestImageRange(img) < 5 {
					t.Fatalf("%s appears trivial/constant (channel range < 5)", p)
				}
			}

			// Verify tangent-space normals always face +Z (B >= 128) and predominantly point outward.
			normImg := tobsnTestDecodePNG(t, doc.Normal)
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
			if meanB := sumB / (64 * 64); meanB < 180 {
				t.Fatalf("style=%s normal map mean B=%.2f, want >= 180 (+Z facing)", style, meanB)
			}
		})
	}

	if lumaByStyle["snowflake"] <= lumaByStyle["conchoidal"]+0.04 {
		t.Fatalf("expected snowflake obsidian luminance (%.4f) to be brighter than conchoidal (%.4f)",
			lumaByStyle["snowflake"], lumaByStyle["conchoidal"])
	}
	if roughByStyle["conchoidal"] >= 0.45 {
		t.Fatalf("expected conchoidal obsidian glass to remain glossy (meanRoughness=%.4f < 0.45)", roughByStyle["conchoidal"])
	}
	if aoByStyle["monolith"] >= aoByStyle["snowflake"] {
		t.Fatalf("expected monolith carved joints to have deeper AO (%.4f) than snowflake (%.4f)",
			aoByStyle["monolith"], aoByStyle["snowflake"])
	}
}

func TestTexObsidianExactPeriodicityAndSeamlessness(t *testing.T) {
	for _, style := range tobsnValidStyles {
		opts := tobsnOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 4,
			Tint:   "indigo",
			Wear:   0.35,
			Seed:   123,
		}
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			s0 := tobsnEvaluatePixel(0.0, coord, opts)
			s1 := tobsnEvaluatePixel(1.0, coord, opts)
			if math.Abs(s0.height-s1.height) > 1e-9 ||
				math.Abs(s0.roughness-s1.roughness) > 1e-9 ||
				math.Abs(s0.cavity-s1.cavity) > 1e-9 ||
				math.Abs(s0.albedo.r-s1.albedo.r) > 1e-9 ||
				math.Abs(s0.albedo.g-s1.albedo.g) > 1e-9 ||
				math.Abs(s0.albedo.b-s1.albedo.b) > 1e-9 {
				t.Fatalf("style=%s X seam mismatch at v=%.4f", style, coord)
			}

			sv0 := tobsnEvaluatePixel(coord, 0.0, opts)
			sv1 := tobsnEvaluatePixel(coord, 1.0, opts)
			if math.Abs(sv0.height-sv1.height) > 1e-9 ||
				math.Abs(sv0.roughness-sv1.roughness) > 1e-9 ||
				math.Abs(sv0.cavity-sv1.cavity) > 1e-9 ||
				math.Abs(sv0.albedo.r-sv1.albedo.r) > 1e-9 ||
				math.Abs(sv0.albedo.g-sv1.albedo.g) > 1e-9 ||
				math.Abs(sv0.albedo.b-sv1.albedo.b) > 1e-9 {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f", style, coord)
			}
		}

		maps := tobsnSynthesize(opts)
		if maps.seamDiff > 0.06 {
			t.Fatalf("style=%s albedo seamDiff=%.4f > 0.06", style, maps.seamDiff)
		}
		if normSeam := tobsnComputeSeamDiff(maps.normal); normSeam > 0.12 {
			t.Fatalf("style=%s normal seamDiff=%.4f > 0.12", style, normSeam)
		}
		if roughSeam := tobsnComputeSeamDiff(maps.roughness); roughSeam > 0.08 {
			t.Fatalf("style=%s roughness seamDiff=%.4f > 0.08", style, roughSeam)
		}
	}
}

func TestTexObsidianDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(prefix, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "obsidian",
			"-o", prefix,
			"-style", "monolith",
			"-size", "48",
			"-repeat", "3",
			"-tint", "indigo",
			"-wear", "0.3",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(seed=%s) exit=%d; stderr=%s", seed, code, stderr.String())
		}
		suffixes := []string{"_albedo.png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"}
		out := make(map[string][]byte, len(suffixes))
		for _, s := range suffixes {
			b, err := os.ReadFile(prefix + s)
			if err != nil {
				t.Fatalf("read %s: %v", prefix+s, err)
			}
			out[s] = b
		}
		return out
	}

	a := runOnce(filepath.Join(t.TempDir(), "obsA"), "777")
	b := runOnce(filepath.Join(t.TempDir(), "obsB"), "777")
	c := runOnce(filepath.Join(t.TempDir(), "obsC"), "778")

	for name, ba := range a {
		if !bytes.Equal(ba, b[name]) {
			t.Fatalf("non-deterministic output for %s with identical seed", name)
		}
	}
	if bytes.Equal(a["_albedo.png"], c["_albedo.png"]) {
		t.Fatal("expected different seeds to produce different albedo maps")
	}
	if bytes.Equal(a["_height.png"], c["_height.png"]) {
		t.Fatal("expected different seeds to produce different height maps")
	}
}

func TestTexObsidianTintsWearAndOutputModes(t *testing.T) {
	for _, tint := range tobsnValidTints {
		m := tobsnSynthesize(tobsnOptions{
			Style:  "monolith",
			Width:  32,
			Height: 32,
			Repeat: 3,
			Tint:   tint,
			Wear:   0.2,
			Seed:   42,
		})
		var sumR, sumG, sumB float64
		for i := 0; i < len(m.albedo.Pix); i += 4 {
			sumR += float64(m.albedo.Pix[i])
			sumG += float64(m.albedo.Pix[i+1])
			sumB += float64(m.albedo.Pix[i+2])
		}
		switch tint {
		case "indigo":
			if sumB <= sumR*1.2 || sumB <= sumG*1.4 {
				t.Fatalf("indigo tint did not emphasize B channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		case "mahogany":
			if sumR <= sumG*1.4 || sumR <= sumB*1.5 {
				t.Fatalf("mahogany tint did not emphasize R channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		case "emerald":
			if sumG <= sumR*1.4 {
				t.Fatalf("emerald tint did not emphasize G channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		}
	}

	lowWear := tobsnSynthesize(tobsnOptions{Style: "conchoidal", Width: 48, Height: 48, Repeat: 4, Tint: "jet", Wear: 0.0, Seed: 42})
	highWear := tobsnSynthesize(tobsnOptions{Style: "conchoidal", Width: 48, Height: 48, Repeat: 4, Tint: "jet", Wear: 0.9, Seed: 42})
	if highWear.meanRough <= lowWear.meanRough+0.05 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear roughness (%.4f)", highWear.meanRough, lowWear.meanRough)
	}

	// Verify .png suffix stripping and plain text output.
	dir := t.TempDir()
	pngOut := filepath.Join(dir, "volcanic.png")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "obsidian",
		"-o", pngOut,
		"-style", "snowflake",
		"-size", "32",
		"-repeat", "3",
		"-tint", "silver",
		"-wear", "0.4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=snowflake") || !strings.Contains(stdout.String(), "tint=silver") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, suf := range []string{"_albedo.png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		if _, err := os.Stat(filepath.Join(dir, "volcanic"+suf)); err != nil {
			t.Fatalf("expected volcanic%s: %v", suf, err)
		}
	}
}

func TestTexObsidianCLIValidationErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "obs")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "obsidian", "-json"}},
		{"positional-arg", []string{"gen", "tex", "obsidian", "-o", out, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "obsidian", "-o", out, "-style", "basalt", "-json"}},
		{"bad-tint", []string{"gen", "tex", "obsidian", "-o", out, "-tint", "crimson", "-json"}},
		{"small-size", []string{"gen", "tex", "obsidian", "-o", out, "-size", "8", "-json"}},
		{"large-size", []string{"gen", "tex", "obsidian", "-o", out, "-size", "8192", "-json"}},
		{"small-repeat", []string{"gen", "tex", "obsidian", "-o", out, "-repeat", "0", "-json"}},
		{"large-repeat", []string{"gen", "tex", "obsidian", "-o", out, "-repeat", "64", "-json"}},
		{"negative-wear", []string{"gen", "tex", "obsidian", "-o", out, "-wear", "-0.1", "-json"}},
		{"high-wear", []string{"gen", "tex", "obsidian", "-o", out, "-wear", "1.5", "-json"}},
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

func tobsnTestDecodePNG(t *testing.T, path string) image.Image {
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

func tobsnTestImageRange(img image.Image) int {
	b := img.Bounds()
	minV := 255
	maxV := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			for _, c := range []int{int(r >> 8), int(g >> 8), int(bl >> 8)} {
				if c < minV {
					minV = c
				}
				if c > maxV {
					maxV = c
				}
			}
		}
	}
	return maxV - minV
}
