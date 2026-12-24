package texl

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

func TestTexLimestoneCLIAllStylesAndMaps(t *testing.T) {
	roughByStyle := make(map[string]float64, len(tlmstValidStyles))
	lumaByStyle := make(map[string]float64, len(tlmstValidStyles))

	for _, style := range tlmstValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "limestone",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.35",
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
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Tint != "natural" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Output != doc.Albedo {
				t.Fatalf("output=%q, want albedo=%q", doc.Output, doc.Albedo)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.15 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style=%s meanLuminance=%.4f out of plausible limestone range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.15 || doc.MeanRoughness > 1.0 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.2 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			roughByStyle[style] = doc.MeanRoughness
			lumaByStyle[style] = doc.MeanLuminance

			// Decode all 5 PBR maps and verify dimensions and non-trivial variance.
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
				img := tlmstTestDecodePNG(t, entry.path)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", entry.name, img.Bounds())
				}
				if tlmstTestImageRange(img) < 8 {
					t.Fatalf("style=%s %s map appears flat/trivial", style, entry.name)
				}
			}

			// Verify tangent-space normal map faces predominantly +Z (B > 128).
			normImg := tlmstTestDecodePNG(t, doc.Normal)
			var sumB float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					_, _, b, _ := normImg.At(x, y).RGBA()
					b8 := b >> 8
					if b8 < 128 {
						t.Fatalf("style=%s inverted normal Z=%d at (%d,%d)", style, b8, x, y)
					}
					sumB += float64(b8)
				}
			}
			meanB := sumB / (64 * 64)
			if meanB < 180 {
				t.Fatalf("style=%s normal map mean B=%.2f, want >= 180 (+Z facing)", style, meanB)
			}
		})
	}

	// Honed fossil limestone should have smoother satin roughness than rough karst strata.
	if roughByStyle["fossil"] >= roughByStyle["strata"]-0.12 {
		t.Fatalf("expected honed fossil roughness (%.4f) to be clearly lower than karst strata (%.4f)",
			roughByStyle["fossil"], roughByStyle["strata"])
	}
	// Dressed cream ashlar should be brighter on average than darker weathered cliff strata.
	if lumaByStyle["ashlar"] <= lumaByStyle["strata"] {
		t.Fatalf("expected pale cream ashlar (%.4f) to be brighter than cliff strata (%.4f)",
			lumaByStyle["ashlar"], lumaByStyle["strata"])
	}
}

func TestTexLimestoneFilePrefixTintAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	outPNG := filepath.Join(dir, "limestone.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "limestone",
		"-o", outPNG,
		"-style", "fossil",
		"-size", "48",
		"-repeat", "3",
		"-tint", "honey",
		"-wear", "0.55",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, "style=fossil") || !strings.Contains(text, "tint=honey") || !strings.Contains(text, "wear=0.55") {
		t.Fatalf("unexpected text output: %s", text)
	}

	expected := []string{
		outPNG,
		filepath.Join(dir, "limestone_normal.png"),
		filepath.Join(dir, "limestone_roughness.png"),
		filepath.Join(dir, "limestone_ao.png"),
		filepath.Join(dir, "limestone_height.png"),
	}
	for _, p := range expected {
		img := tlmstTestDecodePNG(t, p)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s bounds = %v, want 48x48", p, img.Bounds())
		}
	}

	// Verify hex tint shifts chroma cleanly.
	spec, err := tlmstResolveStyle("ashlar")
	if err != nil {
		t.Fatalf("resolve style: %v", err)
	}
	hexTint, err := tlmstResolveTint("#6688aa")
	if err != nil {
		t.Fatalf("resolve hex tint: %v", err)
	}
	honeyTint, err := tlmstResolveTint("honey")
	if err != nil {
		t.Fatalf("resolve honey tint: %v", err)
	}
	mBlue := tlmstSynthesize(tlmstOptions{Style: "ashlar", Width: 32, Height: 32, Repeat: 2, Tint: hexTint, Wear: 0.2, Seed: 42}, spec)
	mHoney := tlmstSynthesize(tlmstOptions{Style: "ashlar", Width: 32, Height: 32, Repeat: 2, Tint: honeyTint, Wear: 0.2, Seed: 42}, spec)
	if bytes.Equal(mBlue.albedo.Pix, mHoney.albedo.Pix) {
		t.Fatal("expected different tints to produce different albedo maps")
	}
}

func TestTexLimestoneDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(outDir string, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "limestone",
			"-o", outDir,
			"-style", "strata",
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

func TestTexLimestoneSeamlessPeriodicity(t *testing.T) {
	tint, err := tlmstResolveTint("natural")
	if err != nil {
		t.Fatalf("resolve tint: %v", err)
	}
	for _, style := range tlmstValidStyles {
		spec, err := tlmstResolveStyle(style)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}
		opts := tlmstOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 4,
			Tint:   tint,
			Wear:   0.5,
			Seed:   123,
		}
		// Exact mathematical periodicity at U=0 vs U=1 and V=0 vs V=1.
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			s0 := tlmstEvaluatePixel(0.0, coord, opts, spec)
			s1 := tlmstEvaluatePixel(1.0, coord, opts, spec)
			if math.Abs(s0.height-s1.height) > 1e-9 || math.Abs(s0.roughness-s1.roughness) > 1e-9 ||
				math.Abs(s0.cavity-s1.cavity) > 1e-9 ||
				math.Abs(s0.albedo.r-s1.albedo.r) > 1e-9 ||
				math.Abs(s0.albedo.g-s1.albedo.g) > 1e-9 ||
				math.Abs(s0.albedo.b-s1.albedo.b) > 1e-9 {
				t.Fatalf("style=%s X seam mismatch at v=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)",
					style, coord, s0.height, s1.height, s0.roughness, s1.roughness)
			}

			sv0 := tlmstEvaluatePixel(coord, 0.0, opts, spec)
			sv1 := tlmstEvaluatePixel(coord, 1.0, opts, spec)
			if math.Abs(sv0.height-sv1.height) > 1e-9 || math.Abs(sv0.roughness-sv1.roughness) > 1e-9 ||
				math.Abs(sv0.cavity-sv1.cavity) > 1e-9 ||
				math.Abs(sv0.albedo.r-sv1.albedo.r) > 1e-9 ||
				math.Abs(sv0.albedo.g-sv1.albedo.g) > 1e-9 ||
				math.Abs(sv0.albedo.b-sv1.albedo.b) > 1e-9 {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)",
					style, coord, sv0.height, sv1.height, sv0.roughness, sv1.roughness)
			}
		}

		// Synthesized map edge continuity check.
		maps := tlmstSynthesize(opts, spec)
		if maps.seamDiff > 0.07 {
			t.Fatalf("style=%s albedo seamDiff=%.4f > 0.07", style, maps.seamDiff)
		}

		// Verify normal map is strictly shift-invariant under toroidal wrap.
		n := opts.Width
		heightBuf := make([]float64, n*n)
		shiftedHeight := make([]float64, n*n)
		shift := n / 2
		for y := 0; y < n; y++ {
			v := (float64(y) + 0.5) / float64(n)
			for x := 0; x < n; x++ {
				u := (float64(x) + 0.5) / float64(n)
				h := tlmstEvaluatePixel(u, v, opts, spec).height
				heightBuf[y*n+x] = h
				sy := (y + shift) % n
				sx := (x + shift) % n
				shiftedHeight[sy*n+sx] = h
			}
		}
		normA := tlmstComputeNormals(heightBuf, n, n, spec.normalStrength)
		normB := tlmstComputeNormals(shiftedHeight, n, n, spec.normalStrength)
		for y := 0; y < n; y++ {
			sy := (y + shift) % n
			for x := 0; x < n; x++ {
				sx := (x + shift) % n
				if normA.NRGBAAt(x, y) != normB.NRGBAAt(sx, sy) {
					t.Fatalf("style=%s normal map not toroidally seamless at (%d,%d)", style, x, y)
				}
			}
		}
	}
}

func TestTexLimestoneCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "limestone", "-json"}},
		{"positional-arg", []string{"gen", "tex", "limestone", "-o", outDir, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "limestone", "-o", outDir, "-style", "granite", "-json"}},
		{"bad-tint", []string{"gen", "tex", "limestone", "-o", outDir, "-tint", "magenta", "-json"}},
		{"bad-hex-tint", []string{"gen", "tex", "limestone", "-o", outDir, "-tint", "#zzzzzz", "-json"}},
		{"size-too-small", []string{"gen", "tex", "limestone", "-o", outDir, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "limestone", "-o", outDir, "-size", "4096", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "limestone", "-o", outDir, "-repeat", "0", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "limestone", "-o", outDir, "-repeat", "64", "-json"}},
		{"wear-negative", []string{"gen", "tex", "limestone", "-o", outDir, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "limestone", "-o", outDir, "-wear", "1.5", "-json"}},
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

func tlmstTestDecodePNG(t *testing.T, path string) image.Image {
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

func tlmstTestImageRange(img image.Image) int {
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
