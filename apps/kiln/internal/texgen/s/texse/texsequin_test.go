package texse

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

func tsqnxDecodePNG(t *testing.T, path string) *image.NRGBA {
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
		nrgba = image.NewNRGBA(b)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				nrgba.Set(x, y, img.At(x, y))
			}
		}
	}
	return nrgba
}

func tsqnxHasNonTrivialVariance(img *image.NRGBA) bool {
	if len(img.Pix) < 8 {
		return false
	}
	r0, g0, b0 := img.Pix[0], img.Pix[1], img.Pix[2]
	diffCount := 0
	for i := 4; i < len(img.Pix); i += 4 {
		if img.Pix[i] != r0 || img.Pix[i+1] != g0 || img.Pix[i+2] != b0 {
			diffCount++
			if diffCount >= 16 {
				return true
			}
		}
	}
	return false
}

func TestTexSequinCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	albedoByStyle := make(map[string][]byte, len(tsqnxStyles))

	for _, style := range tsqnxStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "sq_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "sequin",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "6",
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
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 6 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			wantTint := tsqnxDefaultTintForStyle(style)
			if doc.Tint != wantTint {
				t.Fatalf("style %s: default tint = %q, want %q", style, doc.Tint, wantTint)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness >= 0.90 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}

			albedo := tsqnxDecodePNG(t, doc.Albedo)
			normal := tsqnxDecodePNG(t, doc.Normal)
			rough := tsqnxDecodePNG(t, doc.Roughness)
			ao := tsqnxDecodePNG(t, doc.AO)
			height := tsqnxDecodePNG(t, doc.Height)

			for name, img := range map[string]*image.NRGBA{
				"albedo":    albedo,
				"normal":    normal,
				"roughness": rough,
				"ao":        ao,
				"height":    height,
			} {
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s/%s bounds = %v, want 64x64", style, name, img.Bounds())
				}
				if !tsqnxHasNonTrivialVariance(img) {
					t.Fatalf("%s/%s appears flat / trivial", style, name)
				}
			}

			// Verify grayscale maps have R==G==B.
			for name, img := range map[string]*image.NRGBA{
				"roughness": rough,
				"ao":        ao,
				"height":    height,
			} {
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s/%s pixel %d not grayscale: (%d,%d,%d)", style, name, i/4, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}

			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("%s: inverted normal Z=%d at pixel %d", style, normal.Pix[i+2], i/4)
				}
			}

			albedoByStyle[style] = append([]byte(nil), albedo.Pix...)
		})
	}

	if bytes.Equal(albedoByStyle["round"], albedoByStyle["diamond"]) {
		t.Fatal("round and diamond styles produced identical albedo")
	}
	if bytes.Equal(albedoByStyle["round"], albedoByStyle["mermaid"]) {
		t.Fatal("round and mermaid styles produced identical albedo")
	}
	if bytes.Equal(albedoByStyle["diamond"], albedoByStyle["mermaid"]) {
		t.Fatal("diamond and mermaid styles produced identical albedo")
	}
}

func TestTexSequinSeamlessTileability(t *testing.T) {
	for _, style := range tsqnxStyles {
		t.Run(style, func(t *testing.T) {
			m := tsqnxSynthesize(tsqnxOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 6,
				Tint:   tsqnxDefaultTintForStyle(style),
				Wear:   0.15,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.14", style, m.SeamlessEdgeDiff)
			}
			if hSeam := tsqnxSeamlessEdgeDiff(m.Height); hSeam > 0.14 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.14", style, hSeam)
			}
			if aoSeam := tsqnxSeamlessEdgeDiff(m.AO); aoSeam > 0.14 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.14", style, aoSeam)
			}
			if rSeam := tsqnxSeamlessEdgeDiff(m.Roughness); rSeam > 0.14 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.14", style, rSeam)
			}
		})
	}
}

func TestTexSequinDeterminismAndSeedVariation(t *testing.T) {
	opts := tsqnxOptions{
		Width:  64,
		Height: 64,
		Style:  "mermaid",
		Repeat: 6,
		Tint:   "emerald",
		Wear:   0.20,
		Seed:   777,
	}
	m1 := tsqnxSynthesize(opts)
	m2 := tsqnxSynthesize(opts)

	if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) {
		t.Fatal("albedo is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) {
		t.Fatal("normal map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) {
		t.Fatal("roughness map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.AO.Pix, m2.AO.Pix) {
		t.Fatal("ao map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
		t.Fatal("height map is not deterministic for identical options")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 778
	m3 := tsqnxSynthesize(optsDiffSeed)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different sequin albedo")
	}
	if bytes.Equal(m1.Normal.Pix, m3.Normal.Pix) {
		t.Fatal("expected different seed to produce different sequin normal map")
	}
}

func TestTexSequinTintsAndWear(t *testing.T) {
	for _, tint := range append(append([]string(nil), tsqnxTints...), "#ff4080") {
		m := tsqnxSynthesize(tsqnxOptions{
			Width:  48,
			Height: 48,
			Style:  "round",
			Repeat: 4,
			Tint:   tint,
			Wear:   0.1,
			Seed:   42,
		})
		if !tsqnxHasNonTrivialVariance(m.Albedo) {
			t.Fatalf("tint %s produced flat albedo", tint)
		}
	}

	pristine := tsqnxSynthesize(tsqnxOptions{Width: 64, Height: 64, Style: "round", Repeat: 6, Tint: "gold", Wear: 0.0, Seed: 42})
	worn := tsqnxSynthesize(tsqnxOptions{Width: 64, Height: 64, Style: "round", Repeat: 6, Tint: "gold", Wear: 0.9, Seed: 42})
	if worn.MeanRoughness <= pristine.MeanRoughness+0.05 {
		t.Fatalf("expected worn roughness (%.4f) > pristine roughness (%.4f) + 0.05", worn.MeanRoughness, pristine.MeanRoughness)
	}
}

func TestTexSequinOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "sequin",
		"-o", outDir,
		"-style", "diamond",
		"-size", "32",
		"-repeat", "4",
		"-tint", "sapphire",
		"-wear", "0.2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=diamond") || !strings.Contains(stdout.String(), "tint=sapphire") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "gown.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "sequin",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "gown_albedo.png")); err != nil {
		t.Fatalf("expected gown_albedo.png: %v", err)
	}
}

func TestTexSequinCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "sq")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "sequin", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "sequin", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "sequin", "-o", out, "-style", "hex", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "sequin", "-o", out, "-tint", "magenta", "-json"}, ExitUsage},
		{"bad-hex-tint", []string{"gen", "tex", "sequin", "-o", out, "-tint", "#zzzzzz", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "sequin", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "sequin", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "sequin", "-o", out, "-repeat", "1", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "sequin", "-o", out, "-repeat", "128", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "sequin", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "sequin", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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
