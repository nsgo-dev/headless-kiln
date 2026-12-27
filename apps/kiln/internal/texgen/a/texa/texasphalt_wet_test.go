package texa

import (
	"bytes"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexWetAsphaltCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	chromaByStyle := make(map[string]float64, len(twaspStyles))
	puddleByStyle := make(map[string]float64, len(twaspStyles))

	for _, style := range twaspStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "wasp_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "asphalt",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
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
				Style            string  `json:"style"`
				Repeat           int     `json:"repeat"`
				Tint             string  `json:"tint"`
				Wear             float64 `json:"wear"`
				Seed             int64   `json:"seed"`
				MeanLuminance    float64 `json:"meanLuminance"`
				MeanRoughness    float64 `json:"meanRoughness"`
				PuddleFraction   float64 `json:"puddleFraction"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 3 || doc.Tint != "charcoal" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.01 || doc.MeanLuminance >= 0.70 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible wet-asphalt range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness >= 0.90 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}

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
			}

			// Verify non-trivial variation in height and roughness maps.
			maps := twaspSynthesize(twaspOptions{
				Width:  64,
				Height: 64,
				Style:  style,
				Repeat: 3,
				Tint:   "charcoal",
				Wear:   0.4,
				Seed:   101,
			})
			minH, maxH := twaspGrayRange(maps.Height.Pix)
			if maxH-minH < 30 {
				t.Fatalf("style %s: height map too flat (min=%d max=%d)", style, minH, maxH)
			}
			minR, maxR := twaspGrayRange(maps.Roughness.Pix)
			if maxR-minR < 40 {
				t.Fatalf("style %s: roughness map too flat (min=%d max=%d)", style, minR, maxR)
			}

			chromaByStyle[style] = twaspMeanChroma(maps.Albedo.Pix)
			puddleByStyle[style] = doc.PuddleFraction
		})
	}

	if puddleByStyle["puddled"] < 0.08 {
		t.Fatalf("expected puddled style to have standing puddles (>=0.08), got %.4f", puddleByStyle["puddled"])
	}
	if chromaByStyle["oilslick"] <= chromaByStyle["puddled"]*1.5 {
		t.Fatalf("expected oilslick iridescent chroma (%.4f) to clearly exceed puddled chroma (%.4f)",
			chromaByStyle["oilslick"], chromaByStyle["puddled"])
	}
}

func TestTexWetAsphaltSeamlessTileability(t *testing.T) {
	for _, style := range twaspStyles {
		t.Run(style, func(t *testing.T) {
			m := twaspSynthesize(twaspOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 4,
				Tint:   "charcoal",
				Wear:   0.35,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			if diff := twaspSeamlessEdgeDiff(m.Normal); diff > 0.12 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.12", style, diff)
			}
			if diff := twaspSeamlessEdgeDiff(m.Roughness); diff > 0.08 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			if diff := twaspSeamlessEdgeDiff(m.AO); diff > 0.08 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, diff)
			}
			if diff := twaspSeamlessEdgeDiff(m.Height); diff > 0.06 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.06", style, diff)
			}

			// Tangent-space normals must always point outward (B >= 128).
			flatPuddleNormals := 0
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: found inverted normal Z=%d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
				if m.Normal.Pix[i] >= 126 && m.Normal.Pix[i] <= 130 &&
					m.Normal.Pix[i+1] >= 126 && m.Normal.Pix[i+1] <= 130 &&
					m.Normal.Pix[i+2] >= 253 {
					flatPuddleNormals++
				}
			}
			if style == "puddled" && flatPuddleNormals < 500 {
				t.Fatalf("puddled style expected flattened standing-water normals, got only %d flat pixels", flatPuddleNormals)
			}
		})
	}
}

func TestTexWetAsphaltDeterminismAndSeedVariation(t *testing.T) {
	opts := twaspOptions{
		Width:  64,
		Height: 64,
		Style:  "wet-cracked",
		Repeat: 3,
		Tint:   "slate",
		Wear:   0.45,
		Seed:   777,
	}
	m1 := twaspSynthesize(opts)
	m2 := twaspSynthesize(opts)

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

	optsDiff := opts
	optsDiff.Seed = 778
	m3 := twaspSynthesize(optsDiff)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different wet asphalt albedo")
	}
}

func TestTexWetAsphaltTintsAndWear(t *testing.T) {
	for _, tint := range twaspTints {
		m := twaspSynthesize(twaspOptions{
			Width:  32,
			Height: 32,
			Style:  "puddled",
			Repeat: 2,
			Tint:   tint,
			Wear:   0.3,
			Seed:   42,
		})
		var sumR, sumG, sumB float64
		for i := 0; i < len(m.Albedo.Pix); i += 4 {
			sumR += float64(m.Albedo.Pix[i])
			sumG += float64(m.Albedo.Pix[i+1])
			sumB += float64(m.Albedo.Pix[i+2])
		}
		switch tint {
		case "warm":
			if sumR <= sumB {
				t.Fatalf("warm tint expected R > B: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		case "slate", "midnight":
			if sumB <= sumR {
				t.Fatalf("%s tint expected B > R: R=%.0f G=%.0f B=%.0f", tint, sumR, sumG, sumB)
			}
		}
	}

	lowWear := twaspSynthesize(twaspOptions{Width: 48, Height: 48, Style: "wet-cracked", Repeat: 3, Tint: "charcoal", Wear: 0.05, Seed: 42})
	highWear := twaspSynthesize(twaspOptions{Width: 48, Height: 48, Style: "wet-cracked", Repeat: 3, Tint: "charcoal", Wear: 0.95, Seed: 42})
	if bytes.Equal(lowWear.Albedo.Pix, highWear.Albedo.Pix) {
		t.Fatal("expected -wear to visibly change wet-cracked asphalt output")
	}
}

func TestTexWetAsphaltOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "asphalt",
		"-o", outDir,
		"-style", "oilslick",
		"-size", "32",
		"-repeat", "2",
		"-tint", "midnight",
		"-wear", "0.5",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=oilslick") || !strings.Contains(stdout.String(), "tint=midnight") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// The .png path of the albedo.
	pngPath := filepath.Join(dir, "road.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "asphalt", "-style", "puddled",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "road.png")); err != nil {
		t.Fatalf("expected road.png: %v", err)
	}
}

func TestTexWetAsphaltCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "wasp")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "asphalt", "-style", "puddled", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "asphalt", "-style", "puddled", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "asphalt", "-o", out, "-style", "cobble", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "asphalt", "-style", "puddled", "-o", out, "-tint", "neon", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "asphalt", "-style", "puddled", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "asphalt", "-style", "puddled", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "asphalt", "-style", "puddled", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "asphalt", "-style", "puddled", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "asphalt", "-style", "puddled", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "asphalt", "-style", "puddled", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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

func twaspGrayRange(pix []uint8) (minV, maxV uint8) {
	minV, maxV = 255, 0
	for i := 0; i < len(pix); i += 4 {
		v := pix[i]
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	return minV, maxV
}

func twaspMeanChroma(pix []uint8) float64 {
	var sum float64
	count := 0
	for i := 0; i < len(pix); i += 4 {
		r := float64(pix[i]) / 255.0
		g := float64(pix[i+1]) / 255.0
		b := float64(pix[i+2]) / 255.0
		mx := math.Max(r, math.Max(g, b))
		mn := math.Min(r, math.Min(g, b))
		sum += mx - mn
		count++
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}
