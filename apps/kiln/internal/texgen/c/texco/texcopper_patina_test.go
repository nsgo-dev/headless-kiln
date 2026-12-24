package texco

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

func tcprpImageChannelStddev(img image.Image) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	n := float64(w * h)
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
		variance = 0
	}
	return math.Sqrt(variance)
}

func tcprpMeanGreenMinusRed(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return 0
	}
	var sum float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			sum += (float64(c.G) - float64(c.R)) / 255.0
		}
	}
	return sum / float64(w*h)
}

func TestTexCopperPatinaCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	albedoByStyle := make(map[string][]byte, len(tcprpStyles))

	for _, style := range tcprpStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "copper_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "copper",
				"-o", prefix,
				"-preset", txcpPatinaPresetOf[style],
				"-size", "64",
				"-repeat", "2",
				"-tint", "verdigris",
				"-patina", "0.55",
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
				MeanAO           float64 `json:"meanAO"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Tint != "verdigris" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanAO <= 0.25 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			mapFiles := []struct {
				name string
				path string
			}{
				{"albedo", doc.Albedo},
				{"normal", doc.Normal},
				{"roughness", doc.Roughness},
				{"ao", doc.AO},
				{"height", doc.Height},
			}
			for _, mf := range mapFiles {
				f, err := os.Open(mf.path)
				if err != nil {
					t.Fatalf("open %s (%s): %v", mf.name, mf.path, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s (%s): %v", mf.name, mf.path, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", mf.name, img.Bounds())
				}
				if sd := tcprpImageChannelStddev(img); sd < 0.005 {
					t.Fatalf("style %s map %s appears flat/trivial (stddev=%.6f)", style, mf.name, sd)
				}
				if mf.name == "albedo" {
					raw, err := os.ReadFile(mf.path)
					if err != nil {
						t.Fatalf("read albedo bytes: %v", err)
					}
					albedoByStyle[style] = raw
				}
			}
		})
	}

	if bytes.Equal(albedoByStyle["roof"], albedoByStyle["riveted"]) ||
		bytes.Equal(albedoByStyle["roof"], albedoByStyle["statue"]) ||
		bytes.Equal(albedoByStyle["riveted"], albedoByStyle["statue"]) {
		t.Fatal("expected distinct styles to produce distinct albedo textures")
	}
}

func TestTexCopperPatinaDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tcprpStyles {
		t.Run(style, func(t *testing.T) {
			opts := tcprpOptions{
				Width:  64,
				Height: 64,
				Style:  style,
				Repeat: 3,
				Tint:   "verdigris",
				Wear:   0.5,
				Seed:   777,
			}
			m1 := tcprpSynthesize(opts)
			m2 := tcprpSynthesize(opts)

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
			m3 := tcprpSynthesize(optsDiff)
			if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
				t.Fatalf("style %s: expected different seed to produce different albedo", style)
			}
		})
	}
}

func tcprpInteriorAdjDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 3 || h < 3 {
		return 0
	}
	midX := w / 2
	midY := h / 2
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		sum += tcprpRGBDiff(img.NRGBAAt(midX, y), img.NRGBAAt(midX+1, y))
		count++
	}
	for x := 0; x < w; x++ {
		sum += tcprpRGBDiff(img.NRGBAAt(x, midY), img.NRGBAAt(x, midY+1))
		count++
	}
	return sum / float64(count)
}

func TestTexCopperPatinaSeamlessTileability(t *testing.T) {
	for _, style := range tcprpStyles {
		t.Run(style, func(t *testing.T) {
			m := tcprpSynthesize(tcprpOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 4,
				Tint:   "verdigris",
				Wear:   0.5,
				Seed:   42,
			})
			checks := []struct {
				name   string
				img    *image.NRGBA
				maxAbs float64
			}{
				{"albedo", m.Albedo, 0.08},
				{"height", m.Height, 0.18},
				{"roughness", m.Roughness, 0.08},
				{"ao", m.AO, 0.16},
				{"normal", m.Normal, 0.22},
			}
			for _, chk := range checks {
				edge := tcprpSeamlessEdgeDiff(chk.img)
				interior := tcprpInteriorAdjDiff(chk.img)
				if edge > chk.maxAbs || edge > interior*1.35+0.015 {
					t.Fatalf("style %s %s: seamlessEdgeDiff=%.4f (interior=%.4f, maxAbs=%.2f)", style, chk.name, edge, interior, chk.maxAbs)
				}
			}
			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: found inverted normal Z=%d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexCopperPatinaTintsAndWearOxidation(t *testing.T) {
	lumaByTint := make(map[string]float64, len(tcprpTints))
	for _, tint := range tcprpTints {
		m := tcprpSynthesize(tcprpOptions{
			Width:  48,
			Height: 48,
			Style:  "roof",
			Repeat: 3,
			Tint:   tint,
			Wear:   0.25,
			Seed:   42,
		})
		lumaByTint[tint] = m.MeanLuminance
	}
	if lumaByTint["brass"] <= lumaByTint["antique"]+0.12 {
		t.Fatalf("expected brass tint (%.4f) brighter than antique (%.4f)", lumaByTint["brass"], lumaByTint["antique"])
	}
	if lumaByTint["copper"] <= lumaByTint["antique"]+0.10 {
		t.Fatalf("expected copper tint (%.4f) brighter than antique (%.4f)", lumaByTint["copper"], lumaByTint["antique"])
	}

	for _, style := range tcprpStyles {
		pristine := tcprpSynthesize(tcprpOptions{Width: 64, Height: 64, Style: style, Repeat: 3, Tint: "verdigris", Wear: 0.0, Seed: 55})
		oxidized := tcprpSynthesize(tcprpOptions{Width: 64, Height: 64, Style: style, Repeat: 3, Tint: "verdigris", Wear: 0.95, Seed: 55})

		if oxidized.MeanRoughness <= pristine.MeanRoughness+0.12 {
			t.Fatalf("style %s: expected high verdigris wear roughness (%.4f) > pristine roughness (%.4f) + 0.12",
				style, oxidized.MeanRoughness, pristine.MeanRoughness)
		}
		if tcprpMeanGreenMinusRed(oxidized.Albedo) <= tcprpMeanGreenMinusRed(pristine.Albedo)+0.15 {
			t.Fatalf("style %s: expected high verdigris wear to shift albedo toward turquoise-green (pristine G-R=%.4f, oxidized G-R=%.4f)",
				style, tcprpMeanGreenMinusRed(pristine.Albedo), tcprpMeanGreenMinusRed(oxidized.Albedo))
		}
	}
}

func TestTexCopperPatinaOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "copper",
		"-o", outDir,
		"-preset", "boiler-plate",
		"-size", "32",
		"-repeat", "2",
		"-tint", "brass",
		"-patina", "0.40",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=riveted") || !strings.Contains(stdout.String(), "tint=brass") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "statue.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "copper",
		"-o", pngPath,
		"-preset", "statue",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "statue_albedo.png")); err != nil {
		t.Fatalf("expected statue_albedo.png: %v", err)
	}
}

func TestTexCopperPatinaCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "copper")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "copper", "-preset", "standing-seam", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "copper", "-preset", "standing-seam", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "copper", "-preset", "standing-seam", "-o", out, "-preset", "brick", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "copper", "-preset", "standing-seam", "-o", out, "-tint", "neon", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "copper", "-preset", "standing-seam", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "copper", "-preset", "standing-seam", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "copper", "-preset", "standing-seam", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "copper", "-preset", "standing-seam", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "copper", "-preset", "standing-seam", "-o", out, "-patina", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "copper", "-preset", "standing-seam", "-o", out, "-patina", "1.5", "-json"}, ExitUsage},
		{"copper-only-flag", []string{"gen", "tex", "copper", "-preset", "statue", "-o", out, "-roughness", "0.5", "-json"}, ExitUsage},
		{"patina-only-flag", []string{"gen", "tex", "copper", "-preset", "hammered", "-o", out, "-repeat", "2", "-json"}, ExitUsage},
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

// txcpPatinaPresetOf maps kiln gen tex copperpatina's former -style values to the gen tex copper -preset values that draw them.
var txcpPatinaPresetOf = map[string]string{"roof": "standing-seam", "riveted": "boiler-plate", "statue": "statue"}
