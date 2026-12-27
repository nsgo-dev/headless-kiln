package texpl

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

func TestTexDamagedPlasterCLIAllStylesAndMaps(t *testing.T) {
	roughByStyle := make(map[string]float64, len(tdmplValidStyles))

	for _, style := range tdmplValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "plaster",
				"-o", outDir,
				"-mode", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.40",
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
				Style            string  `json:"mode"`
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
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Tint != "natural" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Output != doc.Albedo {
				t.Fatalf("output=%q, want albedo=%q", doc.Output, doc.Albedo)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("mode=%s seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.15 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("mode=%s meanLuminance=%.4f out of plausible plaster range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.45 || doc.MeanRoughness > 1.0 {
				t.Fatalf("mode=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.2 || doc.MeanAO > 1.0 {
				t.Fatalf("mode=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			roughByStyle[style] = doc.MeanRoughness

			for _, entry := range []struct {
				name string
				path string
			}{
				{"albedo", doc.Albedo},
				{"normal", doc.Normal},
				{"roughness", doc.Roughness},
				{"ao", doc.AO},
				{"height", doc.Height},
			} {
				img := tdmplTestDecodePNG(t, entry.path)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", entry.name, img.Bounds())
				}
				if tdmplTestImageRange(img) < 8 {
					t.Fatalf("mode=%s %s map appears flat/trivial", style, entry.name)
				}
			}

			// Verify tangent-space normal map faces predominantly +Z (B >= 128).
			normImg := tdmplTestDecodePNG(t, doc.Normal)
			var sumB float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					_, _, b, _ := normImg.At(x, y).RGBA()
					b8 := b >> 8
					if b8 < 128 {
						t.Fatalf("mode=%s inverted normal Z=%d at (%d,%d)", style, b8, x, y)
					}
					sumB += float64(b8)
				}
			}
			meanB := sumB / (64 * 64)
			if meanB < 175 {
				t.Fatalf("mode=%s normal map mean B=%.2f, want >= 175 (+Z facing)", style, meanB)
			}
		})
	}

	// Chalky interior lime plaster over wood lath should be rougher than trowel-burnished Mediterranean stucco.
	if roughByStyle["lime-lath"] <= roughByStyle["peeling-stucco"]+0.05 {
		t.Fatalf("expected lime-lath roughness (%.4f) to exceed peeling-stucco roughness (%.4f) by > 0.05",
			roughByStyle["lime-lath"], roughByStyle["peeling-stucco"])
	}
}

func TestTexDamagedPlasterFilePrefixTintAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	outPNG := filepath.Join(dir, "plaster.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "plaster",
		"-o", outPNG,
		"-mode", "peeling-stucco",
		"-size", "48",
		"-repeat", "3",
		"-tint", "ochre",
		"-wear", "0.55",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, "mode=peeling-stucco") || !strings.Contains(text, "tint=ochre") || !strings.Contains(text, "wear=0.55") {
		t.Fatalf("unexpected text output: %s", text)
	}

	expected := []string{
		outPNG,
		filepath.Join(dir, "plaster_normal.png"),
		filepath.Join(dir, "plaster_roughness.png"),
		filepath.Join(dir, "plaster_ao.png"),
		filepath.Join(dir, "plaster_height.png"),
	}
	for _, p := range expected {
		img := tdmplTestDecodePNG(t, p)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s bounds = %v, want 48x48", p, img.Bounds())
		}
	}

	spec, err := tdmplResolveStyle("exposed-brick")
	if err != nil {
		t.Fatalf("resolve style: %v", err)
	}
	hexTint, err := tdmplResolveTint("#6688aa")
	if err != nil {
		t.Fatalf("resolve hex tint: %v", err)
	}
	ochreTint, err := tdmplResolveTint("ochre")
	if err != nil {
		t.Fatalf("resolve ochre tint: %v", err)
	}
	mBlue := tdmplSynthesize(tdmplOptions{Style: "exposed-brick", Width: 32, Height: 32, Repeat: 2, Tint: hexTint, Wear: 0.35, Seed: 42}, spec)
	mOchre := tdmplSynthesize(tdmplOptions{Style: "exposed-brick", Width: 32, Height: 32, Repeat: 2, Tint: ochreTint, Wear: 0.35, Seed: 42}, spec)
	if bytes.Equal(mBlue.albedo.Pix, mOchre.albedo.Pix) {
		t.Fatal("expected different tints to produce different albedo maps")
	}
}

func TestTexDamagedPlasterWearControlsSpalling(t *testing.T) {
	tint, err := tdmplResolveTint("natural")
	if err != nil {
		t.Fatalf("resolve tint: %v", err)
	}
	for _, style := range tdmplValidStyles {
		spec, err := tdmplResolveStyle(style)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}
		mLow := tdmplSynthesize(tdmplOptions{Style: style, Width: 64, Height: 64, Repeat: 4, Tint: tint, Wear: 0.0, Seed: 42}, spec)
		mHigh := tdmplSynthesize(tdmplOptions{Style: style, Width: 64, Height: 64, Repeat: 4, Tint: tint, Wear: 0.85, Seed: 42}, spec)

		meanHLow := tdmplTestMeanGray(mLow.height)
		meanHHigh := tdmplTestMeanGray(mHigh.height)
		if meanHHigh >= meanHLow-0.10 {
			t.Fatalf("mode=%s expected high wear mean height (%.4f) to be clearly lower than intact (%.4f)",
				style, meanHHigh, meanHLow)
		}
	}
}

func TestTexDamagedPlasterDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(outDir string, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "plaster",
			"-o", outDir,
			"-mode", "lime-lath",
			"-size", "48",
			"-repeat", "4",
			"-tint", "chalk",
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
		t.Fatal("expected different seeds to produce different albedo maps")
	}
}

func TestTexDamagedPlasterSeamlessPeriodicity(t *testing.T) {
	tint, err := tdmplResolveTint("natural")
	if err != nil {
		t.Fatalf("resolve tint: %v", err)
	}
	for _, style := range tdmplValidStyles {
		spec, err := tdmplResolveStyle(style)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}
		opts := tdmplOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 4,
			Tint:   tint,
			Wear:   0.5,
			Seed:   123,
		}
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			s0 := tdmplEvaluatePixel(0.0, coord, opts, spec)
			s1 := tdmplEvaluatePixel(1.0, coord, opts, spec)
			if math.Abs(s0.height-s1.height) > 1e-9 || math.Abs(s0.roughness-s1.roughness) > 1e-9 ||
				math.Abs(s0.cavity-s1.cavity) > 1e-9 ||
				math.Abs(s0.albedo.r-s1.albedo.r) > 1e-9 ||
				math.Abs(s0.albedo.g-s1.albedo.g) > 1e-9 ||
				math.Abs(s0.albedo.b-s1.albedo.b) > 1e-9 {
				t.Fatalf("mode=%s X seam mismatch at v=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)",
					style, coord, s0.height, s1.height, s0.roughness, s1.roughness)
			}

			sv0 := tdmplEvaluatePixel(coord, 0.0, opts, spec)
			sv1 := tdmplEvaluatePixel(coord, 1.0, opts, spec)
			if math.Abs(sv0.height-sv1.height) > 1e-9 || math.Abs(sv0.roughness-sv1.roughness) > 1e-9 ||
				math.Abs(sv0.cavity-sv1.cavity) > 1e-9 ||
				math.Abs(sv0.albedo.r-sv1.albedo.r) > 1e-9 ||
				math.Abs(sv0.albedo.g-sv1.albedo.g) > 1e-9 ||
				math.Abs(sv0.albedo.b-sv1.albedo.b) > 1e-9 {
				t.Fatalf("mode=%s Y seam mismatch at u=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)",
					style, coord, sv0.height, sv1.height, sv0.roughness, sv1.roughness)
			}
		}

		maps := tdmplSynthesize(opts, spec)
		if maps.seamDiff > 0.07 {
			t.Fatalf("mode=%s albedo seamDiff=%.4f > 0.07", style, maps.seamDiff)
		}

		n := opts.Width
		heightBuf := make([]float64, n*n)
		shiftedHeight := make([]float64, n*n)
		shift := n / 2
		for y := 0; y < n; y++ {
			v := (float64(y) + 0.5) / float64(n)
			for x := 0; x < n; x++ {
				u := (float64(x) + 0.5) / float64(n)
				h := tdmplEvaluatePixel(u, v, opts, spec).height
				heightBuf[y*n+x] = h
				sy := (y + shift) % n
				sx := (x + shift) % n
				shiftedHeight[sy*n+sx] = h
			}
		}
		normA := tdmplComputeNormals(heightBuf, n, n, spec.normalStrength)
		normB := tdmplComputeNormals(shiftedHeight, n, n, spec.normalStrength)
		for y := 0; y < n; y++ {
			sy := (y + shift) % n
			for x := 0; x < n; x++ {
				sx := (x + shift) % n
				if normA.NRGBAAt(x, y) != normB.NRGBAAt(sx, sy) {
					t.Fatalf("mode=%s normal map not toroidally seamless at (%d,%d)", style, x, y)
				}
			}
		}
	}
}

func TestTexDamagedPlasterCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "plaster", "-mode", "exposed-brick", "-json"}},
		{"positional-arg", []string{"gen", "tex", "plaster", "-mode", "exposed-brick", "-o", outDir, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "plaster", "-o", outDir, "-mode", "concrete", "-json"}},
		{"bad-tint", []string{"gen", "tex", "plaster", "-mode", "exposed-brick", "-o", outDir, "-tint", "magenta", "-json"}},
		{"bad-hex-tint", []string{"gen", "tex", "plaster", "-mode", "exposed-brick", "-o", outDir, "-tint", "#zzzzzz", "-json"}},
		{"size-too-small", []string{"gen", "tex", "plaster", "-mode", "exposed-brick", "-o", outDir, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "plaster", "-mode", "exposed-brick", "-o", outDir, "-size", "4096", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "plaster", "-mode", "exposed-brick", "-o", outDir, "-repeat", "0", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "plaster", "-mode", "exposed-brick", "-o", outDir, "-repeat", "64", "-json"}},
		{"wear-negative", []string{"gen", "tex", "plaster", "-mode", "exposed-brick", "-o", outDir, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "plaster", "-mode", "exposed-brick", "-o", outDir, "-wear", "1.5", "-json"}},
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

func tdmplTestDecodePNG(t *testing.T, path string) image.Image {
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

func tdmplTestImageRange(img image.Image) int {
	b := img.Bounds()
	minV := 255
	maxV := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			v := int((r>>8 + g>>8 + bl>>8) / 3)
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	return maxV - minV
}

func tdmplTestMeanGray(img *image.Gray) float64 {
	b := img.Bounds()
	var sum float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			sum += float64(img.GrayAt(x, y).Y) / 255.0
		}
	}
	return sum / float64(b.Dx()*b.Dy())
}
