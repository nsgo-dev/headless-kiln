package texd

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

func TestTexDiamondCheckerPlateCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	lumaByStyle := make(map[string]float64, len(tchkpxStyles))
	roughByStyle := make(map[string]float64, len(tchkpxStyles))
	warmthByStyle := make(map[string]float64, len(tchkpxStyles))

	for _, style := range tchkpxStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "plate_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "diamond", "-preset", "gunmetal-deck",
				"-o", outDir,
				"-preset", tchkpxPresetFor(style),
				"-size", "64",
				"-cells", "2",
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
				Out              string  `json:"out"`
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.08 || doc.MeanLuminance >= 0.96 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.10 || doc.MeanRoughness >= 0.96 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			expectedNames := []struct {
				path string
				base string
			}{
				{doc.Albedo, "albedo.png"},
				{doc.Normal, "normal.png"},
				{doc.Roughness, "roughness.png"},
				{doc.AO, "ao.png"},
				{doc.Height, "height.png"},
			}
			for _, item := range expectedNames {
				if filepath.Base(item.path) != item.base {
					t.Fatalf("expected filename %s, got %s", item.base, item.path)
				}
				img := tchkpxReadPNG(t, item.path)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", item.path, img.Bounds())
				}
				minV, maxV := tchkpxChannelRange(img)
				if maxV-minV < 18 {
					t.Fatalf("%s appears nearly flat (min=%d, max=%d)", item.path, minV, maxV)
				}
			}

			albedoImg := tchkpxReadPNG(t, doc.Albedo)
			meanR, _, meanB := tchkpxMeanRGB(albedoImg)
			lumaByStyle[style] = doc.MeanLuminance
			roughByStyle[style] = doc.MeanRoughness
			warmthByStyle[style] = meanR - meanB
		})
	}

	if lumaByStyle["aluminum"] <= lumaByStyle["steel"]+0.20 {
		t.Fatalf("expected aluminum (%.4f) significantly brighter than steel (%.4f)", lumaByStyle["aluminum"], lumaByStyle["steel"])
	}
	if roughByStyle["aluminum"] >= roughByStyle["steel"] {
		t.Fatalf("expected aluminum (%.4f) smoother than steel (%.4f)", roughByStyle["aluminum"], roughByStyle["steel"])
	}
	if roughByStyle["rusted"] <= roughByStyle["steel"]+0.10 {
		t.Fatalf("expected rusted (%.4f) rougher than steel (%.4f)", roughByStyle["rusted"], roughByStyle["steel"])
	}
	if warmthByStyle["rusted"] <= warmthByStyle["steel"]+0.08 {
		t.Fatalf("expected rusted (R-B=%.4f) warmer than steel (R-B=%.4f)", warmthByStyle["rusted"], warmthByStyle["steel"])
	}
}

func TestTexDiamondCheckerPlateTextOutputAndPNGPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "al_dir")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "diamond", "-preset", "gunmetal-deck",
		"-o", dir,
		"-preset", tchkpxPresetFor("aluminum"),
		"-size", "32",
		"-cells", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "albedo.png") {
		t.Fatalf("expected text output to mention albedo.png, got %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected output file %s: %v", p, err)
		}
	}

	// Also verify .png base path mode.
	basePNG := filepath.Join(t.TempDir(), "deck.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "diamond", "-preset", "gunmetal-deck",
		"-o", basePNG,
		"-preset", tchkpxPresetFor("steel"),
		"-size", "32",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png path mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	stem := basePNG[:len(basePNG)-4]
	for _, p := range []string{basePNG, stem + "_normal.png", stem + "_roughness.png", stem + "_ao.png", stem + "_height.png"} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected output file %s: %v", p, err)
		}
	}
}

func TestTexDiamondCheckerPlateDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tchkpxStyles {
		opts := tchkpxOptions{
			Width:  64,
			Height: 64,
			Style:  style,
			Repeat: 2,
			Wear:   0.35,
			Seed:   777,
		}
		m1 := tchkpxSynthesize(opts)
		m2 := tchkpxSynthesize(opts)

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
		m3 := tchkpxSynthesize(optsDiff)
		if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
			t.Fatalf("%s: expected different seed to produce different albedo", style)
		}
	}
}

