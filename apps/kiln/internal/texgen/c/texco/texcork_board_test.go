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

func tcrkbImageChannelStddev(img image.Image) float64 {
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

func TestTexCorkBoardNonSquare(t *testing.T) {
	out := filepath.Join(t.TempDir(), "bark.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "cork", "-preset", "bark", "-o", out, "-size", "64x32", "-json"}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s", code, stderr.String())
	}
	var doc tcrkbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Resolution != [2]int{64, 32} || doc.Size != 0 {
		t.Errorf("resolution %v size %d, want [64 32] and no size", doc.Resolution, doc.Size)
	}
	for _, p := range []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Width != 64 || cfg.Height != 32 {
			t.Errorf("%s is %dx%d, want 64x32", p, cfg.Width, cfg.Height)
		}
	}
}

func TestTexCorkBoardCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanRoughByStyle := make(map[string]float64, len(tcrkbStyles))
	meanAOByStyle := make(map[string]float64, len(tcrkbStyles))

	for _, style := range tcrkbStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "cork_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "cork",
				"-o", prefix,
				"-preset", tcrkBoardPresetOf[style],
				"-size", "64",
				"-repeat", "2",
				"-tint", "natural",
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
				MeanAO           float64 `json:"meanAO"`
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
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanAO <= 0.25 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			meanRoughByStyle[style] = doc.MeanRoughness
			meanAOByStyle[style] = doc.MeanAO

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
				if sd := tcrkbImageChannelStddev(img); sd < 0.005 {
					t.Fatalf("style %s map %s appears flat/trivial (stddev=%.6f)", style, mf.name, sd)
				}
			}
		})
	}

	if meanRoughByStyle["bulletin"] <= meanRoughByStyle["tiles"]+0.20 {
		t.Fatalf("expected matte bulletin roughness (%.4f) > satin tiles roughness (%.4f) + 0.20",
			meanRoughByStyle["bulletin"], meanRoughByStyle["tiles"])
	}
	if meanRoughByStyle["bark"] <= meanRoughByStyle["tiles"]+0.20 {
		t.Fatalf("expected raw bark roughness (%.4f) > satin tiles roughness (%.4f) + 0.20",
			meanRoughByStyle["bark"], meanRoughByStyle["tiles"])
	}
	if meanAOByStyle["bark"] >= meanAOByStyle["tiles"] {
		t.Fatalf("expected raw bark deep fissures to have lower mean AO (%.4f) than architectural tiles (%.4f)",
			meanAOByStyle["bark"], meanAOByStyle["tiles"])
	}
}

func TestTexCorkBoardDeterminismAndSeedVariation(t *testing.T) {
	for _, style := range tcrkbStyles {
		t.Run(style, func(t *testing.T) {
			opts := tcrkbOptions{
				Width:  64,
				Height: 64,
				Style:  style,
				Repeat: 3,
				Tint:   "natural",
				Wear:   0.3,
				Seed:   777,
			}
			m1 := tcrkbSynthesize(opts)
			m2 := tcrkbSynthesize(opts)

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
			m3 := tcrkbSynthesize(optsDiff)
			if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
				t.Fatalf("style %s: expected different seed to produce different albedo", style)
			}
		})
	}
}

func tcrkbInteriorAdjDiff(img *image.NRGBA) float64 {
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
		sum += tcrkbRGBDiff(img.NRGBAAt(midX, y), img.NRGBAAt(midX+1, y))
		count++
	}
	for x := 0; x < w; x++ {
		sum += tcrkbRGBDiff(img.NRGBAAt(x, midY), img.NRGBAAt(x, midY+1))
		count++
	}
	return sum / float64(count)
}

func TestTexCorkBoardSeamlessTileability(t *testing.T) {
	for _, style := range tcrkbStyles {
		t.Run(style, func(t *testing.T) {
			m := tcrkbSynthesize(tcrkbOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 4,
				Tint:   "natural",
				Wear:   0.3,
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
				edge := tcrkbSeamlessEdgeDiff(chk.img)
				interior := tcrkbInteriorAdjDiff(chk.img)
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

func TestTexCorkBoardTintsAndWear(t *testing.T) {
	lumaByTint := make(map[string]float64, len(tcrkbTints))
	for _, tint := range tcrkbTints {
		m := tcrkbSynthesize(tcrkbOptions{
			Width:  48,
			Height: 48,
			Style:  "bulletin",
			Repeat: 3,
			Tint:   tint,
			Wear:   0.2,
			Seed:   42,
		})
		lumaByTint[tint] = m.MeanLuminance
	}
	if lumaByTint["bleach"] <= lumaByTint["natural"]+0.08 {
		t.Fatalf("expected bleach tint (%.4f) brighter than natural (%.4f)", lumaByTint["bleach"], lumaByTint["natural"])
	}
	if lumaByTint["natural"] <= lumaByTint["espresso"]+0.18 {
		t.Fatalf("expected natural tint (%.4f) brighter than espresso (%.4f)", lumaByTint["natural"], lumaByTint["espresso"])
	}

	pristine := tcrkbSynthesize(tcrkbOptions{Width: 64, Height: 64, Style: "bulletin", Repeat: 3, Tint: "natural", Wear: 0.0, Seed: 55})
	worn := tcrkbSynthesize(tcrkbOptions{Width: 64, Height: 64, Style: "bulletin", Repeat: 3, Tint: "natural", Wear: 0.95, Seed: 55})
	if bytes.Equal(pristine.Height.Pix, worn.Height.Pix) {
		t.Fatal("expected high wear to alter bulletin height map (pushpin holes)")
	}
	if worn.MeanAO >= pristine.MeanAO {
		t.Fatalf("expected worn bulletin AO (%.4f) lower than pristine AO (%.4f)", worn.MeanAO, pristine.MeanAO)
	}
}

func TestTexCorkBoardOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "cork",
		"-o", outDir,
		"-preset", "floor-tiles",
		"-size", "32",
		"-repeat", "2",
		"-tint", "honey",
		"-wear", "0.15",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=tiles") || !strings.Contains(stdout.String(), "tint=honey") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "wall.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "cork", "-preset", "bulletin",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "wall_albedo.png")); err != nil {
		t.Fatalf("expected wall_albedo.png: %v", err)
	}
}

func TestTexCorkBoardCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "cork")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "cork", "-preset", "bulletin", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "cork", "-preset", "bulletin", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "cork", "-preset", "bulletin", "-o", out, "-preset", "brick", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "cork", "-preset", "bulletin", "-o", out, "-tint", "neon", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "cork", "-preset", "bulletin", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "cork", "-preset", "bulletin", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "cork", "-preset", "bulletin", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "cork", "-preset", "bulletin", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "cork", "-preset", "bulletin", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "cork", "-preset", "bulletin", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
		{"cork-only-flag", []string{"gen", "tex", "cork", "-preset", "floor-tiles", "-o", out, "-grain-size", "1.2", "-json"}, ExitUsage},
		{"board-only-flag", []string{"gen", "tex", "cork", "-preset", "smoked", "-o", out + ".png", "-tint", "honey", "-json"}, ExitUsage},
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

// tcrkBoardPresetOf maps kiln gen tex corkboard's former -style values to the gen tex cork -preset values that draw them.
var tcrkBoardPresetOf = map[string]string{"bulletin": "bulletin", "tiles": "floor-tiles", "bark": "bark"}
