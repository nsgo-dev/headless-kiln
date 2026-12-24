package texpo

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexPorcelainCLIJSONAndAllStyles(t *testing.T) {
	baseDir := t.TempDir()
	minAOByStyle := make(map[string]uint8, len(tprclStyles))
	lumaByStyle := make(map[string]float64, len(tprclStyles))

	for _, style := range tprclStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(baseDir, "porcelain_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "porcelain",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.15",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				OutDir           string  `json:"outDir"`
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
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 3 || doc.Seed != 101 || doc.OutDir != outDir {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.10 || doc.MeanLuminance >= 0.99 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.03 || doc.MeanRoughness >= 0.75 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			expectedNames := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, p := range expectedNames {
				if filepath.Base(p) != name {
					t.Fatalf("expected basename %s, got %s", name, p)
				}
				img := tprclReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				minV, maxV := tprclChannelRange(img)
				if maxV-minV < 12 {
					t.Fatalf("%s appears nearly flat (min=%d, max=%d)", p, minV, maxV)
				}
			}

			aoImg := tprclReadPNG(t, doc.AO)
			minAO, _ := tprclChannelRange(aoImg)
			minAOByStyle[style] = minAO
			lumaByStyle[style] = doc.MeanLuminance

			if style == "celadon" {
				albedoImg := tprclReadPNG(t, doc.Albedo)
				meanR, meanG, meanB := tprclMeanRGB(albedoImg)
				if meanG <= meanR || meanG <= meanB {
					t.Fatalf("celadon expected jade green dominance (G > R,B), got R=%.3f G=%.3f B=%.3f", meanR, meanG, meanB)
				}
			}
			if style == "ming" {
				albedoImg := tprclReadPNG(t, doc.Albedo)
				minA, maxA := tprclChannelRange(albedoImg)
				if maxA-minA < 120 {
					t.Fatalf("ming expected crisp cobalt-on-ivory contrast (>=120), got min=%d max=%d", minA, maxA)
				}
			}
		})
	}

	// Bone china should be the brightest luminous white porcelain.
	if lumaByStyle["bone"] <= lumaByStyle["celadon"] {
		t.Fatalf("expected bone (%.4f) brighter than celadon (%.4f)", lumaByStyle["bone"], lumaByStyle["celadon"])
	}
	// Ge-ware celadon crackle lines must produce deep hairline AO troughs.
	if minAOByStyle["celadon"] > 110 {
		t.Fatalf("expected celadon crackle AO troughs (<110), got minAO=%d", minAOByStyle["celadon"])
	}
}

func TestTexPorcelainTextOutput(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "bone_text")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "porcelain",
		"-o", outDir,
		"-style", "bone",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "albedo.png") {
		t.Fatalf("expected text output to mention albedo.png, got %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		p := filepath.Join(outDir, name)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected output file %s: %v", p, err)
		}
	}
}

func TestTexPorcelainDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tprclStyles {
		opts := tprclOptions{
			Width:  64,
			Height: 64,
			Style:  style,
			Repeat: 3,
			Wear:   0.2,
			Seed:   777,
		}
		m1 := tprclSynthesize(opts)
		m2 := tprclSynthesize(opts)

		if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) {
			t.Fatalf("%s: albedo is not deterministic", style)
		}
		if !bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) {
			t.Fatalf("%s: normal is not deterministic", style)
		}
		if !bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) {
			t.Fatalf("%s: roughness is not deterministic", style)
		}
		if !bytes.Equal(m1.AO.Pix, m2.AO.Pix) {
			t.Fatalf("%s: ao is not deterministic", style)
		}
		if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
			t.Fatalf("%s: height is not deterministic", style)
		}

		optsDiff := opts
		optsDiff.Seed = 778
		m3 := tprclSynthesize(optsDiff)
		if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
			t.Fatalf("%s: expected different seed to produce different albedo", style)
		}
	}
}

