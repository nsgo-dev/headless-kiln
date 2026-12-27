package texd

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

func TestTexDryEarthCLIAllStylesAndJSON(t *testing.T) {
	dir := t.TempDir()
	reports := make(map[string]tdryeReport, len(tdryeStyles))

	for _, style := range tdryeStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "earth_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "dirt",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.55",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tdryeResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 3 || doc.Wear != 0.55 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc.tdryeReport)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.01 {
				t.Fatalf("style %s: flat contrastStdDev=%.4f", style, doc.ContrastStdDev)
			}
			if doc.MeanHeight <= 0.05 || doc.MeanHeight >= 0.95 {
				t.Fatalf("style %s: implausible meanHeight=%.4f", style, doc.MeanHeight)
			}
			if doc.MeanRoughness <= 0.35 || doc.MeanRoughness >= 0.995 {
				t.Fatalf("style %s: implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.25 || doc.MeanAO >= 0.999 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}

			albedo := tdryeReadTestPNG(t, doc.Albedo)
			normal := tdryeReadTestPNG(t, doc.Normal)
			roughness := tdryeReadTestPNG(t, doc.Roughness)
			ao := tdryeReadTestPNG(t, doc.AO)
			height := tdryeReadTestPNG(t, doc.Height)

			for name, img := range map[string]*image.NRGBA{
				"albedo":    albedo,
				"normal":    normal,
				"roughness": roughness,
				"ao":        ao,
				"height":    height,
			} {
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds=%v, want 64x64", name, img.Bounds())
				}
			}

			// Normal map must have positive tangent-space Z and non-flat XY.
			var minNX, maxNX uint8 = 255, 0
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: expected tangent-space normal Z >= 128, got %d", style, normal.Pix[i+2])
				}
				if normal.Pix[i] < minNX {
					minNX = normal.Pix[i]
				}
				if normal.Pix[i] > maxNX {
					maxNX = normal.Pix[i]
				}
			}
			if maxNX-minNX < 12 {
				t.Fatalf("style %s: normal map X range too flat (%d..%d)", style, minNX, maxNX)
			}

			// Grayscale channels must have R==G==B and non-trivial dynamic range.
			for name, img := range map[string]*image.NRGBA{
				"roughness": roughness,
				"ao":        ao,
				"height":    height,
			} {
				var lo, hi uint8 = 255, 0
				for i := 0; i < len(img.Pix); i += 4 {
					r, g, b := img.Pix[i], img.Pix[i+1], img.Pix[i+2]
					if r != g || g != b {
						t.Fatalf("style %s %s: expected grayscale pixel, got (%d,%d,%d)", style, name, r, g, b)
					}
					if r < lo {
						lo = r
					}
					if r > hi {
						hi = r
					}
				}
				if hi-lo < 10 {
					t.Fatalf("style %s %s: unexpectedly flat grayscale range (%d..%d)", style, name, lo, hi)
				}
			}

			reports[style] = doc.tdryeReport
		})
	}

	// Physical contrast across the 3 styles:
	// Steppe is ultra-matte dusty earth; hardpan has lower mean roughness due to wind-scoured varnish stones.
	if reports["steppe"].MeanRoughness < 0.85 {
		t.Fatalf("expected steppe ultra-matte roughness >= 0.85, got %.4f", reports["steppe"].MeanRoughness)
	}
	if reports["hardpan"].MeanRoughness >= reports["steppe"].MeanRoughness-0.05 {
		t.Fatalf("expected hardpan roughness (%.4f) noticeably lower than steppe (%.4f)",
			reports["hardpan"].MeanRoughness, reports["steppe"].MeanRoughness)
	}
	if reports["hardpan"].StoneFraction <= reports["steppe"].StoneFraction+0.10 {
		t.Fatalf("expected hardpan stoneFraction (%.4f) > steppe (%.4f) + 0.10",
			reports["hardpan"].StoneFraction, reports["steppe"].StoneFraction)
	}
	if reports["packed-trail"].StoneFraction < 0.08 {
		t.Fatalf("expected trail to contain scattered pebbles (stoneFraction >= 0.08), got %.4f", reports["packed-trail"].StoneFraction)
	}
}

func TestTexDryEarthDirectoryOutputAndTintTextMode(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "hardpan_set") + string(os.PathSeparator)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "dirt",
		"-o", outDir,
		"-style", "hardpan",
		"-size", "48",
		"-repeat", "2",
		"-tint", "#B54A28",
		"-wear", "0.6",
		"-seed", "7",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex dirt text mode exit %d, stderr=%s", code, stderr.String())
	}

	if !strings.Contains(stdout.String(), "style=hardpan") || !strings.Contains(stdout.String(), "albedo.png") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	for _, fname := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		p := filepath.Join(outDir, fname)
		img := tdryeReadTestPNG(t, p)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s unexpected size %v", p, img.Bounds())
		}
	}

	// Verify -tint shifts albedo toward red/terracotta compared to untinted hardpan.
	tinted := tdryeReadTestPNG(t, filepath.Join(outDir, "albedo.png"))
	untinted := tdryeSynthesize(tdryeOptions{
		Width:  48,
		Height: 48,
		Repeat: 2,
		Style:  "hardpan",
		Wear:   0.6,
		Seed:   7,
	}).albedo

	tintedRB := tdryeMeanChannelDiffRB(tinted)
	untintedRB := tdryeMeanChannelDiffRB(untinted)
	if tintedRB <= untintedRB+12.0 {
		t.Fatalf("expected terracotta -tint to increase R-B channel delta: tinted=%.2f untinted=%.2f", tintedRB, untintedRB)
	}
}

