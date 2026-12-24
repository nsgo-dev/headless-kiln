package text

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexTatamiWeaveAllStylesAndMaps(t *testing.T) {
	baseDir := t.TempDir()

	styles := []struct {
		name         string
		wantRoughMin float64
		wantRoughMax float64
		wantLumMin   float64
		wantLumMax   float64
	}{
		{
			name:         "fresh",
			wantRoughMin: 0.45,
			wantRoughMax: 0.85,
			wantLumMin:   0.30,
			wantLumMax:   0.75,
		},
		{
			name:         "aged",
			wantRoughMin: 0.45,
			wantRoughMax: 0.85,
			wantLumMin:   0.30,
			wantLumMax:   0.75,
		},
		{
			name:         "ryukyu",
			wantRoughMin: 0.45,
			wantRoughMax: 0.85,
			wantLumMin:   0.35,
			wantLumMax:   0.80,
		},
	}

	styleMeanRGB := map[string][3]float64{}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outDir := filepath.Join(baseDir, tc.name)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "tatami", "-style", "weave-fresh",
				"-o", outDir,
				"-style", "weave-" + tc.name,
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.25",
				"-seed", "101",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen tex tatami weave %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc tttmwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tc.name ||
				doc.Size != 64 || doc.Repeat != 2 || doc.Seed != 101 || doc.OutDir != outDir {
				t.Fatalf("unexpected doc: %+v", doc)
			}

			wantAlbedo := filepath.Join(outDir, "albedo.png")
			wantNormal := filepath.Join(outDir, "normal.png")
			wantRough := filepath.Join(outDir, "roughness.png")
			wantAO := filepath.Join(outDir, "ao.png")
			wantHeight := filepath.Join(outDir, "height.png")

			if doc.Albedo != wantAlbedo || doc.Normal != wantNormal ||
				doc.Roughness != wantRough || doc.AO != wantAO || doc.Height != wantHeight {
				t.Fatalf("unexpected output paths: %+v", doc)
			}

			if doc.MeanRoughness < tc.wantRoughMin || doc.MeanRoughness > tc.wantRoughMax {
				t.Fatalf("%s mean roughness %.4f out of [%g, %g]", tc.name, doc.MeanRoughness, tc.wantRoughMin, tc.wantRoughMax)
			}
			if doc.MeanLuminance < tc.wantLumMin || doc.MeanLuminance > tc.wantLumMax {
				t.Fatalf("%s mean luminance %.4f out of [%g, %g]", tc.name, doc.MeanLuminance, tc.wantLumMin, tc.wantLumMax)
			}
			if doc.MeanHeight <= 0.15 || doc.MeanHeight >= 0.95 {
				t.Fatalf("%s unexpected mean height %.4f", tc.name, doc.MeanHeight)
			}
			if doc.MeanAO <= 0.30 || doc.MeanAO >= 0.99 {
				t.Fatalf("%s unexpected mean ao %.4f", tc.name, doc.MeanAO)
			}

			for _, p := range []string{wantAlbedo, wantNormal, wantRough, wantAO, wantHeight} {
				img := clikittest.ReadNRGBA(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s unexpected bounds %v", p, img.Bounds())
				}
			}

			// Verify grayscale maps have R==G==B and A==255.
			for _, p := range []string{wantRough, wantAO, wantHeight} {
				img := clikittest.ReadNRGBA(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] || img.Pix[i+3] != 255 {
						t.Fatalf("%s non-grayscale pixel (%d,%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3])
					}
				}
			}

			// Verify tangent-space normal map points upward (+Z > 0) and has non-trivial relief.
			nImg := clikittest.ReadNRGBA(t, wantNormal)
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

			styleMeanRGB[tc.name] = tttmwMeanRGB(clikittest.ReadNRGBA(t, wantAlbedo))
		})
	}

	// Verify fresh is greener than aged, and aged is warmer (higher R-G) than fresh.
	freshRGB := styleMeanRGB["fresh"]
	agedRGB := styleMeanRGB["aged"]
	if !(agedRGB[0]-agedRGB[1] > freshRGB[0]-freshRGB[1]+0.04) {
		t.Fatalf("expected aged tatami to be warmer golden-straw than fresh sage-green: fresh=%v aged=%v", freshRGB, agedRGB)
	}
}