func TestTexPorcelainWearAndTintVariations(t *testing.T) {
	for _, style := range tprclStyles {
		fresh := tprclSynthesize(tprclOptions{Width: 64, Height: 64, Style: style, Repeat: 3, Wear: 0.0, Seed: 42})
		worn := tprclSynthesize(tprclOptions{Width: 64, Height: 64, Style: style, Repeat: 3, Wear: 0.9, Seed: 42})
		if worn.MeanRoughness <= fresh.MeanRoughness+0.05 {
			t.Fatalf("%s: expected worn roughness (%.4f) > fresh roughness (%.4f) + 0.05", style, worn.MeanRoughness, fresh.MeanRoughness)
		}
	}

	// Verify -tint hex color override shifts glaze channels cleanly via CLI.
	outDir := filepath.Join(t.TempDir(), "tinted_bone")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "porcelain",
		"-o", outDir,
		"-style", "bone",
		"-size", "48",
		"-tint", "#B8D8F8",
		"-wear", "0.05",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("tinted run failed: exit=%d stderr=%s", code, stderr.String())
	}
	var doc struct {
		Tint   string `json:"tint"`
		Albedo string `json:"albedo"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if doc.Tint != "#B8D8F8" {
		t.Fatalf("expected canonical tint #B8D8F8, got %q", doc.Tint)
	}
	tintedImg := tprclReadPNG(t, doc.Albedo)
	untinted := tprclSynthesize(tprclOptions{Width: 48, Height: 48, Style: "bone", Repeat: 3, Wear: 0.05, Seed: 42})
	tR, _, tB := tprclMeanRGB(tintedImg)
	uR, _, uB := tprclMeanRGB(untinted.Albedo)
	if (tB - tR) <= (uB-uR)+0.05 {
		t.Fatalf("expected blue tint to shift B-R noticeably: tinted(R=%.3f,B=%.3f) vs untinted(R=%.3f,B=%.3f)", tR, tB, uR, uB)
	}
}

func TestTexPorcelainSeamlessTileability(t *testing.T) {
	for _, style := range tprclStyles {
		t.Run(style, func(t *testing.T) {
			m := tprclSynthesize(tprclOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 3,
				Wear:   0.2,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.07 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.07", style, m.SeamlessEdgeDiff)
			}
			if d := tprclSeamlessEdgeDiff(m.Height); d > 0.08 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := tprclSeamlessEdgeDiff(m.AO); d > 0.14 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.14", style, d)
			}
			if d := tprclSeamlessEdgeDiff(m.Roughness); d > 0.14 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.14", style, d)
			}
			if d := tprclSeamlessEdgeDiff(m.Normal); d > 0.18 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.18", style, d)
			}

			// Verify wrap-boundary continuity matches interior 1-pixel gradient (no seam jump).
			for name, img := range map[string]*image.NRGBA{
				"albedo":    m.Albedo,
				"height":    m.Height,
				"ao":        m.AO,
				"roughness": m.Roughness,
				"normal":    m.Normal,
			} {
				edgeD := tprclSeamlessEdgeDiff(img)
				intD := tprclInteriorNeighborDiff(img)
				if edgeD > intD*1.6+0.015 {
					t.Fatalf("style %s %s: seam jump detected (edge=%.4f, interior=%.4f)", style, name, edgeD, intD)
				}
			}

			// Verify tangent-space normals always point outward (B > 127).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] <= 127 {
					t.Fatalf("style %s: invalid normal Z byte %d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexPorcelainValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "porcelain"}},
		{"positional arg", []string{"gen", "tex", "porcelain", "-o", "foo", "extra"}},
		{"bad style", []string{"gen", "tex", "porcelain", "-o", "foo", "-style", "terracotta"}},
		{"bad tint short", []string{"gen", "tex", "porcelain", "-o", "foo", "-tint", "#FFF"}},
		{"bad tint hex", []string{"gen", "tex", "porcelain", "-o", "foo", "-tint", "#GGGGGG"}},
		{"size too small", []string{"gen", "tex", "porcelain", "-o", "foo", "-size", "8"}},
		{"size too large", []string{"gen", "tex", "porcelain", "-o", "foo", "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "porcelain", "-o", "foo", "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "porcelain", "-o", "foo", "-repeat", "64"}},
		{"wear negative", []string{"gen", "tex", "porcelain", "-o", "foo", "-wear", "-0.1"}},
		{"wear over one", []string{"gen", "tex", "porcelain", "-o", "foo", "-wear", "1.5"}},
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

func tprclReadPNG(t *testing.T, path string) *image.NRGBA {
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

func tprclChannelRange(img *image.NRGBA) (minV, maxV uint8) {
	minV = 255
	maxV = 0
	for i := 0; i < len(img.Pix); i += 4 {
		for c := 0; c < 3; c++ {
			v := img.Pix[i+c]
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	return minV, maxV
}

func tprclMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	var sr, sg, sb float64
	pixels := len(img.Pix) / 4
	if pixels == 0 {
		return 0, 0, 0
	}
	for i := 0; i < len(img.Pix); i += 4 {
		sr += float64(img.Pix[i]) / 255.0
		sg += float64(img.Pix[i+1]) / 255.0
		sb += float64(img.Pix[i+2]) / 255.0
	}
	inv := 1.0 / float64(pixels)
	return sr * inv, sg * inv, sb * inv
}

func tprclInteriorNeighborDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 4 || h < 4 {
		return 0
	}
	var sum float64
	count := 0
	absDiff := func(a, b uint8) float64 {
		if a > b {
			return float64(a-b) / 255.0
		}
		return float64(b-a) / 255.0
	}
	midX := w / 2
	midY := h / 2
	for y := 0; y < h; y++ {
		iA := img.PixOffset(midX-1, y)
		iB := img.PixOffset(midX, y)
		for c := 0; c < 3; c++ {
			sum += absDiff(img.Pix[iA+c], img.Pix[iB+c])
			count++
		}
	}
	for x := 0; x < w; x++ {
		iA := img.PixOffset(x, midY-1)
		iB := img.PixOffset(x, midY)
		for c := 0; c < 3; c++ {
			sum += absDiff(img.Pix[iA+c], img.Pix[iB+c])
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}
