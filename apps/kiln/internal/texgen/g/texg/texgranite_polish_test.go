package texg

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tgrnpReadTestNRGBA(t *testing.T, path string) *image.NRGBA {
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
		nrgba = image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				nrgba.Set(x-b.Min.X, y-b.Min.Y, img.At(x, y))
			}
		}
	}
	return nrgba
}

func tgrnpMeanRGB(img *image.NRGBA) (r, g, b float64) {
	n := len(img.Pix) / 4
	if n == 0 {
		return 0, 0, 0
	}
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i]) / 255.0
		g += float64(img.Pix[i+1]) / 255.0
		b += float64(img.Pix[i+2]) / 255.0
	}
	inv := 1.0 / float64(n)
	return r * inv, g * inv, b * inv
}

func tgrnpMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		i0 := y*img.Stride + x0*4
		i1 := y*img.Stride + x1*4
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[i0+c]) - float64(img.Pix[i1+c]))
		}
	}
	return sum / float64(h*3)
}

func tgrnpMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		i0 := y0*img.Stride + x*4
		i1 := y1*img.Stride + x*4
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[i0+c]) - float64(img.Pix[i1+c]))
		}
	}
	return sum / float64(w*3)
}

func TestTexGranitePolishAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	reports := make(map[string]tgrnpResult, len(tgrnpValidStyles))
	albedos := make(map[string]*image.NRGBA, len(tgrnpValidStyles))

	for _, style := range tgrnpValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "granite",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.15",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc tgrnpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("style %s: unmarshal JSON: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" ||
				doc.Style != style || doc.Size != 64 || doc.Repeat != 3 || doc.Seed != 42 {
				t.Fatalf("style %s: unexpected doc: %+v", style, doc)
			}
			if doc.OutDir != outDir ||
				doc.Albedo != filepath.Join(outDir, "albedo.png") ||
				doc.Normal != filepath.Join(outDir, "normal.png") ||
				doc.Roughness != filepath.Join(outDir, "roughness.png") ||
				doc.AO != filepath.Join(outDir, "ao.png") ||
				doc.Height != filepath.Join(outDir, "height.png") {
				t.Fatalf("style %s: unexpected output paths: %+v", style, doc)
			}
			if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0.02 ||
				doc.MeanRoughness <= 0.04 || doc.MeanRoughness >= 0.45 ||
				doc.MeanAO <= 0.5 || doc.MeanHeight <= 0.5 {
				t.Fatalf("style %s: unexpected PBR metrics: %+v", style, doc)
			}

			albedo := tgrnpReadTestNRGBA(t, doc.Albedo)
			if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
				t.Fatalf("style %s: albedo bounds=%v, want 64x64", style, albedo.Bounds())
			}
			albedos[style] = albedo

			normal := tgrnpReadTestNRGBA(t, doc.Normal)
			if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
				t.Fatalf("style %s: normal bounds=%v, want 64x64", style, normal.Bounds())
			}
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: expected outward tangent-space normal Z >= 128, got B=%d", style, normal.Pix[i+2])
				}
			}

			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := tgrnpReadTestNRGBA(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("style %s: %s bounds=%v, want 64x64", style, p, img.Bounds())
				}
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("style %s: %s expected grayscale pixel, got (%d,%d,%d)",
							style, p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}

			reports[style] = doc
		})
	}

	// Verify distinct geological color & luminance characteristics across styles.
	roseR, _, roseB := tgrnpMeanRGB(albedos["polished-rose"])
	if roseR <= roseB+0.08 {
		t.Fatalf("expected polished-rose Balmoral granite to be warm red-dominant (R=%.3f, B=%.3f)", roseR, roseB)
	}

	if reports["labradorite"].MeanLuminance >= reports["polished-grey"].MeanLuminance-0.12 {
		t.Fatalf("expected dark labradorite luminance (%.4f) < polished-grey granite (%.4f) - 0.12",
			reports["labradorite"].MeanLuminance, reports["polished-grey"].MeanLuminance)
	}

	// Labradorite must exhibit vibrant blue/teal iridescent flash pixels.
	lab := albedos["labradorite"]
	flashPixels := 0
	for i := 0; i < len(lab.Pix); i += 4 {
		r := int(lab.Pix[i])
		b := int(lab.Pix[i+2])
		if b-r >= 40 && b >= 90 {
			flashPixels++
		}
	}
	if flashPixels < 40 {
		t.Fatalf("expected iridescent blue-flash pixels in labradorite, found only %d", flashPixels)
	}
}

