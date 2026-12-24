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

func TestTexDiamondCheckPlateCLIAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	lumaByStyle := make(map[string]float64, len(tchkpStyles))

	for _, style := range tchkpStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "plate_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "diamond", "-preset", "teardrop",
				"-o", prefix,
				"-preset", tchkpPresetFor(style),
				"-size", "64",
				"-cells", "4",
				"-wear", "0.35",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool       `json:"ok"`
				Command          string     `json:"command"`
				Out              string     `json:"out"`
				Style            string     `json:"style"`
				Size             int        `json:"size"`
				Repeat           int        `json:"repeat"`
				Wear             float64    `json:"wear"`
				Seed             int64      `json:"seed"`
				Maps             tchkpPaths `json:"maps"`
				TreadCoverage    float64    `json:"treadCoverage"`
				MeanLuminance    float64    `json:"meanLuminance"`
				MeanRoughness    float64    `json:"meanRoughness"`
				MeanAO           float64    `json:"meanAO"`
				SeamlessEdgeDiff float64    `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.TreadCoverage <= 0.05 || doc.TreadCoverage >= 0.90 {
				t.Fatalf("style %s: treadCoverage=%.4f out of plausible range", style, doc.TreadCoverage)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.10 || doc.MeanRoughness >= 0.90 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.40 || doc.MeanAO >= 0.995 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			lumaByStyle[style] = doc.MeanLuminance

			// Decode and verify all 5 PBR maps exist, have right size, and contain non-trivial signal.
			mapPaths := []struct {
				name string
				path string
			}{
				{"albedo", doc.Maps.Albedo},
				{"normal", doc.Maps.Normal},
				{"roughness", doc.Maps.Roughness},
				{"ao", doc.Maps.AO},
				{"height", doc.Maps.Height},
			}
			for _, mp := range mapPaths {
				img := tchkpReadPNG(t, mp.path)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", mp.name, img.Bounds())
				}
				minV, maxV := tchkpMinMaxLuma(img)
				if maxV-minV < 18 {
					t.Fatalf("style %s map %s too flat: min=%d max=%d", style, mp.name, minV, maxV)
				}
			}
		})
	}

	if lumaByStyle["fivebar"] <= lumaByStyle["studded"]+0.10 {
		t.Fatalf("expected brushed aluminum fivebar (%.4f) to be brighter than painted studded catwalk (%.4f)",
			lumaByStyle["fivebar"], lumaByStyle["studded"])
	}
}

func TestTexDiamondCheckPlateSeamlessTiling(t *testing.T) {
	// Verify both odd and even repeat counts wrap seamlessly across all 5 maps.
	for _, style := range tchkpStyles {
		for _, rep := range []int{3, 4} {
			m := tchkpSynthesize(tchkpOptions{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: rep,
				Wear:   0.40,
				Seed:   42,
			})
			if m.report.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style=%s repeat=%d: albedo seamlessEdgeDiff=%.4f > 0.06", style, rep, m.report.SeamlessEdgeDiff)
			}
			if diff := tchkpSeamlessEdgeDiff(m.normal); diff > 0.12 {
				t.Fatalf("style=%s repeat=%d: normal seamlessEdgeDiff=%.4f > 0.12", style, rep, diff)
			}
			if diff := tchkpGrayEdgeDiff(m.height); diff > 0.08 {
				t.Fatalf("style=%s repeat=%d: height seamlessEdgeDiff=%.4f > 0.08", style, rep, diff)
			}
			if diff := tchkpGrayEdgeDiff(m.roughness); diff > 0.08 {
				t.Fatalf("style=%s repeat=%d: roughness seamlessEdgeDiff=%.4f > 0.08", style, rep, diff)
			}
			if diff := tchkpGrayEdgeDiff(m.ao); diff > 0.08 {
				t.Fatalf("style=%s repeat=%d: ao seamlessEdgeDiff=%.4f > 0.08", style, rep, diff)
			}

			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(m.normal.Pix); i += 4 {
				if m.normal.Pix[i+2] < 128 {
					t.Fatalf("style=%s repeat=%d: inverted normal Z=%d at pixel %d", style, rep, m.normal.Pix[i+2], i/4)
				}
			}
		}
	}
}

func TestTexDiamondCheckPlateDeterminismAndSeedVariation(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "run1")
	dir2 := filepath.Join(t.TempDir(), "run2")
	dir3 := filepath.Join(t.TempDir(), "run3")

	runOnce := func(outDir string, seed string) tchkpPaths {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "diamond", "-preset", "teardrop",
			"-o", outDir + string(os.PathSeparator),
			"-preset", tchkpPresetFor("diamond"),
			"-size", "64",
			"-cells", "4",
			"-wear", "0.45",
			"-seed", seed,
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("seed %s exit=%d, stderr=%s", seed, code, stderr.String())
		}
		var doc struct {
			Maps tchkpPaths `json:"maps"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return doc.Maps
	}

	p1 := runOnce(dir1, "777")
	p2 := runOnce(dir2, "777")
	p3 := runOnce(dir3, "778")

	for _, pair := range [][2]string{
		{p1.Albedo, p2.Albedo},
		{p1.Normal, p2.Normal},
		{p1.Roughness, p2.Roughness},
		{p1.AO, p2.AO},
		{p1.Height, p2.Height},
	} {
		b1, err := os.ReadFile(pair[0])
		if err != nil {
			t.Fatalf("read %s: %v", pair[0], err)
		}
		b2, err := os.ReadFile(pair[1])
		if err != nil {
			t.Fatalf("read %s: %v", pair[1], err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("non-deterministic output between %s and %s", pair[0], pair[1])
		}
	}

	a1, _ := os.ReadFile(p1.Albedo)
	a3, _ := os.ReadFile(p3.Albedo)
	if bytes.Equal(a1, a3) {
		t.Fatal("expected different seeds to produce different albedo output")
	}
}

