package text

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

func TestTexTravertineCLIAllStylesAndMaps(t *testing.T) {
	roughByStyle := make(map[string]float64, len(ttrvtValidStyles))

	for _, style := range ttrvtValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "travertine",
				"-out", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-tint", "roman",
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
				Size             int     `json:"size"`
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
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 2 || doc.Tint != "roman" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Output != doc.Albedo {
				t.Fatalf("output=%q, want albedo=%q", doc.Output, doc.Albedo)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.1 || doc.MeanLuminance >= 0.98 {
				t.Fatalf("style=%s meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanAO <= 0.2 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanRoughness <= 0.15 || doc.MeanRoughness > 1.0 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}

			roughByStyle[style] = doc.MeanRoughness

			for _, p := range []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height} {
				img := ttrvtTestDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if !ttrvtTestHasVariance(img) {
					t.Fatalf("%s is flat/constant, expected non-trivial PBR detail", p)
				}
			}

			// Verify tangent-space normal map faces predominantly +Z (B > 180).
			normImg := ttrvtTestDecodePNG(t, doc.Normal)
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

	if roughByStyle["veincut"] >= roughByStyle["ashlar"] {
		t.Fatalf("expected honed veincut roughness (%.4f) < weathered ashlar roughness (%.4f)", roughByStyle["veincut"], roughByStyle["ashlar"])
	}
}

func TestTexTravertineTintsAndFilePrefix(t *testing.T) {
	lumaByTint := make(map[string]float64)
	for _, tint := range []string{"ivory", "walnut", "#C8A882"} {
		outDir := filepath.Join(t.TempDir(), strings.TrimPrefix(tint, "#"))
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "travertine",
			"-out", outDir,
			"-style", "ashlar",
			"-size", "48",
			"-repeat", "2",
			"-tint", tint,
			"-wear", "0.5",
			"-seed", "19",
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(tint=%s) exit=%d; stderr=%s stdout=%s", tint, code, stderr.String(), stdout.String())
		}
		var doc struct {
			MeanLuminance float64 `json:"meanLuminance"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal tint=%s: %v", tint, err)
		}
		lumaByTint[tint] = doc.MeanLuminance
	}

	if lumaByTint["walnut"] >= lumaByTint["ivory"] {
		t.Fatalf("expected walnut (%.4f) to be darker than ivory (%.4f)", lumaByTint["walnut"], lumaByTint["ivory"])
	}

	// File prefix mode + text output.
	dir := t.TempDir()
	outPNG := filepath.Join(dir, "travertine.png")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "travertine",
		"-out", outPNG,
		"-style", "versailles",
		"-size", "48",
		"-repeat", "1",
		"-tint", "gold",
		"-wear", "0.75",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, "style=versailles") || !strings.Contains(text, "tint=gold") || !strings.Contains(text, "wear=0.75") {
		t.Fatalf("unexpected text output: %s", text)
	}

	expected := []string{
		outPNG,
		filepath.Join(dir, "travertine_normal.png"),
		filepath.Join(dir, "travertine_roughness.png"),
		filepath.Join(dir, "travertine_ao.png"),
		filepath.Join(dir, "travertine_height.png"),
	}
	for _, p := range expected {
		img := ttrvtTestDecodePNG(t, p)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s bounds = %v, want 48x48", p, img.Bounds())
		}
	}
}

func TestTexTravertineDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(outDir string, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "travertine",
			"-out", outDir,
			"-style", "veincut",
			"-size", "48",
			"-repeat", "2",
			"-tint", "roman",
			"-wear", "0.4",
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

func TestTexTravertineExactPeriodicity(t *testing.T) {
	// Verify Versailles 6x6 modular grid covers every cell exactly once.
	var covered [36]int
	for _, rect := range ttrvtVersaillesTiles {
		for dy := 0; dy < rect.h; dy++ {
			for dx := 0; dx < rect.w; dx++ {
				cx, cy := rect.x0+dx, rect.y0+dy
				if cx < 0 || cx >= 6 || cy < 0 || cy >= 6 {
					t.Fatalf("Versailles tile %d out of 6x6 bounds at (%d,%d)", rect.id, cx, cy)
				}
				covered[cy*6+cx]++
			}
		}
	}
	for i, c := range covered {
		if c != 1 {
			t.Fatalf("Versailles 6x6 cell (%d,%d) covered %d times, want 1", i%6, i/6, c)
		}
	}

	tint, err := ttrvtResolveTint("roman")
	if err != nil {
		t.Fatalf("resolve tint: %v", err)
	}
	for _, styleName := range ttrvtValidStyles {
		styleSpec, err := ttrvtResolveStyle(styleName)
		if err != nil {
			t.Fatalf("resolve style %s: %v", styleName, err)
		}
		opts := ttrvtOptions{
			Style:  styleName,
			Size:   64,
			Repeat: 2,
			Tint:   tint.name,
			Wear:   0.55,
			Seed:   123,
		}
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			c0, h0, r0, m0 := ttrvtEvaluatePixel(0.0, coord, opts, styleSpec, tint)
			c1, h1, r1, m1 := ttrvtEvaluatePixel(1.0, coord, opts, styleSpec, tint)
			if math.Abs(h0-h1) > 1e-9 || math.Abs(r0-r1) > 1e-9 || math.Abs(m0-m1) > 1e-9 ||
				math.Abs(c0.r-c1.r) > 1e-9 || math.Abs(c0.g-c1.g) > 1e-9 || math.Abs(c0.b-c1.b) > 1e-9 {
				t.Fatalf("style=%s X seam mismatch at v=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", styleName, coord, h0, h1, r0, r1)
			}

			cv0, hv0, rv0, mv0 := ttrvtEvaluatePixel(coord, 0.0, opts, styleSpec, tint)
			cv1, hv1, rv1, mv1 := ttrvtEvaluatePixel(coord, 1.0, opts, styleSpec, tint)
			if math.Abs(hv0-hv1) > 1e-9 || math.Abs(rv0-rv1) > 1e-9 || math.Abs(mv0-mv1) > 1e-9 ||
				math.Abs(cv0.r-cv1.r) > 1e-9 || math.Abs(cv0.g-cv1.g) > 1e-9 || math.Abs(cv0.b-cv1.b) > 1e-9 {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", styleName, coord, hv0, hv1, rv0, rv1)
			}
		}
	}
}

func TestTexTravertineCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "travertine", "-json"}},
		{"positional-arg", []string{"gen", "tex", "travertine", "-out", outDir, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "travertine", "-out", outDir, "-style", "basalt", "-json"}},
		{"bad-tint", []string{"gen", "tex", "travertine", "-out", outDir, "-tint", "magenta", "-json"}},
		{"bad-hex-tint", []string{"gen", "tex", "travertine", "-out", outDir, "-tint", "#12345Z", "-json"}},
		{"size-too-small", []string{"gen", "tex", "travertine", "-out", outDir, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "travertine", "-out", outDir, "-size", "4096", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "travertine", "-out", outDir, "-repeat", "0", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "travertine", "-out", outDir, "-repeat", "32", "-json"}},
		{"wear-negative", []string{"gen", "tex", "travertine", "-out", outDir, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "travertine", "-out", outDir, "-wear", "1.5", "-json"}},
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

func ttrvtTestDecodePNG(t *testing.T, path string) image.Image {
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

func ttrvtTestHasVariance(img image.Image) bool {
	b := img.Bounds()
	r0, g0, b0, _ := img.At(b.Min.X, b.Min.Y).RGBA()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r != r0 || g != g0 || bl != b0 {
				return true
			}
		}
	}
	return false
}
