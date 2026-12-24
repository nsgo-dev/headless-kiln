package texso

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

func tslrcDecodePNG(t *testing.T, path string) image.Image {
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
	return img
}

func tslrcToNRGBA(img image.Image) *image.NRGBA {
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba
	}
	b := img.Bounds()
	out := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.Set(x, y, img.At(x, y))
		}
	}
	return out
}

func tslrcHasVariance(img *image.NRGBA) bool {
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

func TestTexSolarCellCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	albedoByStyle := make(map[string][]byte, len(tslrcStyles))
	roughByStyle := make(map[string]float64, len(tslrcStyles))
	lumaByStyle := make(map[string]float64, len(tslrcStyles))

	for _, style := range tslrcStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "solar_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "solarcell",
				"-o", outDir,
				"-style", style,
				"-size", "128",
				"-repeat", "4",
				"-wear", "0.15",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK      bool    `json:"ok"`
				Command string  `json:"command"`
				Out     string  `json:"out"`
				Style   string  `json:"style"`
				Size    int     `json:"size"`
				Repeat  int     `json:"repeat"`
				Tint    string  `json:"tint"`
				Wear    float64 `json:"wear"`
				Seed    int64   `json:"seed"`
				Maps    struct {
					Albedo    string `json:"albedo"`
					Normal    string `json:"normal"`
					Roughness string `json:"roughness"`
					AO        string `json:"ao"`
					Height    string `json:"height"`
				} `json:"maps"`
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
			if doc.Size != 128 || doc.Style != style || doc.Repeat != 4 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.90 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness >= 0.90 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.30 || doc.MeanAO >= 1.0 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			albedo := tslrcToNRGBA(tslrcDecodePNG(t, doc.Maps.Albedo))
			normal := tslrcToNRGBA(tslrcDecodePNG(t, doc.Maps.Normal))
			roughImg := tslrcDecodePNG(t, doc.Maps.Roughness)
			aoImg := tslrcDecodePNG(t, doc.Maps.AO)
			heightImg := tslrcDecodePNG(t, doc.Maps.Height)

			for name, img := range map[string]*image.NRGBA{
				"albedo":    albedo,
				"normal":    normal,
				"roughness": tslrcToNRGBA(roughImg),
				"ao":        tslrcToNRGBA(aoImg),
				"height":    tslrcToNRGBA(heightImg),
			} {
				if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
					t.Fatalf("%s/%s bounds = %v, want 128x128", style, name, img.Bounds())
				}
				if !tslrcHasVariance(img) {
					t.Fatalf("%s/%s appears flat / trivial", style, name)
				}
			}

			// Verify tangent-space normals point outward (B >= 128).
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("%s: inverted normal Z=%d at pixel %d", style, normal.Pix[i+2], i/4)
				}
			}

			albedoByStyle[style] = append([]byte(nil), albedo.Pix...)
			roughByStyle[style] = doc.MeanRoughness
			lumaByStyle[style] = doc.MeanLuminance
		})
	}

	if bytes.Equal(albedoByStyle["mono"], albedoByStyle["satellite"]) {
		t.Fatal("mono and satellite styles produced identical albedo")
	}
	if bytes.Equal(albedoByStyle["mono"], albedoByStyle["thinfilm"]) {
		t.Fatal("mono and thinfilm styles produced identical albedo")
	}
	if bytes.Equal(albedoByStyle["satellite"], albedoByStyle["thinfilm"]) {
		t.Fatal("satellite and thinfilm styles produced identical albedo")
	}
	if roughByStyle["thinfilm"] <= roughByStyle["mono"] {
		t.Fatalf("expected satin thinfilm roughness (%.4f) > glossy mono roughness (%.4f)", roughByStyle["thinfilm"], roughByStyle["mono"])
	}
	if lumaByStyle["thinfilm"] >= lumaByStyle["mono"] {
		t.Fatalf("expected stealth matte-black thinfilm luminance (%.4f) < mono luminance (%.4f)", lumaByStyle["thinfilm"], lumaByStyle["mono"])
	}
}

