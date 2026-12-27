package texca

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

func TestTexCarpetPersianAllStylesAndMaps(t *testing.T) {
	baseDir := t.TempDir()

	styles := []struct {
		name         string
		repeat       string
		wear         string
		wantRoughMin float64
		wantRoughMax float64
	}{
		{
			name:         "medallion",
			repeat:       "2",
			wear:         "0.18",
			wantRoughMin: 0.72,
			wantRoughMax: 0.98,
		},
		{
			name:         "kilim",
			repeat:       "2",
			wear:         "0.15",
			wantRoughMin: 0.72,
			wantRoughMax: 0.98,
		},
		{
			name:         "royal-runner",
			repeat:       "2",
			wear:         "0.20",
			wantRoughMin: 0.62,
			wantRoughMax: 0.95,
		},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outDir := filepath.Join(baseDir, tc.name)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "carpet",
				"-o", outDir,
				"-pattern", tc.name,
				"-size", "64",
				"-repeat", tc.repeat,
				"-wear", tc.wear,
				"-seed", "101",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen tex carpet %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc tcrppResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tc.name ||
				doc.Size != 64 || doc.Repeat != 2 || doc.Seed != 101 || doc.OutDir != outDir {
				t.Fatalf("unexpected doc: %+v", doc)
			}

			wantPaths := []string{
				filepath.Join(outDir, "albedo.png"),
				filepath.Join(outDir, "normal.png"),
				filepath.Join(outDir, "roughness.png"),
				filepath.Join(outDir, "ao.png"),
				filepath.Join(outDir, "height.png"),
			}
			gotPaths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for i := range wantPaths {
				if gotPaths[i] != wantPaths[i] {
					t.Fatalf("%s path[%d]=%q, want %q", tc.name, i, gotPaths[i], wantPaths[i])
				}
			}

			if doc.MeanRoughness < tc.wantRoughMin || doc.MeanRoughness > tc.wantRoughMax {
				t.Fatalf("%s mean roughness %.4f out of [%g, %g]", tc.name, doc.MeanRoughness, tc.wantRoughMin, tc.wantRoughMax)
			}
			if doc.MeanHeight <= 0.1 || doc.MeanHeight >= 0.95 {
				t.Fatalf("%s unexpected mean height %.4f", tc.name, doc.MeanHeight)
			}
			if doc.MeanAO <= 0.2 || doc.MeanAO >= 0.99 {
				t.Fatalf("%s unexpected mean ao %.4f", tc.name, doc.MeanAO)
			}
			if doc.ContrastStdDev <= 0.03 {
				t.Fatalf("%s contrast too flat: %.4f", tc.name, doc.ContrastStdDev)
			}

			// Verify all 5 PNGs exist and have exact 64x64 dimensions.
			for _, p := range wantPaths {
				img := tcrppReadNRGBA(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s unexpected bounds %v", p, img.Bounds())
				}
			}

			// Verify grayscale maps have R==G==B and A==255.
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := tcrppReadNRGBA(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] || img.Pix[i+3] != 255 {
						t.Fatalf("%s non-grayscale pixel (%d,%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3])
					}
				}
			}

			// Verify tangent-space normal map points upward (+Z >= 0) and is non-flat.
			nImg := tcrppReadNRGBA(t, doc.Normal)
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
		})
	}
}

func TestTexCarpetPersianSeamlessPeriodicity(t *testing.T) {
	for _, style := range []tcrppStyle{tcrppStyleMedallion, tcrppStyleKilim, tcrppStyleRunner} {
		for _, rep := range []int{1, 2, 3} {
			opts := tcrppOptions{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: rep,
				Wear:   0.25,
				Seed:   77,
			}
			for _, uv := range [][2]float64{{0.0, 0.25}, {0.37, 0.0}, {0.13, 0.89}, {0.5, 0.5}} {
				a := tcrppEvalStyle(uv[0], uv[1], opts)
				b := tcrppEvalStyle(uv[0]+1.0, uv[1], opts)
				c := tcrppEvalStyle(uv[0], uv[1]+1.0, opts)
				tcrppAssertSampleClose(t, string(style)+"/u+1", a, b)
				tcrppAssertSampleClose(t, string(style)+"/v+1", a, c)
			}
		}
	}
}

func TestTexCarpetPersianDeterminism(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, run := range []struct {
		out  string
		seed string
	}{
		{dirA, "42"},
		{dirB, "42"},
		{dirC, "99"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "carpet", "-o", run.out, "-pattern", "medallion", "-size", "48", "-seed", run.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen tex carpet failed: %d %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), run.out) || !strings.Contains(stdout.String(), "pattern=medallion") {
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
		rawC, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(rawA, rawB) {
			t.Fatalf("%s: same seed produced non-identical PNG bytes", name)
		}
		if bytes.Equal(rawA, rawC) {
			t.Fatalf("%s: different seeds produced identical PNG bytes", name)
		}
	}
}

