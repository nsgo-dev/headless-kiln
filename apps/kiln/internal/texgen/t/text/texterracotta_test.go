package text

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

func TestTexTerracottaCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()

	for _, style := range ttrctStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "tc_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "terracotta",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-tint", "terracotta",
				"-wear", "0.4",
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
				Repeat           int     `json:"repeat"`
				Style            string  `json:"style"`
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
			if doc.Size != 64 || doc.Repeat != 3 || doc.Style != style || doc.Tint != "terracotta" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.10 || doc.MeanLuminance >= 0.90 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.40 || doc.MeanRoughness >= 0.98 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.30 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			paths := []struct {
				name string
				path string
			}{
				{"albedo", doc.Albedo},
				{"normal", doc.Normal},
				{"roughness", doc.Roughness},
				{"ao", doc.AO},
				{"height", doc.Height},
			}
			for _, item := range paths {
				f, err := os.Open(item.path)
				if err != nil {
					t.Fatalf("open %s (%s): %v", item.name, item.path, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s (%s): %v", item.name, item.path, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", item.name, img.Bounds())
				}
				if !ttrctHasNonTrivialVariance(img) {
					t.Fatalf("style %s: %s map is flat/constant", style, item.name)
				}
			}
		})
	}
}

func TestTexTerracottaOctagonGlazedCabochons(t *testing.T) {
	_, tintRGB, err := ttrctResolveTint("terracotta")
	if err != nil {
		t.Fatalf("resolve tint: %v", err)
	}
	m := ttrctSynthesize(ttrctOptions{
		Width:     128,
		Height:    128,
		Repeat:    4,
		Style:     "octagon",
		Tint:      "terracotta",
		TintColor: tintRGB,
		Wear:      0.2,
		Seed:      42,
	})
	glossyCount := 0
	for _, v := range m.Roughness.Pix {
		if v < 95 { // < ~0.37 roughness indicates glazed ceramic cabochon inlays
			glossyCount++
		}
	}
	if glossyCount == 0 {
		t.Fatal("expected octagon style to contain low-roughness glazed cabochon pixels")
	}
}

