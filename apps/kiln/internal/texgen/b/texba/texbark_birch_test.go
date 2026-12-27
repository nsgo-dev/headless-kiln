package texba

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

func TestTexBarkBirchAllStylesAndCLIJSON(t *testing.T) {
	dir := t.TempDir()

	lumaByStyle := make(map[string]float64, len(tbrkbValidStyles))
	roughByStyle := make(map[string]float64, len(tbrkbValidStyles))
	warmthByStyle := make(map[string]float64, len(tbrkbValidStyles))

	for _, style := range tbrkbValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "birch_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "bark",
				"-o", outDir,
				"-species", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.45",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tbrkbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw=%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 3 || doc.Seed != 101 || doc.OutDir != outDir {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.98 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.2 || doc.MeanRoughness >= 0.99 {
				t.Fatalf("style %s: implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.2 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}

			expectedFiles := []string{
				filepath.Join(outDir, "albedo.png"),
				filepath.Join(outDir, "normal.png"),
				filepath.Join(outDir, "roughness.png"),
				filepath.Join(outDir, "ao.png"),
				filepath.Join(outDir, "height.png"),
			}
			if doc.Albedo != expectedFiles[0] || doc.Normal != expectedFiles[1] ||
				doc.Roughness != expectedFiles[2] || doc.AO != expectedFiles[3] ||
				doc.Height != expectedFiles[4] {
				t.Fatalf("unexpected map paths: %+v", doc)
			}

			albedo := tbrkbReadPNG(t, doc.Albedo)
			normal := tbrkbReadPNG(t, doc.Normal)
			rough := tbrkbReadPNG(t, doc.Roughness)
			ao := tbrkbReadPNG(t, doc.AO)
			height := tbrkbReadPNG(t, doc.Height)

			for name, img := range map[string]*image.NRGBA{
				"albedo":    albedo,
				"normal":    normal,
				"roughness": rough,
				"ao":        ao,
				"height":    height,
			} {
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s: got %v, want 64x64", name, img.Bounds())
				}
			}

			// Verify tangent-space normals face outward (B >= 128).
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, normal.Pix[i+2], i/4)
				}
			}

			// Verify grayscale maps have R == G == B.
			for name, img := range map[string]*image.NRGBA{
				"roughness": rough,
				"ao":        ao,
				"height":    height,
			} {
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("style %s %s: non-grayscale pixel (%d,%d,%d)", style, name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}

			lumaByStyle[style] = doc.MeanLuminance
			roughByStyle[style] = doc.MeanRoughness
			warmthByStyle[style] = tbrkbMeanWarmth(albedo)
		})
	}

	// White paper-birch birch must be clearly brighter and smoother than blackened fissured mature-birch birch.
	if lumaByStyle[tbrkbStylePaper] <= lumaByStyle[tbrkbStyleMature]+0.15 {
		t.Fatalf("expected paper-birch luminance (%.4f) > mature-birch (%.4f) + 0.15",
			lumaByStyle[tbrkbStylePaper], lumaByStyle[tbrkbStyleMature])
	}
	if roughByStyle[tbrkbStyleMature] <= roughByStyle[tbrkbStylePaper]+0.12 {
		t.Fatalf("expected mature-birch roughness (%.4f) > paper-birch (%.4f) + 0.12",
			roughByStyle[tbrkbStyleMature], roughByStyle[tbrkbStylePaper])
	}
	// Peeling birch reveals warm cinnamon-orange/amber inner cambium, raising R-B warmth over paper birch.
	if warmthByStyle[tbrkbStylePeeling] <= warmthByStyle[tbrkbStylePaper]+0.04 {
		t.Fatalf("expected peeling-birch warmth (%.4f) > paper-birch (%.4f) + 0.04",
			warmthByStyle[tbrkbStylePeeling], warmthByStyle[tbrkbStylePaper])
	}

	// Text output mode.
	textDir := filepath.Join(dir, "text_out")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "bark",
		"-o", textDir,
		"-species", "peeling-birch",
		"-size", "32",
		"-repeat", "2",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) || !strings.Contains(stdout.String(), "species=peeling-birch") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexBarkBirchSeamlessAndDeterministic(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		outDir string
		seed   string
	}{
		{dirA, "77"},
		{dirB, "77"},
		{dirC, "78"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "bark",
			"-o", tc.outDir,
			"-species", "peeling-birch",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.5",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: exit=%d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, fname := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bA, err := os.ReadFile(filepath.Join(dirA, fname))
		if err != nil {
			t.Fatalf("read A/%s: %v", fname, err)
		}
		bB, err := os.ReadFile(filepath.Join(dirB, fname))
		if err != nil {
			t.Fatalf("read B/%s: %v", fname, err)
		}
		bC, err := os.ReadFile(filepath.Join(dirC, fname))
		if err != nil {
			t.Fatalf("read C/%s: %v", fname, err)
		}
		if !bytes.Equal(bA, bB) {
			t.Fatalf("%s: expected deterministic byte-identical output for same seed", fname)
		}
		if bytes.Equal(bA, bC) {
			t.Fatalf("%s: expected distinct output for different seeds", fname)
		}
	}

	// Verify seamless wrap continuity across left/right and top/bottom edges for all styles.
	for _, style := range tbrkbValidStyles {
		maps, err := tbrkbSynthesize(tbrkbOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 3,
			Wear:   0.4,
			Seed:   19,
		})
		if err != nil {
			t.Fatalf("tbrkbSynthesize(%s): %v", style, err)
		}
		lrEdge := tbrkbMeanColDiff(maps.height, 0, 127)
		lrInner := tbrkbMeanInteriorColDiff(maps.height)
		if lrEdge > lrInner*1.65+2.0 {
			t.Fatalf("style %s: horizontal height seam mismatch edge=%.2f inner=%.2f", style, lrEdge, lrInner)
		}
		tbEdge := tbrkbMeanRowDiff(maps.height, 0, 127)
		tbInner := tbrkbMeanInteriorRowDiff(maps.height)
		if tbEdge > tbInner*1.65+2.0 {
			t.Fatalf("style %s: vertical height seam mismatch edge=%.2f inner=%.2f", style, tbEdge, tbInner)
		}
		if maps.seamlessEdgeDiff > 0.14 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f exceeds 0.14", style, maps.seamlessEdgeDiff)
		}
	}
}