func TestTexDryEarthDeterministicAndSeamless(t *testing.T) {
	dir := t.TempDir()
	prefA := filepath.Join(dir, "a")
	prefB := filepath.Join(dir, "b")
	prefC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		prefix string
		seed   string
	}{
		{prefA, "77"},
		{prefB, "77"},
		{prefC, "78"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "dirt",
			"-o", tc.prefix,
			"-style", "packed-trail",
			"-size", "64",
			"-repeat", "4",
			"-wear", "0.5",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed=%s failed: exit=%d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, suffix := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		a, err := os.ReadFile(filepath.Join(prefA, suffix))
		if err != nil {
			t.Fatalf("read %s: %v", filepath.Join(prefA, suffix), err)
		}
		b, err := os.ReadFile(filepath.Join(prefB, suffix))
		if err != nil {
			t.Fatalf("read %s: %v", filepath.Join(prefB, suffix), err)
		}
		c, err := os.ReadFile(filepath.Join(prefC, suffix))
		if err != nil {
			t.Fatalf("read %s: %v", filepath.Join(prefC, suffix), err)
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("%s: expected byte-identical output for identical seed", suffix)
		}
		if bytes.Equal(a, c) {
			t.Fatalf("%s: expected distinct output for different seeds", suffix)
		}
	}

	// Verify exact mathematical periodicity at u=0/1 and v=0/1, plus pixel-level edge continuity.
	for _, style := range tdryeStyles {
		opts := tdryeOptions{
			Width:  64,
			Height: 64,
			Repeat: 2,
			Style:  style,
			Wear:   0.5,
			Seed:   23,
		}
		seed := uint64(opts.Seed)*0x9E3779B97F4A7C15 + 0xBF58476D1CE4E5B9
		for i := 0; i < 32; i++ {
			tVal := (float64(i) + 0.5) / 32.0
			sU0 := tdryeEvalPixel(0.0, tVal, opts, seed)
			sU1 := tdryeEvalPixel(1.0, tVal, opts, seed)
			if math.Abs(sU0.height-sU1.height) > 1e-9 ||
				math.Abs(sU0.roughness-sU1.roughness) > 1e-9 ||
				math.Abs(sU0.albedo.r-sU1.albedo.r) > 1e-9 {
				t.Fatalf("style %s: horizontal periodicity mismatch at v=%.4f: u=0 %+v vs u=1 %+v", style, tVal, sU0, sU1)
			}
			sV0 := tdryeEvalPixel(tVal, 0.0, opts, seed)
			sV1 := tdryeEvalPixel(tVal, 1.0, opts, seed)
			if math.Abs(sV0.height-sV1.height) > 1e-9 ||
				math.Abs(sV0.roughness-sV1.roughness) > 1e-9 ||
				math.Abs(sV0.albedo.r-sV1.albedo.r) > 1e-9 {
				t.Fatalf("style %s: vertical periodicity mismatch at u=%.4f: v=0 %+v vs v=1 %+v", style, tVal, sV0, sV1)
			}
		}

		maps := tdryeSynthesize(opts)
		if maps.seamlessEdgeDiff > 0.16 {
			t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.16", style, maps.seamlessEdgeDiff)
		}

		lrHeight := tdryeMeanColDiff(maps.height, 0, 63)
		meanIntLR := tdryeMeanInteriorColDiff(maps.height)
		if lrHeight > meanIntLR*1.65+4.0 {
			t.Fatalf("style %s: horizontal height seam discontinuity edge=%.2f meanInterior=%.2f", style, lrHeight, meanIntLR)
		}

		tbHeight := tdryeMeanRowDiff(maps.height, 0, 63)
		meanIntTB := tdryeMeanInteriorRowDiff(maps.height)
		if tbHeight > meanIntTB*1.65+4.0 {
			t.Fatalf("style %s: vertical height seam discontinuity edge=%.2f meanInterior=%.2f", style, tbHeight, meanIntTB)
		}
	}
}

func TestTexDryEarthCLIValidation(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "earth")

	cases := [][]string{
		{"gen", "tex", "dirt", "-style", "steppe"},
		{"gen", "tex", "dirt", "-style", "steppe", "unexpected-arg", "-o", out},
		{"gen", "tex", "dirt", "-o", out, "-style", "mudflat"},
		{"gen", "tex", "dirt", "-style", "steppe", "-o", out, "-size", "8"},
		{"gen", "tex", "dirt", "-style", "steppe", "-o", out, "-size", "8192"},
		{"gen", "tex", "dirt", "-style", "steppe", "-o", out, "-repeat", "0"},
		{"gen", "tex", "dirt", "-style", "steppe", "-o", out, "-repeat", "32"},
		{"gen", "tex", "dirt", "-style", "steppe", "-o", out, "-wear", "-0.1"},
		{"gen", "tex", "dirt", "-style", "steppe", "-o", out, "-wear", "1.5"},
		{"gen", "tex", "dirt", "-style", "steppe", "-o", out, "-tint", "not-a-color"},
		{"gen", "tex", "dirt", "-style", "steppe", "-o", out, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tdryeReadTestPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	nrgba, ok := img.(*image.NRGBA)
	if ok {
		return nrgba
	}
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func tdryeMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tdryeMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tdryeMeanInteriorColDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w-1; x++ {
		sum += tdryeMeanColDiff(img, x, x+1)
	}
	return sum / float64(w-1)
}

func tdryeMeanInteriorRowDiff(img *image.NRGBA) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h-1; y++ {
		sum += tdryeMeanRowDiff(img, y, y+1)
	}
	return sum / float64(h-1)
}

func tdryeMeanChannelDiffRB(img *image.NRGBA) float64 {
	var sum float64
	n := len(img.Pix) / 4
	for i := 0; i < len(img.Pix); i += 4 {
		sum += float64(img.Pix[i]) - float64(img.Pix[i+2])
	}
	return sum / float64(n)
}
