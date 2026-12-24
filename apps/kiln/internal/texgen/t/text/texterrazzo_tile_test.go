package text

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

func TestTexTerrazzoTileAllStylesAndFiles(t *testing.T) {
	styles := []string{"venetian", "modern", "basalt"}
	reports := make(map[string]ttrztReport, len(styles))

	for _, style := range styles {
		outDir := filepath.Join(t.TempDir(), style)
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "terrazzo",
			"-o", outDir,
			"-style", ttrzTileStyleOf[style],
			"-size", "64",
			"-repeat", "2",
			"-wear", "0.15",
			"-seed", "42",
			"-json",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("style=%s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
		}

		var doc ttrztResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("style=%s unmarshal json: %v\n%s", style, err, stdout.String())
		}
		if !doc.OK || doc.Command != "gen" ||
			doc.Style != style || doc.Size != 64 || doc.Repeat != 2 || doc.Seed != 42 {
			t.Fatalf("style=%s unexpected doc: %+v", style, doc)
		}
		if doc.ChipCoverage <= 0.15 || doc.ChipCoverage >= 0.98 {
			t.Fatalf("style=%s unexpected chip coverage %.4f", style, doc.ChipCoverage)
		}
		if doc.MeanRoughness <= 0 || doc.MeanAO <= 0 || doc.MeanHeight <= 0 {
			t.Fatalf("style=%s expected positive PBR metrics: %+v", style, doc)
		}

		reports[style] = doc.ttrztReport

		expectedFiles := []string{
			filepath.Join(outDir, "albedo.png"),
			filepath.Join(outDir, "normal.png"),
			filepath.Join(outDir, "roughness.png"),
			filepath.Join(outDir, "ao.png"),
			filepath.Join(outDir, "height.png"),
		}
		for _, p := range expectedFiles {
			img := ttrztReadPNG(t, p)
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("style=%s %s unexpected bounds %v", style, p, img.Bounds())
			}
		}

		// Verify normal map Z channel is positive tangent-space (>= 128).
		normal := ttrztReadPNG(t, filepath.Join(outDir, "normal.png"))
		for i := 0; i < len(normal.Pix); i += 4 {
			if normal.Pix[i+2] < 128 {
				t.Fatalf("style=%s expected normal Z >= 128, got %d", style, normal.Pix[i+2])
			}
		}

		// Verify roughness, ao, and height are grayscale.
		for _, name := range []string{"roughness.png", "ao.png", "height.png"} {
			img := ttrztReadPNG(t, filepath.Join(outDir, name))
			for i := 0; i < len(img.Pix); i += 4 {
				if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
					t.Fatalf("style=%s %s expected grayscale, got (%d,%d,%d)", style, name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
				}
			}
		}
	}

	// Basalt dark matrix should be significantly darker than Venetian ivory or Modern light-grey.
	if reports["basalt"].MeanLuminance >= reports["venetian"].MeanLuminance-0.20 {
		t.Fatalf("expected basalt luminance (%.4f) < venetian (%.4f) - 0.20",
			reports["basalt"].MeanLuminance, reports["venetian"].MeanLuminance)
	}
	if reports["basalt"].MeanLuminance >= reports["modern"].MeanLuminance-0.20 {
		t.Fatalf("expected basalt luminance (%.4f) < modern (%.4f) - 0.20",
			reports["basalt"].MeanLuminance, reports["modern"].MeanLuminance)
	}
}

