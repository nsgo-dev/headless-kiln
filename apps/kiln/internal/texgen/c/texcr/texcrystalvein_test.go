package texcr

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

func TestTexCrystalVeinAllStylesAndCLIOutput(t *testing.T) {
	dir := t.TempDir()

	for _, style := range tcrsvStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "crystalvein",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.3",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc tcrsvResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Style != style || doc.Size != 64 || doc.Repeat != 3 || doc.Wear != 0.3 || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.ContrastStdDev <= 0.03 {
				t.Fatalf("style %s: unexpectedly flat luminance/contrast: %+v", style, doc)
			}
			if doc.CrystalFraction <= 0.05 || doc.CrystalFraction >= 0.85 {
				t.Fatalf("style %s: crystalFraction=%.4f out of expected vein range", style, doc.CrystalFraction)
			}
			if doc.MeanRoughness <= 0.25 || doc.MeanRoughness >= 0.92 {
				t.Fatalf("style %s: meanRoughness=%.4f out of expected rock+crystal blend range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.30 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of expected range", style, doc.MeanAO)
			}

			expectedFiles := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, gotPath := range expectedFiles {
				wantPath := filepath.Join(outDir, name)
				if gotPath != wantPath {
					t.Fatalf("%s path = %q, want %q", name, gotPath, wantPath)
				}
				img := clikittest.ReadNRGBA(t, wantPath)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", name, img.Bounds())
				}
			}

			normal := clikittest.ReadNRGBA(t, doc.Normal)
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: expected positive tangent-space normal Z, got B=%d", style, normal.Pix[i+2])
				}
			}

			// Verify grayscale maps and strong glossy-crystal vs matte-stone roughness spread.
			rough := clikittest.ReadNRGBA(t, doc.Roughness)
			var minRough, maxRough uint8 = 255, 0
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := clikittest.ReadNRGBA(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
					if p == doc.Roughness {
						if img.Pix[i] < minRough {
							minRough = img.Pix[i]
						}
						if img.Pix[i] > maxRough {
							maxRough = img.Pix[i]
						}
					}
				}
			}
			if int(maxRough)-int(minRough) < 120 {
				t.Fatalf("style %s: expected strong specular contrast between glossy crystals and matte rock, got roughness range [%d..%d] (img=%v)", style, minRough, maxRough, rough.Bounds())
			}
		})
	}

	// Verify human-readable text output mode.
	textDir := filepath.Join(dir, "text_out")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "crystalvein",
		"-o", textDir,
		"-style", "mana",
		"-size", "32",
		"-repeat", "2",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) || !strings.Contains(stdout.String(), "style=mana") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexCrystalVeinDeterminismAndSeamless(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		outDir string
		seed   string
	}{
		{dirA, "99"},
		{dirB, "99"},
		{dirC, "100"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "crystalvein",
			"-o", tc.outDir,
			"-style", "emerald",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.4",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		aBytes, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A/%s: %v", name, err)
		}
		bBytes, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B/%s: %v", name, err)
		}
		cBytes, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatalf("read C/%s: %v", name, err)
		}
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("%s is not byte-identical for identical seed", name)
		}
		if bytes.Equal(aBytes, cBytes) {
			t.Fatalf("%s should differ for distinct seeds", name)
		}
	}

	// Verify exact mathematical periodicity of noise and Voronoi primitives.
	for i := 0; i < 16; i++ {
		tVal := float64(i) / 16.0
		if d := math.Abs(tcrsvTileFBM(0, tVal, 6, 6, 4, 123) - tcrsvTileFBM(1, tVal, 6, 6, 4, 123)); d > 1e-12 {
			t.Fatalf("FBM horizontal periodicity mismatch at v=%g: diff=%g", tVal, d)
		}
		if d := math.Abs(tcrsvTileFBM(tVal, 0, 6, 6, 4, 123) - tcrsvTileFBM(tVal, 1, 6, 6, 4, 123)); d > 1e-12 {
			t.Fatalf("FBM vertical periodicity mismatch at u=%g: diff=%g", tVal, d)
		}
		v0 := tcrsvTileVoronoi(0, tVal, 5, 5, 456)
		v1 := tcrsvTileVoronoi(1, tVal, 5, 5, 456)
		if math.Abs(v0.f1-v1.f1) > 1e-12 || math.Abs(v0.edge-v1.edge) > 1e-12 {
			t.Fatalf("Voronoi horizontal periodicity mismatch at v=%g: %+v vs %+v", tVal, v0, v1)
		}
		v2 := tcrsvTileVoronoi(tVal, 0, 5, 5, 456)
		v3 := tcrsvTileVoronoi(tVal, 1, 5, 5, 456)
		if math.Abs(v2.f1-v3.f1) > 1e-12 || math.Abs(v2.edge-v3.edge) > 1e-12 {
			t.Fatalf("Voronoi vertical periodicity mismatch at u=%g: %+v vs %+v", tVal, v2, v3)
		}
	}

	// Verify seamless wrap continuity across opposite edges for all 3 styles.
	for _, style := range tcrsvStyles {
		maps, err := tcrsvSynthesize(tcrsvOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 3,
			Wear:   0.35,
			Seed:   17,
		})
		if err != nil {
			t.Fatalf("tcrsvSynthesize(%s): %v", style, err)
		}
		lrEdge := tcrsvMeanColDiff(maps.height, 0, 127)
		lrNeighbor := 0.5 * (tcrsvMeanColDiff(maps.height, 0, 1) + tcrsvMeanColDiff(maps.height, 126, 127))
		if math.Abs(lrEdge-lrNeighbor) > 8.0 {
			t.Fatalf("style %s: horizontal height seam discontinuity edge=%.2f neighbor=%.2f", style, lrEdge, lrNeighbor)
		}
		tbEdge := tcrsvMeanRowDiff(maps.height, 0, 127)
		tbNeighbor := 0.5 * (tcrsvMeanRowDiff(maps.height, 0, 1) + tcrsvMeanRowDiff(maps.height, 126, 127))
		if math.Abs(tbEdge-tbNeighbor) > 8.0 {
			t.Fatalf("style %s: vertical height seam discontinuity edge=%.2f neighbor=%.2f", style, tbEdge, tbNeighbor)
		}
		albedoNeighbor := tcrsvMeanNeighborRGBDiff(maps.albedo)
		if math.Abs(maps.report.SeamlessEdgeDiff-albedoNeighbor) > 0.04 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f diverges from neighbor=%.4f", style, maps.report.SeamlessEdgeDiff, albedoNeighbor)
		}
	}
}