func TestTexGranitePolishSeamlessAndDeterministic(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a")
	outB := filepath.Join(dir, "b")
	outC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		outDir string
		seed   string
	}{
		{outA, "1337"},
		{outB, "1337"},
		{outC, "1338"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "granite",
			"-o", tc.outDir,
			"-style", "labradorite",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.2",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bA, err := os.ReadFile(filepath.Join(outA, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		bB, err := os.ReadFile(filepath.Join(outB, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !bytes.Equal(bA, bB) {
			t.Fatalf("%s is not byte-identical for identical seed", name)
		}
	}

	albedoA, _ := os.ReadFile(filepath.Join(outA, "albedo.png"))
	albedoC, _ := os.ReadFile(filepath.Join(outC, "albedo.png"))
	if bytes.Equal(albedoA, albedoC) {
		t.Fatalf("expected different seed to produce distinct albedo.png")
	}

	// Verify exact mathematical periodicity of noise/Voronoi primitives.
	for i := 0; i < 8; i++ {
		u := float64(i)*0.117 + 0.03
		v := float64(i)*0.131 + 0.07
		v0 := tgrnpVoronoi(u, v, 15, 0.88, 99)
		vu := tgrnpVoronoi(u+1.0, v, 15, 0.88, 99)
		vv := tgrnpVoronoi(u, v+1.0, 15, 0.88, 99)
		if math.Abs(v0.f1-vu.f1) > 1e-12 || math.Abs(v0.f1-vv.f1) > 1e-12 || v0.cellHash != vu.cellHash || v0.cellHash != vv.cellHash {
			t.Fatalf("tgrnpVoronoi not periodic at (%.3f,%.3f)", u, v)
		}
		f0 := tgrnpFBM(u, v, 12, 3, 77)
		fu := tgrnpFBM(u+1.0, v, 12, 3, 77)
		fv := tgrnpFBM(u, v+1.0, 12, 3, 77)
		if math.Abs(f0-fu) > 1e-12 || math.Abs(f0-fv) > 1e-12 {
			t.Fatalf("tgrnpFBM not periodic at (%.3f,%.3f)", u, v)
		}
		s0 := tgrnpScratchField(u, v, 3, 1, 2, 55)
		su := tgrnpScratchField(u+1.0, v, 3, 1, 2, 55)
		sv := tgrnpScratchField(u, v+1.0, 3, 1, 2, 55)
		if math.Abs(s0-su) > 1e-12 || math.Abs(s0-sv) > 1e-12 {
			t.Fatalf("tgrnpScratchField not periodic at (%.3f,%.3f)", u, v)
		}
	}

	// Verify seamless wrap continuity across all 3 styles on 128x128 maps
	// by comparing wrap boundary diff against mean interior neighbor diff.
	for _, style := range tgrnpValidStyles {
		maps, err := tgrnpSynthesize(tgrnpOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 3,
			Wear:   0.2,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("tgrnpSynthesize(%s): %v", style, err)
		}
		for _, check := range []struct {
			name string
			img  *image.NRGBA
		}{
			{"albedo", maps.albedo},
			{"height", maps.heightImg},
			{"normal", maps.normal},
		} {
			var sumCol, sumRow float64
			for i := 0; i < 127; i++ {
				sumCol += tgrnpMeanColDiff(check.img, i, i+1)
				sumRow += tgrnpMeanRowDiff(check.img, i, i+1)
			}
			meanInteriorCol := sumCol / 127.0
			meanInteriorRow := sumRow / 127.0

			lrEdge := tgrnpMeanColDiff(check.img, 0, 127)
			if lrEdge > meanInteriorCol*1.35+4.0 {
				t.Fatalf("style %s %s horizontal seam mismatch: edge=%.2f meanInterior=%.2f",
					style, check.name, lrEdge, meanInteriorCol)
			}
			tbEdge := tgrnpMeanRowDiff(check.img, 0, 127)
			if tbEdge > meanInteriorRow*1.35+4.0 {
				t.Fatalf("style %s %s vertical seam mismatch: edge=%.2f meanInterior=%.2f",
					style, check.name, tbEdge, meanInteriorRow)
			}
		}
	}
}

