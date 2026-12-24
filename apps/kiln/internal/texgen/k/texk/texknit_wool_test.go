package texk

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexKnitWoolAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		wantRoughMin float64
		wantRoughMax float64
		wantLumMin   float64
		wantLumMax   float64
	}{
		{
			name:         "cable",
			wantRoughMin: 0.78,
			wantRoughMax: 0.98,
			wantLumMin:   0.45,
			wantLumMax:   0.92,
		},
		{
			name:         "ribbed",
			wantRoughMin: 0.76,
			wantRoughMax: 0.98,
			wantLumMin:   0.08,
			wantLumMax:   0.42,
		},
		{
			name:         "nordic",
			wantRoughMin: 0.78,
			wantRoughMax: 0.98,
			wantLumMin:   0.20,
			wantLumMax:   0.70,
		},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outDir := filepath.Join(dir, tc.name)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "knit", "-style", "aran-cable",
				"-o", outDir,
				"-style", tknwlValue(tc.name),
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.2",
				"-seed", "101",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen tex knit wool %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc tknwlResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tc.name ||
				doc.Size != 64 || doc.Repeat != 2 || doc.Seed != 101 {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.OutDir != outDir ||
				doc.Albedo != filepath.Join(outDir, "albedo.png") ||
				doc.Normal != filepath.Join(outDir, "normal.png") ||
				doc.Roughness != filepath.Join(outDir, "roughness.png") ||
				doc.AO != filepath.Join(outDir, "ao.png") ||
				doc.Height != filepath.Join(outDir, "height.png") {
				t.Fatalf("unexpected output paths: %+v", doc)
			}

			if doc.MeanRoughness < tc.wantRoughMin || doc.MeanRoughness > tc.wantRoughMax {
				t.Fatalf("%s mean roughness %.4f out of [%g, %g]", tc.name, doc.MeanRoughness, tc.wantRoughMin, tc.wantRoughMax)
			}
			if doc.MeanLuminance < tc.wantLumMin || doc.MeanLuminance > tc.wantLumMax {
				t.Fatalf("%s mean luminance %.4f out of [%g, %g]", tc.name, doc.MeanLuminance, tc.wantLumMin, tc.wantLumMax)
			}
			if doc.MeanHeight <= 0.15 || doc.MeanHeight >= 0.92 {
				t.Fatalf("%s unexpected mean height %.4f", tc.name, doc.MeanHeight)
			}
			if doc.MeanAO <= 0.20 || doc.MeanAO >= 0.98 {
				t.Fatalf("%s unexpected mean ao %.4f", tc.name, doc.MeanAO)
			}
			if doc.ContrastStdDev <= 0.03 {
				t.Fatalf("%s contrast too flat: %.4f", tc.name, doc.ContrastStdDev)
			}

			allMaps := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range allMaps {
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
					t.Fatalf("%s unexpected bounds %v", p, img.Bounds())
				}
			}

			// Verify grayscale maps have R==G==B and A==255.
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := clikittest.ReadNRGBA(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] || img.Pix[i+3] != 255 {
						t.Fatalf("%s non-grayscale pixel (%d,%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3])
					}
				}
			}

			// Verify tangent-space normal map points outward (+Z >= 0) and has relief.
			nImg := clikittest.ReadNRGBA(t, doc.Normal)
			nonFlat := 0
			for i := 0; i < len(nImg.Pix); i += 4 {
				if nImg.Pix[i+2] < 128 {
					t.Fatalf("%s normal Z < 0 (blue=%d)", tc.name, nImg.Pix[i+2])
				}
				if nImg.Pix[i] != 128 || nImg.Pix[i+1] != 128 {
					nonFlat++
				}
			}
			if nonFlat == 0 {
				t.Fatalf("%s normal map is completely flat", tc.name)
			}

			// Verify style-specific color balance on default palettes.
			aImg := clikittest.ReadNRGBA(t, doc.Albedo)
			meanR, meanG, meanB := tknwlMeanRGB(aImg.Pix)
			switch tc.name {
			case "cable":
				// Warm Aran cream: R >= G > B.
				if meanR < meanG || meanG <= meanB {
					t.Fatalf("cable expected warm cream R>=G>B, got R=%.3f G=%.3f B=%.3f", meanR, meanG, meanB)
				}
			case "ribbed":
				// Heather navy: B > G > R.
				if meanB <= meanG || meanG <= meanR {
					t.Fatalf("ribbed expected heather-navy B>G>R, got R=%.3f G=%.3f B=%.3f", meanR, meanG, meanB)
				}
			case "nordic":
				// Crimson-heavy Fair-Isle: R > G and R > B.
				if meanR <= meanG || meanR <= meanB {
					t.Fatalf("nordic expected crimson-dominant R>G,B, got R=%.3f G=%.3f B=%.3f", meanR, meanG, meanB)
				}
			}
		})
	}
}

