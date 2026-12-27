package texpe

import (
	"bytes"
	"encoding/json"
	"flag"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestTexPegboardCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	openByStyle := make(map[string]float64, len(tpgbdAllStyles))
	roughByStyle := make(map[string]float64, len(tpgbdAllStyles))

	for _, style := range tpgbdAllStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "pb_"+style)
			var stdout, stderr bytes.Buffer
			code := runPegboard([]string{
				"gen", "tex", "pegboard",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.4",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				OutPrefix        string  `json:"outPrefix"`
				Albedo           string  `json:"albedo"`
				Normal           string  `json:"normal"`
				Roughness        string  `json:"roughness"`
				AO               string  `json:"ao"`
				Height           string  `json:"height"`
				Style            string  `json:"style"`
				Size             int     `json:"size"`
				Repeat           int     `json:"repeat"`
				Tint             string  `json:"tint"`
				Wear             float64 `json:"wear"`
				Seed             int64   `json:"seed"`
				OpenAreaRatio    float64 `json:"openAreaRatio"`
				MeanLuminance    float64 `json:"meanLuminance"`
				MeanRoughness    float64 `json:"meanRoughness"`
				MeanAO           float64 `json:"meanAO"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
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
			if doc.OpenAreaRatio <= 0.03 || doc.OpenAreaRatio >= 0.90 {
				t.Fatalf("style %s: openAreaRatio=%.4f out of plausible range", style, doc.OpenAreaRatio)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanAO <= 0.15 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.06", style, doc.SeamlessEdgeDiff)
			}

			openByStyle[style] = doc.OpenAreaRatio
			roughByStyle[style] = doc.MeanRoughness

			for _, p := range []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height} {
				f, err := os.Open(p)
				if err != nil {
					t.Fatalf("open %s: %v", p, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s: %v", p, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if tpgbdImageStdDev(img) < 2.0 {
					t.Fatalf("%s appears nearly flat (stddev < 2.0)", p)
				}
			}
		})
	}

	if openByStyle["hex-grille"] <= openByStyle["masonite"]+0.25 {
		t.Fatalf("expected hex grille open area (%.4f) to be substantially higher than masonite (%.4f)",
			openByStyle["hex-grille"], openByStyle["masonite"])
	}
	if roughByStyle["masonite"] <= roughByStyle["toolwall"]+0.15 {
		t.Fatalf("expected matte masonite roughness (%.4f) > powder-coated metal roughness (%.4f)",
			roughByStyle["masonite"], roughByStyle["toolwall"])
	}
}

func TestTexPegboardSeamlessTilingContinuity(t *testing.T) {
	for _, style := range tpgbdAllStyles {
		for _, rep := range []int{4, 5} {
			m := tpgbdSynthesize(tpgbdOptions{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: rep,
				Wear:   0.45,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.05 {
				t.Fatalf("style=%s repeat=%d: albedo seamlessEdgeDiff=%.4f > 0.05", style, rep, m.SeamlessEdgeDiff)
			}
			normalSeam := tpgbdSeamlessEdgeDiff(m.Normal)
			if normalSeam > 0.08 {
				t.Fatalf("style=%s repeat=%d: normal seamlessEdgeDiff=%.4f > 0.08", style, rep, normalSeam)
			}
			heightSeam := tpgbdGrayEdgeDiff(m.Height)
			if heightSeam > 0.05 {
				t.Fatalf("style=%s repeat=%d: height edge diff=%.4f > 0.05", style, rep, heightSeam)
			}
			aoSeam := tpgbdGrayEdgeDiff(m.AO)
			if aoSeam > 0.05 {
				t.Fatalf("style=%s repeat=%d: ao edge diff=%.4f > 0.05", style, rep, aoSeam)
			}
			// Verify tangent-space normals always point outward (B >= 128).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] < 128 {
					t.Fatalf("style=%s repeat=%d: inverted normal Z=%d at pixel %d", style, rep, m.Normal.Pix[i+2], i/4)
				}
			}
		}
	}

	// Verify exact periodicity of the hexagonal lattice evaluator across X and Y seams.
	for _, cols := range []int{2, 3, 5, 8} {
		rows := tpgbdPeriodicHexRows(cols)
		if rows < 2 || rows%2 != 0 {
			t.Fatalf("cols=%d: rows=%d, want even >= 2", cols, rows)
		}
		wg := float64(cols)
		hg := float64(rows) * tpgbdHalfSqrt3
		for k := 0; k < 12; k++ {
			frac := (float64(k) + 0.31) / 12.0
			left := tpgbdEvalHex(0, frac*hg, cols, rows)
			right := tpgbdEvalHex(wg, frac*hg, cols, rows)
			if left.cellX != right.cellX || left.cellY != right.cellY || math.Abs(left.hexDist-right.hexDist) > 1e-9 {
				t.Fatalf("cols=%d X-seam mismatch: left=%+v right=%+v", cols, left, right)
			}
			top := tpgbdEvalHex(frac*wg, 0, cols, rows)
			bot := tpgbdEvalHex(frac*wg, hg, cols, rows)
			if top.cellX != bot.cellX || top.cellY != bot.cellY || math.Abs(top.hexDist-bot.hexDist) > 1e-9 {
				t.Fatalf("cols=%d Y-seam mismatch: top=%+v bot=%+v", cols, top, bot)
			}
		}
	}
}

func TestTexPegboardDeterminismAndSeedVariation(t *testing.T) {
	opts := tpgbdOptions{
		Style:  "toolwall",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.5,
		Seed:   777,
	}
	m1 := tpgbdSynthesize(opts)
	m2 := tpgbdSynthesize(opts)

	if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) ||
		!bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) ||
		!bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) ||
		!bytes.Equal(m1.AO.Pix, m2.AO.Pix) ||
		!bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
		t.Fatal("synthesis is not deterministic for identical options")
	}

	optsDiff := opts
	optsDiff.Seed = 778
	m3 := tpgbdSynthesize(optsDiff)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo")
	}
}

func TestTexPegboardTintAndWearEffects(t *testing.T) {
	redRGB, normHex, err := tpgbdParseHexColor("#c82020")
	if err != nil || normHex != "#C82020" {
		t.Fatalf("parse hex color failed: err=%v norm=%q", err, normHex)
	}
	tinted := tpgbdSynthesize(tpgbdOptions{
		Style:   "toolwall",
		Width:   64,
		Height:  64,
		Repeat:  4,
		Tint:    normHex,
		HasTint: true,
		TintRGB: redRGB,
		Wear:    0.1,
		Seed:    42,
	})
	var sumR, sumG, sumB float64
	for i := 0; i < len(tinted.Albedo.Pix); i += 4 {
		sumR += float64(tinted.Albedo.Pix[i])
		sumG += float64(tinted.Albedo.Pix[i+1])
		sumB += float64(tinted.Albedo.Pix[i+2])
	}
	if sumR <= sumG*1.6 || sumR <= sumB*1.6 {
		t.Fatalf("red tint did not dominate R channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}

	clean := tpgbdSynthesize(tpgbdOptions{Style: "masonite", Width: 64, Height: 64, Repeat: 4, Wear: 0.0, Seed: 42})
	worn := tpgbdSynthesize(tpgbdOptions{Style: "masonite", Width: 64, Height: 64, Repeat: 4, Wear: 0.9, Seed: 42})
	if bytes.Equal(clean.Albedo.Pix, worn.Albedo.Pix) {
		t.Fatal("expected wear=0.9 to differ from wear=0.0")
	}
	if worn.MeanLuminance >= clean.MeanLuminance {
		t.Fatalf("expected worn masonite (%.4f) to be darker than clean masonite (%.4f)", worn.MeanLuminance, clean.MeanLuminance)
	}
}

func TestTexPegboardOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := runPegboard([]string{
		"gen", "tex", "pegboard",
		"-o", outDir,
		"-style", "hex-grille",
		"-size", "32",
		"-repeat", "4",
		"-tint", "#305080",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=hex") || !strings.Contains(stdout.String(), "repeat=4") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// The .png path of the albedo.
	pngPath := filepath.Join(dir, "wall.png")
	stdout.Reset()
	stderr.Reset()
	code = runPegboard([]string{
		"gen", "tex", "pegboard",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "wall.png")); err != nil {
		t.Fatalf("expected wall.png: %v", err)
	}
}

func TestTexPegboardCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "pb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "pegboard", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "pegboard", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "pegboard", "-o", out, "-style", "wood", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "pegboard", "-o", out, "-tint", "not-a-color", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "pegboard", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "pegboard", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "pegboard", "-o", out, "-repeat", "1", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "pegboard", "-o", out, "-repeat", "128", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "pegboard", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "pegboard", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runPegboard(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s stdout=%s)", tc.name, code, tc.wantCode, stderr.String(), stdout.String())
			}
			var doc struct {
				OK      bool   `json:"ok"`
				Command string `json:"command"`
				Error   string `json:"error"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("%s: invalid JSON error envelope: %v\nraw: %s", tc.name, err, stdout.String())
			}
			if doc.OK || doc.Command != "gen" || doc.Error == "" {
				t.Fatalf("%s: unexpected JSON error envelope: %+v", tc.name, doc)
			}
		})
	}
}

func tpgbdGrayEdgeDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var lrSum, tbSum float64
	for y := 0; y < h; y++ {
		lrSum += math.Abs(float64(img.GrayAt(0, y).Y)-float64(img.GrayAt(w-1, y).Y)) / 255.0
	}
	for x := 0; x < w; x++ {
		tbSum += math.Abs(float64(img.GrayAt(x, 0).Y)-float64(img.GrayAt(x, h-1).Y)) / 255.0
	}
	return 0.5 * (lrSum/float64(h) + tbSum/float64(w))
}

func tpgbdImageStdDev(img image.Image) float64 {
	b := img.Bounds()
	var sum, sumSq float64
	n := float64(b.Dx() * b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			lum := (0.2126*float64(r>>8) + 0.7152*float64(g>>8) + 0.0722*float64(bl>>8))
			sum += lum
			sumSq += lum * lum
		}
	}
	mean := sum / n
	variance := sumSq/n - mean*mean
	if variance < 0 {
		return 0
	}
	return math.Sqrt(variance)
}

var tpgbdAllStyles = slices.Concat(tpgbdStyles, tpgbdSheetStyles)

// runPegboard runs the pegboard and the styles perforatedmetal has now as one generator, which is what they were.
func runPegboard(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return clikit.Run([]*clikit.Command{{Name: "texpegboard", Out: clikit.OutMaps, Define: func(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
		return tpgbdDefineStyles(a, fs, "pegboard", tpgbdAllStyles)
	}}}, args, stdin, stdout, stderr)
}
