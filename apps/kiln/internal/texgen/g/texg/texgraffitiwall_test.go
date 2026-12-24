package texg

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexGraffitiWallCLIOperationsAndStyles(t *testing.T) {
	styles := []string{"concrete", "brick", "subway"}
	reports := make(map[string]tgrfwReport, len(styles))

	for _, style := range styles {
		outDir := filepath.Join(t.TempDir(), style)
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "graffitiwall",
			"-o", outDir,
			"-style", style,
			"-size", "64",
			"-repeat", "2",
			"-wear", "0.35",
			"-seed", "17",
			"-json",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen tex graffitiwall style=%s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
		}

		var doc tgrfwResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json (%s): %v\n%s", style, err, stdout.String())
		}
		if !doc.OK || doc.Command != "gen" ||
			doc.Style != style || doc.Size != 64 || doc.Repeat != 2 ||
			doc.Wear != 0.35 || doc.Seed != 17 || doc.Out != outDir {
			t.Fatalf("unexpected json report (%s): %+v", style, doc)
		}

		expectedPaths := map[string]string{
			"albedo.png":    doc.Albedo,
			"normal.png":    doc.Normal,
			"roughness.png": doc.Roughness,
			"ao.png":        doc.AO,
			"height.png":    doc.Height,
		}
		for name, got := range expectedPaths {
			want := filepath.Join(outDir, name)
			if got != want {
				t.Fatalf("style=%s %s path got %q, want %q", style, name, got, want)
			}
			img := tgrfwReadPNG(t, want)
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("style=%s %s unexpected dimensions: %v", style, name, img.Bounds())
			}
		}

		normal := tgrfwReadPNG(t, doc.Normal)
		for i := 0; i < len(normal.Pix); i += 4 {
			if normal.Pix[i+2] < 128 {
				t.Fatalf("style=%s expected positive tangent-space normal Z, got B=%d", style, normal.Pix[i+2])
			}
		}

		for _, grayPath := range []string{doc.Roughness, doc.AO, doc.Height} {
			img := tgrfwReadPNG(t, grayPath)
			for i := 0; i < len(img.Pix); i += 4 {
				if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
					t.Fatalf("style=%s %s expected grayscale pixel, got (%d,%d,%d)",
						style, grayPath, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
				}
			}
		}

		if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0.01 ||
			doc.MeanHeight <= 0 || doc.MeanRoughness <= 0 || doc.MeanAO <= 0 ||
			doc.PaintCoverage <= 0.05 {
			t.Fatalf("style=%s expected non-trivial PBR metrics, got %+v", style, doc)
		}
		reports[style] = doc.tgrfwReport
	}

	// Glossy ceramic subway tile wall should be noticeably smoother (lower roughness) than raw concrete or brick.
	if reports["subway"].MeanRoughness >= reports["concrete"].MeanRoughness-0.15 {
		t.Fatalf("expected subway mean roughness (%.4f) < concrete (%.4f) - 0.15",
			reports["subway"].MeanRoughness, reports["concrete"].MeanRoughness)
	}
	if reports["subway"].MeanRoughness >= reports["brick"].MeanRoughness-0.15 {
		t.Fatalf("expected subway mean roughness (%.4f) < brick (%.4f) - 0.15",
			reports["subway"].MeanRoughness, reports["brick"].MeanRoughness)
	}

	// Verify human-readable text mode output.
	textOutDir := filepath.Join(t.TempDir(), "textmode")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "graffitiwall",
		"-o", textOutDir,
		"-style", "brick",
		"-size", "64",
		"-repeat", "2",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textOutDir) || !strings.Contains(stdout.String(), "style=brick") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexGraffitiWallDeterministicAndSeamless(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "a")
	dirB := filepath.Join(t.TempDir(), "b")
	dirC := filepath.Join(t.TempDir(), "c")

	for _, tc := range []struct {
		dir  string
		seed string
	}{
		{dirA, "42"},
		{dirB, "42"},
		{dirC, "43"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "graffitiwall",
			"-o", tc.dir,
			"-style", "concrete",
			"-size", "64",
			"-repeat", "2",
			"-wear", "0.4",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bytesA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A/%s: %v", name, err)
		}
		bytesB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B/%s: %v", name, err)
		}
		bytesC, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatalf("read C/%s: %v", name, err)
		}
		if !bytes.Equal(bytesA, bytesB) {
			t.Fatalf("expected deterministic byte-identical %s for same seed", name)
		}
		if name == "albedo.png" && bytes.Equal(bytesA, bytesC) {
			t.Fatalf("expected distinct albedo.png for different seeds")
		}
	}

	// Verify seamless toroidal continuity on height and albedo for every style.
	for _, style := range []string{"concrete", "brick", "subway"} {
		maps, err := tgrfwSynthesize(tgrfwOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 2,
			Wear:   0.35,
			Seed:   9,
		})
		if err != nil {
			t.Fatalf("tgrfwSynthesize(%s): %v", style, err)
		}

		lrHeight := tgrfwMeanColDiff(maps.heightImg, 0, 63)
		intLRHeight := tgrfwMeanColDiff(maps.heightImg, 0, 1)
		if lrHeight > intLRHeight+8.0 {
			t.Fatalf("style=%s horizontal height wrap jump: edge=%.2f interior=%.2f", style, lrHeight, intLRHeight)
		}
		tbHeight := tgrfwMeanRowDiff(maps.heightImg, 0, 63)
		intTBHeight := tgrfwMeanRowDiff(maps.heightImg, 0, 1)
		if tbHeight > intTBHeight+8.0 {
			t.Fatalf("style=%s vertical height wrap jump: edge=%.2f interior=%.2f", style, tbHeight, intTBHeight)
		}
		if maps.report.SeamlessEdgeDiff > 0.14 {
			t.Fatalf("style=%s seamless edge diff too large: %.4f", style, maps.report.SeamlessEdgeDiff)
		}
	}
}

