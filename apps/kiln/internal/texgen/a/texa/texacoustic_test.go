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

func tacstChannelRange(img image.Image) (uint8, uint8) {
	b := img.Bounds()
	minV := uint8(255)
	maxV := uint8(0)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			for _, c := range []uint8{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8)} {
				if c < minV {
					minV = c
				}
				if c > maxV {
					maxV = c
				}
			}
		}
	}
	return minV, maxV
}

func TestTexAcousticCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanRoughByStyle := make(map[string]float64, len(tacstStyles))
	meanLumaByStyle := make(map[string]float64, len(tacstStyles))

	for _, style := range tacstStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "ac_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "acoustic",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "1",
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
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 1 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if style == "diffuser" && doc.Tint != "natural" {
				t.Fatalf("diffuser style should default tint to natural, got %q", doc.Tint)
			}
			if style != "diffuser" && doc.Tint != "charcoal" {
				t.Fatalf("foam style %s should default tint to charcoal, got %q", style, doc.Tint)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.01 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanAO <= 0.25 || doc.MeanAO >= 0.95 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible occlusion range", style, doc.MeanAO)
			}

			meanRoughByStyle[style] = doc.MeanRoughness
			meanLumaByStyle[style] = doc.MeanLuminance

			paths := map[string]string{
				"albedo":    doc.Albedo,
				"normal":    doc.Normal,
				"roughness": doc.Roughness,
				"ao":        doc.AO,
				"height":    doc.Height,
			}
			for name, p := range paths {
				f, err := os.Open(p)
				if err != nil {
					t.Fatalf("open %s (%s): %v", name, p, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s (%s): %v", name, p, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", name, img.Bounds())
				}
				lo, hi := tacstChannelRange(img)
				if hi-lo < 8 {
					t.Fatalf("style %s map %s appears flat (range %d..%d)", style, name, lo, hi)
				}
			}
		})
	}

	if meanRoughByStyle["wedge"] < 0.85 || meanRoughByStyle["pyramid"] < 0.85 {
		t.Fatalf("expected ultra-matte foam roughness >= 0.85, got wedge=%.4f pyramid=%.4f",
			meanRoughByStyle["wedge"], meanRoughByStyle["pyramid"])
	}
	if meanRoughByStyle["diffuser"] >= meanRoughByStyle["wedge"]-0.25 {
		t.Fatalf("expected satin timber diffuser roughness (%.4f) to be clearly lower than foam wedge (%.4f)",
			meanRoughByStyle["diffuser"], meanRoughByStyle["wedge"])
	}
	if meanLumaByStyle["diffuser"] <= meanLumaByStyle["wedge"]+0.15 {
		t.Fatalf("expected natural timber diffuser luminance (%.4f) to be brighter than charcoal foam wedge (%.4f)",
			meanLumaByStyle["diffuser"], meanLumaByStyle["wedge"])
	}
}

func TestTexAcousticDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tacstStyles {
		opts := tacstOptions{
			Width:  64,
			Height: 64,
			Style:  style,
			Repeat: 1,
			Tint:   "charcoal",
			Wear:   0.25,
			Seed:   777,
		}
		if style == "diffuser" {
			opts.Tint = "natural"
		}
		m1 := tacstSynthesize(opts)
		m2 := tacstSynthesize(opts)

		if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) {
			t.Fatalf("style %s: albedo is not deterministic", style)
		}
		if !bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) {
			t.Fatalf("style %s: normal is not deterministic", style)
		}
		if !bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) {
			t.Fatalf("style %s: roughness is not deterministic", style)
		}
		if !bytes.Equal(m1.AO.Pix, m2.AO.Pix) {
			t.Fatalf("style %s: ao is not deterministic", style)
		}
		if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
			t.Fatalf("style %s: height is not deterministic", style)
		}

		optsDiff := opts
		optsDiff.Seed = 778
		m3 := tacstSynthesize(optsDiff)
		if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
			t.Fatalf("style %s: expected different seed to produce different albedo", style)
		}
	}
}

