package texst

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

func TestTexStuccoWallAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	meanLuma := make(map[string]float64, len(tstcwStyles))
	meanRough := make(map[string]float64, len(tstcwStyles))

	for _, style := range tstcwStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "stucco_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "stucco",
				"-o", outDir,
				"-preset", tstcWallPresetOf[style],
				"-size", "64",
				"-repeat", "3",
				"-weathering", "0.4",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tstcwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Style != style || doc.Size != 64 || doc.Repeat != 3 || doc.Wear != 0.4 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.10 || doc.MeanLuminance >= 0.98 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.005 {
				t.Fatalf("style %s: unexpectedly flat contrastStdDev=%.4f", style, doc.ContrastStdDev)
			}
			if doc.MeanRoughness < 0.60 || doc.MeanRoughness > 0.98 {
				t.Fatalf("style %s: implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.20 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}

			meanLuma[style] = doc.MeanLuminance
			meanRough[style] = doc.MeanRoughness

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
					t.Fatalf("path[%d] = %q, want %q", i, gotPaths[i], wantPaths[i])
				}
			}

			albedo := tstcwReadNRGBA(t, doc.Albedo)
			if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
				t.Fatalf("albedo size = %v, want 64x64", albedo.Bounds())
			}

			normal := tstcwReadNRGBA(t, doc.Normal)
			if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
				t.Fatalf("normal size = %v, want 64x64", normal.Bounds())
			}
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: normal Z=%d < 128 at pixel %d", style, normal.Pix[i+2], i/4)
				}
			}

			for _, gp := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := tstcwReadNRGBA(t, gp)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s size = %v, want 64x64", gp, img.Bounds())
				}
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", gp, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}
		})
	}

	// Mediterranean cream lime plaster should be noticeably brighter than earthen terracotta adobe.
	if meanLuma["mediterranean"] <= meanLuma["adobe"]+0.12 {
		t.Fatalf("expected mediterranean luma (%.4f) > adobe luma (%.4f) + 0.12",
			meanLuma["mediterranean"], meanLuma["adobe"])
	}
	if meanRough["adobe"] < 0.75 || meanRough["peeling"] < 0.72 {
		t.Fatalf("expected matte stucco roughness, got adobe=%.4f peeling=%.4f",
			meanRough["adobe"], meanRough["peeling"])
	}
}

func TestTexStuccoWallSeamlessAndDeterministic(t *testing.T) {
	for _, style := range tstcwStyles {
		opts := tstcwOptions{
			Style:  style,
			Width:  96,
			Height: 96,
			Repeat: 3,
			Wear:   0.45,
			Seed:   77,
		}
		m1, err := tstcwSynthesize(opts)
		if err != nil {
			t.Fatalf("tstcwSynthesize(%s) #1: %v", style, err)
		}
		m2, err := tstcwSynthesize(opts)
		if err != nil {
			t.Fatalf("tstcwSynthesize(%s) #2: %v", style, err)
		}
		if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) ||
			!bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) ||
			!bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) ||
			!bytes.Equal(m1.AO.Pix, m2.AO.Pix) ||
			!bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
			t.Fatalf("style %s: non-deterministic output for identical seed", style)
		}

		optsDiff := opts
		optsDiff.Seed = 78
		m3, err := tstcwSynthesize(optsDiff)
		if err != nil {
			t.Fatalf("tstcwSynthesize(%s) diff seed: %v", style, err)
		}
		if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
			t.Fatalf("style %s: expected distinct output for different seed", style)
		}

		// Verify horizontal and vertical wrap continuity against adjacent interior step.
		lrEdge := tstcwMeanColDiff(m1.Height, 0, opts.Width-1)
		lrInterior := tstcwMeanColDiff(m1.Height, 0, 1)
		if math.Abs(lrEdge-lrInterior) > 8.0 {
			t.Fatalf("style %s: horizontal wrap discontinuity edge=%.2f interior=%.2f", style, lrEdge, lrInterior)
		}
		tbEdge := tstcwMeanRowDiff(m1.Height, 0, opts.Height-1)
		tbInterior := tstcwMeanRowDiff(m1.Height, 0, 1)
		if math.Abs(tbEdge-tbInterior) > 8.0 {
			t.Fatalf("style %s: vertical wrap discontinuity edge=%.2f interior=%.2f", style, tbEdge, tbInterior)
		}
		if m1.SeamlessEdgeDiff > 0.08 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f exceeds 0.08", style, m1.SeamlessEdgeDiff)
		}
	}
}

