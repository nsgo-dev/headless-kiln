package texcr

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

func TestTexCrackedMudCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanLumaByStyle := make(map[string]float64, len(tckmdValidStyles))
	meanRoughByStyle := make(map[string]float64, len(tckmdValidStyles))

	for _, style := range tckmdValidStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "mud_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "crackedmud",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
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
				Style            string  `json:"style"`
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 4 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.25 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.25", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.96 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanAO <= 0.30 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			meanLumaByStyle[style] = doc.MeanLuminance
			meanRoughByStyle[style] = doc.MeanRoughness

			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range paths {
				f, err := os.Open(p)
				if err != nil {
					t.Fatalf("open %s: %v", p, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s: %v", p, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if tckmdImageChannelSpan(img) < 20 {
					t.Fatalf("%s appears trivially flat (channel span < 20)", p)
				}
			}
		})
	}

	if meanLumaByStyle["alkali"] <= meanLumaByStyle["redclay"]+0.15 {
		t.Fatalf("expected alkali salt flat luminance (%.4f) to be clearly brighter than redclay (%.4f)",
			meanLumaByStyle["alkali"], meanLumaByStyle["redclay"])
	}
	if meanRoughByStyle["playa"] <= meanRoughByStyle["alkali"]+0.12 {
		t.Fatalf("expected dusty playa roughness (%.4f) to be clearly higher than crystalline alkali (%.4f)",
			meanRoughByStyle["playa"], meanRoughByStyle["alkali"])
	}
}

func TestTexCrackedMudDeterminismAndSeedVariation(t *testing.T) {
	spec, err := tckmdResolveStyle("playa")
	if err != nil {
		t.Fatalf("resolve style: %v", err)
	}
	opts := tckmdOptions{
		Style:  "playa",
		Width:  64,
		Height: 64,
		Repeat: 5,
		Wear:   0.40,
		Seed:   777,
	}
	m1 := tckmdSynthesize(opts, spec)
	m2 := tckmdSynthesize(opts, spec)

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

	optsDiffSeed := opts
	optsDiffSeed.Seed = 778
	m3 := tckmdSynthesize(optsDiffSeed, spec)
	if bytes.Equal(m1.albedo.Pix, m3.albedo.Pix) {
		t.Fatal("expected different seed to produce different cracked mud albedo")
	}
}

func TestTexCrackedMudSeamlessTileabilityAndNormals(t *testing.T) {
	// Verify exact mathematical periodicity of underlying Voronoi and fBm primitives.
	for i := 0; i < 16; i++ {
		c := (float64(i) + 0.5) / 16.0
		v0 := tckmdVoronoiPeriodic(0.0, c, 6, 0.82, 42)
		v1 := tckmdVoronoiPeriodic(1.0, c, 6, 0.82, 42)
		if math.Abs(v0.edgeDist-v1.edgeDist) > 1e-12 || v0.cellHash != v1.cellHash {
			t.Fatalf("Voronoi not U-periodic at v=%.3f: edge0=%.9f edge1=%.9f", c, v0.edgeDist, v1.edgeDist)
		}
		h0 := tckmdVoronoiPeriodic(c, 0.0, 6, 0.82, 42)
		h1 := tckmdVoronoiPeriodic(c, 1.0, 6, 0.82, 42)
		if math.Abs(h0.edgeDist-h1.edgeDist) > 1e-12 || h0.cellHash != h1.cellHash {
			t.Fatalf("Voronoi not V-periodic at u=%.3f: edge0=%.9f edge1=%.9f", c, h0.edgeDist, h1.edgeDist)
		}
		n0 := tckmdPeriodicFBM(0.0, c, 8, 3, 99)
		n1 := tckmdPeriodicFBM(1.0, c, 8, 3, 99)
		if math.Abs(n0-n1) > 1e-12 {
			t.Fatalf("periodic fBm not U-periodic at v=%.3f: n0=%.9f n1=%.9f", c, n0, n1)
		}
	}

	for _, style := range tckmdValidStyles {
		spec, err := tckmdResolveStyle(style)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}
		m := tckmdSynthesize(tckmdOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 6,
			Wear:   spec.defaultWear,
			Seed:   42,
		}, spec)

		interiorDiff := tckmdInteriorAdjDiff(m.albedo)
		if m.seamlessEdgeDiff > interiorDiff*1.55+0.015 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f significantly exceeds interior 1-px gradient %.4f",
				style, m.seamlessEdgeDiff, interiorDiff)
		}
		normalSeam := tckmdSeamlessEdgeDiff(m.normal)
		normalInterior := tckmdInteriorAdjDiff(m.normal)
		if normalSeam > normalInterior*1.55+0.02 {
			t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f significantly exceeds interior 1-px gradient %.4f",
				style, normalSeam, normalInterior)
		}
		// Verify tangent-space normals always point outward (Z > 127).
		for i := 0; i < len(m.normal.Pix); i += 4 {
			if m.normal.Pix[i+2] < 128 {
				t.Fatalf("style %s: found inverted normal Z=%d at pixel %d", style, m.normal.Pix[i+2], i/4)
			}
		}
	}
}

