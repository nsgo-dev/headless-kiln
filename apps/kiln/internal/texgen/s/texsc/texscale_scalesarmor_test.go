package texsc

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

func TestTexScaleArmorStylesCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "steel_set")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "scale",
		"-o", outDir,
		"-style", "steel",
		"-size", "64",
		"-repeat", "3",
		"-wear", "0.4",
		"-seed", "17",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex scale armor style exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsclaResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Style != "steel" || doc.Size != 64 || doc.Repeat != 3 ||
		doc.Wear != 0.4 || doc.Seed != 17 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.OutDir != outDir ||
		doc.Albedo != filepath.Join(outDir, "albedo.png") ||
		doc.Normal != filepath.Join(outDir, "normal.png") ||
		doc.Roughness != filepath.Join(outDir, "roughness.png") ||
		doc.AO != filepath.Join(outDir, "ao.png") ||
		doc.Height != filepath.Join(outDir, "height.png") {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 || doc.MeanHeight <= 0 ||
		doc.MeanRoughness <= 0 || doc.MeanAO <= 0 {
		t.Fatalf("expected positive PBR metrics, got %+v", doc)
	}

	albedo := tsclaReadPNG(t, doc.Albedo)
	if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
		t.Fatalf("albedo unexpected size: %v", albedo.Bounds())
	}

	normal := tsclaReadPNG(t, doc.Normal)
	if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
		t.Fatalf("normal unexpected size: %v", normal.Bounds())
	}
	for i := 0; i < len(normal.Pix); i += 4 {
		if normal.Pix[i+2] < 128 {
			t.Fatalf("expected positive tangent-space normal Z, got B=%d", normal.Pix[i+2])
		}
	}

	for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
		img := tsclaReadPNG(t, p)
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s unexpected size: %v", p, img.Bounds())
		}
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Text mode with dragon style and custom tint.
	dragonDir := filepath.Join(dir, "dragon_set")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "scale",
		"-o", dragonDir,
		"-style", "gilded-dragon",
		"-size", "64",
		"-repeat", "4",
		"-tint", "#7A1220",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex scale armor style text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), dragonDir) ||
		!strings.Contains(stdout.String(), "style=dragon") ||
		!strings.Contains(stdout.String(), "64x64") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(dragonDir, name)); err != nil {
			t.Fatalf("expected %s to exist: %v", name, err)
		}
	}
}

func TestTexScaleArmorStylesAllStyles(t *testing.T) {
	styles := []string{"steel", "dragon", "bronze"}
	mapsByStyle := make(map[string]*tsclaMaps, len(styles))

	for _, style := range styles {
		m, err := tsclaSynthesize(tsclaOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.45,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("tsclaSynthesize(%s): %v", style, err)
		}
		mapsByStyle[style] = m
		if m.report.ContrastStdDev <= 0.02 {
			t.Fatalf("style %s has unexpectedly flat contrast: %.4f", style, m.report.ContrastStdDev)
		}
		if m.report.MeanAO <= 0.35 || m.report.MeanAO >= 0.99 {
			t.Fatalf("style %s unexpected mean AO: %.4f", style, m.report.MeanAO)
		}
	}

	// Verify distinct visual palettes across styles: dragon has strong red-over-blue warmth,
	// steel is cool/neutral, bronze is warm with verdigris green-blue patina presence.
	steelR, _, steelB := tsclaMeanRGB(mapsByStyle["steel"].albedo)
	dragonR, _, dragonB := tsclaMeanRGB(mapsByStyle["dragon"].albedo)
	bronzeR, bronzeG, bronzeB := tsclaMeanRGB(mapsByStyle["bronze"].albedo)

	if dragonR-dragonB <= (steelR-steelB)+0.15 {
		t.Fatalf("expected dragon to be warmer/redder than steel: dragon(R-B)=%.3f steel(R-B)=%.3f",
			dragonR-dragonB, steelR-steelB)
	}
	if bronzeR <= bronzeB+0.05 || bronzeG <= bronzeB+0.03 {
		t.Fatalf("expected bronze to have warm bronze/verdigris channels, got RGB=(%.3f,%.3f,%.3f)",
			bronzeR, bronzeG, bronzeB)
	}
	// Gilded dragon crests should average lower roughness than matte-patinated bronze lamellar.
	if mapsByStyle["dragon"].report.MeanRoughness >= mapsByStyle["bronze"].report.MeanRoughness {
		t.Fatalf("expected dragon roughness (%.4f) < bronze roughness (%.4f)",
			mapsByStyle["dragon"].report.MeanRoughness, mapsByStyle["bronze"].report.MeanRoughness)
	}
}

func TestTexScaleArmorStylesDeterministicAndSeamless(t *testing.T) {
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
			"gen", "tex", "scale",
			"-o", tc.outDir,
			"-style", "bronze",
			"-size", "64",
			"-repeat", "4",
			"-wear", "0.5",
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
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("expected deterministic byte-identical %s for same seed", name)
		}
	}

	aAlbedo, _ := os.ReadFile(filepath.Join(dirA, "albedo.png"))
	cAlbedo, _ := os.ReadFile(filepath.Join(dirC, "albedo.png"))
	if bytes.Equal(aAlbedo, cAlbedo) {
		t.Fatalf("expected distinct albedo output for different seeds")
	}

	// Verify seamless wrap continuity across left/right and top/bottom borders for all styles.
	for _, style := range []string{"steel", "dragon", "bronze"} {
		m, err := tsclaSynthesize(tsclaOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.35,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("tsclaSynthesize(%s): %v", style, err)
		}
		lrEdge := tsclaMeanColDiff(m.height, 0, 63)
		lrAvg := tsclaMeanAdjColDiff(m.height)
		if lrEdge > lrAvg*1.8+4.0 {
			t.Fatalf("style %s horizontal wrap discontinuity: edgeDiff=%.2f avgAdjDiff=%.2f", style, lrEdge, lrAvg)
		}
		tbEdge := tsclaMeanRowDiff(m.height, 0, 63)
		tbAvg := tsclaMeanAdjRowDiff(m.height)
		if tbEdge > tbAvg*1.8+4.0 {
			t.Fatalf("style %s vertical wrap discontinuity: edgeDiff=%.2f avgAdjDiff=%.2f", style, tbEdge, tbAvg)
		}
	}
}

