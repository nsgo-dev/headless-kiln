package texba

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

func TestTexPineBarkCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanLumaByStyle := make(map[string]float64, len(tpnbkValidStyles))

	for _, style := range tpnbkValidStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "bark_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "bark",
				"-o", prefix,
				"-species", style,
				"-size", "64",
				"-repeat", "3",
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
				Style            string  `json:"species"`
				Size             int     `json:"size"`
				Repeat           int     `json:"repeat"`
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
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 3 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.90 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness < 0.55 || doc.MeanRoughness > 0.98 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible conifer bark range", style, doc.MeanRoughness)
			}
			if doc.MeanAO < 0.25 || doc.MeanAO > 0.95 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			meanLumaByStyle[style] = doc.MeanLuminance

			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range paths {
				img := tpnbkDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if !tpnbkImageHasVariance(img) {
					t.Fatalf("%s appears flat (zero pixel variance)", p)
				}
			}
		})
	}

	if meanLumaByStyle["charred-pine"] >= meanLumaByStyle["flaking-ponderosa"]*0.65 {
		t.Fatalf("expected charred-pine luminance (%.4f) to be clearly darker than ponderosa (%.4f)",
			meanLumaByStyle["charred-pine"], meanLumaByStyle["flaking-ponderosa"])
	}
}

func TestTexPineBarkSeamlessTileability(t *testing.T) {
	for _, style := range tpnbkValidStyles {
		t.Run(style, func(t *testing.T) {
			m := tpnbkSynthesize(tpnbkOptions{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: 4,
				Wear:   0.35,
				Seed:   42,
			})
			if m.seamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.seamlessEdgeDiff)
			}
			normalSeam := tpnbkSeamlessEdgeDiff(m.normal)
			if normalSeam > 0.14 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, normalSeam)
			}
			heightSeam := tpnbkGraySeamlessEdgeDiff(m.height)
			heightInterior := tpnbkGrayInteriorDiff(m.height)
			if heightSeam > heightInterior*1.5+0.015 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f exceeds interior continuity baseline %.4f", style, heightSeam, heightInterior)
			}

			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(m.normal.Pix); i += 4 {
				if m.normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, m.normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexPineBarkDeterminismAndSeedVariation(t *testing.T) {
	opts := tpnbkOptions{
		Style:  "flaking-ponderosa",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.3,
		Seed:   777,
	}
	m1 := tpnbkSynthesize(opts)
	m2 := tpnbkSynthesize(opts)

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

	optsDiff := opts
	optsDiff.Seed = 778
	m3 := tpnbkSynthesize(optsDiff)
	if bytes.Equal(m1.albedo.Pix, m3.albedo.Pix) {
		t.Fatal("expected different seed to produce different bark albedo")
	}
}

func TestTexPineBarkTintWearAndOutputModes(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode with hex tint and text output.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "bark",
		"-o", outDir,
		"-species", "fibrous-redwood",
		"-size", "32",
		"-repeat", "2",
		"-tint", "#3366CC",
		"-wear", "0.75",
		"-seed", "9",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "species=fibrous-redwood") || !strings.Contains(stdout.String(), "repeat=2") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// The .png path of the albedo.
	pngPath := filepath.Join(dir, "trunk.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "bark", "-species", "flaking-ponderosa",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "trunk.png")); err != nil {
		t.Fatalf("expected trunk.png: %v", err)
	}

	// Verify tint measurably shifts channel balance.
	base := tpnbkSynthesize(tpnbkOptions{Style: "flaking-ponderosa", Width: 32, Height: 32, Repeat: 3, Wear: 0.2, Seed: 42})
	tintRGB, _, err := tpnbkParseHexTint("#2050FF")
	if err != nil {
		t.Fatalf("parse tint: %v", err)
	}
	tinted := tpnbkSynthesize(tpnbkOptions{Style: "flaking-ponderosa", Width: 32, Height: 32, Repeat: 3, Tint: "#2050FF", HasTint: true, TintRGB: tintRGB, Wear: 0.2, Seed: 42})
	if bytes.Equal(base.albedo.Pix, tinted.albedo.Pix) {
		t.Fatal("expected -tint to alter albedo pixels")
	}

	// Verify wear alters charred ash/weathering.
	lowWear := tpnbkSynthesize(tpnbkOptions{Style: "charred-pine", Width: 32, Height: 32, Repeat: 3, Wear: 0.0, Seed: 42})
	highWear := tpnbkSynthesize(tpnbkOptions{Style: "charred-pine", Width: 32, Height: 32, Repeat: 3, Wear: 0.9, Seed: 42})
	if highWear.meanLuminance <= lowWear.meanLuminance {
		t.Fatalf("expected high wear charred-pine bark (%.4f) to show brighter ash/ember highlights than zero wear (%.4f)",
			highWear.meanLuminance, lowWear.meanLuminance)
	}
}

func TestTexPineBarkCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "pine")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "bark", "-species", "flaking-ponderosa", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "bark", "-species", "flaking-ponderosa", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "bark", "-o", out, "-species", "unknown", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "bark", "-species", "flaking-ponderosa", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "bark", "-species", "flaking-ponderosa", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "bark", "-species", "flaking-ponderosa", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "bark", "-species", "flaking-ponderosa", "-o", out, "-repeat", "32", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "bark", "-species", "flaking-ponderosa", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "bark", "-species", "flaking-ponderosa", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "bark", "-species", "flaking-ponderosa", "-o", out, "-tint", "notacolor", "-json"}, ExitUsage},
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

func tpnbkDecodePNG(t *testing.T, path string) image.Image {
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
	return img
}

func tpnbkImageHasVariance(img image.Image) bool {
	b := img.Bounds()
	first := img.At(b.Min.X, b.Min.Y)
	r0, g0, b0, a0 := first.RGBA()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if r != r0 || g != g0 || bl != b0 || a != a0 {
				return true
			}
		}
	}
	return false
}

func tpnbkGraySeamlessEdgeDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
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

func tpnbkGrayInteriorDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h-1; y++ {
		for x := 0; x < w-1; x++ {
			c := float64(img.GrayAt(x, y).Y)
			sum += math.Abs(c-float64(img.GrayAt(x+1, y).Y)) / 255.0
			sum += math.Abs(c-float64(img.GrayAt(x, y+1).Y)) / 255.0
			count += 2
		}
	}
	return sum / float64(count)
}
