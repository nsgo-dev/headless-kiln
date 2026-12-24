package texr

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

func trbmtGrayEdgeDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		sum += math.Abs(float64(img.GrayAt(0, y).Y)-float64(img.GrayAt(w-1, y).Y)) / 255.0
		count++
	}
	for x := 0; x < w; x++ {
		sum += math.Abs(float64(img.GrayAt(x, 0).Y)-float64(img.GrayAt(x, h-1).Y)) / 255.0
		count++
	}
	return sum / float64(count)
}

func TestTexRubberMatCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()

	for _, style := range trbmtStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "rm_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "rubbermat",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-tint", "charcoal",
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Tint != "charcoal" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.90 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.25 || doc.MeanRoughness >= 0.98 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}

			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range paths {
				f, err := os.Open(p)
				if err != nil {
					t.Fatalf("open %s: %v", p, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s: %v", p, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
			}
		})
	}
}

func TestTexRubberMatStyleCharacteristics(t *testing.T) {
	// Gym style should contain chromatic EPDM rubber flecks (R-B or B-R color spread).
	gym := trbmtSynthesize(trbmtOptions{Width: 128, Height: 128, Style: "gym", Repeat: 4, Tint: "charcoal", Wear: 0.2, Seed: 42})
	chromaticPixels := 0
	for i := 0; i < len(gym.Albedo.Pix); i += 4 {
		r := int(gym.Albedo.Pix[i])
		g := int(gym.Albedo.Pix[i+1])
		b := int(gym.Albedo.Pix[i+2])
		maxC := max(r, max(g, b))
		minC := min(r, min(g, b))
		if maxC-minC > 35 {
			chromaticPixels++
		}
	}
	if chromaticPixels < 50 {
		t.Fatalf("gym style expected chromatic EPDM flecks, got only %d chromatic pixels", chromaticPixels)
	}

	// Drainage style should have deep dark hole AO and strong height relief.
	drain := trbmtSynthesize(trbmtOptions{Width: 128, Height: 128, Style: "drainage", Repeat: 4, Tint: "charcoal", Wear: 0.25, Seed: 42})
	var minAO, maxAO uint8 = 255, 0
	var minH, maxH uint8 = 255, 0
	for i := 0; i < len(drain.AO.Pix); i++ {
		if drain.AO.Pix[i] < minAO {
			minAO = drain.AO.Pix[i]
		}
		if drain.AO.Pix[i] > maxAO {
			maxAO = drain.AO.Pix[i]
		}
		if drain.Height.Pix[i] < minH {
			minH = drain.Height.Pix[i]
		}
		if drain.Height.Pix[i] > maxH {
			maxH = drain.Height.Pix[i]
		}
	}
	if minAO > 100 || maxAO-minAO < 110 {
		t.Fatalf("drainage style expected deep hole AO contrast, got min=%d max=%d", minAO, maxAO)
	}
	if maxH-minH < 140 {
		t.Fatalf("drainage style expected strong height relief, got min=%d max=%d", minH, maxH)
	}

	// Ribbed style should have strong periodic height modulation along X.
	ribbed := trbmtSynthesize(trbmtOptions{Width: 128, Height: 128, Style: "ribbed", Repeat: 2, Tint: "charcoal", Wear: 0.4, Seed: 42})
	minH, maxH = 255, 0
	for x := 0; x < 128; x++ {
		h := ribbed.Height.GrayAt(x, 64).Y
		if h < minH {
			minH = h
		}
		if h > maxH {
			maxH = h
		}
	}
	if maxH-minH < 120 {
		t.Fatalf("ribbed style expected crisp traction ridge height contrast along X, got min=%d max=%d", minH, maxH)
	}
}

func TestTexRubberMatSeamlessTileability(t *testing.T) {
	for _, style := range trbmtStyles {
		for _, rep := range []int{3, 4} {
			m := trbmtSynthesize(trbmtOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: rep,
				Tint:   "charcoal",
				Wear:   0.3,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s repeat=%d: albedo seamlessEdgeDiff=%.4f > 0.08", style, rep, m.SeamlessEdgeDiff)
			}
			normalSeam := trbmtSeamlessEdgeDiff(m.Normal)
			if normalSeam > 0.16 {
				t.Fatalf("style %s repeat=%d: normal seamlessEdgeDiff=%.4f > 0.16", style, rep, normalSeam)
			}
			heightSeam := trbmtGrayEdgeDiff(m.Height)
			if heightSeam > 0.12 {
				t.Fatalf("style %s repeat=%d: height seamlessEdgeDiff=%.4f > 0.12", style, rep, heightSeam)
			}
			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] < 128 {
					t.Fatalf("style %s repeat=%d: inverted normal Z=%d at pixel %d", style, rep, m.Normal.Pix[i+2], i/4)
				}
			}
		}
	}
}

func TestTexRubberMatDeterminismAndSeedVariation(t *testing.T) {
	opts := trbmtOptions{
		Width:  64,
		Height: 64,
		Style:  "gym",
		Repeat: 4,
		Tint:   "charcoal",
		Wear:   0.35,
		Seed:   777,
	}
	m1 := trbmtSynthesize(opts)
	m2 := trbmtSynthesize(opts)

	if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) {
		t.Fatal("albedo is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) {
		t.Fatal("normal map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) {
		t.Fatal("roughness map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.AO.Pix, m2.AO.Pix) {
		t.Fatal("ao map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
		t.Fatal("height map is not deterministic for identical options")
	}

	optsDiff := opts
	optsDiff.Seed = 778
	m3 := trbmtSynthesize(optsDiff)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo")
	}
}

func TestTexRubberMatTintsAndOutputPathModes(t *testing.T) {
	dir := t.TempDir()

	// Hex tint support and directory output mode.
	outDir := filepath.Join(dir, "mat_maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "rubbermat",
		"-o", outDir,
		"-style", "ribbed",
		"-size", "32",
		"-repeat", "2",
		"-tint", "#224466",
		"-wear", "0.5",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=ribbed") || !strings.Contains(stdout.String(), "tint=#224466") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "runner.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "rubbermat",
		"-o", pngPath,
		"-style", "drainage",
		"-size", "32",
		"-repeat", "2",
		"-tint", "terracotta",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "runner_albedo.png")); err != nil {
		t.Fatalf("expected runner_albedo.png: %v", err)
	}
}

func TestTexRubberMatCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "rm")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "rubbermat", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "rubbermat", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "rubbermat", "-o", out, "-style", "wood", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "rubbermat", "-o", out, "-tint", "magenta", "-json"}, ExitUsage},
		{"bad-hex-tint", []string{"gen", "tex", "rubbermat", "-o", out, "-tint", "#zzzzzz", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "rubbermat", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "rubbermat", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "rubbermat", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "rubbermat", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "rubbermat", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "rubbermat", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s stdout=%s)", tc.name, code, tc.wantCode, stderr.String(), stdout.String())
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
