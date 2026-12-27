package texmu

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tmdgdImageBytes(img image.Image) []byte {
	b := img.Bounds()
	out := make([]byte, 0, b.Dx()*b.Dy()*4)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			out = append(out, uint8(r>>8), uint8(g>>8), uint8(bl>>8), uint8(a>>8))
		}
	}
	return out
}

func tmdgdChannelRange(img image.Image) (minV, maxV uint8) {
	b := img.Bounds()
	minV = 255
	maxV = 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, _, _, _ := img.At(x, y).RGBA()
			v := uint8(r >> 8)
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	return minV, maxV
}

func TestTexMuddyGroundCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	albedoPix := make(map[string][]byte, len(tmdgdStyles))

	for _, style := range tmdgdStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "mud_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "mud",
				"-o", prefix,
				"-mode", style,
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.55",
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
				Style            string  `json:"mode"`
				Repeat           int     `json:"repeat"`
				Tint             string  `json:"tint"`
				Wear             float64 `json:"wear"`
				Seed             int64   `json:"seed"`
				PuddleCoverage   float64 `json:"puddleCoverage"`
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.PuddleCoverage <= 0.01 || doc.PuddleCoverage >= 0.95 {
				t.Fatalf("style %s: puddleCoverage=%.4f out of plausible range", style, doc.PuddleCoverage)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.85 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.08 || doc.MeanRoughness >= 0.92 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			maps := []struct {
				name string
				path string
			}{
				{"albedo", doc.Albedo},
				{"normal", doc.Normal},
				{"roughness", doc.Roughness},
				{"ao", doc.AO},
				{"height", doc.Height},
			}
			for _, m := range maps {
				f, err := os.Open(m.path)
				if err != nil {
					t.Fatalf("open %s (%s): %v", m.name, m.path, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s (%s): %v", m.name, m.path, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", m.name, img.Bounds())
				}
				minV, maxV := tmdgdChannelRange(img)
				if int(maxV)-int(minV) < 12 {
					t.Fatalf("style %s %s map appears flat: min=%d max=%d", style, m.name, minV, maxV)
				}
				if m.name == "albedo" {
					albedoPix[style] = tmdgdImageBytes(img)
					if len(albedoPix[style]) == 0 {
						t.Fatalf("style %s: empty albedo bytes", style)
					}
				}
			}
		})
	}

	if bytes.Equal(albedoPix["wheel-ruts"], albedoPix["trench"]) {
		t.Fatal("expected wheel-ruts and trench styles to produce distinct albedo maps")
	}
	if bytes.Equal(albedoPix["wheel-ruts"], albedoPix["marsh"]) {
		t.Fatal("expected wheel-ruts and marsh styles to produce distinct albedo maps")
	}
	if bytes.Equal(albedoPix["trench"], albedoPix["marsh"]) {
		t.Fatal("expected trench and marsh styles to produce distinct albedo maps")
	}
}

func TestTexMuddyGroundSeamlessTileability(t *testing.T) {
	for _, style := range tmdgdStyles {
		t.Run(style, func(t *testing.T) {
			m := tmdgdSynthesize(tmdgdOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 2,
				Wear:   0.5,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			if diff := tmdgdSeamlessEdgeDiff(m.Normal); diff > 0.14 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, diff)
			}
			if diff := tmdgdSeamlessEdgeDiff(m.Roughness); diff > 0.10 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.10", style, diff)
			}
			if diff := tmdgdSeamlessEdgeDiff(m.AO); diff > 0.10 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.10", style, diff)
			}
			if diff := tmdgdSeamlessEdgeDiff(m.Height); diff > 0.08 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.08", style, diff)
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

func TestTexMuddyGroundDeterminismAndSeedVariation(t *testing.T) {
	opts := tmdgdOptions{
		Width:  64,
		Height: 64,
		Style:  "trench",
		Repeat: 2,
		Wear:   0.6,
		Seed:   777,
	}
	m1 := tmdgdSynthesize(opts)
	m2 := tmdgdSynthesize(opts)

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
	m3 := tmdgdSynthesize(optsDiff)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo")
	}
	if bytes.Equal(m1.Height.Pix, m3.Height.Pix) {
		t.Fatal("expected different seed to produce different height")
	}
}

