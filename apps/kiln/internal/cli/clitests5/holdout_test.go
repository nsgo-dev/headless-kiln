package clitests5

import (
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

func TestRenderHoldoutUsage(t *testing.T) {
	dir := t.TempDir()
	for name, args := range map[string][]string{
		"opaque":     {"render", clitest1.SpinScene, "-holdout", "crate", "-o", filepath.Join(dir, "a.png")},
		"unknown":    {"render", clitest1.SpinScene, "-transparent", "-holdout", "nope", "-o", filepath.Join(dir, "b.png")},
		"panorama":   {"render", clitest1.SpinScene, "-transparent", "-holdout", "crate", "-panorama", "equirect", "-size", "64x32", "-o", filepath.Join(dir, "d.png")},
		"frames bad": {"frames", clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-transparent", "-holdout", "nope", "-size", clitest1.TinySize, "-o", dir},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%s: want exit %d, got %d (stderr=%s)", name, clicore.ExitUsage, code, stderr)
		}
	}
}

// TestRenderHoldout checks that a holdout object cuts a hole through everything behind it, unlike -hide, and leaves the rest of the frame untouched.
func TestRenderHoldout(t *testing.T) {
	dir := t.TempDir()
	render := func(name string, extra ...string) *image.RGBA {
		t.Helper()
		out := filepath.Join(dir, name+".png")
		args := append([]string{"render", clitest1.SpinScene, "-size", "64x36", "-device", "cpu", "-o", out}, extra...)
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%s: exit %d, stderr=%s", name, code, stderr)
		}
		return clitest2.DecodePNGFile(t, out)
	}
	plain := render("plain", "-transparent")
	held := render("holdout", "-transparent", "-holdout", "crate")
	again := render("again", "-transparent", "-holdout", "crate")
	hidden := render("hide", "-transparent", "-hide", "crate")

	if string(held.Pix) != string(again.Pix) {
		t.Error("-holdout output is not deterministic")
	}
	clear := func(img *image.RGBA) int {
		n := 0
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] == 0 {
				n++
			}
		}
		return n
	}
	// -hide reveals the ground behind the crate, -holdout keeps it occluded and transparent.
	if clear(held) <= clear(hidden) || clear(held) <= clear(plain) {
		t.Errorf("transparent pixels: holdout %d, hide %d, plain %d; want holdout above both", clear(held), clear(hidden), clear(plain))
	}
	changed := 0
	for i := 0; i < len(plain.Pix); i += 4 {
		if held.Pix[i+3] == 255 && string(held.Pix[i:i+4]) != string(plain.Pix[i:i+4]) {
			changed++
		}
	}
	if changed != 0 {
		t.Errorf("%d fully opaque pixels outside the holdout differ from the plain render", changed)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "holdout.png"), held, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})

	// The -bg-color backdrop shows through the hole wherever the transparent render was cut open.
	green := color.RGBA{G: 255, A: 255}
	bg := render("bg", "-bg-color", "#00ff00", "-holdout", "crate")
	for i := 0; i < len(held.Pix); i += 4 {
		if held.Pix[i+3] == 0 && plain.Pix[i+3] != 0 {
			x, y := (i/4)%64, (i/4)/64
			if got := bg.RGBAAt(x, y); got != green {
				t.Fatalf("pixel %d,%d inside the holdout is %v over -bg-color, want %v", x, y, got, green)
			}
		}
	}

	if code, _, stderr := clitest1.RunCapture(t, "frames", clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-transparent", "-holdout", "crate", "-size", clitest1.TinySize, "-o", t.TempDir()); code != clicore.ExitOK {
		t.Fatalf("frames -holdout: exit %d, stderr=%s", code, stderr)
	}
}
