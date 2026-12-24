package texbu

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexBurlapCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	gapByStyle := make(map[string]float64, len(tbrlpStyles))
	lumaByStyle := make(map[string]float64, len(tbrlpStyles))

	for _, style := range tbrlpStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "burlap_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "burlap",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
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
				Repeat           int     `json:"repeat"`
				Style            string  `json:"style"`
				Wear             float64 `json:"wear"`
				Seed             int64   `json:"seed"`
				MeanLuminance    float64 `json:"meanLuminance"`
				MeanRoughness    float64 `json:"meanRoughness"`
				MeanAO           float64 `json:"meanAO"`
				GapFraction      float64 `json:"gapFraction"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Repeat != 4 || doc.Style != style || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.92 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness < 0.70 || doc.MeanRoughness > 0.99 {
				t.Fatalf("style %s: meanRoughness=%.4f expected matte fabric roughness", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.15 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			gapByStyle[style] = doc.GapFraction
			lumaByStyle[style] = doc.MeanLuminance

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

	if gapByStyle["sack"] <= gapByStyle["sandbag"] {
		t.Fatalf("expected loose-weave sack gapFraction (%.4f) > dense sandbag gapFraction (%.4f)",
			gapByStyle["sack"], gapByStyle["sandbag"])
	}
	if lumaByStyle["striped"] <= lumaByStyle["sandbag"] {
		t.Fatalf("expected bleached flax striped luminance (%.4f) > olive sandbag luminance (%.4f)",
			lumaByStyle["striped"], lumaByStyle["sandbag"])
	}
}

func TestTexBurlapSeamlessTileability(t *testing.T) {
	for _, style := range tbrlpStyles {
		m := tbrlpSynthesize(tbrlpOptions{
			Width:  128,
			Height: 128,
			Repeat: 6,
			Style:  style,
			Wear:   0.35,
			Seed:   42,
		})
		if m.SeamlessEdgeDiff > 0.06 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
		}
		if d := tbrlpSeamlessEdgeDiff(m.Height); d > 0.08 {
			t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, d)
		}
		if d := tbrlpSeamlessEdgeDiff(m.Roughness); d > 0.06 {
			t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.06", style, d)
		}
		if d := tbrlpSeamlessEdgeDiff(m.AO); d > 0.08 {
			t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.08", style, d)
		}
		if d := tbrlpSeamlessEdgeDiff(m.Normal); d > 0.14 {
			t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, d)
		}
		for i := 0; i < len(m.Normal.Pix); i += 4 {
			if m.Normal.Pix[i+2] < 128 {
				t.Fatalf("style %s: found inverted normal Z=%d at pixel %d", style, m.Normal.Pix[i+2], i/4)
			}
		}
	}
}

func TestTexBurlapDeterminismAndSeedVariation(t *testing.T) {
	opts := tbrlpOptions{
		Width:  64,
		Height: 64,
		Repeat: 4,
		Style:  "sack",
		Wear:   0.4,
		Seed:   777,
	}
	m1 := tbrlpSynthesize(opts)
	m2 := tbrlpSynthesize(opts)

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
	m3 := tbrlpSynthesize(optsDiff)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different burlap albedo")
	}
}

func TestTexBurlapTintAndWear(t *testing.T) {
	redRGB, normRed, err := tbrlpParseHexColor("#c22")
	if err != nil || normRed != "#CC2222" {
		t.Fatalf("tbrlpParseHexColor(#c22) = (%+v, %q, %v)", redRGB, normRed, err)
	}
	blueRGB, normBlue, err := tbrlpParseHexColor("#2244CC")
	if err != nil || normBlue != "#2244CC" {
		t.Fatalf("tbrlpParseHexColor(#2244CC) = (%+v, %q, %v)", blueRGB, normBlue, err)
	}

	mRed := tbrlpSynthesize(tbrlpOptions{
		Width:   48,
		Height:  48,
		Repeat:  4,
		Style:   "sandbag",
		Tint:    normRed,
		TintRGB: redRGB,
		HasTint: true,
		Wear:    0.2,
		Seed:    42,
	})
	mBlue := tbrlpSynthesize(tbrlpOptions{
		Width:   48,
		Height:  48,
		Repeat:  4,
		Style:   "sandbag",
		Tint:    normBlue,
		TintRGB: blueRGB,
		HasTint: true,
		Wear:    0.2,
		Seed:    42,
	})

	var redR, redB, blueR, blueB float64
	for i := 0; i < len(mRed.Albedo.Pix); i += 4 {
		redR += float64(mRed.Albedo.Pix[i])
		redB += float64(mRed.Albedo.Pix[i+2])
		blueR += float64(mBlue.Albedo.Pix[i])
		blueB += float64(mBlue.Albedo.Pix[i+2])
	}
	if redR/redB <= blueR/blueB*1.25 {
		t.Fatalf("expected red tint R/B ratio (%.3f) to clearly exceed blue tint R/B ratio (%.3f)",
			redR/redB, blueR/blueB)
	}

	mClean := tbrlpSynthesize(tbrlpOptions{Width: 48, Height: 48, Repeat: 4, Style: "striped", Wear: 0.0, Seed: 42})
	mWorn := tbrlpSynthesize(tbrlpOptions{Width: 48, Height: 48, Repeat: 4, Style: "striped", Wear: 0.9, Seed: 42})
	if bytes.Equal(mClean.Albedo.Pix, mWorn.Albedo.Pix) {
		t.Fatal("expected -wear to modify burlap albedo")
	}
	if mWorn.MeanRoughness <= mClean.MeanRoughness {
		t.Fatalf("expected worn burlap roughness (%.4f) > clean burlap roughness (%.4f)",
			mWorn.MeanRoughness, mClean.MeanRoughness)
	}
}

func TestTexBurlapOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "burlap",
		"-o", outDir,
		"-style", "sandbag",
		"-size", "32",
		"-repeat", "3",
		"-tint", "#889977",
		"-wear", "0.25",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=sandbag") || !strings.Contains(stdout.String(), "repeat=3") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "grain_sack.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "burlap",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "grain_sack_albedo.png")); err != nil {
		t.Fatalf("expected grain_sack_albedo.png: %v", err)
	}
}

func TestTexBurlapCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "burlap")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "burlap", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "burlap", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "burlap", "-o", out, "-style", "silk", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "burlap", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "burlap", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "burlap", "-o", out, "-repeat", "1", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "burlap", "-o", out, "-repeat", "128", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "burlap", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "burlap", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "burlap", "-o", out, "-tint", "notacolor", "-json"}, ExitUsage},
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