func TestTexDiamondCheckerPlateWearAndTintVariations(t *testing.T) {
	// Wear variation on rusted catwalk plate increases rust roughness noticeably.
	lowWear := tchkpxSynthesize(tchkpxOptions{Width: 64, Height: 64, Style: "rusted", Repeat: 2, Wear: 0.05, Seed: 42})
	highWear := tchkpxSynthesize(tchkpxOptions{Width: 64, Height: 64, Style: "rusted", Repeat: 2, Wear: 0.95, Seed: 42})
	if highWear.MeanRoughness <= lowWear.MeanRoughness+0.06 {
		t.Fatalf("expected high-wear rusted roughness (%.4f) > low-wear (%.4f) + 0.06", highWear.MeanRoughness, lowWear.MeanRoughness)
	}
	if bytes.Equal(lowWear.Albedo.Pix, highWear.Albedo.Pix) {
		t.Fatalf("expected -wear variation to alter albedo")
	}

	// Hex -tint override shifts metallic base hue predictably via CLI.
	dir := t.TempDir()
	outBlue := filepath.Join(dir, "blue")
	outCopper := filepath.Join(dir, "copper")
	for _, tc := range []struct {
		out  string
		tint string
	}{
		{outBlue, "#2266cc"},
		{outCopper, "#d84"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "diamond", "-preset", "gunmetal-deck",
			"-o", tc.out,
			"-preset", tchkpxPresetFor("steel"),
			"-size", "64",
			"-cells", "2",
			"-tint", tc.tint,
			"-wear", "0.2",
			"-seed", "42",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("tint %s: exit=%d, want %d; stderr=%s", tc.tint, code, ExitOK, stderr.String())
		}
	}

	blueR, _, blueB := tchkpxMeanRGB(tchkpxReadPNG(t, filepath.Join(outBlue, "albedo.png")))
	copperR, _, copperB := tchkpxMeanRGB(tchkpxReadPNG(t, filepath.Join(outCopper, "albedo.png")))
	if blueB <= blueR+0.06 {
		t.Fatalf("expected blue tint to yield B (%.4f) > R (%.4f) + 0.06", blueB, blueR)
	}
	if copperR <= copperB+0.06 {
		t.Fatalf("expected copper tint to yield R (%.4f) > B (%.4f) + 0.06", copperR, copperB)
	}
}

func TestTexDiamondCheckerPlateSeamlessTileability(t *testing.T) {
	for _, style := range tchkpxStyles {
		t.Run(style, func(t *testing.T) {
			m := tchkpxSynthesize(tchkpxOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 3,
				Wear:   0.35,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			if d := tchkpxSeamlessEdgeDiff(m.Height); d > 0.06 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.06", style, d)
			}
			if d := tchkpxSeamlessEdgeDiff(m.AO); d > 0.06 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.06", style, d)
			}
			if d := tchkpxSeamlessEdgeDiff(m.Roughness); d > 0.06 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.06", style, d)
			}
			if d := tchkpxSeamlessEdgeDiff(m.Normal); d > 0.10 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.10", style, d)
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

func TestTexDiamondCheckerPlateValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "diamond", "-preset", "gunmetal-deck"}},
		{"positional arg", []string{"gen", "tex", "diamond", "-preset", "gunmetal-deck", "-o", "foo", "extra"}},
		{"bad style", []string{"gen", "tex", "diamond", "-preset", "gunmetal-deck", "-o", "foo", "-preset", tchkpxPresetFor("brass")}},
		{"bad tint length", []string{"gen", "tex", "diamond", "-preset", "gunmetal-deck", "-o", "foo", "-tint", "#1234"}},
		{"bad tint hex", []string{"gen", "tex", "diamond", "-preset", "gunmetal-deck", "-o", "foo", "-tint", "#zzzzzz"}},
		{"size too small", []string{"gen", "tex", "diamond", "-preset", "gunmetal-deck", "-o", "foo", "-size", "8"}},
		{"size too large", []string{"gen", "tex", "diamond", "-preset", "gunmetal-deck", "-o", "foo", "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "diamond", "-preset", "gunmetal-deck", "-o", "foo", "-cells", "0"}},
		{"repeat too large", []string{"gen", "tex", "diamond", "-preset", "gunmetal-deck", "-o", "foo", "-cells", "64"}},
		{"wear negative", []string{"gen", "tex", "diamond", "-preset", "gunmetal-deck", "-o", "foo", "-wear", "-0.1"}},
		{"wear over one", []string{"gen", "tex", "diamond", "-preset", "gunmetal-deck", "-o", "foo", "-wear", "1.5"}},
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

func tchkpxReadPNG(t *testing.T, path string) *image.NRGBA {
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

func tchkpxChannelRange(img *image.NRGBA) (minV, maxV uint8) {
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

func tchkpxMeanRGB(img *image.NRGBA) (r, g, b float64) {
	n := len(img.Pix) / 4
	if n == 0 {
		return 0, 0, 0
	}
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i])
		g += float64(img.Pix[i+1])
		b += float64(img.Pix[i+2])
	}
	scale := 1.0 / (float64(n) * 255.0)
	return r * scale, g * scale, b * scale
}

// tchkpxPresetFor returns the gen tex diamond -preset that draws kiln gen tex checkerplate's -style style, or style itself when there is none.
func tchkpxPresetFor(style string) string {
	for preset, s := range txdmCheckerplatePresets {
		if s == style {
			return preset
		}
	}
	return style
}
