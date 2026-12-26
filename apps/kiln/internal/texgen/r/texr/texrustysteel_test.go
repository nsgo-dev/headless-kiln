package texr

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

func TestTexRustySteelCLIOperations(t *testing.T) {
	dir := t.TempDir()

	var hullDoc, cortenDoc, blisteredDoc trstsResult
	styles := []struct {
		name string
		tint string
		dst  *trstsResult
	}{
		{"hull", "oxide", &hullDoc},
		{"corten", "corten", &cortenDoc},
		{"blistered", "navy", &blisteredDoc},
	}

	for _, tc := range styles {
		prefix := filepath.Join(dir, tc.name)
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "rustysteel",
			"-o", prefix,
			"-style", tc.name,
			"-size", "96",
			"-repeat", "4",
			"-tint", tc.tint,
			"-wear", "0.55",
			"-seed", "19",
			"-json",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen tex rustysteel %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
		}

		if err := json.Unmarshal(stdout.Bytes(), tc.dst); err != nil {
			t.Fatalf("unmarshal %s json: %v\n%s", tc.name, err, stdout.String())
		}
		doc := tc.dst
		if !doc.OK || doc.Command != "gen" ||
			doc.Style != tc.name || doc.Size != 96 || doc.Repeat != 4 ||
			doc.Tint != tc.tint || doc.Seed != 19 {
			t.Fatalf("unexpected %s doc: %+v", tc.name, doc)
		}
		if doc.MeanLuminance <= 0.08 || doc.MeanRoughness <= 0.20 || doc.MeanRoughness >= 0.98 ||
			doc.MeanAO <= 0.30 || doc.MeanHeight <= 0.15 || doc.ContrastStdDev <= 0.01 {
			t.Fatalf("expected non-trivial %s PBR metrics, got %+v", tc.name, doc)
		}

		mapPaths := []string{
			doc.Maps.Albedo,
			doc.Maps.Normal,
			doc.Maps.Roughness,
			doc.Maps.AO,
			doc.Maps.Height,
		}
		for _, p := range mapPaths {
			got := clikittest.ReadNRGBA(t, p)
			if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 96 {
				t.Fatalf("%s unexpected bounds: %v", p, got.Bounds())
			}
		}

		// Grayscale PBR maps must have R==G==B and opaque alpha.
		for _, p := range []string{doc.Maps.Roughness, doc.Maps.AO, doc.Maps.Height} {
			img := clikittest.ReadNRGBA(t, p)
			minV, maxV := uint8(255), uint8(0)
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if r != g || g != b || a != 255 {
					t.Fatalf("%s expected opaque grayscale pixel, got (%d,%d,%d,%d)", p, r, g, b, a)
				}
				if r < minV {
					minV = r
				}
				if r > maxV {
					maxV = r
				}
			}
			if maxV <= minV {
				t.Fatalf("%s expected non-flat grayscale map, got constant %d", p, minV)
			}
		}

		// Tangent-space normal map must have positive Z (B >= 128) and non-flat XY variation.
		normImg := clikittest.ReadNRGBA(t, doc.Maps.Normal)
		minR, maxR := uint8(255), uint8(0)
		for i := 0; i < len(normImg.Pix); i += 4 {
			if normImg.Pix[i+2] < 128 {
				t.Fatalf("%s normal map expected +Z blue >= 128, got %d", tc.name, normImg.Pix[i+2])
			}
			if normImg.Pix[i] < minR {
				minR = normImg.Pix[i]
			}
			if normImg.Pix[i] > maxR {
				maxR = normImg.Pix[i]
			}
		}
		if maxR <= minR {
			t.Fatalf("%s normal map expected non-flat X channel, got constant %d", tc.name, minR)
		}
	}

	// Heavily corroded shipyard hull should be rougher than semi-gloss blistered painted steel at moderate wear.
	if hullDoc.MeanRoughness <= blisteredDoc.MeanRoughness {
		t.Fatalf("expected hull roughness (%.4f) > blistered roughness (%.4f)", hullDoc.MeanRoughness, blisteredDoc.MeanRoughness)
	}

	// Increasing wear on blistered painted steel exposes more rough rust, raising mean roughness.
	lowWear := trstsGenerate(trstsOptions{
		Width: 64, Height: 64, Repeat: 4, Style: trstsStyleBlistered, Tint: "navy", Wear: 0.15, Seed: 19,
	})
	highWear := trstsGenerate(trstsOptions{
		Width: 64, Height: 64, Repeat: 4, Style: trstsStyleBlistered, Tint: "navy", Wear: 0.85, Seed: 19,
	})
	if highWear.MeanRoughness <= lowWear.MeanRoughness {
		t.Fatalf("expected high-wear blistered roughness (%.4f) > low-wear roughness (%.4f)", highWear.MeanRoughness, lowWear.MeanRoughness)
	}

	// Directory output mode + hex tint + text stdout.
	subDir := filepath.Join(dir, "hex_dir")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "rustysteel",
		"-o", subDir + string(os.PathSeparator),
		"-style", "blistered",
		"-size", "64",
		"-tint", "#35586c",
		"-wear", "0.40",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex rustysteel dir mode exit %d, stderr=%s", code, stderr.String())
	}
	expectedAlbedo := filepath.Join(subDir, "albedo.png")
	if !strings.Contains(stdout.String(), expectedAlbedo) || !strings.Contains(stdout.String(), "style=blistered") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(subDir, name)); err != nil {
			t.Fatalf("expected %s to exist: %v", name, err)
		}
	}
}

