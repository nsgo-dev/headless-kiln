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

func TestTexAsphaltStripeCLIJSONAndAllStyles(t *testing.T) {
	baseDir := t.TempDir()
	paintByStyle := make(map[string]float64, len(taspsStyles))

	for _, style := range taspsStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(baseDir, "asphalt_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "asphalt",
				"-o", outDir,
				"-style", taspStripeStyleOf[style],
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.25",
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
				PaintCoverage    float64 `json:"paintCoverage"`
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
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.85 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.30 || doc.MeanRoughness >= 0.96 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.PaintCoverage <= 0.03 || doc.PaintCoverage >= 0.80 {
				t.Fatalf("style %s: paintCoverage=%.4f out of plausible range", style, doc.PaintCoverage)
			}
			if doc.SeamlessEdgeDiff > 0.10 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.10", style, doc.SeamlessEdgeDiff)
			}

			expectedNames := []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"}
			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for i, p := range paths {
				if filepath.Base(p) != expectedNames[i] {
					t.Fatalf("expected filename %s, got %s", expectedNames[i], p)
				}
				img := taspsReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				minV, maxV := taspsChannelRange(img)
				if maxV-minV < 15 {
					t.Fatalf("%s appears nearly flat (min=%d, max=%d)", p, minV, maxV)
				}
			}

			if style == "highway" {
				albedoImg := taspsReadPNG(t, doc.Albedo)
				yellowPixels := 0
				for i := 0; i < len(albedoImg.Pix); i += 4 {
					r, g, b := int(albedoImg.Pix[i]), int(albedoImg.Pix[i+1]), int(albedoImg.Pix[i+2])
					if r > 140 && g > 100 && r-b > 80 {
						yellowPixels++
					}
				}
				if yellowPixels < 80 {
					t.Fatalf("highway style should contain traffic-yellow centerline pixels, got %d", yellowPixels)
				}
			}

			paintByStyle[style] = doc.PaintCoverage
		})
	}

	if paintByStyle["crosswalk"] <= paintByStyle["highway"] {
		t.Fatalf("expected crosswalk paintCoverage (%.4f) > highway paintCoverage (%.4f)",
			paintByStyle["crosswalk"], paintByStyle["highway"])
	}
}

func TestTexAsphaltStripeTextOutput(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "parking_out")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "asphalt",
		"-o", outDir,
		"-style", "parking",
		"-size", "32",
		"-repeat", "1",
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

func TestTexAsphaltStripeDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range taspsStyles {
		opts := taspsOptions{
			Width:  64,
			Height: 64,
			Style:  style,
			Repeat: 2,
			Wear:   0.30,
			Seed:   777,
		}
		m1 := taspsSynthesize(opts)
		m2 := taspsSynthesize(opts)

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
		m3 := taspsSynthesize(optsDiff)
		if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
			t.Fatalf("%s: expected different seed to produce different albedo", style)
		}
	}
}