func TestTexCarpetPersianWearAndTintVariations(t *testing.T) {
	dir := t.TempDir()

	// Wear variation: wear=0.0 vs wear=0.85
	freshDir := filepath.Join(dir, "fresh")
	wornDir := filepath.Join(dir, "worn")
	freshDoc := tcrppRunJSON(t, []string{
		"gen", "tex", "carpet", "-o", freshDir, "-pattern", "royal-runner", "-size", "64", "-wear", "0.0", "-seed", "55", "-json",
	})
	wornDoc := tcrppRunJSON(t, []string{
		"gen", "tex", "carpet", "-o", wornDir, "-pattern", "royal-runner", "-size", "64", "-wear", "0.85", "-seed", "55", "-json",
	})
	if wornDoc.MeanRoughness <= freshDoc.MeanRoughness {
		t.Fatalf("expected higher wear to increase roughness: fresh=%.4f worn=%.4f", freshDoc.MeanRoughness, wornDoc.MeanRoughness)
	}
	if wornDoc.MeanLuminance <= freshDoc.MeanLuminance {
		t.Fatalf("expected dusty wear to lighten dark burgundy royal-runner: fresh=%.4f worn=%.4f", freshDoc.MeanLuminance, wornDoc.MeanLuminance)
	}

	// Tint variation: default madder-red medallion vs emerald green tint #1E6B42
	defDir := filepath.Join(dir, "default")
	tintDir := filepath.Join(dir, "tinted")
	tcrppRunJSON(t, []string{
		"gen", "tex", "carpet", "-o", defDir, "-pattern", "medallion", "-size", "64", "-seed", "42", "-json",
	})
	tintDoc := tcrppRunJSON(t, []string{
		"gen", "tex", "carpet", "-o", tintDir, "-pattern", "medallion", "-size", "64", "-tint", "#1E6B42", "-seed", "42", "-json",
	})
	if tintDoc.Tint != "#1E6B42" {
		t.Fatalf("expected normalized tint #1E6B42, got %q", tintDoc.Tint)
	}

	defImg := tcrppReadNRGBA(t, filepath.Join(defDir, "albedo.png"))
	tintImg := tcrppReadNRGBA(t, filepath.Join(tintDir, "albedo.png"))
	defR, defG := tcrppMeanRG(defImg)
	tintR, tintG := tcrppMeanRG(tintImg)
	if tintG <= defG || tintR >= defR {
		t.Fatalf("expected green tint to increase mean G and decrease mean R: default=(R=%.2f,G=%.2f) tinted=(R=%.2f,G=%.2f)", defR, defG, tintR, tintG)
	}
}

func TestTexCarpetPersianUsageErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "err")

	cases := [][]string{
		{"gen", "tex", "carpet", "-pattern", "medallion"},
		{"gen", "tex", "carpet", "-pattern", "medallion", "extra-arg", "-o", out},
		{"gen", "tex", "carpet", "-o", out, "-pattern", "unknown"},
		{"gen", "tex", "carpet", "-pattern", "medallion", "-o", out, "-size", "8"},
		{"gen", "tex", "carpet", "-pattern", "medallion", "-o", out, "-size", "8192"},
		{"gen", "tex", "carpet", "-pattern", "medallion", "-o", out, "-repeat", "0"},
		{"gen", "tex", "carpet", "-pattern", "medallion", "-o", out, "-repeat", "32"},
		{"gen", "tex", "carpet", "-pattern", "medallion", "-o", out, "-wear", "-0.1"},
		{"gen", "tex", "carpet", "-pattern", "medallion", "-o", out, "-wear", "1.5"},
		{"gen", "tex", "carpet", "-pattern", "medallion", "-o", out, "-tint", "not-a-color"},
		{"gen", "tex", "carpet", "-pattern", "medallion", "-o", out, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tcrppRunJSON(t *testing.T, args []string) tcrppResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("args %v failed with exit %d: stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc tcrppResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	return doc
}

func tcrppReadNRGBA(t *testing.T, path string) *image.NRGBA {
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
	nrgba, ok := img.(*image.NRGBA)
	if !ok {
		b := img.Bounds()
		nrgba = image.NewNRGBA(b)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				nrgba.Set(x, y, img.At(x, y))
			}
		}
	}
	return nrgba
}

func tcrppMeanRG(img *image.NRGBA) (float64, float64) {
	var sumR, sumG float64
	n := float64(len(img.Pix) / 4)
	for i := 0; i < len(img.Pix); i += 4 {
		sumR += float64(img.Pix[i])
		sumG += float64(img.Pix[i+1])
	}
	return sumR / n, sumG / n
}

func tcrppAssertSampleClose(t *testing.T, label string, a, b tcrppSample) {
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