func TestTexGraffitiWallWearAndTintVariations(t *testing.T) {
	lowWear, err := tgrfwSynthesize(tgrfwOptions{
		Style:  "subway",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   0.0,
		Seed:   21,
	})
	if err != nil {
		t.Fatalf("low wear synthesize: %v", err)
	}
	highWear, err := tgrfwSynthesize(tgrfwOptions{
		Style:  "subway",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   1.0,
		Seed:   21,
	})
	if err != nil {
		t.Fatalf("high wear synthesize: %v", err)
	}

	if highWear.report.MeanRoughness <= lowWear.report.MeanRoughness+0.04 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear roughness (%.4f) + 0.04",
			highWear.report.MeanRoughness, lowWear.report.MeanRoughness)
	}
	if highWear.report.PaintCoverage >= lowWear.report.PaintCoverage-0.02 {
		t.Fatalf("expected high wear paint flaking to reduce paint coverage: high=%.4f low=%.4f",
			highWear.report.PaintCoverage, lowWear.report.PaintCoverage)
	}

	redTint, err := tgrfwSynthesize(tgrfwOptions{
		Style:  "concrete",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Tint:   "#FF2020",
		Wear:   0.2,
		Seed:   33,
	})
	if err != nil {
		t.Fatalf("red tint synthesize: %v", err)
	}
	blueTint, err := tgrfwSynthesize(tgrfwOptions{
		Style:  "concrete",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Tint:   "#2040FF",
		Wear:   0.2,
		Seed:   33,
	})
	if err != nil {
		t.Fatalf("blue tint synthesize: %v", err)
	}

	redR, _, redB := tgrfwMeanRGB(redTint.albedo)
	blueR, _, blueB := tgrfwMeanRGB(blueTint.albedo)
	if (redR - redB) <= (blueR-blueB)+15.0 {
		t.Fatalf("expected -tint to shift graffiti color balance: red(R-B)=%.2f blue(R-B)=%.2f",
			redR-redB, blueR-blueB)
	}
}

func TestTexGraffitiWallCLIValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "invalid")

	cases := [][]string{
		{"gen", "tex", "graffitiwall"},
		{"gen", "tex", "graffitiwall", "unexpected-positional", "-o", outDir},
		{"gen", "tex", "graffitiwall", "-o", outDir, "-style", "wood"},
		{"gen", "tex", "graffitiwall", "-o", outDir, "-size", "8"},
		{"gen", "tex", "graffitiwall", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "graffitiwall", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "graffitiwall", "-o", outDir, "-repeat", "32"},
		{"gen", "tex", "graffitiwall", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "graffitiwall", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "graffitiwall", "-o", outDir, "-tint", "not-a-hex"},
		{"gen", "tex", "graffitiwall", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s",
				args, code, ExitUsage, stderr.String())
		}
	}
}

func tgrfwReadPNG(t *testing.T, path string) *image.NRGBA {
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
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba
	}
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

func tgrfwMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tgrfwMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tgrfwMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	b := img.Bounds()
	var sr, sg, sb float64
	n := float64(b.Dx() * b.Dy())
	for i := 0; i < len(img.Pix); i += 4 {
		sr += float64(img.Pix[i])
		sg += float64(img.Pix[i+1])
		sb += float64(img.Pix[i+2])
	}
	return sr / n, sg / n, sb / n
}