func TestTexAcousticSeamlessTileability(t *testing.T) {
	for _, style := range tacstStyles {
		tint := "charcoal"
		if style == "diffuser" {
			tint = "natural"
		}
		m := tacstSynthesize(tacstOptions{
			Width:  128,
			Height: 128,
			Style:  style,
			Repeat: 2,
			Tint:   tint,
			Wear:   0.2,
			Seed:   42,
		})
		if m.SeamlessEdgeDiff > 0.06 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
		}
		if d := tacstSeamlessEdgeDiff(m.Height); d > 0.08 {
			t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, d)
		}
		if d := tacstSeamlessEdgeDiff(m.AO); d > 0.08 {
			t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, d)
		}
		if d := tacstSeamlessEdgeDiff(m.Roughness); d > 0.08 {
			t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, d)
		}
		if d := tacstSeamlessEdgeDiff(m.Normal); d > 0.18 {
			t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.18", style, d)
		}
		// Tangent-space normals must always face outward (B >= 128).
		for i := 0; i < len(m.Normal.Pix); i += 4 {
			if m.Normal.Pix[i+2] < 128 {
				t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, m.Normal.Pix[i+2], i/4)
			}
		}
	}
}

func TestTexAcousticTintsAndWear(t *testing.T) {
	crimson := tacstSynthesize(tacstOptions{Width: 32, Height: 32, Style: "pyramid", Repeat: 1, Tint: "crimson", Wear: 0.1, Seed: 42})
	cobalt := tacstSynthesize(tacstOptions{Width: 32, Height: 32, Style: "pyramid", Repeat: 1, Tint: "cobalt", Wear: 0.1, Seed: 42})

	var crR, crG, crB float64
	for i := 0; i < len(crimson.Albedo.Pix); i += 4 {
		crR += float64(crimson.Albedo.Pix[i])
		crG += float64(crimson.Albedo.Pix[i+1])
		crB += float64(crimson.Albedo.Pix[i+2])
	}
	if crR <= crG*1.5 || crR <= crB*1.5 {
		t.Fatalf("crimson tint did not dominate R channel: R=%.0f G=%.0f B=%.0f", crR, crG, crB)
	}

	var coR, coG, coB float64
	for i := 0; i < len(cobalt.Albedo.Pix); i += 4 {
		coR += float64(cobalt.Albedo.Pix[i])
		coG += float64(cobalt.Albedo.Pix[i+1])
		coB += float64(cobalt.Albedo.Pix[i+2])
	}
	if coB <= coR*1.5 || coB <= coG*1.2 {
		t.Fatalf("cobalt tint did not dominate B channel: R=%.0f G=%.0f B=%.0f", coR, coG, coB)
	}

	clean := tacstSynthesize(tacstOptions{Width: 32, Height: 32, Style: "wedge", Repeat: 1, Tint: "charcoal", Wear: 0.0, Seed: 42})
	worn := tacstSynthesize(tacstOptions{Width: 32, Height: 32, Style: "wedge", Repeat: 1, Tint: "charcoal", Wear: 0.9, Seed: 42})
	if bytes.Equal(clean.Albedo.Pix, worn.Albedo.Pix) {
		t.Fatal("expected wear to visibly modify charcoal foam albedo")
	}
	if worn.MeanLuminance <= clean.MeanLuminance {
		t.Fatalf("expected dusty/scuffed wear luminance (%.4f) > clean charcoal foam (%.4f)", worn.MeanLuminance, clean.MeanLuminance)
	}
}

func TestTexAcousticOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "studio_maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "acoustic",
		"-o", outDir,
		"-style", "pyramid",
		"-size", "32",
		"-repeat", "1",
		"-tint", "slate",
		"-wear", "0.2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=pyramid") || !strings.Contains(stdout.String(), "tint=slate") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "panel.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "acoustic",
		"-o", pngPath,
		"-style", "diffuser",
		"-size", "32",
		"-repeat", "1",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "panel_albedo.png")); err != nil {
		t.Fatalf("expected panel_albedo.png: %v", err)
	}
}

func TestTexAcousticCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "ac")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "acoustic", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "acoustic", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "acoustic", "-o", out, "-style", "brick", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "acoustic", "-o", out, "-tint", "neon", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "acoustic", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "acoustic", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"zero-repeat", []string{"gen", "tex", "acoustic", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "acoustic", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "acoustic", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "acoustic", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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
