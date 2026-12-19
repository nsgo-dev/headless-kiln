package clitests4

import (
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
)

func TestDiffCLI(t *testing.T) {
	dir := t.TempDir()
	imgA := image.NewRGBA(image.Rect(0, 0, 20, 16))
	imgB := image.NewRGBA(image.Rect(0, 0, 20, 16))
	for y := range 16 {
		for x := range 20 {
			c := color.RGBA{R: 40, G: 80, B: 120, A: 255}
			imgA.SetRGBA(x, y, c)
			imgB.SetRGBA(x, y, c)
		}
	}
	// Modify a 4x3 block at (6, 5)..(9, 7) by +10 on R.
	for y := 5; y <= 7; y++ {
		for x := 6; x <= 9; x++ {
			imgB.SetRGBA(x, y, color.RGBA{R: 50, G: 80, B: 120, A: 255})
		}
	}
	pathA := filepath.Join(dir, "a.png")
	pathB := filepath.Join(dir, "b.png")
	if err := climesh.WritePNGFile(pathA, imgA); err != nil {
		t.Fatal(err)
	}
	if err := climesh.WritePNGFile(pathB, imgB); err != nil {
		t.Fatal(err)
	}

	// Identical comparison.
	code, stSame, stderr := clitest1.RunCapture(t, "diff", pathA, pathA, "-fail-on-diff", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("diff identical: exit %d, stderr=%s", code, stderr)
	}
	var dSame clitexpack.DiffResult
	clitest1.DecodeOne(t, stSame, &dSame)
	if !dSame.OK || dSame.Metrics == nil || !dSame.Metrics.Same || dSame.Metrics.DiffPixels != 0 || dSame.Metrics.PSNR != 999 {
		t.Errorf("identical diff = %+v", dSame)
	}

	// Different images with -o visual diff.
	visOut := filepath.Join(dir, "diff.png")
	code, stDiff, stderr := clitest1.RunCapture(t, "diff", pathA, pathB, "-o", visOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("diff different: exit %d, stderr=%s", code, stderr)
	}
	var dDiff clitexpack.DiffResult
	clitest1.DecodeOne(t, stDiff, &dDiff)
	if dDiff.Metrics.Same || dDiff.Metrics.DiffPixels != 12 || dDiff.Metrics.MaxChannelDiff != 10 || !slices.Equal(dDiff.Metrics.DiffBBox, []int{6, 5, 4, 3}) {
		t.Errorf("diff metrics = %+v", dDiff.Metrics)
	}
	visImg := clitest2.DecodePNGFile(t, visOut)
	// 3 panels of 20x16 with 2px gaps -> 64x16.
	if visImg.Bounds().Dx() != 64 || visImg.Bounds().Dy() != 16 {
		t.Errorf("visual diff size = %dx%d, want 64x16", visImg.Bounds().Dx(), visImg.Bounds().Dy())
	}

	// -threshold 10 treats max diff 10 as identical; -fail-on-diff with threshold 5 exits ExitFailed.
	if code, _, _ := clitest1.RunCapture(t, "diff", pathA, pathB, "-threshold", "10", "-fail-on-diff"); code != clicore.ExitOK {
		t.Errorf("diff -threshold 10 -fail-on-diff: exit %d, want ExitOK", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "diff", pathA, pathB, "-threshold", "5", "-fail-on-diff"); code != clicore.ExitFailed {
		t.Errorf("diff -threshold 5 -fail-on-diff: exit %d, want ExitFailed", code)
	}

	// Validation.
	if code, _, _ := clitest1.RunCapture(t, "diff", pathA); code != clicore.ExitUsage {
		t.Errorf("diff 1 arg: exit %d, want ExitUsage", code)
	}
}