func TestTexCrystalVeinWearAndTintVariations(t *testing.T) {
	lowWear, err := tcrsvSynthesize(tcrsvOptions{
		Style:  "amethyst",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.0,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("low wear synthesize: %v", err)
	}
	highWear, err := tcrsvSynthesize(tcrsvOptions{
		Style:  "amethyst",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   1.0,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("high wear synthesize: %v", err)
	}
	if highWear.report.MeanRoughness <= lowWear.report.MeanRoughness+0.02 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear roughness (%.4f) + 0.02",
			highWear.report.MeanRoughness, lowWear.report.MeanRoughness)
	}
	if bytes.Equal(lowWear.albedo.Pix, highWear.albedo.Pix) {
		t.Fatal("expected wear variation to alter albedo")
	}

	// Verify -tint shifts crystal color toward the requested hex tint.
	baseEmerald, err := tcrsvSynthesize(tcrsvOptions{
		Style:  "emerald",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.25,
		Seed:   12,
	})
	if err != nil {
		t.Fatalf("base emerald: %v", err)
	}
	rubyTinted, err := tcrsvSynthesize(tcrsvOptions{
		Style:  "emerald",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Tint:   "#E62E2D",
		Wear:   0.25,
		Seed:   12,
	})
	if err != nil {
		t.Fatalf("ruby tinted emerald: %v", err)
	}
	baseR, baseG, _ := tcrsvMeanRGB(baseEmerald.albedo)
	tintR, tintG, _ := tcrsvMeanRGB(rubyTinted.albedo)
	if tintR <= baseR+12.0 {
		t.Fatalf("expected red tint to increase mean R significantly: baseR=%.2f tintR=%.2f", baseR, tintR)
	}
	if tintG >= baseG-8.0 {
		t.Fatalf("expected red tint on emerald to decrease mean G: baseG=%.2f tintG=%.2f", baseG, tintG)
	}
}

func TestTexCrystalVeinCLIValidation(t *testing.T) {
	dir := t.TempDir()

	cases := [][]string{
		{"gen", "tex", "crystalvein"},
		{"gen", "tex", "crystalvein", "unexpected-arg", "-o", dir},
		{"gen", "tex", "crystalvein", "-o", dir, "-style", "obsidian"},
		{"gen", "tex", "crystalvein", "-o", dir, "-size", "8"},
		{"gen", "tex", "crystalvein", "-o", dir, "-size", "8192"},
		{"gen", "tex", "crystalvein", "-o", dir, "-repeat", "0"},
		{"gen", "tex", "crystalvein", "-o", dir, "-repeat", "32"},
		{"gen", "tex", "crystalvein", "-o", dir, "-wear", "-0.1"},
		{"gen", "tex", "crystalvein", "-o", dir, "-wear", "1.5"},
		{"gen", "tex", "crystalvein", "-o", dir, "-tint", "purple"},
		{"gen", "tex", "crystalvein", "-o", dir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tcrsvMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tcrsvMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tcrsvMeanNeighborRGBDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var sum float64
	for y := 0; y < h; y++ {
		o0 := img.PixOffset(0, y)
		o1 := img.PixOffset(1, y)
		o2 := img.PixOffset(w-2, y)
		o3 := img.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += 0.5 * (math.Abs(float64(img.Pix[o0+c])-float64(img.Pix[o1+c])) +
				math.Abs(float64(img.Pix[o2+c])-float64(img.Pix[o3+c])))
		}
	}
	for x := 0; x < w; x++ {
		o0 := img.PixOffset(x, 0)
		o1 := img.PixOffset(x, 1)
		o2 := img.PixOffset(x, h-2)
		o3 := img.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += 0.5 * (math.Abs(float64(img.Pix[o0+c])-float64(img.Pix[o1+c])) +
				math.Abs(float64(img.Pix[o2+c])-float64(img.Pix[o3+c])))
		}
	}
	return sum / (float64(w+h) * 3.0 * 255.0)
}

func tcrsvMeanRGB(img *image.NRGBA) (r, g, b float64) {
	n := float64(img.Bounds().Dx() * img.Bounds().Dy())
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i])
		g += float64(img.Pix[i+1])
		b += float64(img.Pix[i+2])
	}
	return r / n, g / n, b / n
}