func TestTexScaleArmorStylesWearAndTintVariations(t *testing.T) {
	// Wear variation on bronze should measurably change roughness and albedo (patina + edge polish).
	lowWear, err := tsclaSynthesize(tsclaOptions{
		Style:  "bronze",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.05,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("low wear synthesize: %v", err)
	}
	highWear, err := tsclaSynthesize(tsclaOptions{
		Style:  "bronze",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.95,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("high wear synthesize: %v", err)
	}
	if bytes.Equal(lowWear.albedo.Pix, highWear.albedo.Pix) {
		t.Fatalf("expected wear to change bronze albedo pixels")
	}
	if highWear.report.MeanRoughness <= lowWear.report.MeanRoughness {
		t.Fatalf("expected high wear bronze roughness (%.4f) > low wear (%.4f) due to verdigris patina",
			highWear.report.MeanRoughness, lowWear.report.MeanRoughness)
	}

	// Tint variation on steel should shift channel balance toward the requested tint.
	baseSteel, err := tsclaSynthesize(tsclaOptions{
		Style:  "steel",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.25,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("base steel synthesize: %v", err)
	}
	blueTint, err := tsclaSynthesize(tsclaOptions{
		Style:  "steel",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   "#2040B0",
		Wear:   0.25,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("tinted steel synthesize: %v", err)
	}
	baseR, _, baseB := tsclaMeanRGB(baseSteel.albedo)
	tintR, _, tintB := tsclaMeanRGB(blueTint.albedo)
	if (tintB - tintR) <= (baseB-baseR)+0.15 {
		t.Fatalf("expected blue tint to shift B-R upward: base(B-R)=%.3f tinted(B-R)=%.3f",
			baseB-baseR, tintB-tintR)
	}
}

func TestTexScaleArmorStylesCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "scale", "-style", "steel"},
		{"gen", "tex", "scale", "-style", "steel", "extra-arg", "-o", outDir},
		{"gen", "tex", "scale", "-style", "steel", "-cols", "4", "-o", outDir},
		{"gen", "tex", "scale", "-style", "steel", "-mode", "normal", "-o", outDir},
		{"gen", "tex", "scale", "-repeat", "4", "-o", outDir},
		{"gen", "tex", "scale", "-style", "steel", "-size", "8", "-o", outDir},
		{"gen", "tex", "scale", "-style", "steel", "-size", "8192", "-o", outDir},
		{"gen", "tex", "scale", "-style", "steel", "-repeat", "0", "-o", outDir},
		{"gen", "tex", "scale", "-style", "steel", "-repeat", "64", "-o", outDir},
		{"gen", "tex", "scale", "-style", "steel", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "scale", "-style", "steel", "-wear", "1.5", "-o", outDir},
		{"gen", "tex", "scale", "-style", "steel", "-tint", "not-a-color", "-o", outDir},
		{"gen", "tex", "scale", "-style", "steel", "-tint", "#12345", "-o", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}

func TestTexScaleArmorStylesWxH(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "scale", "-style", "bronze", "-size", "32x16", "-o", outDir}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s", code, stderr.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if b := tsclaReadPNG(t, filepath.Join(outDir, name)).Bounds(); b.Dx() != 32 || b.Dy() != 16 {
			t.Errorf("%s is %dx%d, want 32x16", name, b.Dx(), b.Dy())
		}
	}
}

func tsclaReadPNG(t *testing.T, path string) *image.NRGBA {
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
	dst := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.Set(x, y, img.At(x, y))
		}
	}
	return dst
}

func tsclaMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	b := img.Bounds()
	n := float64(b.Dx() * b.Dy())
	var sr, sg, sb float64
	for i := 0; i < len(img.Pix); i += 4 {
		sr += float64(img.Pix[i+0]) / 255.0
		sg += float64(img.Pix[i+1]) / 255.0
		sb += float64(img.Pix[i+2]) / 255.0
	}
	return sr / n, sg / n, sb / n
}

func tsclaMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		o0 := y*img.Stride + x0*4
		o1 := y*img.Stride + x1*4
		sum += math.Abs(float64(img.Pix[o0]) - float64(img.Pix[o1]))
	}
	return sum / float64(h)
}

func tsclaMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		o0 := y0*img.Stride + x*4
		o1 := y1*img.Stride + x*4
		sum += math.Abs(float64(img.Pix[o0]) - float64(img.Pix[o1]))
	}
	return sum / float64(w)
}

func tsclaMeanAdjColDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w-1; x++ {
		sum += tsclaMeanColDiff(img, x, x+1)
	}
	return sum / float64(w-1)
}

func tsclaMeanAdjRowDiff(img *image.NRGBA) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h-1; y++ {
		sum += tsclaMeanRowDiff(img, y, y+1)
	}
	return sum / float64(h-1)
}