func TestTexCrackedMudTintAndWearEffect(t *testing.T) {
	spec, err := tckmdResolveStyle("redclay")
	if err != nil {
		t.Fatalf("resolve redclay: %v", err)
	}

	// Verify redclay naturally has warm iron-rich red > blue.
	base := tckmdSynthesize(tckmdOptions{
		Style:  "redclay",
		Width:  48,
		Height: 48,
		Repeat: 4,
		Wear:   0.4,
		Seed:   42,
	}, spec)
	var sumR, sumB float64
	for i := 0; i < len(base.albedo.Pix); i += 4 {
		sumR += float64(base.albedo.Pix[i])
		sumB += float64(base.albedo.Pix[i+2])
	}
	if sumR <= sumB*1.5 {
		t.Fatalf("expected redclay R channel to dominate B: R=%.0f B=%.0f", sumR, sumB)
	}

	// Verify -tint shifts albedo toward requested blue hex color.
	tintRGB, _, err := tckmdParseHexColor("#3366EE")
	if err != nil {
		t.Fatalf("parse tint: %v", err)
	}
	tinted := tckmdSynthesize(tckmdOptions{
		Style:   "redclay",
		Width:   48,
		Height:  48,
		Repeat:  4,
		Tint:    "#3366EE",
		TintRGB: tintRGB,
		HasTint: true,
		Wear:    0.4,
		Seed:    42,
	}, spec)
	var tR, tB float64
	for i := 0; i < len(tinted.albedo.Pix); i += 4 {
		tR += float64(tinted.albedo.Pix[i])
		tB += float64(tinted.albedo.Pix[i+2])
	}
	if tB <= tR*1.2 {
		t.Fatalf("expected blue tint to shift B over R: R=%.0f B=%.0f", tR, tB)
	}

	// Verify higher wear changes height/AO due to wider eroded fissures and micro-cracks.
	lowWear := tckmdSynthesize(tckmdOptions{Style: "playa", Width: 48, Height: 48, Repeat: 4, Wear: 0.05, Seed: 42}, spec)
	highWear := tckmdSynthesize(tckmdOptions{Style: "playa", Width: 48, Height: 48, Repeat: 4, Wear: 0.95, Seed: 42}, spec)
	if bytes.Equal(lowWear.height.Pix, highWear.height.Pix) {
		t.Fatal("expected -wear variation to affect synthesized heightmap")
	}
	if highWear.meanAO >= lowWear.meanAO {
		t.Fatalf("expected higher wear to deepen fissures/micro-cracks and lower meanAO: low=%.4f high=%.4f",
			lowWear.meanAO, highWear.meanAO)
	}
}

func TestTexCrackedMudOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "playa_maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "crackedmud",
		"-o", outDir,
		"-style", "alkali",
		"-size", "32",
		"-repeat", "3",
		"-wear", "0.25",
		"-tint", "#F0E8D8",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=alkali") || !strings.Contains(stdout.String(), "repeat=3") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "lakebed.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "crackedmud",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "3",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	for _, suffix := range []string{"_albedo.png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		if _, err := os.Stat(filepath.Join(dir, "lakebed"+suffix)); err != nil {
			t.Fatalf("expected lakebed%s: %v", suffix, err)
		}
	}
}

func TestTexCrackedMudCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "mud")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "crackedmud", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "crackedmud", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "crackedmud", "-o", out, "-style", "glacier", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "crackedmud", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "crackedmud", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "crackedmud", "-o", out, "-repeat", "1", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "crackedmud", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "crackedmud", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "crackedmud", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "crackedmud", "-o", out, "-tint", "not-a-color", "-json"}, ExitUsage},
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

func tckmdInteriorAdjDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 3 || h < 3 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		for x := 0; x < w-1; x++ {
			c1 := img.NRGBAAt(x, y)
			c2 := img.NRGBAAt(x+1, y)
			sum += (math.Abs(float64(c1.R)-float64(c2.R)) +
				math.Abs(float64(c1.G)-float64(c2.G)) +
				math.Abs(float64(c1.B)-float64(c2.B))) / (3.0 * 255.0)
			count++
		}
	}
	for y := 0; y < h-1; y++ {
		for x := 0; x < w; x++ {
			c1 := img.NRGBAAt(x, y)
			c2 := img.NRGBAAt(x, y+1)
			sum += (math.Abs(float64(c1.R)-float64(c2.R)) +
				math.Abs(float64(c1.G)-float64(c2.G)) +
				math.Abs(float64(c1.B)-float64(c2.B))) / (3.0 * 255.0)
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func tckmdImageChannelSpan(img image.Image) int {
	b := img.Bounds()
	minV := 255
	maxV := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			v := int((r + g + bl) / (3 * 257))
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	return maxV - minV
}