func TestTexMuddyGroundTintsAndWear(t *testing.T) {
	base := tmdgdSynthesize(tmdgdOptions{
		Width:  64,
		Height: 64,
		Style:  "wheel-ruts",
		Repeat: 2,
		Wear:   0.5,
		Seed:   42,
	})

	for _, tint := range append(append([]string{}, tmdgdNamedTints...), "#994422", "#364") {
		norm, rgb, ok, err := tmdgdParseTint(tint)
		if err != nil || !ok {
			t.Fatalf("tmdgdParseTint(%q) failed: ok=%v err=%v", tint, ok, err)
		}
		m := tmdgdSynthesize(tmdgdOptions{
			Width:   64,
			Height:  64,
			Style:   "wheel-ruts",
			Repeat:  2,
			Tint:    norm,
			TintRGB: rgb,
			HasTint: true,
			Wear:    0.5,
			Seed:    42,
		})
		if bytes.Equal(base.Albedo.Pix, m.Albedo.Pix) {
			t.Fatalf("expected tint %q to modify albedo", tint)
		}
	}

	dryWear := tmdgdSynthesize(tmdgdOptions{Width: 64, Height: 64, Style: "wheel-ruts", Repeat: 2, Wear: 0.1, Seed: 42})
	wetWear := tmdgdSynthesize(tmdgdOptions{Width: 64, Height: 64, Style: "wheel-ruts", Repeat: 2, Wear: 0.9, Seed: 42})
	if wetWear.PuddleCoverage <= dryWear.PuddleCoverage+0.05 {
		t.Fatalf("expected high wear puddle coverage (%.4f) > low wear (%.4f)", wetWear.PuddleCoverage, dryWear.PuddleCoverage)
	}
	if wetWear.MeanRoughness >= dryWear.MeanRoughness-0.05 {
		t.Fatalf("expected high wear roughness (%.4f) < low wear roughness (%.4f)", wetWear.MeanRoughness, dryWear.MeanRoughness)
	}
}

func TestTexMuddyGroundOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "mudmaps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "mud",
		"-o", outDir,
		"-mode", "marsh",
		"-size", "32",
		"-repeat", "2",
		"-tint", "silt",
		"-wear", "0.65",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mode=marsh") || !strings.Contains(stdout.String(), "tint=silt") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// The .png path of the albedo.
	pngPath := filepath.Join(dir, "trail.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "mud", "-mode", "wheel-ruts",
		"-o", pngPath,
		"-size", "32",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	for _, suffix := range []string{".png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		p := filepath.Join(dir, "trail"+suffix)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected %s in prefix output: %v", p, err)
		}
	}
}

func TestTexMuddyGroundValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad")

	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "mud", "-mode", "wheel-ruts"}},
		{"positional arg", []string{"gen", "tex", "mud", "-mode", "wheel-ruts", "-o", out, "extra"}},
		{"invalid style", []string{"gen", "tex", "mud", "-o", out, "-mode", "lava"}},
		{"size too small", []string{"gen", "tex", "mud", "-mode", "wheel-ruts", "-o", out, "-size", "8"}},
		{"size too large", []string{"gen", "tex", "mud", "-mode", "wheel-ruts", "-o", out, "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "mud", "-mode", "wheel-ruts", "-o", out, "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "mud", "-mode", "wheel-ruts", "-o", out, "-repeat", "32"}},
		{"wear negative", []string{"gen", "tex", "mud", "-mode", "wheel-ruts", "-o", out, "-wear", "-0.1"}},
		{"wear over one", []string{"gen", "tex", "mud", "-mode", "wheel-ruts", "-o", out, "-wear", "1.5"}},
		{"invalid tint name", []string{"gen", "tex", "mud", "-mode", "wheel-ruts", "-o", out, "-tint", "neonpink"}},
		{"invalid tint hex", []string{"gen", "tex", "mud", "-mode", "wheel-ruts", "-o", out, "-tint", "#12345"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
