package texma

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

func TestTexMacrameCLIAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	meanHeightByStyle := make(map[string]float64, len(tmcrmStyles))
	meanLumaByStyle := make(map[string]float64, len(tmcrmStyles))

	for _, style := range tmcrmStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "macrame_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "macrame",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.3",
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
				MeanHeight       float64 `json:"meanHeight"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 3 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness < 0.55 || doc.MeanRoughness > 0.99 {
				t.Fatalf("style %s: meanRoughness=%.4f out of textile range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.10 || doc.MeanAO >= 0.98 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanHeight <= 0.05 || doc.MeanHeight >= 0.95 {
				t.Fatalf("style %s: meanHeight=%.4f out of plausible range", style, doc.MeanHeight)
			}

			meanHeightByStyle[style] = doc.MeanHeight
			meanLumaByStyle[style] = doc.MeanLuminance

			// Verify all 5 PBR PNG files exist, decode cleanly, and have non-trivial variance.
			paths := map[string]string{
				"albedo":    doc.Albedo,
				"normal":    doc.Normal,
				"roughness": doc.Roughness,
				"ao":        doc.AO,
				"height":    doc.Height,
			}
			for kind, p := range paths {
				img := tmcrmReadTestPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s (%s): bounds = %v, want 64x64", kind, p, img.Bounds())
				}
				minV, maxV := tmcrmChannelRange(img)
				if maxV-minV < 15 {
					t.Fatalf("style %s %s map appears flat: range=[%d..%d]", style, kind, minV, maxV)
				}
				if kind == "roughness" || kind == "ao" || kind == "height" {
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
							t.Fatalf("style %s %s pixel not grayscale: (%d,%d,%d)", style, kind, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
						}
					}
				}
				if kind == "normal" {
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i+2] < 128 {
							t.Fatalf("style %s normal has inverted Z=%d at pixel %d", style, img.Pix[i+2], i/4)
						}
					}
				}
			}
		})
	}

	// Dense braid should have higher average height/coverage than open diamond lattice.
	if meanHeightByStyle["braid"] <= meanHeightByStyle["diamond"]+0.04 {
		t.Fatalf("expected braid mean height (%.4f) > diamond (%.4f)", meanHeightByStyle["braid"], meanHeightByStyle["diamond"])
	}
	// Ecru diamond cotton should be brighter than dark weathered hemp cargo netting.
	if meanLumaByStyle["diamond"] <= meanLumaByStyle["cargo"]+0.03 {
		t.Fatalf("expected diamond luminance (%.4f) > cargo hemp luminance (%.4f)", meanLumaByStyle["diamond"], meanLumaByStyle["cargo"])
	}
}

func TestTexMacrameSeamlessTileability(t *testing.T) {
	for _, style := range tmcrmStyles {
		m := tmcrmSynthesize(tmcrmOptions{
			Width:  128,
			Height: 128,
			Style:  style,
			Repeat: 4,
			Wear:   0.35,
			Seed:   42,
		})
		if m.SeamlessEdgeDiff > 0.06 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
		}
		if d := tmcrmSeamlessEdgeDiff(m.Height); d > 0.06 {
			t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.06", style, d)
		}
		if d := tmcrmSeamlessEdgeDiff(m.AO); d > 0.06 {
			t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.06", style, d)
		}
		if d := tmcrmSeamlessEdgeDiff(m.Roughness); d > 0.06 {
			t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.06", style, d)
		}
		if d := tmcrmSeamlessEdgeDiff(m.Normal); d > 0.14 {
			t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, d)
		}
	}
}

func TestTexMacrameDeterminismAndSeedVariation(t *testing.T) {
	opts := tmcrmOptions{
		Width:  64,
		Height: 64,
		Style:  "cargo",
		Repeat: 3,
		Wear:   0.45,
		Seed:   777,
	}
	m1 := tmcrmSynthesize(opts)
	m2 := tmcrmSynthesize(opts)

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
		t.Fatal("ao map is not deterministic for identical seed")
	}
	if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
		t.Fatal("height map is not deterministic for identical seed")
	}

	optsDiff := opts
	optsDiff.Seed = 778
	m3 := tmcrmSynthesize(optsDiff)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo")
	}
}

func TestTexMacrameTintsAndOutputModes(t *testing.T) {
	// Verify hex tint and named tint shift color channels appropriately.
	_, indigoRGB, ok, err := tmcrmParseTint("indigo")
	if err != nil || !ok {
		t.Fatalf("parse indigo tint: %v", err)
	}
	mIndigo := tmcrmSynthesize(tmcrmOptions{
		Width:      48,
		Height:     48,
		Style:      "braid",
		Repeat:     2,
		Tint:       "indigo",
		TintRGB:    indigoRGB,
		HasTintRGB: true,
		Wear:       0.1,
		Seed:       11,
	})
	var sumR, sumG, sumB float64
	for i := 0; i < len(mIndigo.Albedo.Pix); i += 4 {
		sumR += float64(mIndigo.Albedo.Pix[i])
		sumG += float64(mIndigo.Albedo.Pix[i+1])
		sumB += float64(mIndigo.Albedo.Pix[i+2])
	}
	if sumB <= sumR*1.25 {
		t.Fatalf("indigo tint did not shift blue above red: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}

	// Directory output mode + hex tint + text output.
	dir := t.TempDir()
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "macrame",
		"-o", outDir,
		"-style", "diamond",
		"-size", "32",
		"-repeat", "2",
		"-tint", "#B85D3B",
		"-wear", "0.2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=diamond") || !strings.Contains(stdout.String(), "tint=#b85d3b") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "net.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "macrame",
		"-o", pngPath,
		"-style", "cargo",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	for _, suffix := range []string{"_albedo.png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		if _, err := os.Stat(filepath.Join(dir, "net"+suffix)); err != nil {
			t.Fatalf("expected net%s: %v", suffix, err)
		}
	}
}

func TestTexMacrameCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "macrame")

	cases := [][]string{
		{"gen", "tex", "macrame"},
		{"gen", "tex", "macrame", "extra", "-o", out},
		{"gen", "tex", "macrame", "-o", out, "-style", "unknown"},
		{"gen", "tex", "macrame", "-o", out, "-size", "8"},
		{"gen", "tex", "macrame", "-o", out, "-size", "8192"},
		{"gen", "tex", "macrame", "-o", out, "-repeat", "0"},
		{"gen", "tex", "macrame", "-o", out, "-repeat", "64"},
		{"gen", "tex", "macrame", "-o", out, "-wear", "-0.1"},
		{"gen", "tex", "macrame", "-o", out, "-wear", "1.5"},
		{"gen", "tex", "macrame", "-o", out, "-tint", "notacolor"},
		{"gen", "tex", "macrame", "-o", out, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit=%d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tmcrmReadTestPNG(t *testing.T, path string) *image.NRGBA {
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

func tmcrmChannelRange(img *image.NRGBA) (minV, maxV uint8) {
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
