package texl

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

func TestTexLinenWeaveAllStylesAndMaps(t *testing.T) {
	lumaByStyle := make(map[string]float64, len(tlnnwValidStyles))
	roughByStyle := make(map[string]float64, len(tlnnwValidStyles))

	for _, style := range tlnnwValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "linen",
				"-o", outDir,
				"-style", style,
				"-size", "128",
				"-repeat", "4",
				"-wear", "0.2",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run(%s) exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tlnnwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 128 || doc.Repeat != 4 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Output != doc.Albedo {
				t.Fatalf("output=%q, want albedo=%q", doc.Output, doc.Albedo)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanAO <= 0.25 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanRoughness < 0.50 || doc.MeanRoughness > 0.99 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}

			lumaByStyle[style] = doc.MeanLuminance
			roughByStyle[style] = doc.MeanRoughness

			wantFiles := []string{
				filepath.Join(outDir, "albedo.png"),
				filepath.Join(outDir, "normal.png"),
				filepath.Join(outDir, "roughness.png"),
				filepath.Join(outDir, "ao.png"),
				filepath.Join(outDir, "height.png"),
			}
			for _, p := range wantFiles {
				img := tlnnwTestDecodePNG(t, p)
				if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
					t.Fatalf("%s bounds = %v, want 128x128", p, img.Bounds())
				}
			}

			// Verify tangent-space normal map faces predominantly +Z and has real weave relief.
			normImg := tlnnwTestDecodePNG(t, doc.Normal)
			var sumB float64
			nonFlat := 0
			for y := 0; y < 128; y++ {
				for x := 0; x < 128; x++ {
					r, g, b, _ := normImg.At(x, y).RGBA()
					r8, g8, b8 := r>>8, g>>8, b>>8
					sumB += float64(b8)
					if r8 != 128 || g8 != 128 {
						nonFlat++
					}
				}
			}
			meanB := sumB / (128 * 128)
			if meanB < 170 {
				t.Fatalf("style=%s normal map mean B=%.2f, want >= 170 (+Z facing)", style, meanB)
			}
			if nonFlat < 64 {
				t.Fatalf("style=%s normal map appears too flat (nonFlat=%d)", style, nonFlat)
			}
		})
	}

	if lumaByStyle["ivory"] <= lumaByStyle["flax"] {
		t.Fatalf("expected ivory (%.4f) to be brighter than flax (%.4f)", lumaByStyle["ivory"], lumaByStyle["flax"])
	}
	if lumaByStyle["homespun"] >= lumaByStyle["flax"] {
		t.Fatalf("expected homespun (%.4f) to be darker than flax (%.4f)", lumaByStyle["homespun"], lumaByStyle["flax"])
	}
	if roughByStyle["ivory"] >= roughByStyle["flax"] {
		t.Fatalf("expected ivory (%.4f) to be smoother than flax (%.4f)", roughByStyle["ivory"], roughByStyle["flax"])
	}
	if roughByStyle["homespun"] <= roughByStyle["ivory"] {
		t.Fatalf("expected homespun (%.4f) to be rougher than ivory (%.4f)", roughByStyle["homespun"], roughByStyle["ivory"])
	}
}

func TestTexLinenWeaveFilePrefixAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	outPNG := filepath.Join(dir, "tunic.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "linen",
		"-o", outPNG,
		"-style", "homespun",
		"-size", "48",
		"-repeat", "3",
		"-wear", "0.45",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}

	text := stdout.String()
	if !strings.Contains(text, "style=homespun") || !strings.Contains(text, "repeat=3") || !strings.Contains(text, "wear=0.45") {
		t.Fatalf("unexpected text output: %s", text)
	}

	expected := []string{
		outPNG,
		filepath.Join(dir, "tunic_normal.png"),
		filepath.Join(dir, "tunic_roughness.png"),
		filepath.Join(dir, "tunic_ao.png"),
		filepath.Join(dir, "tunic_height.png"),
	}
	for _, p := range expected {
		img := tlnnwTestDecodePNG(t, p)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s bounds = %v, want 48x48", p, img.Bounds())
		}
	}
}

func TestTexLinenWeaveExactPeriodicity(t *testing.T) {
	for _, style := range tlnnwValidStyles {
		spec, err := tlnnwResolveStyle(style)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}
		for _, repeat := range []int{1, 3, 4} {
			opts := tlnnwOptions{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: repeat,
				Wear:   0.35,
				Seed:   77,
			}
			for _, uv := range [][2]float64{{0.0, 0.25}, {0.37, 0.0}, {0.13, 0.89}, {0.5, 0.5}} {
				a := tlnnwEvalSample(uv[0], uv[1], opts, spec)
				b := tlnnwEvalSample(uv[0]+1.0, uv[1], opts, spec)
				c := tlnnwEvalSample(uv[0], uv[1]+1.0, opts, spec)
				tlnnwAssertSampleClose(t, style+"/u+1", a, b)
				tlnnwAssertSampleClose(t, style+"/v+1", a, c)
			}
		}
	}
}

func TestTexLinenWeaveDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(outDir, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "linen",
			"-o", outDir,
			"-style", "flax",
			"-size", "48",
			"-repeat", "4",
			"-wear", "0.3",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(seed=%s) exit=%d; stderr=%s", seed, code, stderr.String())
		}
		files := []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"}
		out := make(map[string][]byte, len(files))
		for _, f := range files {
			b, err := os.ReadFile(filepath.Join(outDir, f))
			if err != nil {
				t.Fatalf("read %s: %v", f, err)
			}
			out[f] = b
		}
		return out
	}

	a := runOnce(filepath.Join(t.TempDir(), "runA"), "42")
	b := runOnce(filepath.Join(t.TempDir(), "runB"), "42")
	c := runOnce(filepath.Join(t.TempDir(), "runC"), "999")

	for name, ba := range a {
		if !bytes.Equal(ba, b[name]) {
			t.Fatalf("non-deterministic output for %s with identical seed", name)
		}
	}
	if bytes.Equal(a["albedo.png"], c["albedo.png"]) {
		t.Fatalf("expected different seeds to produce different albedo maps")
	}
}

func TestTexLinenWeaveWearAndTintVariations(t *testing.T) {
	runJSON := func(extraArgs ...string) (tlnnwResult, image.Image) {
		outDir := t.TempDir()
		args := append([]string{
			"gen", "tex", "linen",
			"-o", outDir,
			"-style", "flax",
			"-size", "64",
			"-repeat", "4",
			"-seed", "55",
			"-json",
		}, extraArgs...)
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run(%v) exit=%d; stderr=%s", extraArgs, code, stderr.String())
		}
		var doc tlnnwResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return doc, tlnnwTestDecodePNG(t, doc.Albedo)
	}

	lowWear, _ := runJSON("-wear", "0.0")
	highWear, _ := runJSON("-wear", "0.95")
	if highWear.MeanRoughness <= lowWear.MeanRoughness {
		t.Fatalf("expected high wear roughness (%.4f) > low wear roughness (%.4f)", highWear.MeanRoughness, lowWear.MeanRoughness)
	}

	tintedDoc, tintedImg := runJSON("-tint", "#28508C")
	if tintedDoc.Tint != "#28508c" {
		t.Fatalf("got tint=%q, want #28508c", tintedDoc.Tint)
	}
	var sumR, sumG, sumB float64
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			r, g, b, _ := tintedImg.At(x, y).RGBA()
			sumR += float64(r >> 8)
			sumG += float64(g >> 8)
			sumB += float64(b >> 8)
		}
	}
	if sumB <= sumR || sumB <= sumG {
		t.Fatalf("expected blue-tinted linen to have B > R and B > G, got R=%.1f G=%.1f B=%.1f", sumR, sumG, sumB)
	}
}

func TestTexLinenWeaveUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err")

	cases := [][]string{
		{"gen", "tex", "linen", "-style", "flax"},
		{"gen", "tex", "linen", "-style", "flax", "extra-arg", "-o", out},
		{"gen", "tex", "linen", "-o", out, "-style", "silk"},
		{"gen", "tex", "linen", "-style", "flax", "-o", out, "-size", "8"},
		{"gen", "tex", "linen", "-style", "flax", "-o", out, "-size", "4096"},
		{"gen", "tex", "linen", "-style", "flax", "-o", out, "-repeat", "0"},
		{"gen", "tex", "linen", "-style", "flax", "-o", out, "-repeat", "64"},
		{"gen", "tex", "linen", "-style", "flax", "-o", out, "-wear", "-0.1"},
		{"gen", "tex", "linen", "-style", "flax", "-o", out, "-wear", "1.5"},
		{"gen", "tex", "linen", "-style", "flax", "-o", out, "-tint", "not-a-color"},
		{"gen", "tex", "linen", "-style", "flax", "-o", out, "-tint", "#123"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tlnnwTestDecodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png %s: %v", path, err)
	}
	return img
}

func tlnnwAssertSampleClose(t *testing.T, label string, a, b tlnnwSample) {
	t.Helper()
	const eps = 1e-9
	if math.Abs(a.albedo.r-b.albedo.r) > eps ||
		math.Abs(a.albedo.g-b.albedo.g) > eps ||
		math.Abs(a.albedo.b-b.albedo.b) > eps ||
		math.Abs(a.height-b.height) > eps ||
		math.Abs(a.roughness-b.roughness) > eps ||
		math.Abs(a.poreMask-b.poreMask) > eps {
		t.Fatalf("%s periodicity mismatch: a=%+v b=%+v", label, a, b)
	}
}