func TestTexStuccoWallWearTintRepeatAndTextOutput(t *testing.T) {
	// Wear variation on peeling style: high wear exposes more rough grey under-plaster (higher roughness, lower height).
	lowWear, err := tstcwSynthesize(tstcwOptions{
		Style:  "peeling",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.05,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("low wear synthesize: %v", err)
	}
	highWear, err := tstcwSynthesize(tstcwOptions{
		Style:  "peeling",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.95,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("high wear synthesize: %v", err)
	}
	if highWear.MeanHeight >= lowWear.MeanHeight-0.05 {
		t.Fatalf("expected high wear peeling height (%.4f) < low wear height (%.4f) - 0.05",
			highWear.MeanHeight, lowWear.MeanHeight)
	}
	if highWear.MeanRoughness <= lowWear.MeanRoughness+0.02 {
		t.Fatalf("expected high wear peeling roughness (%.4f) > low wear roughness (%.4f) + 0.02",
			highWear.MeanRoughness, lowWear.MeanRoughness)
	}

	// Tint variation shifts color channels cleanly.
	blueTinted, err := tstcwSynthesize(tstcwOptions{
		Style:  "mediterranean",
		Width:  48,
		Height: 48,
		Repeat: 3,
		Tint:   "#3B78C4",
		Wear:   0.2,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("blue tint synthesize: %v", err)
	}
	untinted, err := tstcwSynthesize(tstcwOptions{
		Style:  "mediterranean",
		Width:  48,
		Height: 48,
		Repeat: 3,
		Wear:   0.2,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("untinted synthesize: %v", err)
	}
	bTintR, _, bTintB := tstcwMeanRGB(blueTinted.Albedo)
	uR, _, uB := tstcwMeanRGB(untinted.Albedo)
	if (bTintB - bTintR) <= (uB - uR + 25.0) {
		t.Fatalf("expected blue tint to shift B-R upward: tinted(R=%.1f,B=%.1f) untinted(R=%.1f,B=%.1f)",
			bTintR, bTintB, uR, uB)
	}

	// Text mode CLI invocation with -tint and -repeat.
	outDir := filepath.Join(t.TempDir(), "text_out")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "stucco",
		"-o", outDir,
		"-preset", "sunbaked-adobe",
		"-size", "48",
		"-repeat", "4",
		"-tint", "#C86A42",
		"-weathering", "0.5",
		"-seed", "9",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=adobe") || !strings.Contains(stdout.String(), "repeat=4") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexStuccoWallNonSquare(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "wall")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "stucco", "-preset", "lime-stucco", "-o", outDir, "-size", "64x32"}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s", code, stderr.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		img := tstcwReadNRGBA(t, filepath.Join(outDir, name))
		if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 32 {
			t.Errorf("%s is %dx%d, want 64x32", name, b.Dx(), b.Dy())
		}
	}
}

func TestTexStuccoWallCLIValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "err_out")

	cases := [][]string{
		{"gen", "tex", "stucco", "-preset", "lime-stucco"},
		{"gen", "tex", "stucco", "-preset", "lime-stucco", "extra-arg", "-o", outDir},
		{"gen", "tex", "stucco", "-preset", "lime-stucco", "-o", outDir, "-preset", "unknown"},
		{"gen", "tex", "stucco", "-preset", "lime-stucco", "-o", outDir, "-size", "8"},
		{"gen", "tex", "stucco", "-preset", "lime-stucco", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "stucco", "-preset", "lime-stucco", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "stucco", "-preset", "lime-stucco", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "stucco", "-preset", "lime-stucco", "-o", outDir, "-weathering", "-0.1"},
		{"gen", "tex", "stucco", "-preset", "lime-stucco", "-o", outDir, "-weathering", "1.5"},
		{"gen", "tex", "stucco", "-preset", "lime-stucco", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "stucco", "-preset", "lime-stucco", "-o", outDir, "-tint", "#12345"},
		{"gen", "tex", "stucco", "-preset", "lime-stucco", "-o", outDir, "-mode", "normal"},
		{"gen", "tex", "stucco", "-preset", "peeling", "-o", outDir, "-out-normal", filepath.Join(outDir, "n.png")},
		{"gen", "tex", "stucco", "-o", filepath.Join(outDir, "a.png"), "-repeat", "2"},
		{"gen", "tex", "stucco", "-preset", "tuscan", "-o", filepath.Join(outDir, "a.png"), "-tint", "#ffffff"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tstcwReadNRGBA(t *testing.T, path string) *image.NRGBA {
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
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.Set(x-b.Min.X, y-b.Min.Y, img.At(x, y))
		}
	}
	return out
}

func tstcwMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tstcwMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tstcwMeanRGB(img *image.NRGBA) (r, g, b float64) {
	n := float64(img.Bounds().Dx() * img.Bounds().Dy())
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i])
		g += float64(img.Pix[i+1])
		b += float64(img.Pix[i+2])
	}
	return r / n, g / n, b / n
}

// tstcWallPresetOf maps kiln gen tex stuccowall's former -style values to the gen tex stucco -preset values that draw them.
var tstcWallPresetOf = map[string]string{"mediterranean": "lime-stucco", "adobe": "sunbaked-adobe", "peeling": "peeling"}