func TestTexRustySteelDeterminismAndSeamless(t *testing.T) {
	dir := t.TempDir()
	prefA := filepath.Join(dir, "a")
	prefB := filepath.Join(dir, "b")
	prefC := filepath.Join(dir, "c")

	trstsRunOK(t, []string{"gen", "tex", "rustysteel", "-o", prefA, "-style", "hull", "-size", "64", "-seed", "77"})
	trstsRunOK(t, []string{"gen", "tex", "rustysteel", "-o", prefB, "-style", "hull", "-size", "64", "-seed", "77"})
	trstsRunOK(t, []string{"gen", "tex", "rustysteel", "-o", prefC, "-style", "hull", "-size", "64", "-seed", "78"})

	for _, suffix := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bytesA, err := os.ReadFile(filepath.Join(prefA, suffix))
		if err != nil {
			t.Fatalf("read %s: %v", filepath.Join(prefA, suffix), err)
		}
		bytesB, err := os.ReadFile(filepath.Join(prefB, suffix))
		if err != nil {
			t.Fatalf("read %s: %v", filepath.Join(prefB, suffix), err)
		}
		if !bytes.Equal(bytesA, bytesB) {
			t.Fatalf("expected byte-identical %s for identical seed", suffix)
		}
	}
	albedoA, _ := os.ReadFile(filepath.Join(prefA, "albedo.png"))
	albedoC, _ := os.ReadFile(filepath.Join(prefC, "albedo.png"))
	if bytes.Equal(albedoA, albedoC) {
		t.Fatalf("expected different output for different seeds")
	}

	// Verify exact toroidal periodicity at u=0 vs u=1 and v=0 vs v=1 for every style.
	for _, style := range []trstsStyle{trstsStyleHull, trstsStyleCorten, trstsStyleBlistered} {
		opts := trstsOptions{
			Width:  64,
			Height: 64,
			Repeat: 4,
			Style:  style,
			Tint:   "oxide",
			Wear:   0.55,
			Seed:   42,
		}
		st := trstsNewState(opts)
		for i := 0; i < 16; i++ {
			coord := float64(i) / 16.0
			sX0 := trstsEvalSample(0.0, coord, &st)
			sX1 := trstsEvalSample(1.0, coord, &st)
			if !trstsSamplesClose(sX0, sX1, 1e-9) {
				t.Fatalf("style=%s X seam mismatch at v=%.4f: %+v vs %+v", style, coord, sX0, sX1)
			}
			sY0 := trstsEvalSample(coord, 0.0, &st)
			sY1 := trstsEvalSample(coord, 1.0, &st)
			if !trstsSamplesClose(sY0, sY1, 1e-9) {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f: %+v vs %+v", style, coord, sY0, sY1)
			}
		}

		// Also verify rendered tile has low opposite-edge difference.
		maps := trstsGenerate(opts)
		if maps.SeamlessEdgeDiff > 0.14 {
			t.Fatalf("style=%s expected seamless edge diff <= 0.14, got %.4f", style, maps.SeamlessEdgeDiff)
		}
	}
}

func TestTexRustySteelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPrefix := filepath.Join(dir, "err")

	cases := [][]string{
		{"gen", "tex", "rustysteel"},
		{"gen", "tex", "rustysteel", "extra-arg", "-o", outPrefix},
		{"gen", "tex", "rustysteel", "-style", "unknown", "-o", outPrefix},
		{"gen", "tex", "rustysteel", "-tint", "unknown", "-o", outPrefix},
		{"gen", "tex", "rustysteel", "-tint", "#zzzzzz", "-o", outPrefix},
		{"gen", "tex", "rustysteel", "-size", "8", "-o", outPrefix},
		{"gen", "tex", "rustysteel", "-size", "8192", "-o", outPrefix},
		{"gen", "tex", "rustysteel", "-repeat", "0", "-o", outPrefix},
		{"gen", "tex", "rustysteel", "-repeat", "64", "-o", outPrefix},
		{"gen", "tex", "rustysteel", "-wear", "-0.1", "-o", outPrefix},
		{"gen", "tex", "rustysteel", "-wear", "1.5", "-o", outPrefix},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func trstsRunOK(t *testing.T, args []string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("args %v failed with exit %d, stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
}

func trstsSamplesClose(a, b trstsSample, eps float64) bool {
	return math.Abs(a.r-b.r) <= eps &&
		math.Abs(a.g-b.g) <= eps &&
		math.Abs(a.b-b.b) <= eps &&
		math.Abs(a.height-b.height) <= eps &&
		math.Abs(a.roughness-b.roughness) <= eps &&
		math.Abs(a.ao-b.ao) <= eps
}