func TestTexKnitWoolExactToroidalPeriodicity(t *testing.T) {
	for _, style := range []tknwlStyle{tknwlStyleCable, tknwlStyleRibbed, tknwlStyleNordic} {
		for _, rep := range []int{1, 2, 4} {
			opts := tknwlOptions{
				Width:  64,
				Height: 64,
				Style:  style,
				Repeat: rep,
				Wear:   0.25,
				Seed:   77,
			}
			for _, uv := range [][2]float64{{0.0, 0.25}, {0.37, 0.0}, {0.13, 0.89}, {0.5, 0.5}} {
				a := tknwlEvalStyle(uv[0], uv[1], opts)
				b := tknwlEvalStyle(uv[0]+1.0, uv[1], opts)
				c := tknwlEvalStyle(uv[0], uv[1]+1.0, opts)
				tknwlAssertSampleClose(t, string(style)+"/u+1", a, b)
				tknwlAssertSampleClose(t, string(style)+"/v+1", a, c)
			}
		}

		_, rep := tknwlSynthesize(tknwlOptions{
			Width:  128,
			Height: 128,
			Style:  style,
			Repeat: 2,
			Wear:   0.2,
			Seed:   42,
		})
		if rep.SeamlessEdgeDiff > 0.12 {
			t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.12", style, rep.SeamlessEdgeDiff)
		}
	}
}

func TestTexKnitWoolDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, run := range []struct {
		outDir string
		seed   string
	}{
		{dirA, "42"},
		{dirB, "42"},
		{dirC, "99"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "knit", "-style", "aran-cable",
			"-o", run.outDir,
			"-style", "aran-cable",
			"-size", "48",
			"-repeat", "2",
			"-seed", run.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen tex knit wool failed: %d %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), run.outDir) || !strings.Contains(stdout.String(), "style=aran-cable") {
			t.Fatalf("unexpected text stdout: %q", stdout.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		rawA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatal(err)
		}
		rawB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(rawA, rawB) {
			t.Fatalf("same seed produced non-identical %s bytes", name)
		}
	}

	albedoA, err := os.ReadFile(filepath.Join(dirA, "albedo.png"))
	if err != nil {
		t.Fatal(err)
	}
	albedoC, err := os.ReadFile(filepath.Join(dirC, "albedo.png"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(albedoA, albedoC) {
		t.Fatal("different seeds produced identical albedo.png bytes")
	}
}

func TestTexKnitWoolWearAndTintVariations(t *testing.T) {
	dir := t.TempDir()

	// Compare wear=0.0 vs wear=0.95 on ribbed style.
	mFresh, rFresh := tknwlSynthesize(tknwlOptions{
		Width:  64,
		Height: 64,
		Style:  tknwlStyleRibbed,
		Repeat: 2,
		Wear:   0.0,
		Seed:   42,
	})
	mWorn, rWorn := tknwlSynthesize(tknwlOptions{
		Width:  64,
		Height: 64,
		Style:  tknwlStyleRibbed,
		Repeat: 2,
		Wear:   0.95,
		Seed:   42,
	})
	if bytes.Equal(mFresh.albedo.Pix, mWorn.albedo.Pix) {
		t.Fatal("expected -wear to alter ribbed albedo")
	}
	if bytes.Equal(mFresh.height.Pix, mWorn.height.Pix) {
		t.Fatal("expected -wear to alter ribbed height (pilling)")
	}
	if rWorn.MeanLuminance <= rFresh.MeanLuminance {
		t.Fatalf("expected worn heather-navy luminance (%.4f) > fresh luminance (%.4f)", rWorn.MeanLuminance, rFresh.MeanLuminance)
	}

	// Verify 6-digit hex tint override on cable via CLI + JSON.
	outGreen := filepath.Join(dir, "green_cable")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "knit", "-style", "aran-cable",
		"-o", outGreen,
		"-style", "aran-cable",
		"-size", "48",
		"-repeat", "2",
		"-color1", "#2D8A4E",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("green tint failed: %d %s", code, stderr.String())
	}
	var doc tknwlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.Tint != "#2d8a4e" {
		t.Fatalf("expected normalized tint #2d8a4e, got %q", doc.Tint)
	}
	gImg := clikittest.ReadNRGBA(t, doc.Albedo)
	rMean, gMean, bMean := tknwlMeanRGB(gImg.Pix)
	if gMean <= rMean*1.2 || gMean <= bMean*1.15 {
		t.Fatalf("expected green tint G to dominate R/B, got R=%.3f G=%.3f B=%.3f", rMean, gMean, bMean)
	}

	// Verify 3-digit hex tint override on nordic style (replaces crimson field with teal).
	outTeal := filepath.Join(dir, "teal_nordic")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "knit", "-style", "aran-cable",
		"-o", outTeal,
		"-style", "fair-isle",
		"-size", "48",
		"-repeat", "2",
		"-color1", "#19a",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("3-digit tint failed: %d %s", code, stderr.String())
	}
	var docTeal tknwlResult
	if err := json.Unmarshal(stdout.Bytes(), &docTeal); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if docTeal.Tint != "#1199aa" {
		t.Fatalf("expected normalized tint #1199aa, got %q", docTeal.Tint)
	}
	tImg := clikittest.ReadNRGBA(t, docTeal.Albedo)
	tr, tg, tb := tknwlMeanRGB(tImg.Pix)
	if tb <= tr || tg <= tr {
		t.Fatalf("expected teal nordic tint B,G > R, got R=%.3f G=%.3f B=%.3f", tr, tg, tb)
	}
}

