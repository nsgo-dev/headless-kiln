package texbr

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexBraidAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		wantMetalMin float64
		wantMetalMax float64
		wantRoughMin float64
		wantRoughMax float64
		strands      string
		tightness    string
		wear         string
	}{
		{
			name:         "rope",
			wantMetalMin: 0.0,
			wantMetalMax: 0.01,
			wantRoughMin: 0.72,
			wantRoughMax: 0.98,
			strands:      "4",
			tightness:    "0.75",
			wear:         "0.25",
		},
		{
			name:         "wicker",
			wantMetalMin: 0.0,
			wantMetalMax: 0.01,
			wantRoughMin: 0.35,
			wantRoughMax: 0.80,
			strands:      "3",
			tightness:    "0.8",
			wear:         "0.2",
		},
		{
			name:         "wire",
			wantMetalMin: 0.60,
			wantMetalMax: 0.99,
			wantRoughMin: 0.20,
			wantRoughMax: 0.65,
			strands:      "5",
			tightness:    "0.78",
			wear:         "0.15",
		},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outAlbedo := filepath.Join(dir, tc.name+"_albedo.png")
			outNormal := filepath.Join(dir, tc.name+"_normal.png")
			outRough := filepath.Join(dir, tc.name+"_roughness.png")
			outMetal := filepath.Join(dir, tc.name+"_metallic.png")
			outHeight := filepath.Join(dir, tc.name+"_height.png")
			outAO := filepath.Join(dir, tc.name+"_ao.png")

			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "braid",
				"-style", tc.name,
				"-mode", "albedo",
				"-size", "64",
				"-strands", tc.strands,
				"-tightness", tc.tightness,
				"-wear", tc.wear,
				"-normal-strength", "3.0",
				"-seed", "101",
				"-o", outAlbedo,
				"-out-normal", outNormal,
				"-out-roughness", outRough,
				"-out-metallic", outMetal,
				"-out-height", outHeight,
				"-out-ao", outAO,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen tex braid %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc txbrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tc.name || doc.Mode != "albedo" ||
				doc.Width != 64 || doc.Height != 64 || doc.Seed != 101 {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Output != outAlbedo || doc.NormalOutput != outNormal ||
				doc.RoughnessOutput != outRough || doc.MetallicOutput != outMetal ||
				doc.HeightOutput != outHeight || doc.AOOutput != outAO {
				t.Fatalf("unexpected output paths: %+v", doc)
			}
			if doc.MeanMetallic < tc.wantMetalMin || doc.MeanMetallic > tc.wantMetalMax {
				t.Fatalf("%s mean metallic %.4f out of [%g, %g]", tc.name, doc.MeanMetallic, tc.wantMetalMin, tc.wantMetalMax)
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
			if doc.ContrastStdDev <= 0.02 {
				t.Fatalf("%s contrast too flat: %.4f", tc.name, doc.ContrastStdDev)
			}

			for _, p := range []string{outAlbedo, outNormal, outRough, outMetal, outHeight, outAO} {
				img := clikittest.ReadNRGBA(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s unexpected bounds %v", p, img.Bounds())
				}
			}

			// Verify grayscale maps have R==G==B and A==255.
			for _, p := range []string{outRough, outMetal, outHeight, outAO} {
				img := clikittest.ReadNRGBA(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] || img.Pix[i+3] != 255 {
						t.Fatalf("%s non-grayscale pixel (%d,%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3])
					}
				}
			}

			// Verify tangent-space normal map points upward (+Z > 0) and is non-trivial.
			nImg := clikittest.ReadNRGBA(t, outNormal)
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

func TestTexBraidExactToroidalPeriodicity(t *testing.T) {
	for _, style := range []txbrStyle{txbrStyleRope, txbrStyleWicker, txbrStyleWire} {
		for _, strands := range []int{1, 3, 4} {
			opts := txbrOptions{
				Width:          64,
				Height:         64,
				Style:          style,
				Mode:           txbrModeAlbedo,
				Strands:        strands,
				Tightness:      0.72,
				Wear:           0.3,
				NormalStrength: 2.5,
				Seed:           77,
			}
			for _, uv := range [][2]float64{{0.0, 0.25}, {0.37, 0.0}, {0.13, 0.89}, {0.5, 0.5}} {
				a := txbrEvalStyle(uv[0], uv[1], opts)
				b := txbrEvalStyle(uv[0]+1.0, uv[1], opts)
				c := txbrEvalStyle(uv[0], uv[1]+1.0, opts)
				txbrAssertSampleClose(t, string(style)+"/u+1", a, b)
				txbrAssertSampleClose(t, string(style)+"/v+1", a, c)
			}
		}
	}
}

func TestTexBraidDeterminismAndModes(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.png")
	outB := filepath.Join(dir, "b.png")
	outC := filepath.Join(dir, "c.png")

	for _, pair := range []struct {
		path string
		seed string
	}{
		{outA, "42"},
		{outB, "42"},
		{outC, "99"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "braid", "-style", "wicker", "-size", "48", "-seed", pair.seed, "-o", pair.path,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen tex braid failed: %d %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), pair.path) || !strings.Contains(stdout.String(), "style=wicker") {
			t.Fatalf("unexpected text stdout: %q", stdout.String())
		}
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatal("same seed produced non-identical PNG bytes")
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatal("different seeds produced identical PNG bytes")
	}

	// Verify -size WxH and non-albedo primary modes.
	for _, mode := range []string{"normal", "roughness", "metallic", "height", "ao"} {
		outM := filepath.Join(dir, "mode_"+mode+".png")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "braid", "-style", "wire", "-mode", mode, "-size", "48x32", "-o", outM,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen tex braid mode=%s failed: %d %s", mode, code, stderr.String())
		}
		img := clikittest.ReadNRGBA(t, outM)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 32 {
			t.Fatalf("mode=%s unexpected bounds %v", mode, img.Bounds())
		}
	}
}

func TestTexBraidUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.png")

	cases := [][]string{
		{"gen", "tex", "braid"},
		{"gen", "tex", "braid", "extra-arg", "-o", out},
		{"gen", "tex", "braid", "-style", "unknown", "-o", out},
		{"gen", "tex", "braid", "-mode", "unknown", "-o", out},
		{"gen", "tex", "braid", "-size", "8", "-o", out},
		{"gen", "tex", "braid", "-size", "32", "-width", "48", "-o", out},
		{"gen", "tex", "braid", "-size", "4096", "-o", out},
		{"gen", "tex", "braid", "-width", "8", "-o", out},
		{"gen", "tex", "braid", "-height", "4096", "-o", out},
		{"gen", "tex", "braid", "-strands", "0", "-o", out},
		{"gen", "tex", "braid", "-strands", "32", "-o", out},
		{"gen", "tex", "braid", "-tightness", "0.1", "-o", out},
		{"gen", "tex", "braid", "-tightness", "1.5", "-o", out},
		{"gen", "tex", "braid", "-wear", "-0.1", "-o", out},
		{"gen", "tex", "braid", "-wear", "1.2", "-o", out},
		{"gen", "tex", "braid", "-normal-strength", "0", "-o", out},
		{"gen", "tex", "braid", "-normal-strength", "20", "-o", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func txbrEvalStyle(u, v float64, opts txbrOptions) txbrSample {
	switch opts.Style {
	case txbrStyleRope:
		return txbrEvalRope(u, v, opts)
	case txbrStyleWicker:
		return txbrEvalWicker(u, v, opts)
	default:
		return txbrEvalWire(u, v, opts)
	}
}

func txbrAssertSampleClose(t *testing.T, label string, a, b txbrSample) {
	t.Helper()
	const eps = 1e-9
	if math.Abs(a.albedo.r-b.albedo.r) > eps ||
		math.Abs(a.albedo.g-b.albedo.g) > eps ||
		math.Abs(a.albedo.b-b.albedo.b) > eps ||
		math.Abs(a.height-b.height) > eps ||
		math.Abs(a.roughness-b.roughness) > eps ||
		math.Abs(a.metallic-b.metallic) > eps ||
		math.Abs(a.creviceAO-b.creviceAO) > eps {
		t.Fatalf("%s periodicity mismatch: a=%+v b=%+v", label, a, b)
	}
}