func TestTexTerrazzoTileTextOutputAndDeterminism(t *testing.T) {
	base := t.TempDir()
	dirA := filepath.Join(base, "a")
	dirB := filepath.Join(base, "b")
	dirC := filepath.Join(base, "c")

	for _, tc := range []struct {
		dir  string
		seed string
	}{
		{dirA, "101"},
		{dirB, "101"},
		{dirC, "102"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "terrazzo",
			"-o", tc.dir,
			"-style", "modern-tile",
			"-size", "64",
			"-repeat", "2",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed=%s exit %d stderr=%s", tc.seed, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), tc.dir) || !strings.Contains(stdout.String(), "style=modern") {
			t.Fatalf("unexpected text output: %q", stdout.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		aBytes := ttrztReadFileBytes(t, filepath.Join(dirA, name))
		bBytes := ttrztReadFileBytes(t, filepath.Join(dirB, name))
		cBytes := ttrztReadFileBytes(t, filepath.Join(dirC, name))
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("%s expected byte-identical deterministic output for same seed", name)
		}
		if bytes.Equal(aBytes, cBytes) {
			t.Fatalf("%s expected distinct output for different seeds", name)
		}
	}
}

func TestTexTerrazzoTileWearAndTintVariations(t *testing.T) {
	base := t.TempDir()
	dirClean := filepath.Join(base, "clean")
	dirWorn := filepath.Join(base, "worn")
	dirTinted := filepath.Join(base, "tinted")

	runJSON := func(args ...string) ttrztResult {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"gen", "tex", "terrazzo", "-json"}, args...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("args %v failed with exit %d: stderr=%s", args, code, stderr.String())
		}
		var doc ttrztResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		return doc
	}

	clean := runJSON("-o", dirClean, "-style", "venetian-tile", "-size", "64", "-wear", "0.0", "-seed", "7")
	worn := runJSON("-o", dirWorn, "-style", "venetian-tile", "-size", "64", "-wear", "0.9", "-seed", "7")
	tinted := runJSON("-o", dirTinted, "-style", "venetian-tile", "-size", "64", "-wear", "0.0", "-base-color", "#204080", "-seed", "7")

	if worn.MeanRoughness <= clean.MeanRoughness+0.05 {
		t.Fatalf("expected worn roughness (%.4f) > clean roughness (%.4f) + 0.05", worn.MeanRoughness, clean.MeanRoughness)
	}
	if tinted.Tint != "#204080" {
		t.Fatalf("expected tint=#204080 in report, got %q", tinted.Tint)
	}
	if tinted.MeanLuminance >= clean.MeanLuminance-0.05 {
		t.Fatalf("expected dark blue tint luminance (%.4f) < clean ivory luminance (%.4f) - 0.05",
			tinted.MeanLuminance, clean.MeanLuminance)
	}

	cleanAlbedo := ttrztReadFileBytes(t, filepath.Join(dirClean, "albedo.png"))
	tintedAlbedo := ttrztReadFileBytes(t, filepath.Join(dirTinted, "albedo.png"))
	if bytes.Equal(cleanAlbedo, tintedAlbedo) {
		t.Fatalf("expected -tint to change albedo output")
	}
}

func TestTexTerrazzoTileSeamlessPeriodicity(t *testing.T) {
	maps := ttrztSynthesize(ttrztOptions{
		Style:  "venetian",
		Size:   64,
		Repeat: 2,
		Wear:   0.3,
		Seed:   17,
	})

	lrEdge := ttrztMeanColDiff(maps.Height, 0, 63)
	lrInterior := ttrztMeanColDiff(maps.Height, 15, 16)
	if math.Abs(lrEdge-lrInterior) > 20.0 {
		t.Fatalf("expected seamless horizontal continuity, got edgeDiff=%.2f interiorDiff=%.2f", lrEdge, lrInterior)
	}

	tbEdge := ttrztMeanRowDiff(maps.Height, 0, 63)
	tbInterior := ttrztMeanRowDiff(maps.Height, 15, 16)
	if math.Abs(tbEdge-tbInterior) > 20.0 {
		t.Fatalf("expected seamless vertical continuity, got edgeDiff=%.2f interiorDiff=%.2f", tbEdge, tbInterior)
	}
}

func TestTexTerrazzoTileCLIUsageErrors(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")

	cases := [][]string{
		{"gen", "tex", "terrazzo", "-style", "venetian-tile"},
		{"gen", "tex", "terrazzo", "-style", "venetian-tile", "extra", "-o", dir},
		{"gen", "tex", "terrazzo", "-style", "venetian-tile", "-o", dir, "-style", "unknown"},
		{"gen", "tex", "terrazzo", "-style", "venetian-tile", "-o", dir, "-size", "8"},
		{"gen", "tex", "terrazzo", "-style", "venetian-tile", "-o", dir, "-size", "8192"},
		{"gen", "tex", "terrazzo", "-style", "venetian-tile", "-o", dir, "-repeat", "0"},
		{"gen", "tex", "terrazzo", "-style", "venetian-tile", "-o", dir, "-repeat", "32"},
		{"gen", "tex", "terrazzo", "-style", "venetian-tile", "-o", dir, "-wear", "-0.1"},
		{"gen", "tex", "terrazzo", "-style", "venetian-tile", "-o", dir, "-wear", "1.5"},
		{"gen", "tex", "terrazzo", "-style", "venetian-tile", "-o", dir, "-base-color", "not-hex"},
		{"gen", "tex", "terrazzo", "-style", "venetian-tile", "-o", dir, "-base-color", "#12345"},
		{"gen", "tex", "terrazzo", "-style", "basalt", "-o", dir, "-size", "64x32"},
		{"gen", "tex", "terrazzo", "-style", "basalt", "-o", dir, "-mode", "height"},
		{"gen", "tex", "terrazzo", "-style", "modern-tile", "-o", dir, "-density", "1.5"},
		{"gen", "tex", "terrazzo", "-o", filepath.Join(dir, "a.png"), "-repeat", "2"},
		{"gen", "tex", "terrazzo", "-style", "dark", "-o", filepath.Join(dir, "a.png"), "-wear", "0.5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func ttrztReadPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	raw, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	b := raw.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.Set(x, y, raw.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func ttrztReadFileBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func ttrztMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func ttrztMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

// ttrzTileStyleOf maps kiln gen tex terrazzotile's former -style values to the gen tex terrazzo values that draw them.
var ttrzTileStyleOf = map[string]string{"venetian": "venetian-tile", "modern": "modern-tile", "basalt": "basalt"}
