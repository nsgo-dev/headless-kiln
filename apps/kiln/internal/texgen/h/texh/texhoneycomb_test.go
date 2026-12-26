package texh

import (
	"bytes"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexHoneycombAllPresetsAndCLIJSON(t *testing.T) {
	dir := t.TempDir()

	meanLuma := make(map[string]float64, len(txhcPresets))
	meanMetal := make(map[string]float64, len(txhcPresets))

	for _, preset := range txhcPresets {
		outPath := filepath.Join(dir, preset+".png")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "honeycomb",
			"-o", outPath,
			"-style", preset,
			"-size", "64",
			"-cells", "6",
			"-bevel", "0.14",
			"-depth", "0.75",
			"-seed", "123",
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)

		if code != ExitOK {
			t.Fatalf("preset %s: Run exit=%d, want %d; stderr=%s stdout=%s", preset, code, ExitOK, stderr.String(), stdout.String())
		}

		var doc struct {
			OK               bool    `json:"ok"`
			Command          string  `json:"command"`
			Output           string  `json:"output"`
			Albedo           string  `json:"albedo"`
			Normal           string  `json:"normal"`
			Roughness        string  `json:"roughness"`
			Metallic         string  `json:"metallic"`
			Height           string  `json:"height"`
			AO               string  `json:"ao"`
			Preset           string  `json:"preset"`
			Size             int     `json:"size"`
			Cells            int     `json:"cells"`
			Rows             int     `json:"rows"`
			Bevel            float64 `json:"bevel"`
			Depth            float64 `json:"depth"`
			Seed             int64   `json:"seed"`
			MeanLuminance    float64 `json:"meanLuminance"`
			MeanRoughness    float64 `json:"meanRoughness"`
			MeanMetallic     float64 `json:"meanMetallic"`
			SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("preset %s: unmarshal JSON: %v\nraw: %s", preset, err, stdout.String())
		}
		if !doc.OK || doc.Command != "gen" {
			t.Fatalf("preset %s: unexpected JSON envelope: %+v", preset, doc)
		}
		if doc.Preset != preset || doc.Size != 64 || doc.Cells != 6 || doc.Rows%2 != 0 || doc.Seed != 123 {
			t.Fatalf("preset %s: unexpected report metadata: %+v", preset, doc)
		}
		if doc.Output != outPath || doc.Albedo != outPath {
			t.Fatalf("preset %s: output/albedo = %q/%q, want %q", preset, doc.Output, doc.Albedo, outPath)
		}
		if doc.SeamlessEdgeDiff > 0.08 {
			t.Fatalf("preset %s: seamlessEdgeDiff = %.4f, want <= 0.08", preset, doc.SeamlessEdgeDiff)
		}

		meanLuma[preset] = doc.MeanLuminance
		meanMetal[preset] = doc.MeanMetallic

		for _, p := range []string{doc.Albedo, doc.Normal, doc.Roughness, doc.Metallic, doc.Height, doc.AO} {
			f, err := os.Open(p)
			if err != nil {
				t.Fatalf("preset %s: open %s: %v", preset, p, err)
			}
			img, err := png.Decode(f)
			_ = f.Close()
			if err != nil {
				t.Fatalf("preset %s: decode %s: %v", preset, p, err)
			}
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("preset %s: %s bounds = %v, want 64x64", preset, p, img.Bounds())
			}
		}
	}

	if meanMetal["aerospace"] < 0.85 {
		t.Fatalf("aerospace meanMetallic = %.4f, want >= 0.85", meanMetal["aerospace"])
	}
	if meanMetal["beeswax"] != 0 || meanMetal["tile"] != 0 {
		t.Fatalf("beeswax/tile should be non-metallic, got beeswax=%.4f tile=%.4f", meanMetal["beeswax"], meanMetal["tile"])
	}
	if meanLuma["tile"] <= meanLuma["armor"] {
		t.Fatalf("tile luma (%.4f) should be brighter than armor (%.4f)", meanLuma["tile"], meanLuma["armor"])
	}
}

func TestTexHoneycombDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	runOnce := func(prefix string, seed string) []byte {
		out := filepath.Join(dir, prefix+".png")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "honeycomb",
			"-o", out,
			"-style", "cyber",
			"-size", "48",
			"-cells", "5",
			"-bevel", "0.16",
			"-depth", "0.8",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=cyber") {
			t.Fatalf("unexpected text output: %s", stdout.String())
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read %s: %v", out, err)
		}
		return b
	}

	a1 := runOnce("a1", "77")
	a2 := runOnce("a2", "77")
	if !bytes.Equal(a1, a2) {
		t.Fatalf("identical parameters produced non-identical PNG bytes")
	}

	b1 := runOnce("b1", "999")
	if bytes.Equal(a1, b1) {
		t.Fatalf("different seeds produced identical PNG bytes")
	}
}

func TestTexHoneycombPeriodicTileability(t *testing.T) {
	for _, cells := range []int{2, 3, 5, 8, 12} {
		ny := txhcPeriodicRows(cells)
		if ny < 2 || ny%2 != 0 {
			t.Fatalf("cells=%d: rows=%d, want even >= 2", cells, ny)
		}
		wg := float64(cells)
		hg := float64(ny) * txhcHalfSqrt3

		for k := 0; k < 16; k++ {
			tFrac := (float64(k) + 0.37) / 16.0
			py := tFrac * hg
			left := txhcEvalHex(0, py, cells, ny)
			right := txhcEvalHex(wg, py, cells, ny)
			if left.cellX != right.cellX || left.cellY != right.cellY || math.Abs(left.hexDist-right.hexDist) > 1e-9 {
				t.Fatalf("cells=%d X-seam mismatch at k=%d: left=%+v right=%+v", cells, k, left, right)
			}

			px := tFrac * wg
			top := txhcEvalHex(px, 0, cells, ny)
			bot := txhcEvalHex(px, hg, cells, ny)
			if top.cellX != bot.cellX || top.cellY != bot.cellY || math.Abs(top.hexDist-bot.hexDist) > 1e-9 {
				t.Fatalf("cells=%d Y-seam mismatch at k=%d: top=%+v bot=%+v", cells, k, top, bot)
			}
		}
	}
}

func TestTexHoneycombPrefixPathAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "sub", "panel")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "honeycomb",
		"-o", prefix,
		"-style", "vent",
		"-size", "32",
		"-cells", "4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("prefix Run exit=%d, stderr=%s", code, stderr.String())
	}
	for _, suffix := range []string{"albedo.png", "normal.png", "roughness.png", "metallic.png", "height.png", "ao.png"} {
		if _, err := os.Stat(filepath.Join(prefix, suffix)); err != nil {
			t.Fatalf("expected output %s: %v", filepath.Join(prefix, suffix), err)
		}
	}

	cases := [][]string{
		{"gen", "tex", "honeycomb"},
		{"gen", "tex", "honeycomb", "-o", filepath.Join(dir, "x.png"), "extra"},
		{"gen", "tex", "honeycomb", "-o", filepath.Join(dir, "x.png"), "-style", "invalid"},
		{"gen", "tex", "honeycomb", "-o", filepath.Join(dir, "x.png"), "-size", "8"},
		{"gen", "tex", "honeycomb", "-o", filepath.Join(dir, "x.png"), "-cells", "1"},
		{"gen", "tex", "honeycomb", "-o", filepath.Join(dir, "x.png"), "-bevel", "0.9"},
		{"gen", "tex", "honeycomb", "-o", filepath.Join(dir, "x.png"), "-depth", "1.5"},
	}
	for _, args := range cases {
		stdout.Reset()
		stderr.Reset()
		got := Run(args, strings.NewReader(""), &stdout, &stderr)
		if got != ExitUsage {
			t.Fatalf("args %v: exit=%d, want %d; stderr=%s", args, got, ExitUsage, stderr.String())
		}
	}
}