func TestTexSolarCellSeamlessTileability(t *testing.T) {
	for _, style := range tslrcStyles {
		t.Run(style, func(t *testing.T) {
			m := tslrcSynthesize(tslrcConfig{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: 4,
				Wear:   0.20,
				Seed:   42,
			})
			if m.report.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.12", style, m.report.SeamlessEdgeDiff)
			}
			if hSeam := tslrcGraySeamlessEdgeDiff(m.height); hSeam > 0.12 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.12", style, hSeam)
			}
			if aoSeam := tslrcGraySeamlessEdgeDiff(m.ao); aoSeam > 0.12 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.12", style, aoSeam)
			}
			if rSeam := tslrcGraySeamlessEdgeDiff(m.roughness); rSeam > 0.12 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.12", style, rSeam)
			}
		})
	}
}

func TestTexSolarCellDeterminismAndSeedVariation(t *testing.T) {
	cfg := tslrcConfig{
		Style:  "satellite",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.20,
		Seed:   777,
	}
	m1 := tslrcSynthesize(cfg)
	m2 := tslrcSynthesize(cfg)

	if !bytes.Equal(m1.albedo.Pix, m2.albedo.Pix) {
		t.Fatal("albedo is not deterministic for identical options")
	}
	if !bytes.Equal(m1.normal.Pix, m2.normal.Pix) {
		t.Fatal("normal map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.roughness.Pix, m2.roughness.Pix) {
		t.Fatal("roughness map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.ao.Pix, m2.ao.Pix) {
		t.Fatal("ao map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.height.Pix, m2.height.Pix) {
		t.Fatal("height map is not deterministic for identical options")
	}

	cfgDiff := cfg
	cfgDiff.Seed = 778
	m3 := tslrcSynthesize(cfgDiff)
	if bytes.Equal(m1.albedo.Pix, m3.albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo")
	}
	if bytes.Equal(m1.normal.Pix, m3.normal.Pix) {
		t.Fatal("expected different seed to produce different normal map")
	}
}

func TestTexSolarCellWearAndTintVariations(t *testing.T) {
	for _, style := range tslrcStyles {
		pristine := tslrcSynthesize(tslrcConfig{Style: style, Width: 64, Height: 64, Repeat: 4, Wear: 0.0, Seed: 42})
		worn := tslrcSynthesize(tslrcConfig{Style: style, Width: 64, Height: 64, Repeat: 4, Wear: 0.9, Seed: 42})
		if worn.report.MeanRoughness <= pristine.report.MeanRoughness+0.05 {
			t.Fatalf("style %s: expected worn roughness (%.4f) > pristine roughness (%.4f) + 0.05",
				style, worn.report.MeanRoughness, pristine.report.MeanRoughness)
		}
		if bytes.Equal(pristine.albedo.Pix, worn.albedo.Pix) {
			t.Fatalf("style %s: expected wear=0.9 to alter albedo", style)
		}

		tintRGB, normHex, err := tslrcParseHexColor("#1d8a4e")
		if err != nil {
			t.Fatalf("parse hex color: %v", err)
		}
		tinted := tslrcSynthesize(tslrcConfig{
			Style:   style,
			Width:   64,
			Height:  64,
			Repeat:  4,
			Tint:    normHex,
			HasTint: true,
			TintRGB: tintRGB,
			Wear:    0.15,
			Seed:    42,
		})
		if bytes.Equal(pristine.albedo.Pix, tinted.albedo.Pix) {
			t.Fatalf("style %s: expected -tint override to alter albedo", style)
		}
	}
}

func TestTexSolarCellOutputModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory mode with tint override.
	outDir := filepath.Join(dir, "panel_dir")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "solarcell",
		"-o", outDir,
		"-style", "mono",
		"-size", "32",
		"-repeat", "2",
		"-tint", "#184488",
		"-wear", "0.1",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=mono") || !strings.Contains(stdout.String(), "repeat=2") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png prefix mode.
	pngPath := filepath.Join(dir, "wing.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "solarcell",
		"-o", pngPath,
		"-style", "satellite",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png prefix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	for _, name := range []string{"wing.png", "wing_normal.png", "wing_roughness.png", "wing_ao.png", "wing_height.png"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected %s in prefix output: %v", name, err)
		}
	}
}

func TestTexSolarCellCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "solar")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "solarcell", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "solarcell", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "solarcell", "-o", out, "-style", "perovskite", "-json"}, ExitUsage},
		{"bad-tint-length", []string{"gen", "tex", "solarcell", "-o", out, "-tint", "#fff", "-json"}, ExitUsage},
		{"bad-tint-hex", []string{"gen", "tex", "solarcell", "-o", out, "-tint", "#zzzzzz", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "solarcell", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "solarcell", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "solarcell", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "solarcell", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "solarcell", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "solarcell", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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
