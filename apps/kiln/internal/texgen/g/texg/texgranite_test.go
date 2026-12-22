package texg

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

func TestTexGraniteCLIAllStylesAndMaps(t *testing.T) {
	roughByStyle := make(map[string]float64, len(tgrntValidStyles))
	aoByStyle := make(map[string]float64, len(tgrntValidStyles))

	for _, style := range tgrntValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "granite",
				"-out", outDir,
				"-style", style,
				"-tint", "gray",
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.3",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("Run(%s) exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				Output           string  `json:"output"`
				Albedo           string  `json:"albedo"`
				Normal           string  `json:"normal"`
				Roughness        string  `json:"roughness"`
				AO               string  `json:"ao"`
				Height           string  `json:"height"`
				Style            string  `json:"style"`
				Tint             string  `json:"tint"`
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
			if doc.Style != style || doc.Tint != "gray" || doc.Size != 64 || doc.Repeat != 4 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Output != doc.Albedo {
				t.Fatalf("output=%q, want albedo=%q", doc.Output, doc.Albedo)
			}
			if doc.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.14", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanAO <= 0.2 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanRoughness < 0.04 || doc.MeanRoughness > 0.99 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}

			roughByStyle[style] = doc.MeanRoughness
			aoByStyle[style] = doc.MeanAO

			for _, p := range []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height} {
				img := tgrntTestDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
			}

			// Verify non-trivial pixel variance on albedo and height maps.
			if std := tgrntTestImageLumaStd(tgrntTestDecodePNG(t, doc.Albedo)); std < 0.02 {
				t.Fatalf("style=%s albedo luminance stddev=%.4f is trivially flat", style, std)
			}
			if std := tgrntTestImageLumaStd(tgrntTestDecodePNG(t, doc.Height)); std < 0.004 {
				t.Fatalf("style=%s height luminance stddev=%.4f is trivially flat", style, std)
			}

			// Verify tangent-space normal map faces predominantly +Z (B > 180).
			normImg := tgrntTestDecodePNG(t, doc.Normal)
			var sumB float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					_, _, b, _ := normImg.At(x, y).RGBA()
					sumB += float64(b >> 8)
				}
			}
			meanB := sumB / (64 * 64)
			if meanB < 180 {
				t.Fatalf("style=%s normal map mean B=%.2f, want >= 180 (+Z facing)", style, meanB)
			}
		})
	}

	if roughByStyle["polished"] >= roughByStyle["hammered"] {
		t.Fatalf("expected polished roughness (%.4f) < hammered roughness (%.4f)", roughByStyle["polished"], roughByStyle["hammered"])
	}
	if roughByStyle["polished"] >= roughByStyle["ashlar"] {
		t.Fatalf("expected polished roughness (%.4f) < ashlar roughness (%.4f)", roughByStyle["polished"], roughByStyle["ashlar"])
	}
	if aoByStyle["ashlar"] >= aoByStyle["polished"] {
		t.Fatalf("expected ashlar meanAO (%.4f) < polished meanAO (%.4f)", aoByStyle["ashlar"], aoByStyle["polished"])
	}
}