func TestTexAsphaltStripeSeamlessTileability(t *testing.T) {
	for _, style := range taspsStyles {
		t.Run(style, func(t *testing.T) {
			m := taspsSynthesize(taspsOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 2,
				Wear:   0.30,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.08", style, m.SeamlessEdgeDiff)
			}
			if d := taspsSeamlessEdgeDiff(m.Height); d > 0.09 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.09", style, d)
			}
			if d := taspsSeamlessEdgeDiff(m.AO); d > 0.14 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.14", style, d)
			}
			if d := taspsSeamlessEdgeDiff(m.Roughness); d > 0.11 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.11", style, d)
			}
			if d := taspsSeamlessEdgeDiff(m.Normal); d > 0.16 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.16", style, d)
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

func TestTexAsphaltStripeWearAndTintVariations(t *testing.T) {
	for _, style := range taspsStyles {
		fresh := taspsSynthesize(taspsOptions{Width: 64, Height: 64, Style: style, Repeat: 2, Wear: 0.0, Seed: 42})
		worn := taspsSynthesize(taspsOptions{Width: 64, Height: 64, Style: style, Repeat: 2, Wear: 0.9, Seed: 42})
		if worn.PaintCoverage >= fresh.PaintCoverage {
			t.Fatalf("style %s: expected worn paintCoverage (%.4f) < fresh paintCoverage (%.4f)",
				style, worn.PaintCoverage, fresh.PaintCoverage)
		}
		if bytes.Equal(fresh.Albedo.Pix, worn.Albedo.Pix) {
			t.Fatalf("style %s: expected wear to alter albedo", style)
		}
	}

	outDir := filepath.Join(t.TempDir(), "tinted")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "asphalt",
		"-o", outDir,
		"-style", "centerline",
		"-size", "64",
		"-repeat", "2",
		"-paint-color", "#2288EE",
		"-wear", "0.1",
		"-seed", "42",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("tinted run failed: exit=%d stderr=%s", code, stderr.String())
	}

	var doc struct {
		OK     bool   `json:"ok"`
		Tint   string `json:"tint"`
		Albedo string `json:"albedo"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if !doc.OK || doc.Tint != "#2288EE" {
		t.Fatalf("expected normalized tint #2288EE, got %+v", doc)
	}
	tintedImg := taspsReadPNG(t, doc.Albedo)
	bluePixels := 0
	for i := 0; i < len(tintedImg.Pix); i += 4 {
		r, b := int(tintedImg.Pix[i]), int(tintedImg.Pix[i+2])
		if b > 140 && b-r > 70 {
			bluePixels++
		}
	}
	if bluePixels < 80 {
		t.Fatalf("expected -tint #2288EE to produce blue road markings, got %d blue pixels", bluePixels)
	}
}

func TestTexAsphaltStripeNonSquare(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "zebra")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "asphalt", "-style", "zebra", "-o", outDir, "-size", "64x32"}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s", code, stderr.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		img := taspsReadPNG(t, filepath.Join(outDir, name))
		if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 32 {
			t.Errorf("%s is %dx%d, want 64x32", name, b.Dx(), b.Dy())
		}
	}
}

func TestTexAsphaltStripeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "asphalt", "-style", "centerline"}},
		{"positional arg", []string{"gen", "tex", "asphalt", "-style", "centerline", "-o", "foo", "extra"}},
		{"bad style", []string{"gen", "tex", "asphalt", "-style", "centerline", "-o", "foo", "-style", "cobble"}},
		{"bad tint short", []string{"gen", "tex", "asphalt", "-style", "centerline", "-o", "foo", "-paint-color", "#FFF"}},
		{"bad tint chars", []string{"gen", "tex", "asphalt", "-style", "centerline", "-o", "foo", "-paint-color", "#ZZZZZZ"}},
		{"size too small", []string{"gen", "tex", "asphalt", "-style", "centerline", "-o", "foo", "-size", "8"}},
		{"size too large", []string{"gen", "tex", "asphalt", "-style", "centerline", "-o", "foo", "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "asphalt", "-style", "centerline", "-o", "foo", "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "asphalt", "-style", "centerline", "-o", "foo", "-repeat", "64"}},
		{"wear negative", []string{"gen", "tex", "asphalt", "-style", "centerline", "-o", "foo", "-wear", "-0.1"}},
		{"wear over one", []string{"gen", "tex", "asphalt", "-style", "centerline", "-o", "foo", "-wear", "1.5"}},
		{"asphalt-only flag", []string{"gen", "tex", "asphalt", "-style", "parking", "-o", "foo", "-puddles", "0.5"}},
		{"stripe-only flag", []string{"gen", "tex", "asphalt", "-style", "dashed", "-o", "foo.png", "-repeat", "3"}},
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

func taspsReadPNG(t *testing.T, path string) *image.NRGBA {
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

func taspsChannelRange(img *image.NRGBA) (minV, maxV uint8) {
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

// taspStripeStyleOf maps kiln gen tex asphaltstripe's former -style values to the gen tex asphalt values that draw them.
var taspStripeStyleOf = map[string]string{"highway": "centerline", "crosswalk": "zebra", "parking": "parking"}