func TestTexTatamiWeaveToroidalPeriodicity(t *testing.T) {
	for _, style := range []tttmwStyle{tttmwStyleFresh, tttmwStyleAged, tttmwStyleRyukyu} {
		for _, repeat := range []int{1, 2, 3} {
			opts := tttmwOptions{
				Width:  64,
				Height: 64,
				Style:  style,
				Repeat: repeat,
				Wear:   0.35,
				Seed:   77,
			}
			for _, uv := range [][2]float64{{0.0, 0.25}, {0.37, 0.0}, {0.13, 0.89}, {0.5, 0.5}} {
				a := tttmwEvalSample(uv[0], uv[1], opts)
				b := tttmwEvalSample(uv[0]+1.0, uv[1], opts)
				c := tttmwEvalSample(uv[0], uv[1]+1.0, opts)
				tttmwAssertSampleClose(t, string(style)+"/u+1", a, b)
				tttmwAssertSampleClose(t, string(style)+"/v+1", a, c)
			}
		}
	}
}

func TestTexTatamiWeaveDeterminismAndSeed(t *testing.T) {
	baseDir := t.TempDir()
	dirA := filepath.Join(baseDir, "a")
	dirB := filepath.Join(baseDir, "b")
	dirC := filepath.Join(baseDir, "c")

	for _, tc := range []struct {
		dir  string
		seed string
	}{
		{dirA, "42"},
		{dirB, "42"},
		{dirC, "99"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "tatami", "-style", "weave-fresh",
			"-o", tc.dir,
			"-style", "weave-aged",
			"-size", "48",
			"-repeat", "2",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("gen tex tatami weave failed: %d %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), tc.dir) || !strings.Contains(stdout.String(), "style=weave-aged") {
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

func TestTexTatamiWeaveWearAndTintVariations(t *testing.T) {
	baseDir := t.TempDir()
	dirLowWear := filepath.Join(baseDir, "wear_low")
	dirHighWear := filepath.Join(baseDir, "wear_high")
	dirTinted := filepath.Join(baseDir, "tinted")

	run := func(extra ...string) tttmwResult {
		args := append([]string{"gen", "tex", "tatami", "-style", "weave-fresh", "-size", "64", "-repeat", "2", "-seed", "55", "-json"}, extra...)
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %v failed: %d %s", args, code, stderr.String())
		}
		var doc tttmwResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return doc
	}

	lowDoc := run("-o", dirLowWear, "-style", "weave-aged", "-wear", "0.0")
	highDoc := run("-o", dirHighWear, "-style", "weave-aged", "-wear", "0.95")
	tintDoc := run("-o", dirTinted, "-style", "weave-ryukyu", "-tint", "#c87050")

	rawLow, err := os.ReadFile(lowDoc.Albedo)
	if err != nil {
		t.Fatal(err)
	}
	rawHigh, err := os.ReadFile(highDoc.Albedo)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(rawLow, rawHigh) {
		t.Fatal("wear=0.0 and wear=0.95 produced identical albedo output")
	}

	if tintDoc.Tint != "#c87050" {
		t.Fatalf("expected normalized tint #c87050, got %q", tintDoc.Tint)
	}
	tintRGB := tttmwMeanRGB(clikittest.ReadNRGBA(t, tintDoc.Albedo))
	if !(tintRGB[0] > tintRGB[1] && tintRGB[0] > tintRGB[2]) {
		t.Fatalf("expected warm terracotta tint #c87050 to make R dominant, got %v", tintRGB)
	}
}

func TestTexTatamiWeaveUsageErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "err")

	cases := [][]string{
		{"gen", "tex", "tatami", "-style", "weave-fresh"},
		{"gen", "tex", "tatami", "-style", "weave-fresh", "extra-arg", "-o", out},
		{"gen", "tex", "tatami", "-style", "weave-fresh", "-o", out, "-style", "unknown"},
		{"gen", "tex", "tatami", "-style", "weave-fresh", "-o", out, "-size", "8"},
		{"gen", "tex", "tatami", "-style", "weave-fresh", "-o", out, "-size", "8192"},
		{"gen", "tex", "tatami", "-style", "weave-fresh", "-o", out, "-repeat", "0"},
		{"gen", "tex", "tatami", "-style", "weave-fresh", "-o", out, "-repeat", "32"},
		{"gen", "tex", "tatami", "-style", "weave-fresh", "-o", out, "-wear", "-0.1"},
		{"gen", "tex", "tatami", "-style", "weave-fresh", "-o", out, "-wear", "1.5"},
		{"gen", "tex", "tatami", "-style", "weave-fresh", "-o", out, "-tint", "#xyz"},
		{"gen", "tex", "tatami", "-style", "weave-fresh", "-o", out, "-tint", "12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tttmwMeanRGB(img *image.NRGBA) [3]float64 {
	var r, g, b float64
	n := len(img.Pix) / 4
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i]) / 255.0
		g += float64(img.Pix[i+1]) / 255.0
		b += float64(img.Pix[i+2]) / 255.0
	}
	inv := 1.0 / float64(n)
	return [3]float64{r * inv, g * inv, b * inv}
}

func tttmwAssertSampleClose(t *testing.T, label string, a, b tttmwSample) {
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
