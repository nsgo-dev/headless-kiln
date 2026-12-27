package texh

import (
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
)

func TestTexTweedWoolAllStylesAndMaps(t *testing.T) {
	baseDir := t.TempDir()

	styles := []struct {
		name         string
		wantRoughMin float64
		wantRoughMax float64
		wantLumMin   float64
		wantLumMax   float64
		repeat       string
		wear         string
	}{
		{
			name:         "harris-tweed",
			wantRoughMin: 0.78,
			wantRoughMax: 0.98,
			wantLumMin:   0.20,
			wantLumMax:   0.75,
			repeat:       "4",
			wear:         "0.2",
		},
		{
			name:         "wool-suiting",
			wantRoughMin: 0.65,
			wantRoughMax: 0.92,
			wantLumMin:   0.25,
			wantLumMax:   0.75,
			repeat:       "4",
			wear:         "0.15",
		},
		{
			name:         "highland-wool",
			wantRoughMin: 0.75,
			wantRoughMax: 0.96,
			wantLumMin:   0.08,
			wantLumMax:   0.55,
			repeat:       "3",
			wear:         "0.2",
		},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outDir := filepath.Join(baseDir, tc.name)

			var stdout, stderr bytes.Buffer
			code := runTweed([]string{
				"gen", "tex", "tweedwool",
				"-o", outDir,
				"-style", tc.name,
				"-size", "64",
				"-repeat", tc.repeat,
				"-wear", tc.wear,
				"-seed", "101",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen tex tweedwool %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc ttwdwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tc.name || doc.Size != 64 || doc.Seed != 101 {
				t.Fatalf("unexpected doc: %+v", doc)
			}

			wantAlbedo := filepath.Join(outDir, "albedo.png")
			wantNormal := filepath.Join(outDir, "normal.png")
			wantRough := filepath.Join(outDir, "roughness.png")
			wantAO := filepath.Join(outDir, "ao.png")
			wantHeight := filepath.Join(outDir, "height.png")
			if doc.Albedo != wantAlbedo || doc.Normal != wantNormal ||
				doc.Roughness != wantRough || doc.AO != wantAO || doc.Height != wantHeight {
				t.Fatalf("unexpected map paths: %+v", doc)
			}

			if doc.MeanRoughness < tc.wantRoughMin || doc.MeanRoughness > tc.wantRoughMax {
				t.Fatalf("%s mean roughness %.4f out of [%g, %g]", tc.name, doc.MeanRoughness, tc.wantRoughMin, tc.wantRoughMax)
			}
			if doc.MeanLuminance < tc.wantLumMin || doc.MeanLuminance > tc.wantLumMax {
				t.Fatalf("%s mean luminance %.4f out of [%g, %g]", tc.name, doc.MeanLuminance, tc.wantLumMin, tc.wantLumMax)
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
		})
	}
}

func TestTexTweedWoolExactToroidalPeriodicity(t *testing.T) {
	for _, style := range []ttwdwStyle{ttwdwStyleHerringbone, ttwdwStyleHoundstooth, ttwdwStyleTartan} {
		for _, rep := range []int{1, 2, 4} {
			opts := ttwdwOptions{
				Width:  64,
				Height: 64,
				Style:  style,
				Repeat: rep,
				Wear:   0.3,
				Seed:   77,
			}
			for _, uv := range [][2]float64{{0.0, 0.25}, {0.37, 0.0}, {0.13, 0.89}, {0.5, 0.5}} {
				a := ttwdwEvalSample(uv[0], uv[1], opts)
				b := ttwdwEvalSample(uv[0]+1.0, uv[1], opts)
				c := ttwdwEvalSample(uv[0], uv[1]+1.0, opts)
				ttwdwAssertSampleClose(t, string(style)+"/u+1", a, b)
				ttwdwAssertSampleClose(t, string(style)+"/v+1", a, c)
			}
		}
	}
}

func TestTexTweedWoolDeterminismAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a")
	outB := filepath.Join(dir, "b")
	outC := filepath.Join(dir, "c")

	for _, pair := range []struct {
		out  string
		seed string
	}{
		{outA, "42"},
		{outB, "42"},
		{outC, "99"},
	} {
		var stdout, stderr bytes.Buffer
		if code := runTweed([]string{
			"gen", "tex", "tweedwool", "-o", pair.out, "-style", "harris-tweed", "-size", "48", "-seed", pair.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen tex tweedwool failed: %d %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), pair.out) || !strings.Contains(stdout.String(), "style=harris-tweed") {
			t.Fatalf("unexpected text stdout: %q", stdout.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		rawA, err := os.ReadFile(filepath.Join(outA, name))
		if err != nil {
			t.Fatal(err)
		}
		rawB, err := os.ReadFile(filepath.Join(outB, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(rawA, rawB) {
			t.Fatalf("%s: same seed produced non-identical PNG bytes", name)
		}
	}

	albedoA, err := os.ReadFile(filepath.Join(outA, "albedo.png"))
	if err != nil {
		t.Fatal(err)
	}
	albedoC, err := os.ReadFile(filepath.Join(outC, "albedo.png"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(albedoA, albedoC) {
		t.Fatal("different seeds produced identical albedo.png bytes")
	}
}

func TestTexTweedWoolWearAndTintVariations(t *testing.T) {
	dir := t.TempDir()

	// Wear variation: wear=0 vs wear=0.95 should measurably alter albedo & roughness.
	outFresh := filepath.Join(dir, "fresh")
	outWorn := filepath.Join(dir, "worn")
	docFresh := ttwdwRunJSON(t, []string{
		"gen", "tex", "tweedwool", "-o", outFresh, "-style", "wool-suiting", "-size", "48", "-wear", "0.0", "-seed", "17", "-json",
	})
	docWorn := ttwdwRunJSON(t, []string{
		"gen", "tex", "tweedwool", "-o", outWorn, "-style", "wool-suiting", "-size", "48", "-wear", "0.95", "-seed", "17", "-json",
	})
	if math.Abs(docFresh.MeanRoughness-docWorn.MeanRoughness) < 0.005 {
		t.Fatalf("expected wear to change mean roughness: fresh=%.4f worn=%.4f", docFresh.MeanRoughness, docWorn.MeanRoughness)
	}
	freshBytes, _ := os.ReadFile(filepath.Join(outFresh, "albedo.png"))
	wornBytes, _ := os.ReadFile(filepath.Join(outWorn, "albedo.png"))
	if bytes.Equal(freshBytes, wornBytes) {
		t.Fatal("expected wear=0.0 and wear=0.95 to produce distinct albedo.png")
	}

	// Tint override variation: #b8322a vs untinted and shorthand #369.
	outBase := filepath.Join(dir, "tartan_base")
	outRed := filepath.Join(dir, "tartan_red")
	outShort := filepath.Join(dir, "tartan_short")
	_ = ttwdwRunJSON(t, []string{
		"gen", "tex", "tweedwool", "-o", outBase, "-style", "highland-wool", "-size", "48", "-seed", "21", "-json",
	})
	docRed := ttwdwRunJSON(t, []string{
		"gen", "tex", "tweedwool", "-o", outRed, "-style", "highland-wool", "-size", "48", "-tint", "#B8322A", "-seed", "21", "-json",
	})
	docShort := ttwdwRunJSON(t, []string{
		"gen", "tex", "tweedwool", "-o", outShort, "-style", "highland-wool", "-size", "48", "-tint", "369", "-seed", "21", "-json",
	})
	if docRed.Tint != "#b8322a" {
		t.Fatalf("expected normalized tint #b8322a, got %q", docRed.Tint)
	}
	if docShort.Tint != "#336699" {
		t.Fatalf("expected normalized shorthand tint #336699, got %q", docShort.Tint)
	}
	baseBytes, _ := os.ReadFile(filepath.Join(outBase, "albedo.png"))
	redBytes, _ := os.ReadFile(filepath.Join(outRed, "albedo.png"))
	if bytes.Equal(baseBytes, redBytes) {
		t.Fatal("expected -tint to alter albedo.png")
	}
	if docRed.ContrastStdDev <= 0.02 {
		t.Fatalf("tinted texture contrast too flat: %.4f", docRed.ContrastStdDev)
	}
}

func TestTexTweedWoolUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err")

	cases := [][]string{
		{"gen", "tex", "tweedwool"},
		{"gen", "tex", "tweedwool", "extra-arg", "-o", out},
		{"gen", "tex", "tweedwool", "-style", "plaid", "-o", out},
		{"gen", "tex", "tweedwool", "-size", "8", "-o", out},
		{"gen", "tex", "tweedwool", "-size", "8192", "-o", out},
		{"gen", "tex", "tweedwool", "-repeat", "0", "-o", out},
		{"gen", "tex", "tweedwool", "-repeat", "64", "-o", out},
		{"gen", "tex", "tweedwool", "-wear", "-0.1", "-o", out},
		{"gen", "tex", "tweedwool", "-wear", "1.5", "-o", out},
		{"gen", "tex", "tweedwool", "-tint", "not-a-color", "-o", out},
		{"gen", "tex", "tweedwool", "-tint", "#12345", "-o", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := runTweed(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func ttwdwRunJSON(t *testing.T, args []string) ttwdwResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runTweed(args, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("args %v failed with exit %d: stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc ttwdwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	return doc
}

func ttwdwAssertSampleClose(t *testing.T, label string, a, b ttwdwSample) {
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

// runTweed runs the three weaves as one generator, kiln gen tex tweedwool, which is what they were.
func runTweed(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return clikit.Run([]*clikit.Command{{Name: "textweedwool", Out: clikit.OutMaps, Define: func(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
		return ttwdwDefine(a, fs, "tweedwool", ttwdwStyleHerringbone, ttwdwStyleHoundstooth, ttwdwStyleTartan)
	}}}, args, stdin, stdout, stderr)
}