func TestTexGranitePolishWearTintAndRepeat(t *testing.T) {
	fresh, err := tgrnpSynthesize(tgrnpOptions{
		Style:  "polished-grey",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.0,
		Seed:   99,
	})
	if err != nil {
		t.Fatalf("fresh synthesize: %v", err)
	}
	worn, err := tgrnpSynthesize(tgrnpOptions{
		Style:  "polished-grey",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.9,
		Seed:   99,
	})
	if err != nil {
		t.Fatalf("worn synthesize: %v", err)
	}
	if worn.report.MeanRoughness <= fresh.report.MeanRoughness+0.15 {
		t.Fatalf("expected worn roughness (%.4f) > fresh (%.4f) + 0.15",
			worn.report.MeanRoughness, fresh.report.MeanRoughness)
	}
	if worn.report.MeanAO >= fresh.report.MeanAO {
		t.Fatalf("expected worn AO (%.4f) < fresh AO (%.4f)", worn.report.MeanAO, fresh.report.MeanAO)
	}

	// Hex tint override should visibly shift channel balance.
	blueTint, err := tgrnpSynthesize(tgrnpOptions{
		Style:  "polished-grey",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Tint:   "#2277DD",
		Wear:   0.1,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("blue tint synthesize: %v", err)
	}
	redTint, err := tgrnpSynthesize(tgrnpOptions{
		Style:  "polished-grey",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Tint:   "#DD4422",
		Wear:   0.1,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("red tint synthesize: %v", err)
	}
	br, _, bb := tgrnpMeanRGB(blueTint.albedo)
	rr, _, rb := tgrnpMeanRGB(redTint.albedo)
	if bb <= br+0.12 {
		t.Fatalf("expected blue tint to raise B over R (R=%.3f, B=%.3f)", br, bb)
	}
	if rr <= rb+0.12 {
		t.Fatalf("expected red tint to raise R over B (R=%.3f, B=%.3f)", rr, rb)
	}

	// Different repeat values produce distinct patterns.
	rep2, err := tgrnpSynthesize(tgrnpOptions{Style: "polished-rose", Width: 64, Height: 64, Repeat: 2, Wear: 0.1, Seed: 42})
	if err != nil {
		t.Fatalf("rep2 synthesize: %v", err)
	}
	rep6, err := tgrnpSynthesize(tgrnpOptions{Style: "polished-rose", Width: 64, Height: 64, Repeat: 6, Wear: 0.1, Seed: 42})
	if err != nil {
		t.Fatalf("rep6 synthesize: %v", err)
	}
	if bytes.Equal(rep2.albedo.Pix, rep6.albedo.Pix) {
		t.Fatalf("expected different -repeat values to produce distinct albedo patterns")
	}

	// Verify human-readable text output mode.
	outDir := filepath.Join(t.TempDir(), "text_out")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "granite",
		"-o", outDir,
		"-style", "polished-rose",
		"-size", "32",
		"-repeat", "2",
		"-tint", "#C86D58",
		"-wear", "0.25",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDir) ||
		!strings.Contains(stdout.String(), "style=polished-rose") ||
		!strings.Contains(stdout.String(), "repeat=2") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexGranitePolishCLIValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")

	cases := [][]string{
		{"gen", "tex", "granite", "-style", "polished-grey"},
		{"gen", "tex", "granite", "-style", "polished-grey", "unexpected-arg", "-o", outDir},
		{"gen", "tex", "granite", "-o", outDir, "-style", "obsidian"},
		{"gen", "tex", "granite", "-style", "polished-grey", "-o", outDir, "-size", "8"},
		{"gen", "tex", "granite", "-style", "polished-grey", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "granite", "-style", "polished-grey", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "granite", "-style", "polished-grey", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "granite", "-style", "polished-grey", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "granite", "-style", "polished-grey", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "granite", "-style", "polished-grey", "-o", outDir, "-wear", "NaN"},
		{"gen", "tex", "granite", "-style", "polished-grey", "-o", outDir, "-tint", "#123"},
		{"gen", "tex", "granite", "-style", "polished-grey", "-o", outDir, "-tint", "ZZZZZZ"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args=%v: got exit=%d, want ExitUsage (%d); stderr=%s stdout=%s",
				args, code, ExitUsage, stderr.String(), stdout.String())
		}
	}

	// Verify -json failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "granite", "-style", "bad", "-o", outDir, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("json usage error: got exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal failure JSON: %v\n%s", err, stdout.String())
	}
	if env.OK || env.Command != "gen" || env.Error == "" {
		t.Fatalf("unexpected failure JSON envelope: %+v", env)
	}
}