func TestTexBarkBirchWearAndTintVariations(t *testing.T) {
	// Wear variation on peeling: higher wear exposes more warm inner cambium bark.
	lowWear, err := tbrkbSynthesize(tbrkbOptions{
		Style:  tbrkbStylePeeling,
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.05,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("lowWear: %v", err)
	}
	highWear, err := tbrkbSynthesize(tbrkbOptions{
		Style:  tbrkbStylePeeling,
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.95,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("highWear: %v", err)
	}
	if tbrkbMeanWarmth(highWear.albedo) <= tbrkbMeanWarmth(lowWear.albedo)+0.05 {
		t.Fatalf("expected high-wear peeling-birch warmth (%.4f) > low-wear (%.4f) + 0.05",
			tbrkbMeanWarmth(highWear.albedo), tbrkbMeanWarmth(lowWear.albedo))
	}

	// Wear variation on mature: higher wear lowers luminance and raises roughness via deeper cork fissures.
	matureLow, err := tbrkbSynthesize(tbrkbOptions{
		Style:  tbrkbStyleMature,
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.1,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("matureLow: %v", err)
	}
	matureHigh, err := tbrkbSynthesize(tbrkbOptions{
		Style:  tbrkbStyleMature,
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.9,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("matureHigh: %v", err)
	}
	if matureHigh.meanLuminance >= matureLow.meanLuminance-0.04 {
		t.Fatalf("expected high-wear mature-birch luminance (%.4f) < low-wear (%.4f) - 0.04",
			matureHigh.meanLuminance, matureLow.meanLuminance)
	}
	if matureHigh.meanRoughness <= matureLow.meanRoughness+0.02 {
		t.Fatalf("expected high-wear mature-birch roughness (%.4f) > low-wear (%.4f) + 0.02",
			matureHigh.meanRoughness, matureLow.meanRoughness)
	}

	// Tint variation on paper birch: warm amber tint vs cool blue tint.
	warmTint, err := tbrkbSynthesize(tbrkbOptions{
		Style:  tbrkbStylePaper,
		Width:  64,
		Height: 64,
		Repeat: 3,
		Tint:   "#E09050",
		Wear:   0.2,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("warmTint: %v", err)
	}
	coolTint, err := tbrkbSynthesize(tbrkbOptions{
		Style:  tbrkbStylePaper,
		Width:  64,
		Height: 64,
		Repeat: 3,
		Tint:   "#6098E0",
		Wear:   0.2,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("coolTint: %v", err)
	}
	if tbrkbMeanWarmth(warmTint.albedo) <= tbrkbMeanWarmth(coolTint.albedo)+0.15 {
		t.Fatalf("expected warm tint warmth (%.4f) > cool tint (%.4f) + 0.15",
			tbrkbMeanWarmth(warmTint.albedo), tbrkbMeanWarmth(coolTint.albedo))
	}
}

func TestTexBarkBirchCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "bark", "-species", "paper-birch"},
		{"gen", "tex", "bark", "-species", "paper-birch", "extra", "-o", outDir},
		{"gen", "tex", "bark", "-o", outDir, "-species", "unknown"},
		{"gen", "tex", "bark", "-species", "paper-birch", "-o", outDir, "-size", "8"},
		{"gen", "tex", "bark", "-species", "paper-birch", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "bark", "-species", "paper-birch", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "bark", "-species", "paper-birch", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "bark", "-species", "paper-birch", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "bark", "-species", "paper-birch", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "bark", "-species", "paper-birch", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "bark", "-species", "paper-birch", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}

func tbrkbReadPNG(t *testing.T, path string) *image.NRGBA {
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
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.Set(x-b.Min.X, y-b.Min.Y, img.At(x, y))
		}
	}
	return dst
}

func tbrkbMeanWarmth(img *image.NRGBA) float64 {
	b := img.Bounds()
	total := b.Dx() * b.Dy()
	if total == 0 {
		return 0
	}
	var sum float64
	for i := 0; i < len(img.Pix); i += 4 {
		sum += (float64(img.Pix[i]) - float64(img.Pix[i+2])) / 255.0
	}
	return sum / float64(total)
}

func tbrkbMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(x0, y)
		c1 := img.NRGBAAt(x1, y)
		sum += math.Abs(float64(c0.R) - float64(c1.R))
	}
	return sum / float64(h)
}

func tbrkbMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, y0)
		c1 := img.NRGBAAt(x, y1)
		sum += math.Abs(float64(c0.R) - float64(c1.R))
	}
	return sum / float64(w)
}

func tbrkbMeanInteriorColDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w-1; x++ {
		sum += tbrkbMeanColDiff(img, x, x+1)
	}
	return sum / float64(w-1)
}

func tbrkbMeanInteriorRowDiff(img *image.NRGBA) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h-1; y++ {
		sum += tbrkbMeanRowDiff(img, y, y+1)
	}
	return sum / float64(h-1)
}
