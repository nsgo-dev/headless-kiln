package texsa

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSandDunesDuneCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanRoughByStyle := make(map[string]float64, len(tsndnStyles))
	meanLumaByStyle := make(map[string]float64, len(tsndnStyles))
	redRatioByStyle := make(map[string]float64, len(tsndnStyles))

	for _, style := range tsndnStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "dune_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "sanddunes",
				"-o", prefix,
				"-style", tsndnsDuneStyleOf[style],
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
				Size             int     `json:"size"`
				Style            string  `json:"style"`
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
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanAO <= 0.40 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			meanRoughByStyle[style] = doc.MeanRoughness
			meanLumaByStyle[style] = doc.MeanLuminance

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

			// Verify height map has non-trivial ripple relief contrast.
			heightImg := tsndnReadPNG(t, doc.Height)
			var minH, maxH uint8 = 255, 0
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					v := heightImg.NRGBAAt(x, y).R
					if v < minH {
						minH = v
					}
					if v > maxH {
						maxH = v
					}
				}
			}
			if maxH-minH < 80 {
				t.Fatalf("style %s: height contrast too flat: min=%d max=%d", style, minH, maxH)
			}

			// Measure mean R/G ratio of albedo to distinguish Mars iron-oxide red from Sahara/Beach.
			albedoImg := tsndnReadPNG(t, doc.Albedo)
			var sumR, sumG float64
			for i := 0; i < len(albedoImg.Pix); i += 4 {
				sumR += float64(albedoImg.Pix[i])
				sumG += float64(albedoImg.Pix[i+1])
			}
			redRatioByStyle[style] = sumR / (sumG + 1.0)
		})
	}

	if meanRoughByStyle["beach"] >= meanRoughByStyle["sahara"]-0.15 {
		t.Fatalf("expected wet beach roughness (%.4f) to be clearly lower than dry sahara (%.4f)",
			meanRoughByStyle["beach"], meanRoughByStyle["sahara"])
	}
	if meanRoughByStyle["beach"] >= meanRoughByStyle["mars"]-0.15 {
		t.Fatalf("expected wet beach roughness (%.4f) to be clearly lower than dusty mars (%.4f)",
			meanRoughByStyle["beach"], meanRoughByStyle["mars"])
	}
	if redRatioByStyle["mars"] <= redRatioByStyle["sahara"]+0.35 {
		t.Fatalf("expected mars R/G ratio (%.4f) to be distinctly redder than sahara (%.4f)",
			redRatioByStyle["mars"], redRatioByStyle["sahara"])
	}
	if meanLumaByStyle["sahara"] <= meanLumaByStyle["mars"]+0.15 {
		t.Fatalf("expected golden sahara luminance (%.4f) to be brighter than iron-oxide mars (%.4f)",
			meanLumaByStyle["sahara"], meanLumaByStyle["mars"])
	}
}

func TestTexSandDunesDuneSeamlessTileability(t *testing.T) {
	for _, style := range tsndnStyles {
		t.Run(style, func(t *testing.T) {
			spec, _ := tsndnLookupStyle(style)
			m := tsndnSynthesize(tsndnOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 6,
				Wear:   spec.defaultWear,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			if normalSeam := tsndnSeamlessEdgeDiff(m.Normal); normalSeam > 0.12 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.12", style, normalSeam)
			}
			if heightSeam := tsndnSeamlessEdgeDiff(m.Height); heightSeam > 0.06 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.06", style, heightSeam)
			}
			if roughSeam := tsndnSeamlessEdgeDiff(m.Roughness); roughSeam > 0.08 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, roughSeam)
			}
			if aoSeam := tsndnSeamlessEdgeDiff(m.AO); aoSeam > 0.06 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.06", style, aoSeam)
			}
			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: found inverted normal Z=%d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexSandDunesDuneDeterminismAndSeedVariation(t *testing.T) {
	opts := tsndnOptions{
		Width:  64,
		Height: 64,
		Style:  "mars",
		Repeat: 6,
		Wear:   0.5,
		Seed:   777,
	}
	m1 := tsndnSynthesize(opts)
	m2 := tsndnSynthesize(opts)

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
	m3 := tsndnSynthesize(optsDiffSeed)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo")
	}
	if bytes.Equal(m1.Height.Pix, m3.Height.Pix) {
		t.Fatal("expected different seed to produce different height")
	}
}

