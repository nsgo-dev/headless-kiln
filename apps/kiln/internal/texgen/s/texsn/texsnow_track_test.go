package texsn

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

func TestTexSnowTrackCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()

	for _, style := range tsntkValidStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "snow_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "snow",
				"-o", prefix,
				"-mode", style,
				"-size", "64",
				"-repeat", "2",
				"-tint", "fresh",
				"-wear", "0.4",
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
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 2 || doc.Tint != "fresh" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance < 0.45 || doc.MeanLuminance > 0.99 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible snow range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness < 0.25 || doc.MeanRoughness > 0.95 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO < 0.35 || doc.MeanAO > 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			paths := []struct {
				name string
				path string
			}{
				{"albedo", doc.Albedo},
				{"normal", doc.Normal},
				{"roughness", doc.Roughness},
				{"ao", doc.AO},
				{"height", doc.Height},
			}
			for _, item := range paths {
				f, err := os.Open(item.path)
				if err != nil {
					t.Fatalf("open %s (%s): %v", item.name, item.path, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s (%s): %v", item.name, item.path, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", item.name, img.Bounds())
				}
				if !tsntkHasNonTrivialVariance(img) {
					t.Fatalf("style %s: %s map is flat/trivial", style, item.name)
				}
			}
		})
	}
}

func TestTexSnowTrackSeamlessTileability(t *testing.T) {
	for _, style := range tsntkValidStyles {
		t.Run(style, func(t *testing.T) {
			m := tsntkSynthesize(tsntkOptions{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: 2,
				Tint:   "fresh",
				Wear:   0.4,
				Seed:   42,
			})
			if m.seamDiff > 0.05 {
				t.Fatalf("style %s: albedo seamDiff=%.4f > 0.05", style, m.seamDiff)
			}
			if normalSeam := tsntkComputeSeamDiff(m.normal); normalSeam > 0.14 {
				t.Fatalf("style %s: normal seamDiff=%.4f > 0.14", style, normalSeam)
			}
			if heightSeam := tsntkGraySeamDiff(m.height); heightSeam > 0.06 {
				t.Fatalf("style %s: height seamDiff=%.4f > 0.06", style, heightSeam)
			}
			if roughSeam := tsntkGraySeamDiff(m.roughness); roughSeam > 0.08 {
				t.Fatalf("style %s: roughness seamDiff=%.4f > 0.08", style, roughSeam)
			}
			if aoSeam := tsntkGraySeamDiff(m.ao); aoSeam > 0.06 {
				t.Fatalf("style %s: ao seamDiff=%.4f > 0.06", style, aoSeam)
			}
			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(m.normal.Pix); i += 4 {
				if m.normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: found inverted normal Z=%d at pixel %d", style, m.normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexSnowTrackDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tsntkValidStyles {
		t.Run(style, func(t *testing.T) {
			opts := tsntkOptions{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: 2,
				Tint:   "alpine",
				Wear:   0.5,
				Seed:   777,
			}
			m1 := tsntkSynthesize(opts)
			m2 := tsntkSynthesize(opts)

			if !bytes.Equal(m1.albedo.Pix, m2.albedo.Pix) {
				t.Fatalf("style %s: albedo is not deterministic", style)
			}
			if !bytes.Equal(m1.normal.Pix, m2.normal.Pix) {
				t.Fatalf("style %s: normal is not deterministic", style)
			}
			if !bytes.Equal(m1.roughness.Pix, m2.roughness.Pix) {
				t.Fatalf("style %s: roughness is not deterministic", style)
			}
			if !bytes.Equal(m1.ao.Pix, m2.ao.Pix) {
				t.Fatalf("style %s: ao is not deterministic", style)
			}
			if !bytes.Equal(m1.height.Pix, m2.height.Pix) {
				t.Fatalf("style %s: height is not deterministic", style)
			}

			optsDiff := opts
			optsDiff.Seed = 778
			m3 := tsntkSynthesize(optsDiff)
			if bytes.Equal(m1.albedo.Pix, m3.albedo.Pix) && bytes.Equal(m1.height.Pix, m3.height.Pix) {
				t.Fatalf("style %s: expected different seed to produce different output", style)
			}
		})
	}
}

func TestTexSnowTrackTintsAndWear(t *testing.T) {
	fresh := tsntkSynthesize(tsntkOptions{Style: "tire-tracks", Width: 64, Height: 64, Repeat: 2, Tint: "fresh", Wear: 0.3, Seed: 42})
	slush := tsntkSynthesize(tsntkOptions{Style: "tire-tracks", Width: 64, Height: 64, Repeat: 2, Tint: "slush", Wear: 0.3, Seed: 42})
	twilight := tsntkSynthesize(tsntkOptions{Style: "tire-tracks", Width: 64, Height: 64, Repeat: 2, Tint: "twilight", Wear: 0.3, Seed: 42})

	if fresh.meanLuma <= slush.meanLuma+0.03 {
		t.Fatalf("expected fresh snow luminance (%.4f) > slush luminance (%.4f)", fresh.meanLuma, slush.meanLuma)
	}
	if fresh.meanLuma <= twilight.meanLuma+0.05 {
		t.Fatalf("expected fresh snow luminance (%.4f) > twilight luminance (%.4f)", fresh.meanLuma, twilight.meanLuma)
	}

	lowWear := tsntkSynthesize(tsntkOptions{Style: "tire-tracks", Width: 64, Height: 64, Repeat: 2, Tint: "fresh", Wear: 0.0, Seed: 42})
	highWear := tsntkSynthesize(tsntkOptions{Style: "tire-tracks", Width: 64, Height: 64, Repeat: 2, Tint: "fresh", Wear: 1.0, Seed: 42})
	if highWear.meanLuma >= lowWear.meanLuma-0.02 {
		t.Fatalf("expected high wear tire-tracks ruts (luma=%.4f) to darken compared to low wear (luma=%.4f)", highWear.meanLuma, lowWear.meanLuma)
	}
}

func TestTexSnowTrackOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "snow",
		"-o", outDir,
		"-mode", "corduroy",
		"-size", "32",
		"-repeat", "2",
		"-tint", "alpine",
		"-wear", "0.2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mode=corduroy") || !strings.Contains(stdout.String(), "tint=alpine") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// The .png path of the albedo.
	pngPath := filepath.Join(dir, "winter.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "snow",
		"-o", pngPath,
		"-mode", "boot-trail",
		"-size", "32",
		"-repeat", "1",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	for _, suffix := range []string{".png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		p := filepath.Join(dir, "winter"+suffix)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected %s: %v", p, err)
		}
	}
}

func TestTexSnowTrackCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "snow")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "snow", "-mode", "tire-tracks", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "snow", "-mode", "tire-tracks", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "snow", "-o", out, "-mode", "sand", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "snow", "-mode", "tire-tracks", "-o", out, "-tint", "neon", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "snow", "-mode", "tire-tracks", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "snow", "-mode", "tire-tracks", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "snow", "-mode", "tire-tracks", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "snow", "-mode", "tire-tracks", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "snow", "-mode", "tire-tracks", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "snow", "-mode", "tire-tracks", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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

func tsntkHasNonTrivialVariance(img image.Image) bool {
	b := img.Bounds()
	minV := uint32(0xffff)
	maxV := uint32(0)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			lum := (r*299 + g*587 + bl*114) / 1000
			if lum < minV {
				minV = lum
			}
			if lum > maxV {
				maxV = lum
			}
		}
	}
	return maxV-minV > 1200
}

func tsntkGraySeamDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		c0 := img.GrayAt(0, y).Y
		c1 := img.GrayAt(w-1, y).Y
		sum += math.Abs(float64(c0) - float64(c1))
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.GrayAt(x, 0).Y
		c1 := img.GrayAt(x, h-1).Y
		sum += math.Abs(float64(c0) - float64(c1))
		count++
	}
	return sum / (float64(count) * 255.0)
}
