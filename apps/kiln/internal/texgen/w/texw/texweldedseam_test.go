package texw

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

func TestTexWeldedSeamCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	lumaByStyle := make(map[string]float64, len(twldsStyles))
	roughByStyle := make(map[string]float64, len(twldsStyles))

	for _, style := range twldsStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "weld_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "weldedseam",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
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
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.12 || doc.MeanRoughness >= 0.96 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			expectedNames := []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"}
			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for i, p := range paths {
				if filepath.Base(p) != expectedNames[i] {
					t.Fatalf("expected filename %s, got %s", expectedNames[i], p)
				}
				img := twldsReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				minV, maxV := twldsChannelRange(img)
				if maxV-minV < 15 {
					t.Fatalf("%s appears nearly flat (min=%d, max=%d)", p, minV, maxV)
				}
			}

			lumaByStyle[style] = doc.MeanLuminance
			roughByStyle[style] = doc.MeanRoughness
		})
	}

	// Raw brushed stainless TIG should be brighter and smoother than dark RHA battleship armor.
	if lumaByStyle["tig"] <= lumaByStyle["armor"]+0.15 {
		t.Fatalf("expected tig luma (%.4f) significantly brighter than armor (%.4f)", lumaByStyle["tig"], lumaByStyle["armor"])
	}
	if roughByStyle["tig"] >= roughByStyle["armor"]-0.10 {
		t.Fatalf("expected tig roughness (%.4f) smoother than armor (%.4f)", roughByStyle["tig"], roughByStyle["armor"])
	}
}

func TestTexWeldedSeamTextOutput(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "hull_text")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "weldedseam",
		"-o", outDir,
		"-style", "hull",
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

func TestTexWeldedSeamDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range twldsStyles {
		opts := twldsOptions{
			Width:  64,
			Height: 64,
			Style:  style,
			Repeat: 2,
			Wear:   0.35,
			Seed:   777,
		}
		m1 := twldsSynthesize(opts)
		m2 := twldsSynthesize(opts)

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
		m3 := twldsSynthesize(optsDiff)
		if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
			t.Fatalf("%s: expected different seed to produce different albedo", style)
		}
	}
}

func TestTexWeldedSeamTintAndWearVariations(t *testing.T) {
	dir := t.TempDir()

	// Verify -tint hex override (both with and without leading #) shifts albedo color.
	outRed := filepath.Join(dir, "tint_red")
	outBlue := filepath.Join(dir, "tint_blue")
	for _, tc := range []struct {
		out  string
		tint string
	}{
		{outRed, "#A83228"},
		{outBlue, "285AA8"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "weldedseam",
			"-o", tc.out,
			"-style", "hull",
			"-size", "64",
			"-repeat", "2",
			"-tint", tc.tint,
			"-wear", "0.1",
			"-seed", "42",
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("tint %s failed: exit=%d stderr=%s", tc.tint, code, stderr.String())
		}
	}
	redR, _, redB := twldsMeanRGB(twldsReadPNG(t, filepath.Join(outRed, "albedo.png")))
	blueR, _, blueB := twldsMeanRGB(twldsReadPNG(t, filepath.Join(outBlue, "albedo.png")))
	if redR <= redB+0.15 {
		t.Fatalf("expected red-tinted hull R (%.3f) > B (%.3f) + 0.15", redR, redB)
	}
	if blueB <= blueR+0.15 {
		t.Fatalf("expected blue-tinted hull B (%.3f) > R (%.3f) + 0.15", blueB, blueR)
	}

	// Verify -wear increases roughness across all styles.
	for _, style := range twldsStyles {
		fresh := twldsSynthesize(twldsOptions{Width: 64, Height: 64, Style: style, Repeat: 2, Wear: 0.0, Seed: 42})
		worn := twldsSynthesize(twldsOptions{Width: 64, Height: 64, Style: style, Repeat: 2, Wear: 0.95, Seed: 42})
		if worn.MeanRoughness <= fresh.MeanRoughness+0.04 {
			t.Fatalf("style %s: expected worn roughness (%.4f) > fresh roughness (%.4f) + 0.04", style, worn.MeanRoughness, fresh.MeanRoughness)
		}
		if bytes.Equal(fresh.Albedo.Pix, worn.Albedo.Pix) {
			t.Fatalf("style %s: expected wear to change albedo", style)
		}
	}
}

func TestTexWeldedSeamSeamlessTileability(t *testing.T) {
	for _, style := range twldsStyles {
		t.Run(style, func(t *testing.T) {
			m := twldsSynthesize(twldsOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 2,
				Wear:   0.35,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.07 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.07", style, m.SeamlessEdgeDiff)
			}
			if d := twldsSeamlessEdgeDiff(m.Height); d > 0.08 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := twldsSeamlessEdgeDiff(m.AO); d > 0.08 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := twldsSeamlessEdgeDiff(m.Roughness); d > 0.08 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := twldsSeamlessEdgeDiff(m.Normal); d > 0.14 {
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

func TestTexWeldedSeamValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "weldedseam"}},
		{"positional arg", []string{"gen", "tex", "weldedseam", "-o", "foo", "extra"}},
		{"bad style", []string{"gen", "tex", "weldedseam", "-o", "foo", "-style", "brass"}},
		{"bad tint short", []string{"gen", "tex", "weldedseam", "-o", "foo", "-tint", "#FFF"}},
		{"bad tint hex", []string{"gen", "tex", "weldedseam", "-o", "foo", "-tint", "#GGGGGG"}},
		{"size too small", []string{"gen", "tex", "weldedseam", "-o", "foo", "-size", "8"}},
		{"size too large", []string{"gen", "tex", "weldedseam", "-o", "foo", "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "weldedseam", "-o", "foo", "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "weldedseam", "-o", "foo", "-repeat", "32"}},
		{"wear negative", []string{"gen", "tex", "weldedseam", "-o", "foo", "-wear", "-0.1"}},
		{"wear over one", []string{"gen", "tex", "weldedseam", "-o", "foo", "-wear", "1.5"}},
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

func twldsReadPNG(t *testing.T, path string) *image.NRGBA {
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

func twldsChannelRange(img *image.NRGBA) (minV, maxV uint8) {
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

func twldsMeanRGB(img *image.NRGBA) (r, g, b float64) {
	n := len(img.Pix) / 4
	if n == 0 {
		return 0, 0, 0
	}
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i]) / 255.0
		g += float64(img.Pix[i+1]) / 255.0
		b += float64(img.Pix[i+2]) / 255.0
	}
	inv := 1.0 / float64(n)
	return r * inv, g * inv, b * inv
}
