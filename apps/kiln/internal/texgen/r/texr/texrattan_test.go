package texr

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

func TestTexRattanCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	minAOByStyle := make(map[string]uint8, len(trttnStyles))

	for _, style := range trttnStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "rattan_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "rattan",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-tint", "natural",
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
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Tint != "natural" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.92 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.15 || doc.MeanRoughness >= 0.96 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range paths {
				img := trttnReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				minV, maxV := trttnChannelRange(img)
				if maxV-minV < 15 {
					t.Fatalf("%s appears nearly flat (min=%d, max=%d)", p, minV, maxV)
				}
			}

			aoImg := trttnReadPNG(t, doc.AO)
			minAO, _ := trttnChannelRange(aoImg)
			minAOByStyle[style] = minAO
		})
	}

	// Open-hole Viennese cane must contain deeply recessed dark octagonal cavities.
	if minAOByStyle["cane"] > 90 {
		t.Fatalf("expected cane style to have deep recessed octagonal AO (<90), got minAO=%d", minAOByStyle["cane"])
	}
}

func TestTexRattanDirectoryOutput(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "rattan_dir")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "rattan",
		"-o", dir + string(os.PathSeparator),
		"-style", "wicker",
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
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected output file %s: %v", p, err)
		}
	}
}

func TestTexRattanDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range trttnStyles {
		opts := trttnOptions{
			Width:  64,
			Height: 64,
			Style:  style,
			Repeat: 2,
			Tint:   "natural",
			Wear:   0.25,
			Seed:   777,
		}
		m1 := trttnSynthesize(opts)
		m2 := trttnSynthesize(opts)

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
		m3 := trttnSynthesize(optsDiff)
		if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
			t.Fatalf("%s: expected different seed to produce different albedo", style)
		}
	}
}

func TestTexRattanTintsAndWear(t *testing.T) {
	lumaByTint := make(map[string]float64, len(trttnTints))
	for _, tint := range trttnTints {
		m := trttnSynthesize(trttnOptions{
			Width:  64,
			Height: 64,
			Style:  "wicker",
			Repeat: 2,
			Tint:   tint,
			Wear:   0.1,
			Seed:   42,
		})
		lumaByTint[tint] = m.MeanLuminance
	}

	if lumaByTint["bleached"] <= lumaByTint["natural"] {
		t.Fatalf("expected bleached (%.4f) brighter than natural (%.4f)", lumaByTint["bleached"], lumaByTint["natural"])
	}
	if lumaByTint["natural"] <= lumaByTint["walnut"] {
		t.Fatalf("expected natural (%.4f) brighter than walnut (%.4f)", lumaByTint["natural"], lumaByTint["walnut"])
	}
	if lumaByTint["walnut"] <= lumaByTint["ebony"] {
		t.Fatalf("expected walnut (%.4f) brighter than ebony (%.4f)", lumaByTint["walnut"], lumaByTint["ebony"])
	}

	fresh := trttnSynthesize(trttnOptions{Width: 64, Height: 64, Style: "herringbone", Repeat: 2, Tint: "honey", Wear: 0.0, Seed: 42})
	worn := trttnSynthesize(trttnOptions{Width: 64, Height: 64, Style: "herringbone", Repeat: 2, Tint: "honey", Wear: 0.9, Seed: 42})
	if worn.MeanRoughness <= fresh.MeanRoughness+0.12 {
		t.Fatalf("expected worn rattan roughness (%.4f) > fresh roughness (%.4f) + 0.12", worn.MeanRoughness, fresh.MeanRoughness)
	}
}

func TestTexRattanSeamlessTileability(t *testing.T) {
	for _, style := range trttnStyles {
		t.Run(style, func(t *testing.T) {
			m := trttnSynthesize(trttnOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 3,
				Tint:   "natural",
				Wear:   0.2,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.07 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.07", style, m.SeamlessEdgeDiff)
			}
			if d := trttnSeamlessEdgeDiff(m.Height); d > 0.08 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := trttnSeamlessEdgeDiff(m.AO); d > 0.08 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := trttnSeamlessEdgeDiff(m.Roughness); d > 0.08 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := trttnSeamlessEdgeDiff(m.Normal); d > 0.14 {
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

func TestTexRattanValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "rattan"}},
		{"positional arg", []string{"gen", "tex", "rattan", "-o", "foo", "extra"}},
		{"bad style", []string{"gen", "tex", "rattan", "-o", "foo", "-style", "bamboo"}},
		{"bad tint", []string{"gen", "tex", "rattan", "-o", "foo", "-tint", "purple"}},
		{"size too small", []string{"gen", "tex", "rattan", "-o", "foo", "-size", "8"}},
		{"size too large", []string{"gen", "tex", "rattan", "-o", "foo", "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "rattan", "-o", "foo", "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "rattan", "-o", "foo", "-repeat", "64"}},
		{"wear negative", []string{"gen", "tex", "rattan", "-o", "foo", "-wear", "-0.1"}},
		{"wear over one", []string{"gen", "tex", "rattan", "-o", "foo", "-wear", "1.5"}},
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

func trttnReadPNG(t *testing.T, path string) *image.NRGBA {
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

func trttnChannelRange(img *image.NRGBA) (minV, maxV uint8) {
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