func TestTexGraniteTintsPaletteOrdering(t *testing.T) {
	lumaByTint := make(map[string]float64, len(tgrntValidTints))
	for _, tint := range tgrntValidTints {
		outDir := filepath.Join(t.TempDir(), tint)
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "granite",
			"-out", outDir,
			"-style", "polished",
			"-tint", tint,
			"-size", "48",
			"-seed", "77",
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(tint=%s) exit=%d; stderr=%s", tint, code, stderr.String())
		}
		var doc struct {
			MeanLuminance float64 `json:"meanLuminance"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal tint=%s: %v", tint, err)
		}
		lumaByTint[tint] = doc.MeanLuminance
	}

	if lumaByTint["charcoal"] >= lumaByTint["ivory"] {
		t.Fatalf("expected charcoal (%.4f) to be darker than ivory (%.4f)", lumaByTint["charcoal"], lumaByTint["ivory"])
	}
	if lumaByTint["emerald"] >= lumaByTint["ivory"] {
		t.Fatalf("expected emerald (%.4f) to be darker than ivory (%.4f)", lumaByTint["emerald"], lumaByTint["ivory"])
	}
}

func TestTexGraniteCLIFilePrefixAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	outPNG := filepath.Join(dir, "granite.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "granite",
		"-out", outPNG,
		"-style", "ashlar",
		"-tint", "rose",
		"-size", "48",
		"-repeat", "4",
		"-wear", "0.65",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, "style=ashlar") || !strings.Contains(text, "tint=rose") || !strings.Contains(text, "wear=0.65") {
		t.Fatalf("unexpected text output: %s", text)
	}

	expected := []string{
		outPNG,
		filepath.Join(dir, "granite_normal.png"),
		filepath.Join(dir, "granite_roughness.png"),
		filepath.Join(dir, "granite_ao.png"),
		filepath.Join(dir, "granite_height.png"),
	}
	for _, p := range expected {
		img := tgrntTestDecodePNG(t, p)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s bounds = %v, want 48x48", p, img.Bounds())
		}
	}
}

func TestTexGraniteDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(outDir string, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "granite",
			"-out", outDir,
			"-style", "hammered",
			"-tint", "rose",
			"-size", "48",
			"-repeat", "4",
			"-wear", "0.45",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(seed=%s) exit=%d; stderr=%s", seed, code, stderr.String())
		}
		files := []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"}
		out := make(map[string][]byte, len(files))
		for _, f := range files {
			b, err := os.ReadFile(filepath.Join(outDir, f))
			if err != nil {
				t.Fatalf("read %s: %v", f, err)
			}
			out[f] = b
		}
		return out
	}

	a := runOnce(filepath.Join(t.TempDir(), "runA"), "42")
	b := runOnce(filepath.Join(t.TempDir(), "runB"), "42")
	c := runOnce(filepath.Join(t.TempDir(), "runC"), "999")

	for name, ba := range a {
		if !bytes.Equal(ba, b[name]) {
			t.Fatalf("non-deterministic output for %s with identical seed", name)
		}
	}
	if bytes.Equal(a["albedo.png"], c["albedo.png"]) {
		t.Fatalf("expected different seeds to produce different albedo maps")
	}
}

func TestTexGraniteExactPeriodicity(t *testing.T) {
	tintSpec, err := tgrntResolveTint("rose")
	if err != nil {
		t.Fatalf("resolve tint: %v", err)
	}
	for _, style := range tgrntValidStyles {
		styleSpec, err := tgrntResolveStyle(style)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}
		opts := tgrntOptions{
			Style:  style,
			Tint:   "rose",
			Size:   64,
			Repeat: 5,
			Wear:   0.55,
			Seed:   123,
		}
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			c0, h0, r0, cr0 := tgrntEvaluatePixel(0.0, coord, opts, styleSpec, tintSpec)
			c1, h1, r1, cr1 := tgrntEvaluatePixel(1.0, coord, opts, styleSpec, tintSpec)
			if math.Abs(h0-h1) > 1e-9 || math.Abs(r0-r1) > 1e-9 || math.Abs(cr0-cr1) > 1e-9 ||
				math.Abs(c0.r-c1.r) > 1e-9 || math.Abs(c0.g-c1.g) > 1e-9 || math.Abs(c0.b-c1.b) > 1e-9 {
				t.Fatalf("style=%s X seam mismatch at v=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", style, coord, h0, h1, r0, r1)
			}

			cv0, hv0, rv0, crv0 := tgrntEvaluatePixel(coord, 0.0, opts, styleSpec, tintSpec)
			cv1, hv1, rv1, crv1 := tgrntEvaluatePixel(coord, 1.0, opts, styleSpec, tintSpec)
			if math.Abs(hv0-hv1) > 1e-9 || math.Abs(rv0-rv1) > 1e-9 || math.Abs(crv0-crv1) > 1e-9 ||
				math.Abs(cv0.r-cv1.r) > 1e-9 || math.Abs(cv0.g-cv1.g) > 1e-9 || math.Abs(cv0.b-cv1.b) > 1e-9 {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", style, coord, hv0, hv1, rv0, rv1)
			}
		}
	}
}

func TestTexGraniteCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "granite", "-json"}},
		{"positional-arg", []string{"gen", "tex", "granite", "-out", outDir, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "granite", "-out", outDir, "-style", "basalt", "-json"}},
		{"bad-tint", []string{"gen", "tex", "granite", "-out", outDir, "-tint", "magenta", "-json"}},
		{"size-too-small", []string{"gen", "tex", "granite", "-out", outDir, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "granite", "-out", outDir, "-size", "4096", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "granite", "-out", outDir, "-repeat", "0", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "granite", "-out", outDir, "-repeat", "64", "-json"}},
		{"wear-negative", []string{"gen", "tex", "granite", "-out", outDir, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "granite", "-out", outDir, "-wear", "1.5", "-json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s stdout=%s)", tc.name, code, ExitUsage, stderr.String(), stdout.String())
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

func tgrntTestDecodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return img
}

func tgrntTestImageLumaStd(img image.Image) float64 {
	b := img.Bounds()
	n := float64(b.Dx() * b.Dy())
	if n == 0 {
		return 0
	}
	var sum, sumSq float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			luma := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(bl)) / 65535.0
			sum += luma
			sumSq += luma * luma
		}
	}
	mean := sum / n
	variance := sumSq/n - mean*mean
	if variance < 0 {
		return 0
	}
	return math.Sqrt(variance)
}
