package texce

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

func TestTexCeramicGlazeCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()

	for _, style := range tcrmgStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "ceramic_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "ceramicglaze",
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
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Seed != 101 || doc.Tint != "" {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.92 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.08 || doc.MeanRoughness >= 0.95 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			expectedNames := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for base, p := range expectedNames {
				if filepath.Base(p) != base {
					t.Fatalf("expected filename %s, got %s", base, p)
				}
				img := tcrmgReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				minV, maxV := tcrmgChannelRange(img)
				if maxV-minV < 15 {
					t.Fatalf("%s appears nearly flat (min=%d, max=%d)", p, minV, maxV)
				}
			}

			roughImg := tcrmgReadPNG(t, doc.Roughness)
			minR, maxR := tcrmgChannelRange(roughImg)
			switch style {
			case "raku":
				// Stark glossy-vs-matte contrast between pooled glaze and reduction cracks.
				if maxR-minR < 130 {
					t.Fatalf("raku expected wide glossy-vs-matte roughness contrast (>=130), got min=%d max=%d", minR, maxR)
				}
			case "subway":
				// Glossy glazed tiles vs matte recessed sanded grout lines.
				if maxR-minR < 130 {
					t.Fatalf("subway expected wide tile-vs-grout roughness contrast (>=130), got min=%d max=%d", minR, maxR)
				}
			case "stoneware":
				// Satin-matte eggshell glaze roughness.
				if doc.MeanRoughness < 0.30 || doc.MeanRoughness > 0.65 {
					t.Fatalf("stoneware expected satin-matte mean roughness in [0.30, 0.65], got %.4f", doc.MeanRoughness)
				}
			}
		})
	}
}

func TestTexCeramicGlazeTextOutput(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "subway_out")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "ceramicglaze",
		"-o", outDir,
		"-style", "subway",
		"-size", "32",
		"-repeat", "2",
		"-tint", "#2A7B6F",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "albedo.png") || !strings.Contains(stdout.String(), "#2A7B6F") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		p := filepath.Join(outDir, name)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected output file %s: %v", p, err)
		}
	}
}

func TestTexCeramicGlazeDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tcrmgStyles {
		opts := tcrmgOptions{
			Width:  64,
			Height: 64,
			Style:  style,
			Repeat: 2,
			Wear:   0.25,
			Seed:   777,
		}
		m1 := tcrmgSynthesize(opts)
		m2 := tcrmgSynthesize(opts)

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
		m3 := tcrmgSynthesize(optsDiff)
		if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
			t.Fatalf("%s: expected different seed to produce different albedo", style)
		}
	}
}

