package texa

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

func tazljReadPNG(t *testing.T, path string) *image.NRGBA {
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
	nrgba, ok := img.(*image.NRGBA)
	if !ok {
		b := img.Bounds()
		nrgba = image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				nrgba.Set(x-b.Min.X, y-b.Min.Y, img.At(x, y))
			}
		}
	}
	return nrgba
}

func tazljChannelRange(img *image.NRGBA) (minV, maxV uint8) {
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

func TestTexAzulejoCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	albedoPix := make(map[string][]byte, len(tazljStyles))

	for _, style := range tazljStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "azulejo_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "azulejo",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.2",
				"-seed", "77",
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Seed != 77 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.1 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness >= 0.85 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			albedo := tazljReadPNG(t, doc.Albedo)
			normal := tazljReadPNG(t, doc.Normal)
			rough := tazljReadPNG(t, doc.Roughness)
			ao := tazljReadPNG(t, doc.AO)
			height := tazljReadPNG(t, doc.Height)

			for name, img := range map[string]*image.NRGBA{
				"albedo":    albedo,
				"normal":    normal,
				"roughness": rough,
				"ao":        ao,
				"height":    height,
			} {
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", name, img.Bounds())
				}
				minV, maxV := tazljChannelRange(img)
				if maxV-minV < 12 {
					t.Fatalf("style %s map %s appears flat (range %d..%d)", style, name, minV, maxV)
				}
			}

			// Verify grayscale channels on roughness, ao, height.
			for name, img := range map[string]*image.NRGBA{
				"roughness": rough,
				"ao":        ao,
				"height":    height,
			} {
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("style %s %s: expected grayscale pixel, got (%d,%d,%d)", name, style, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}

			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, normal.Pix[i+2], i/4)
				}
			}

			albedoPix[style] = append([]byte(nil), albedo.Pix...)
		})
	}

	if bytes.Equal(albedoPix["lisbon"], albedoPix["moorish"]) ||
		bytes.Equal(albedoPix["lisbon"], albedoPix["talavera"]) ||
		bytes.Equal(albedoPix["moorish"], albedoPix["talavera"]) {
		t.Fatal("expected distinct albedo outputs across lisbon, moorish, and talavera styles")
	}
}

func TestTexAzulejoSeamlessTileability(t *testing.T) {
	for _, style := range tazljStyles {
		m := tazljSynthesize(tazljOptions{
			Width:  128,
			Height: 128,
			Style:  style,
			Repeat: 4,
			Wear:   0.22,
			Seed:   42,
		})
		if m.SeamlessEdgeDiff > 0.06 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
		}
		if diff := tazljSeamlessEdgeDiff(m.Normal); diff > 0.10 {
			t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.10", style, diff)
		}
		if diff := tazljSeamlessEdgeDiff(m.Height); diff > 0.06 {
			t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.06", style, diff)
		}
		if diff := tazljSeamlessEdgeDiff(m.Roughness); diff > 0.06 {
			t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.06", style, diff)
		}
		if diff := tazljSeamlessEdgeDiff(m.AO); diff > 0.06 {
			t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.06", style, diff)
		}
	}
}

func TestTexAzulejoDeterminismAndSeedVariation(t *testing.T) {
	opts := tazljOptions{
		Width:  64,
		Height: 64,
		Style:  "lisbon",
		Repeat: 2,
		Wear:   0.25,
		Seed:   31415,
	}
	m1 := tazljSynthesize(opts)
	m2 := tazljSynthesize(opts)

	if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) ||
		!bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) ||
		!bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) ||
		!bytes.Equal(m1.AO.Pix, m2.AO.Pix) ||
		!bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
		t.Fatal("synthesis is not deterministic for identical options")
	}

	optsDiff := opts
	optsDiff.Seed = 31416
	m3 := tazljSynthesize(optsDiff)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo")
	}
}

func TestTexAzulejoTintAndWearEffects(t *testing.T) {
	tintRGB, _, err := tazljParseHexColor("#1E7A3A")
	if err != nil {
		t.Fatalf("parse hex: %v", err)
	}
	base := tazljSynthesize(tazljOptions{
		Width:  64,
		Height: 64,
		Style:  "lisbon",
		Repeat: 2,
		Wear:   0.1,
		Seed:   42,
	})
	tinted := tazljSynthesize(tazljOptions{
		Width:   64,
		Height:  64,
		Style:   "lisbon",
		Repeat:  2,
		Tint:    "#1E7A3A",
		HasTint: true,
		TintRGB: tintRGB,
		Wear:    0.1,
		Seed:    42,
	})
	if bytes.Equal(base.Albedo.Pix, tinted.Albedo.Pix) {
		t.Fatal("expected -tint to alter albedo pigment")
	}

	worn := tazljSynthesize(tazljOptions{
		Width:  64,
		Height: 64,
		Style:  "lisbon",
		Repeat: 2,
		Wear:   0.85,
		Seed:   42,
	})
	if worn.MeanRoughness <= base.MeanRoughness+0.04 {
		t.Fatalf("expected worn glaze roughness (%.4f) > low-wear roughness (%.4f)", worn.MeanRoughness, base.MeanRoughness)
	}
}

func TestTexAzulejoOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "tilemaps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "azulejo",
		"-o", outDir,
		"-style", "moorish",
		"-size", "32",
		"-repeat", "2",
		"-tint", "#1F4E9E",
		"-wear", "0.15",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=moorish") || !strings.Contains(stdout.String(), "repeat=2") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "wall.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "azulejo",
		"-o", pngPath,
		"-style", "talavera",
		"-size", "32",
		"-repeat", "1",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	for _, suffix := range []string{"_albedo.png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		p := filepath.Join(dir, "wall"+suffix)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected %s: %v", p, err)
		}
	}
}

func TestTexAzulejoCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "bad")

	cases := [][]string{
		{"gen", "tex", "azulejo"},
		{"gen", "tex", "azulejo", "extra", "-o", prefix},
		{"gen", "tex", "azulejo", "-o", prefix, "-style", "unknown"},
		{"gen", "tex", "azulejo", "-o", prefix, "-size", "8"},
		{"gen", "tex", "azulejo", "-o", prefix, "-size", "8192"},
		{"gen", "tex", "azulejo", "-o", prefix, "-repeat", "0"},
		{"gen", "tex", "azulejo", "-o", prefix, "-repeat", "64"},
		{"gen", "tex", "azulejo", "-o", prefix, "-wear", "-0.1"},
		{"gen", "tex", "azulejo", "-o", prefix, "-wear", "1.5"},
		{"gen", "tex", "azulejo", "-o", prefix, "-tint", "not-a-color"},
		{"gen", "tex", "azulejo", "-o", prefix, "-tint", "#123"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