func TestTexSandDunesDuneTintAndWearEffects(t *testing.T) {
	tintRGB, _, err := tsndnParseHexColor("#3080d0")
	if err != nil {
		t.Fatalf("parse hex: %v", err)
	}
	untinted := tsndnSynthesize(tsndnOptions{Width: 64, Height: 64, Style: "sahara", Repeat: 4, Wear: 0.35, Seed: 42})
	tinted := tsndnSynthesize(tsndnOptions{Width: 64, Height: 64, Style: "sahara", Repeat: 4, HasTint: true, Tint: "#3080d0", TintRGB: tintRGB, Wear: 0.35, Seed: 42})

	var sumBUntinted, sumBTinted float64
	for i := 0; i < len(untinted.Albedo.Pix); i += 4 {
		sumBUntinted += float64(untinted.Albedo.Pix[i+2])
		sumBTinted += float64(tinted.Albedo.Pix[i+2])
	}
	if sumBTinted <= sumBUntinted*1.15 {
		t.Fatalf("expected blue tint to raise B channel: untinted=%.0f tinted=%.0f", sumBUntinted, sumBTinted)
	}

	// Higher wear on beach increases pooled water film, lowering mean roughness.
	dryBeach := tsndnSynthesize(tsndnOptions{Width: 64, Height: 64, Style: "beach", Repeat: 4, Wear: 0.05, Seed: 42})
	wetBeach := tsndnSynthesize(tsndnOptions{Width: 64, Height: 64, Style: "beach", Repeat: 4, Wear: 0.95, Seed: 42})
	if wetBeach.MeanRoughness >= dryBeach.MeanRoughness-0.08 {
		t.Fatalf("expected high-wear beach roughness (%.4f) < low-wear beach roughness (%.4f)",
			wetBeach.MeanRoughness, dryBeach.MeanRoughness)
	}
}

func TestTexSandDunesDuneOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "dune_maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "sanddunes",
		"-o", outDir,
		"-style", "beach",
		"-size", "32",
		"-repeat", "4",
		"-tint", "#c8b89a",
		"-wear", "0.6",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=beach") || !strings.Contains(stdout.String(), "repeat=4") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "desert.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "sanddunes", "-style", "quartz-sahara",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "desert_albedo.png")); err != nil {
		t.Fatalf("expected desert_albedo.png: %v", err)
	}
}

func TestTexSandDunesDuneCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "dune")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "sanddunes", "-style", "quartz-sahara", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "sanddunes", "-style", "quartz-sahara", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "sanddunes", "-style", "quartz-sahara", "-o", out, "-style", "glacier", "-json"}, ExitUsage},
		{"bad-tint-len", []string{"gen", "tex", "sanddunes", "-style", "quartz-sahara", "-o", out, "-tint", "#fff", "-json"}, ExitUsage},
		{"bad-tint-hex", []string{"gen", "tex", "sanddunes", "-style", "quartz-sahara", "-o", out, "-tint", "#zzzzzz", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "sanddunes", "-style", "quartz-sahara", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "sanddunes", "-style", "quartz-sahara", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "sanddunes", "-style", "quartz-sahara", "-o", out, "-repeat", "1", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "sanddunes", "-style", "quartz-sahara", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "sanddunes", "-style", "quartz-sahara", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "sanddunes", "-style", "quartz-sahara", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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

func tsndnReadPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	return clikittest.ReadNRGBA(t, path)
}

// tsndnsDuneStyleOf maps kiln gen tex sanddune's former -style values to the gen tex sanddunes values that draw them.
var tsndnsDuneStyleOf = map[string]string{"sahara": "quartz-sahara", "beach": "beach", "mars": "pebbled-mars"}
