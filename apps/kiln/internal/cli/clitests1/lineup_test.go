package clitests1

import (
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// lineupHumanoid is a mirrored sculpt of a standing figure, its sizes scaled by s.
func lineupHumanoid(s float64, color string) string {
	v := func(x float64) string { return fmt.Sprintf("%.4f", x*s) }
	return "version: 1\nresolution: 40\nmirror: x\ncolor: '" + color + "'\nprimitives:\n" +
		"  - {shape: sphere, pos: [0, " + v(1.6) + ", 0], radius: " + v(0.12) + "}\n" +
		"  - {shape: capsule, a: [0, " + v(1.38) + ", 0], b: [0, " + v(0.98) + ", 0], radius: " + v(0.16) + "}\n" +
		"  - {shape: capsule, a: [" + v(0.2) + ", " + v(1.4) + ", 0], b: [" + v(0.42) + ", " + v(0.95) + ", 0], radius: " + v(0.05) + "}\n" +
		"  - {shape: capsule, a: [" + v(0.09) + ", " + v(0.95) + ", 0], b: [" + v(0.1) + ", " + v(0.05) + ", 0], radius: " + v(0.07) + "}\n"
}

// lineupBeast is a mirrored sculpt of a horned quadruped facing +Z.
func lineupBeast(color string) string {
	return "version: 1\nresolution: 40\nmirror: x\ncolor: '" + color + "'\nprimitives:\n" +
		"  - {shape: ellipsoid, pos: [0, 0.6, 0], radii: [0.32, 0.26, 0.6]}\n" +
		"  - {shape: capsule, a: [0.2, 0.5, 0.4], b: [0.22, 0.02, 0.42], radius: 0.07}\n" +
		"  - {shape: capsule, a: [0.2, 0.5, -0.4], b: [0.22, 0.02, -0.42], radius: 0.07}\n" +
		"  - {shape: sphere, pos: [0, 0.82, 0.62], radius: 0.18}\n" +
		"  - {shape: capsule, a: [0.12, 0.92, 0.62], b: [0.42, 1.12, 0.6], radius: 0.035}\n"
}

func writeLineupCast(t *testing.T) (dir, hero, twin, beast string) {
	t.Helper()
	dir = t.TempDir()
	hero = clitest1.WriteTestFile(t, filepath.Join(dir, "hero.sculpt.yaml"), lineupHumanoid(1, "#c8c8c8"))
	twin = clitest1.WriteTestFile(t, filepath.Join(dir, "twin.sculpt.yaml"), lineupHumanoid(1.02, "#c8c8c8"))
	beast = clitest1.WriteTestFile(t, filepath.Join(dir, "beast.sculpt.yaml"), lineupBeast("#c8c8c8"))
	return dir, hero, twin, beast
}

func runLineup(t *testing.T, args ...string) (int, climatops.LineupResult, string) {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"lineup", "-json"}, args...)...)
	var doc climatops.LineupResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("exit %d, unreadable JSON: %v\n%s\n%s", code, err, stdout, stderr)
	}
	return code, doc, stderr
}