func TestTexCeramicGlazeWearAndTintVariations(t *testing.T) {
	for _, style := range tcrmgStyles {
		fresh := tcrmgSynthesize(tcrmgOptions{Width: 64, Height: 64, Style: style, Repeat: 2, Wear: 0.0, Seed: 42})
		worn := tcrmgSynthesize(tcrmgOptions{Width: 64, Height: 64, Style: style, Repeat: 2, Wear: 0.9, Seed: 42})
		if worn.MeanRoughness <= fresh.MeanRoughness+0.08 {
			t.Fatalf("style %s: expected worn roughness (%.4f) > fresh roughness (%.4f) + 0.08", style, worn.MeanRoughness, fresh.MeanRoughness)
		}

		redRGB, redHex, err := tcrmgParseHexColor("#C82828")
		if err != nil || redHex != "#C82828" {
			t.Fatalf("parse red tint failed: err=%v hex=%q", err, redHex)
		}
		blueRGB, blueHex, err := tcrmgParseHexColor("2850C8")
		if err != nil || blueHex != "#2850C8" {
			t.Fatalf("parse blue tint failed: err=%v hex=%q", err, blueHex)
		}

		redMaps := tcrmgSynthesize(tcrmgOptions{Width: 64, Height: 64, Style: style, Repeat: 2, HasTint: true, TintRGB: redRGB, TintHex: redHex, Wear: 0.15, Seed: 42})
		blueMaps := tcrmgSynthesize(tcrmgOptions{Width: 64, Height: 64, Style: style, Repeat: 2, HasTint: true, TintRGB: blueRGB, TintHex: blueHex, Wear: 0.15, Seed: 42})

		redR, _, redB := tcrmgMeanRGB(redMaps.Albedo)
		blueR, _, blueB := tcrmgMeanRGB(blueMaps.Albedo)
		if redR <= blueR+0.08 {
			t.Fatalf("style %s: expected red tint mean R (%.4f) > blue tint mean R (%.4f) + 0.08", style, redR, blueR)
		}
		if blueB <= redB+0.08 {
			t.Fatalf("style %s: expected blue tint mean B (%.4f) > red tint mean B (%.4f) + 0.08", style, blueB, redB)
		}
	}

	// Verify 3-digit shorthand hex tint via CLI JSON output.
	outDir := filepath.Join(t.TempDir(), "short_hex")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "ceramicglaze",
		"-o", outDir,
		"-style", "stoneware",
		"-size", "32",
		"-tint", "#39c",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	var doc struct {
		Tint string `json:"tint"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Tint != "#3399CC" {
		t.Fatalf("expected normalized tint #3399CC, got %q", doc.Tint)
	}
}

func TestTexCeramicGlazeSeamlessTileability(t *testing.T) {
	for _, style := range tcrmgStyles {
		t.Run(style, func(t *testing.T) {
			m := tcrmgSynthesize(tcrmgOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 3,
				Wear:   0.2,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.07 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.07", style, m.SeamlessEdgeDiff)
			}
			if d := tcrmgSeamlessEdgeDiff(m.Height); d > 0.08 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := tcrmgSeamlessEdgeDiff(m.AO); d > 0.08 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, d)
			}
			if d := tcrmgSeamlessEdgeDiff(m.Roughness); d > 0.14 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.14", style, d)
			}
			if d := tcrmgSeamlessEdgeDiff(m.Normal); d > 0.14 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, d)
			}
			for name, img := range map[string]*image.NRGBA{
				"albedo":    m.Albedo,
				"height":    m.Height,
				"ao":        m.AO,
				"roughness": m.Roughness,
				"normal":    m.Normal,
			} {
				edge := tcrmgSeamlessEdgeDiff(img)
				interior := tcrmgInteriorAdjDiff(img)
				if edge > interior*1.5+0.025 {
					t.Fatalf("style %s %s: seam discontinuity detected (edge=%.4f, interior=%.4f)", style, name, edge, interior)
				}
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

func TestTexCeramicGlazeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "ceramicglaze"}},
		{"positional arg", []string{"gen", "tex", "ceramicglaze", "-o", "foo", "extra"}},
		{"bad style", []string{"gen", "tex", "ceramicglaze", "-o", "foo", "-style", "porcelain"}},
		{"bad tint length", []string{"gen", "tex", "ceramicglaze", "-o", "foo", "-tint", "#12345"}},
		{"bad tint hex", []string{"gen", "tex", "ceramicglaze", "-o", "foo", "-tint", "#ZZZZZZ"}},
		{"size too small", []string{"gen", "tex", "ceramicglaze", "-o", "foo", "-size", "8"}},
		{"size too large", []string{"gen", "tex", "ceramicglaze", "-o", "foo", "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "ceramicglaze", "-o", "foo", "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "ceramicglaze", "-o", "foo", "-repeat", "64"}},
		{"wear negative", []string{"gen", "tex", "ceramicglaze", "-o", "foo", "-wear", "-0.1"}},
		{"wear over one", []string{"gen", "tex", "ceramicglaze", "-o", "foo", "-wear", "1.5"}},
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

func tcrmgReadPNG(t *testing.T, path string) *image.NRGBA {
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

func tcrmgChannelRange(img *image.NRGBA) (minV, maxV uint8) {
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

func tcrmgMeanRGB(img *image.NRGBA) (r, g, b float64) {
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

func tcrmgInteriorAdjDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 4 || h < 4 {
		return 0
	}
	var sum float64
	count := 0
	midX := w / 2
	midY := h / 2
	for y := 0; y < h; y++ {
		iL := img.PixOffset(midX-1, y)
		iR := img.PixOffset(midX, y)
		for c := 0; c < 3; c++ {
			d := float64(img.Pix[iL+c]) - float64(img.Pix[iR+c])
			if d < 0 {
				d = -d
			}
			sum += d / 255.0
			count++
		}
	}
	for x := 0; x < w; x++ {
		iT := img.PixOffset(x, midY-1)
		iB := img.PixOffset(x, midY)
		for c := 0; c < 3; c++ {
			d := float64(img.Pix[iT+c]) - float64(img.Pix[iB+c])
			if d < 0 {
				d = -d
			}
			sum += d / 255.0
			count++
		}
	}
	return sum / float64(count)
}
