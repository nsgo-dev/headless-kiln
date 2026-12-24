package texpe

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

func TestTexPerforatedMetalCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	minAOByStyle := make(map[string]uint8, len(tprfmStyles))
	lumaByStyle := make(map[string]float64, len(tprfmStyles))

	for _, style := range tprfmStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "metal_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "perforatedmetal",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.2",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				OutDir           string  `json:"outDir"`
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
				OpenAreaFraction float64 `json:"openAreaFraction"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.03 || doc.MeanLuminance >= 0.90 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.15 || doc.MeanRoughness >= 0.96 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.OpenAreaFraction <= 0.10 || doc.OpenAreaFraction >= 0.70 {
				t.Fatalf("style %s: openAreaFraction=%.4f out of plausible range", style, doc.OpenAreaFraction)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			expectedNames := []struct {
				name string
				path string
			}{
				{"albedo.png", doc.Albedo},
				{"normal.png", doc.Normal},
				{"roughness.png", doc.Roughness},
				{"ao.png", doc.AO},
				{"height.png", doc.Height},
			}
			for _, item := range expectedNames {
				if filepath.Base(item.path) != item.name {
					t.Fatalf("expected %s, got %s", item.name, item.path)
				}
				img := tprfmReadPNG(t, item.path)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", item.path, img.Bounds())
				}
				minV, maxV := tprfmChannelRange(img)
				if maxV-minV < 15 {
					t.Fatalf("%s appears nearly flat (min=%d, max=%d)", item.path, minV, maxV)
				}
			}

			aoImg := tprfmReadPNG(t, doc.AO)
			minAO, _ := tprfmChannelRange(aoImg)
			minAOByStyle[style] = minAO
			lumaByStyle[style] = doc.MeanLuminance
		})
	}

	// Round stainless steel holes must have deep pitch-black interior cavity AO.
	if minAOByStyle["round"] > 35 {
		t.Fatalf("expected round style to have pitch-black cavity AO (<=35), got minAO=%d", minAOByStyle["round"])
	}
	if minAOByStyle["slotted"] > 45 {
		t.Fatalf("expected slotted style to have dark vent cavity AO (<=45), got minAO=%d", minAOByStyle["slotted"])
	}
	// Brushed stainless round panel should be brighter than matte-black speaker grille.
	if lumaByStyle["round"] <= lumaByStyle["speaker"]*2.0 {
		t.Fatalf("expected round stainless luma (%.4f) significantly brighter than matte-black speaker (%.4f)",
			lumaByStyle["round"], lumaByStyle["speaker"])
	}
}

func TestTexPerforatedMetalTextOutput(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "speaker_out")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "perforatedmetal",
		"-o", outDir,
		"-style", "speaker",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "albedo.png") {
		t.Fatalf("expected text output to mention albedo.png, got %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		p := filepath.Join(outDir, name)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected output file %s: %v", p, err)
		}
	}
}

func TestTexPerforatedMetalDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tprfmStyles {
		opts := tprfmOptions{
			Width:  64,
			Height: 64,
			Style:  style,
			Repeat: 2,
			Wear:   0.25,
			Seed:   777,
		}
		m1 := tprfmSynthesize(opts)
		m2 := tprfmSynthesize(opts)

		if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) {
			t.Fatalf("%s: albedo is not deterministic", style)
		}
		if !bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) {
			t.Fatalf("%s: normal is not deterministic", style)
		}
		if !bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) {
			t.Fatalf("%s: roughness is not deterministic", style)
		}
		if !bytes.Equal(m1.AO.Pix, m2.AO.Pix) {
			t.Fatalf("%s: ao is not deterministic", style)
		}
		if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
			t.Fatalf("%s: height is not deterministic", style)
		}

		optsDiff := opts
		optsDiff.Seed = 778
		m3 := tprfmSynthesize(optsDiff)
		if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
			t.Fatalf("%s: expected different seed to produce different albedo", style)
		}
	}
}

func TestTexPerforatedMetalTintAndWearVariations(t *testing.T) {
	dir := t.TempDir()

	// Verify -tint overrides base sheet color (bright copper/orange vs dark navy).
	brightDir := filepath.Join(dir, "tint_bright")
	darkDir := filepath.Join(dir, "tint_dark")

	var outBright, errBright bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "perforatedmetal", "-o", brightDir, "-style", "slotted",
		"-size", "64", "-repeat", "2", "-tint", "#e08030", "-wear", "0.1", "-json",
	}, strings.NewReader(""), &outBright, &errBright); code != ExitOK {
		t.Fatalf("bright tint failed: exit=%d stderr=%s", code, errBright.String())
	}

	var outDark, errDark bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "perforatedmetal", "-o", darkDir, "-style", "slotted",
		"-size", "64", "-repeat", "2", "-tint", "182030", "-wear", "0.1", "-json",
	}, strings.NewReader(""), &outDark, &errDark); code != ExitOK {
		t.Fatalf("dark tint failed: exit=%d stderr=%s", code, errDark.String())
	}

	var bDoc, dDoc struct {
		Tint          string  `json:"tint"`
		MeanLuminance float64 `json:"meanLuminance"`
	}
	if err := json.Unmarshal(outBright.Bytes(), &bDoc); err != nil {
		t.Fatalf("unmarshal bright: %v", err)
	}
	if err := json.Unmarshal(outDark.Bytes(), &dDoc); err != nil {
		t.Fatalf("unmarshal dark: %v", err)
	}
	if bDoc.Tint != "#e08030" || dDoc.Tint != "#182030" {
		t.Fatalf("unexpected normalized tint values: bright=%q dark=%q", bDoc.Tint, dDoc.Tint)
	}
	if bDoc.MeanLuminance <= dDoc.MeanLuminance*2.0 {
		t.Fatalf("expected bright tint luma (%.4f) >> dark tint luma (%.4f)", bDoc.MeanLuminance, dDoc.MeanLuminance)
	}

	// Verify wear increases roughness on oxidized stainless steel and alters albedo on slotted paint.
	freshRound := tprfmSynthesize(tprfmOptions{Width: 64, Height: 64, Style: "round", Repeat: 2, Wear: 0.0, Seed: 42})
	wornRound := tprfmSynthesize(tprfmOptions{Width: 64, Height: 64, Style: "round", Repeat: 2, Wear: 0.9, Seed: 42})
	if wornRound.MeanRoughness <= freshRound.MeanRoughness+0.03 {
		t.Fatalf("expected worn round roughness (%.4f) > fresh (%.4f) + 0.03", wornRound.MeanRoughness, freshRound.MeanRoughness)
	}

	freshSlot := tprfmSynthesize(tprfmOptions{Width: 64, Height: 64, Style: "slotted", Repeat: 2, Wear: 0.0, Seed: 42})
	wornSlot := tprfmSynthesize(tprfmOptions{Width: 64, Height: 64, Style: "slotted", Repeat: 2, Wear: 0.9, Seed: 42})
	if bytes.Equal(freshSlot.Albedo.Pix, wornSlot.Albedo.Pix) {
		t.Fatalf("expected wear to alter slotted panel albedo")
	}
}

func TestTexPerforatedMetalSeamlessTileability(t *testing.T) {
	for _, style := range tprfmStyles {
		t.Run(style, func(t *testing.T) {
			m := tprfmSynthesize(tprfmOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 3,
				Wear:   0.25,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.07 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.07", style, m.SeamlessEdgeDiff)
			}
			if d := tprfmSeamlessEdgeDiff(m.Height); d > 0.08 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := tprfmSeamlessEdgeDiff(m.AO); d > 0.08 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := tprfmSeamlessEdgeDiff(m.Roughness); d > 0.08 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := tprfmSeamlessEdgeDiff(m.Normal); d > 0.14 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, d)
			}

			// Verify tangent-space normals always point outward (B > 127).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] <= 127 {
					t.Fatalf("style %s: invalid normal Z byte %d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexPerforatedMetalValidationErrors(t *testing.T) {
	existingFile := filepath.Join(t.TempDir(), "not_a_dir.txt")
	if err := os.WriteFile(existingFile, []byte("x"), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "perforatedmetal"}},
		{"out is file", []string{"gen", "tex", "perforatedmetal", "-o", existingFile}},
		{"positional arg", []string{"gen", "tex", "perforatedmetal", "-o", "foo", "extra"}},
		{"bad style", []string{"gen", "tex", "perforatedmetal", "-o", "foo", "-style", "wood"}},
		{"bad tint short", []string{"gen", "tex", "perforatedmetal", "-o", "foo", "-tint", "#fff"}},
		{"bad tint chars", []string{"gen", "tex", "perforatedmetal", "-o", "foo", "-tint", "#zzzzzz"}},
		{"size too small", []string{"gen", "tex", "perforatedmetal", "-o", "foo", "-size", "8"}},
		{"size too large", []string{"gen", "tex", "perforatedmetal", "-o", "foo", "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "perforatedmetal", "-o", "foo", "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "perforatedmetal", "-o", "foo", "-repeat", "64"}},
		{"wear negative", []string{"gen", "tex", "perforatedmetal", "-o", "foo", "-wear", "-0.1"}},
		{"wear over one", []string{"gen", "tex", "perforatedmetal", "-o", "foo", "-wear", "1.5"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d; stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}

func tprfmReadPNG(t *testing.T, path string) *image.NRGBA {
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

func tprfmChannelRange(img *image.NRGBA) (minV, maxV uint8) {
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