// TestLineupFlagsTheLookalikes flags the hero and its 2% larger twin, which align by the feet at one height into the same silhouette, and neither against the horned beast; two runs give the same sheet.
func TestLineupFlagsTheLookalikes(t *testing.T) {
	dir, hero, twin, beast := writeLineupCast(t)
	sheet := filepath.Join(dir, "cast.png")
	code, doc, stderr := runLineup(t, hero, twin, beast, "-o", sheet)
	if code != clicore.ExitFailed || doc.OK || doc.TooAlike != 1 {
		t.Fatalf("exit %d ok %v tooAlike %d, want exit %d with one pair: %s\n%+v", code, doc.OK, doc.TooAlike, clicore.ExitFailed, stderr, doc)
	}
	if len(doc.Figures) != 3 || len(doc.Pairs) != 3 || doc.View != "front" || doc.HeightPx != 128 {
		t.Fatalf("document %+v", doc)
	}
	for _, p := range doc.Pairs {
		twinPair := p.A == 1 && p.B == 2
		if p.TooAlike != twinPair {
			t.Errorf("pair %d-%d: tooAlike %v (IoU %.3f, distance %.4f)", p.A, p.B, p.TooAlike, p.IoU, p.Distance)
		}
		// The twin is the hero at 1.02 times the size, so after normalising the height the descriptor and the overlap are the same.
		if twinPair && (p.IoU < 0.95 || p.Distance > 0.01) {
			t.Errorf("hero and its scaled twin: IoU %.3f, distance %.4f, want at least 0.95 and at most 0.01", p.IoU, p.Distance)
		}
		if !twinPair && (p.IoU > 0.8 || p.Distance < 0.03) {
			t.Errorf("pair %d-%d with the beast: IoU %.3f, distance %.4f", p.A, p.B, p.IoU, p.Distance)
		}
	}
	for i, f := range doc.Figures {
		if f.Index != i+1 || f.Pixels == 0 || f.Width == 0 || f.Contrast != nil {
			t.Errorf("figure %+v", f)
		}
	}
	f, err := os.Open(sheet)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(f)
	// Close before the next run renames its output over this file, which Windows refuses while the file is open.
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	// Three tiles 128 + 2*4 px tall plus frames, above a 4x4 matrix of 18 px cells.
	if wantH := 2*6 + 128 + 2*2 + 2 + 6 + 4*18; cfg.Height != wantH || cfg.Width < 3*(2*2) {
		t.Errorf("sheet %dx%d, want height %d", cfg.Width, cfg.Height, wantH)
	}
	if _, again, _ := runLineup(t, hero, twin, beast, "-o", sheet); again.PixelSHA256 != doc.PixelSHA256 || again.Pairs[0] != doc.Pairs[0] {
		t.Error("two runs differ")
	}
	if code, doc, _ := runLineup(t, hero, beast, "-o", sheet, "-view", "three-quarter", "-height-px", "64"); code != clicore.ExitOK || !doc.OK || doc.TooAlike != 0 {
		t.Errorf("hero and beast at three-quarter: exit %d %+v", code, doc)
	}
}

// TestLineupValueContrast fails a dark figure on a dark backdrop and passes a light one, and passes both on a light backdrop when the dark one stands out.
func TestLineupValueContrast(t *testing.T) {
	dir, hero, _, _ := writeLineupCast(t)
	dark := clitest1.WriteTestFile(t, filepath.Join(dir, "shade.sculpt.yaml"), lineupBeast("#141414"))
	sheet := filepath.Join(dir, "value.png")
	code, doc, stderr := runLineup(t, hero, dark, "-backdrop", "#101010", "-o", sheet)
	if code != clicore.ExitFailed || doc.LowContrast != 1 || doc.TooAlike != 0 {
		t.Fatalf("exit %d lowContrast %d tooAlike %d: %s", code, doc.LowContrast, doc.TooAlike, stderr)
	}
	light, shade := doc.Figures[0], doc.Figures[1]
	if light.LowContrast || !shade.LowContrast || light.Contrast == nil || *light.Contrast < 3 || *shade.Contrast > 1.5 {
		t.Errorf("figures %+v %+v", light, shade)
	}
	if !strings.Contains(doc.Error, "low in value contrast") {
		t.Errorf("error %q", doc.Error)
	}
	// A backdrop image works as a colour does: a white PNG behind the dark figure.
	white := filepath.Join(dir, "white.png")
	writeWhitePNG(t, white)
	if code, doc, stderr := runLineup(t, dark, hero, "-backdrop", white, "-min-contrast", "1.2", "-o", sheet); code != clicore.ExitOK || doc.LowContrast != 0 {
		t.Errorf("dark and light figures on white at 1.2:1: exit %d %+v %s", code, doc.Figures, stderr)
	}
}

// TestLineupReportAndUsage writes the too-alike pair as a SARIF result with the same exit status, and rejects bad calls with the usage status.
func TestLineupReportAndUsage(t *testing.T) {
	dir, hero, twin, _ := writeLineupCast(t)
	sheet := filepath.Join(dir, "r.png")
	code, stdout, stderr := clitest1.RunCapture(t, "lineup", "-report", "sarif", "-o", sheet, hero, twin)
	if code != clicore.ExitFailed || !strings.Contains(stdout, `"ruleId": "silhouette-too-alike"`) || !strings.Contains(stderr, "TOO ALIKE") {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{hero}, "at least two characters"},
		{[]string{"-view", "top", hero, twin}, "-view must be"},
		{[]string{"-height-px", "4", hero, twin}, "-height-px must lie"},
		{[]string{"-min-contrast", "2", hero, twin}, "-min-contrast needs -backdrop"},
		{[]string{"-backdrop", "nope.txt", hero, twin}, "-backdrop"},
		{[]string{"-o", "x.jpg", hero, twin}, "-o must end in .png"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"lineup"}, tc.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d, stderr %q, want %d and %q", tc.args, code, stderr, clicore.ExitUsage, tc.want)
		}
	}
}

func writeWhitePNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	draw.Draw(img, img.Rect, image.White, image.Point{}, draw.Src)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