func TestTexDiamondCheckPlateTintWearAndOutputModes(t *testing.T) {
	// Named tint and hex tint influence albedo channels.
	yellowTint, _, _, err := tchkpParseTint("safety-yellow")
	if err != nil {
		t.Fatalf("parse safety-yellow: %v", err)
	}
	mYellow := tchkpSynthesize(tchkpOptions{
		Style:   "studded",
		Width:   48,
		Height:  48,
		Repeat:  3,
		Tint:    "safety-yellow",
		TintRGB: yellowTint,
		HasTint: true,
		Wear:    0.20,
		Seed:    42,
	})
	var sumR, sumG, sumB float64
	for i := 0; i < len(mYellow.albedo.Pix); i += 4 {
		sumR += float64(mYellow.albedo.Pix[i])
		sumG += float64(mYellow.albedo.Pix[i+1])
		sumB += float64(mYellow.albedo.Pix[i+2])
	}
	if sumR <= sumB*1.3 || sumG <= sumB*1.2 {
		t.Fatalf("safety-yellow tint did not warm albedo: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}

	// Higher wear increases mean roughness (more grime/rust on recessed plate).
	mClean := tchkpSynthesize(tchkpOptions{Style: "diamond", Width: 48, Height: 48, Repeat: 4, Wear: 0.0, Seed: 42})
	mWorn := tchkpSynthesize(tchkpOptions{Style: "diamond", Width: 48, Height: 48, Repeat: 4, Wear: 0.95, Seed: 42})
	if mWorn.report.MeanRoughness <= mClean.report.MeanRoughness {
		t.Fatalf("expected worn plate roughness (%.4f) > clean plate roughness (%.4f)",
			mWorn.report.MeanRoughness, mClean.report.MeanRoughness)
	}

	// Test text output + .png suffix stripping + hex tint via CLI.
	dir := t.TempDir()
	pngPrefix := filepath.Join(dir, "catwalk.png")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "diamond", "-preset", "teardrop",
		"-o", pngPrefix,
		"-preset", tchkpPresetFor("fivebar"),
		"-size", "32",
		"-cells", "2",
		"-tint", "#336699",
		"-wear", "0.25",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=fivebar") || !strings.Contains(stdout.String(), "catwalk_albedo.png") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, suffix := range []string{"_albedo.png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		if _, err := os.Stat(filepath.Join(dir, "catwalk"+suffix)); err != nil {
			t.Fatalf("expected %s: %v", suffix, err)
		}
	}
}

func TestTexDiamondCheckPlateCLIValidationErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "plate")
	cases := [][]string{
		{"gen", "tex", "diamond", "-preset", "teardrop"},
		{"gen", "tex", "diamond", "-preset", "teardrop", "-o", out, "extra-arg"},
		{"gen", "tex", "diamond", "-preset", "teardrop", "-o", out, "-preset", tchkpPresetFor("unknown")},
		{"gen", "tex", "diamond", "-preset", "teardrop", "-o", out, "-size", "8"},
		{"gen", "tex", "diamond", "-preset", "teardrop", "-o", out, "-size", "8192"},
		{"gen", "tex", "diamond", "-preset", "teardrop", "-o", out, "-cells", "0"},
		{"gen", "tex", "diamond", "-preset", "teardrop", "-o", out, "-cells", "128"},
		{"gen", "tex", "diamond", "-preset", "teardrop", "-o", out, "-wear", "-0.1"},
		{"gen", "tex", "diamond", "-preset", "teardrop", "-o", out, "-wear", "1.5"},
		{"gen", "tex", "diamond", "-preset", "teardrop", "-o", out, "-tint", "not-a-color"},
		{"gen", "tex", "diamond", "-preset", "teardrop", "-o", out, "-tint", "#ZZZZZZ"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tchkpReadPNG(t *testing.T, path string) image.Image {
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
	return img
}

func tchkpMinMaxLuma(img image.Image) (uint8, uint8) {
	b := img.Bounds()
	minV, maxV := uint8(255), uint8(0)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			luma := uint8((0.2126*float64(r>>8) + 0.7152*float64(g>>8) + 0.0722*float64(bl>>8)))
			if luma < minV {
				minV = luma
			}
			if luma > maxV {
				maxV = luma
			}
		}
	}
	return minV, maxV
}

func tchkpGrayEdgeDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		sum += math.Abs(float64(img.GrayAt(0, y).Y) - float64(img.GrayAt(w-1, y).Y))
		count++
	}
	for x := 0; x < w; x++ {
		sum += math.Abs(float64(img.GrayAt(x, 0).Y) - float64(img.GrayAt(x, h-1).Y))
		count++
	}
	return sum / (float64(count) * 255.0)
}

// tchkpPresetFor returns the gen tex diamond -preset that draws kiln gen tex checkplate's -style style, or style itself when there is none.
func tchkpPresetFor(style string) string {
	for preset, s := range txdmCheckplatePresets {
		if s == style {
			return preset
		}
	}
	return style
}

func TestTexDiamondMergedPresetFlags(t *testing.T) {
	out := filepath.Join(t.TempDir(), "plate")
	for _, args := range [][]string{
		{"gen", "tex", "diamond", "-o", out, "-preset", "steel", "-tint", "#336699"},
		{"gen", "tex", "diamond", "-o", out, "-preset", "studded", "-relief", "1.5"},
		{"gen", "tex", "diamond", "-o", out, "-preset", "rusted-catwalk", "-relief", "0.5"},
		{"gen", "tex", "diamond", "-o", out, "-preset", "mirror-fivebar", "-tint", "steel"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