func TestTexTerracottaSeamlessTileability(t *testing.T) {
	_, tintRGB, err := ttrctResolveTint("terracotta")
	if err != nil {
		t.Fatalf("resolve tint: %v", err)
	}
	for _, style := range ttrctStyles {
		t.Run(style, func(t *testing.T) {
			m := ttrctSynthesize(ttrctOptions{
				Width:     128,
				Height:    128,
				Repeat:    4,
				Style:     style,
				Tint:      "terracotta",
				TintColor: tintRGB,
				Wear:      0.35,
				Seed:      42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			normalSeam := ttrctSeamlessEdgeDiff(m.Normal)
			if normalSeam > 0.12 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.12", style, normalSeam)
			}
			heightSeam := ttrctGrayEdgeDiff(m.Height)
			if heightSeam > 0.08 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, heightSeam)
			}
			roughSeam := ttrctGrayEdgeDiff(m.Roughness)
			if roughSeam > 0.08 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, roughSeam)
			}
			aoSeam := ttrctGrayEdgeDiff(m.AO)
			if aoSeam > 0.08 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, aoSeam)
			}
			// Tangent-space normals must point outward (B >= 128).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexTerracottaDeterminismAndSeedVariation(t *testing.T) {
	_, tintRGB, err := ttrctResolveTint("tuscan")
	if err != nil {
		t.Fatalf("resolve tint: %v", err)
	}
	opts := ttrctOptions{
		Width:     64,
		Height:    64,
		Repeat:    4,
		Style:     "hex",
		Tint:      "tuscan",
		TintColor: tintRGB,
		Wear:      0.5,
		Seed:      777,
	}
	m1 := ttrctSynthesize(opts)
	m2 := ttrctSynthesize(opts)

	if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) {
		t.Fatal("albedo is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) {
		t.Fatal("normal is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) {
		t.Fatal("roughness is not deterministic for identical options")
	}
	if !bytes.Equal(m1.AO.Pix, m2.AO.Pix) {
		t.Fatal("ao is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
		t.Fatal("height is not deterministic for identical options")
	}

	optsDiff := opts
	optsDiff.Seed = 778
	m3 := ttrctSynthesize(optsDiff)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different terracotta albedo")
	}
}

func TestTexTerracottaTintsAndWear(t *testing.T) {
	_, ochreRGB, err := ttrctResolveTint("ochre")
	if err != nil {
		t.Fatalf("resolve ochre: %v", err)
	}
	_, siennaRGB, err := ttrctResolveTint("sienna")
	if err != nil {
		t.Fatalf("resolve sienna: %v", err)
	}
	_, hexRGB, err := ttrctResolveTint("#d07040")
	if err != nil {
		t.Fatalf("resolve hex tint: %v", err)
	}

	ochre := ttrctSynthesize(ttrctOptions{Width: 48, Height: 48, Repeat: 3, Style: "saltillo", Tint: "ochre", TintColor: ochreRGB, Wear: 0.2, Seed: 42})
	sienna := ttrctSynthesize(ttrctOptions{Width: 48, Height: 48, Repeat: 3, Style: "saltillo", Tint: "sienna", TintColor: siennaRGB, Wear: 0.2, Seed: 42})
	custom := ttrctSynthesize(ttrctOptions{Width: 48, Height: 48, Repeat: 3, Style: "saltillo", Tint: "#d07040", TintColor: hexRGB, Wear: 0.2, Seed: 42})

	if ochre.MeanLuminance <= sienna.MeanLuminance+0.04 {
		t.Fatalf("expected ochre luminance (%.4f) > sienna luminance (%.4f)", ochre.MeanLuminance, sienna.MeanLuminance)
	}
	if bytes.Equal(custom.Albedo.Pix, sienna.Albedo.Pix) {
		t.Fatal("expected custom hex tint to differ from sienna")
	}

	lowWear := ttrctSynthesize(ttrctOptions{Width: 64, Height: 64, Repeat: 3, Style: "hex", Tint: "terracotta", TintColor: ochreRGB, Wear: 0.0, Seed: 42})
	highWear := ttrctSynthesize(ttrctOptions{Width: 64, Height: 64, Repeat: 3, Style: "hex", Tint: "terracotta", TintColor: ochreRGB, Wear: 1.0, Seed: 42})
	if bytes.Equal(lowWear.Albedo.Pix, highWear.Albedo.Pix) || bytes.Equal(lowWear.Height.Pix, highWear.Height.Pix) {
		t.Fatal("expected wear=1.0 to visibly alter albedo and height compared to wear=0.0")
	}
}

func TestTexTerracottaOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "terracotta",
		"-o", outDir,
		"-style", "octagon",
		"-size", "32",
		"-repeat", "2",
		"-tint", "#b85c38",
		"-wear", "0.25",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=octagon") || !strings.Contains(stdout.String(), "tint=#b85c38") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "courtyard.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "terracotta",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	for _, suffix := range []string{"_albedo.png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		if _, err := os.Stat(filepath.Join(dir, "courtyard"+suffix)); err != nil {
			t.Fatalf("expected courtyard%s: %v", suffix, err)
		}
	}
}

func TestTexTerracottaCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "tc")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "terracotta", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "terracotta", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "terracotta", "-o", out, "-style", "marble", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "terracotta", "-o", out, "-tint", "notacolor", "-json"}, ExitUsage},
		{"bad-hex-tint", []string{"gen", "tex", "terracotta", "-o", out, "-tint", "#12345", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "terracotta", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "terracotta", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"zero-repeat", []string{"gen", "tex", "terracotta", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "terracotta", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "terracotta", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "terracotta", "-o", out, "-wear", "1.2", "-json"}, ExitUsage},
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

func ttrctHasNonTrivialVariance(img image.Image) bool {
	b := img.Bounds()
	minV, maxV := uint32(math.MaxUint32), uint32(0)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			v := (r + g + bl) / 3
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	return maxV-minV > 1024
}

func ttrctGrayEdgeDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		sum += math.Abs(float64(img.GrayAt(0, y).Y)-float64(img.GrayAt(w-1, y).Y)) / 255.0
		count++
	}
	for x := 0; x < w; x++ {
		sum += math.Abs(float64(img.GrayAt(x, 0).Y)-float64(img.GrayAt(x, h-1).Y)) / 255.0
		count++
	}
	return sum / float64(count)
}
