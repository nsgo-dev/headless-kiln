package texci

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCircuitBoardCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanRoughByStyle := make(map[string]float64, len(tcrcbStyles))
	meanLumaByStyle := make(map[string]float64, len(tcrcbStyles))

	for _, style := range tcrcbStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "pcb_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "circuitboard",
				"-out", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "1",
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 1 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}

			meanRoughByStyle[style] = doc.MeanRoughness
			meanLumaByStyle[style] = doc.MeanLuminance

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

			// Verify height map has non-trivial relief variation (drill holes, traces, IC chips).
			hf, err := os.Open(doc.Height)
			if err != nil {
				t.Fatalf("open height: %v", err)
			}
			hImg, err := png.Decode(hf)
			_ = hf.Close()
			if err != nil {
				t.Fatalf("decode height: %v", err)
			}
			var minH, maxH uint8 = 255, 0
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					r, _, _, _ := hImg.At(x, y).RGBA()
					v := uint8(r >> 8)
					if v < minH {
						minH = v
					}
					if v > maxH {
						maxH = v
					}
				}
			}
			if maxH-minH < 80 {
				t.Fatalf("style %s: height contrast too flat: min=%d max=%d", style, minH, maxH)
			}
		})
	}

	if meanRoughByStyle["vintage"] <= meanRoughByStyle["motherboard"]+0.10 {
		t.Fatalf("expected vintage roughness (%.4f) > motherboard roughness (%.4f)",
			meanRoughByStyle["vintage"], meanRoughByStyle["motherboard"])
	}
	if meanLumaByStyle["vintage"] <= meanLumaByStyle["cyber"] {
		t.Fatalf("expected vintage luminance (%.4f) > cyber luminance (%.4f)",
			meanLumaByStyle["vintage"], meanLumaByStyle["cyber"])
	}
}

func TestTexCircuitBoardSeamlessTileability(t *testing.T) {
	for _, style := range tcrcbStyles {
		t.Run(style, func(t *testing.T) {
			spec, _ := tcrcbLookupStyle(style)
			m := tcrcbSynthesize(tcrcbOptions{
				Size:   128,
				Style:  style,
				Repeat: 2,
				Wear:   spec.defaultWear,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.08", style, m.SeamlessEdgeDiff)
			}
			heightSeam := tcrcbSeamlessEdgeDiff(m.Height)
			if heightSeam > 0.08 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, heightSeam)
			}
			normalSeam := tcrcbSeamlessEdgeDiff(m.Normal)
			if normalSeam > 0.14 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, normalSeam)
			}
			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexCircuitBoardDeterminismAndSeedVariation(t *testing.T) {
	opts := tcrcbOptions{
		Size:   64,
		Style:  "motherboard",
		Repeat: 2,
		Wear:   0.20,
		Seed:   777,
	}
	m1 := tcrcbSynthesize(opts)
	m2 := tcrcbSynthesize(opts)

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
	m3 := tcrcbSynthesize(optsDiff)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different circuit board albedo")
	}
}

func TestTexCircuitBoardTintAndWear(t *testing.T) {
	blueRGB, _, err := tcrcbParseHexColor("#1030B8")
	if err != nil {
		t.Fatalf("parse hex: %v", err)
	}
	mBlue := tcrcbSynthesize(tcrcbOptions{
		Size:    64,
		Style:   "motherboard",
		Repeat:  2,
		Tint:    "#1030B8",
		HasTint: true,
		TintRGB: blueRGB,
		Wear:    0.10,
		Seed:    42,
	})
	var sumR, sumG, sumB float64
	for i := 0; i < len(mBlue.Albedo.Pix); i += 4 {
		sumR += float64(mBlue.Albedo.Pix[i])
		sumG += float64(mBlue.Albedo.Pix[i+1])
		sumB += float64(mBlue.Albedo.Pix[i+2])
	}
	if sumB <= sumR*1.4 || sumB <= sumG*1.2 {
		t.Fatalf("expected blue tint to dominate B channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}

	lowWear := tcrcbSynthesize(tcrcbOptions{Size: 64, Style: "motherboard", Repeat: 2, Wear: 0.0, Seed: 42})
	highWear := tcrcbSynthesize(tcrcbOptions{Size: 64, Style: "motherboard", Repeat: 2, Wear: 0.95, Seed: 42})
	if highWear.MeanRoughness <= lowWear.MeanRoughness+0.05 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear roughness (%.4f)", highWear.MeanRoughness, lowWear.MeanRoughness)
	}
}

func TestTexCircuitBoardOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "circuitboard",
		"-out", outDir,
		"-style", "cyber",
		"-size", "32",
		"-repeat", "1",
		"-wear", "0.25",
		"-tint", "#112233",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=cyber") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "board.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "circuitboard",
		"-out", pngPath,
		"-size", "32",
		"-repeat", "1",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "board_albedo.png")); err != nil {
		t.Fatalf("expected board_albedo.png: %v", err)
	}
}

func TestTexCircuitBoardCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "pcb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "circuitboard", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "circuitboard", "-out", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "circuitboard", "-out", out, "-style", "wood", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "circuitboard", "-out", out, "-tint", "not-a-hex", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "circuitboard", "-out", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "circuitboard", "-out", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "circuitboard", "-out", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "circuitboard", "-out", out, "-repeat", "32", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "circuitboard", "-out", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "circuitboard", "-out", out, "-wear", "1.5", "-json"}, ExitUsage},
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