func TestTexKnitWoolNonSquare(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "wool")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "knit", "-style", "aran-cable", "-size", "64x32", "-o", outDir}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s", code, stderr.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		f, err := os.Open(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Width != 64 || cfg.Height != 32 {
			t.Errorf("%s is %dx%d, want 64x32", name, cfg.Width, cfg.Height)
		}
	}
}

func TestTexKnitWoolUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err")

	cases := [][]string{
		{"gen", "tex", "knit", "-style", "aran-cable"},
		{"gen", "tex", "knit", "-style", "aran-cable", "extra-arg", "-o", out},
		{"gen", "tex", "knit", "-style", "aran-cable", "-style", "unknown", "-o", out},
		{"gen", "tex", "knit", "-style", "aran-cable", "-size", "8", "-o", out},
		{"gen", "tex", "knit", "-style", "aran-cable", "-size", "8192", "-o", out},
		{"gen", "tex", "knit", "-style", "aran-cable", "-repeat", "0", "-o", out},
		{"gen", "tex", "knit", "-style", "aran-cable", "-repeat", "64", "-o", out},
		{"gen", "tex", "knit", "-style", "aran-cable", "-wear", "-0.1", "-o", out},
		{"gen", "tex", "knit", "-style", "aran-cable", "-wear", "1.5", "-o", out},
		{"gen", "tex", "knit", "-style", "aran-cable", "-color1", "notacolor", "-o", out},
		{"gen", "tex", "knit", "-style", "aran-cable", "-color1", "#12345", "-o", out},
		{"gen", "tex", "knit", "-style", "aran-cable", "-color1", "#gggggg", "-o", out},
		{"gen", "tex", "knit", "-style", "aran-cable", "-width", "64", "-o", out},
		{"gen", "tex", "knit", "-style", "aran-cable", "-mode", "height", "-o", out},
		{"gen", "tex", "knit", "-style", "aran-cable", "-out-mask", out + ".png", "-o", out},
		{"gen", "tex", "knit", "-style", "cable", "-repeat", "2", "-o", out + ".png"},
		{"gen", "tex", "knit", "-style", "rib", "-wear", "0.5", "-o", out + ".png"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tknwlMeanRGB(pix []uint8) (r, g, b float64) {
	n := float64(len(pix) / 4)
	if n == 0 {
		return 0, 0, 0
	}
	for i := 0; i < len(pix); i += 4 {
		r += float64(pix[i]) / 255.0
		g += float64(pix[i+1]) / 255.0
		b += float64(pix[i+2]) / 255.0
	}
	return r / n, g / n, b / n
}

func tknwlAssertSampleClose(t *testing.T, label string, a, b tknwlSample) {
	t.Helper()
	const eps = 1e-9
	if math.Abs(a.albedo.r-b.albedo.r) > eps ||
		math.Abs(a.albedo.g-b.albedo.g) > eps ||
		math.Abs(a.albedo.b-b.albedo.b) > eps ||
		math.Abs(a.height-b.height) > eps ||
		math.Abs(a.roughness-b.roughness) > eps ||
		math.Abs(a.creviceAO-b.creviceAO) > eps {
		t.Fatalf("%s periodicity mismatch: a=%+v b=%+v", label, a, b)
	}
}

// tknwlValue returns the gen tex knit -style value that draws knitwool's style name.
func tknwlValue(name string) string {
	for v, r := range tknwlStyleValues {
		if r == name {
			return v
		}
	}
	return ""
}
