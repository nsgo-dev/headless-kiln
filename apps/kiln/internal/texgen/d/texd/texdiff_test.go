package texd

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexDiffCLIOperations(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "a.png")
	pathB := filepath.Join(dir, "b.png")
	pathAlpha := filepath.Join(dir, "alpha.png")

	imgA := clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 100, G: 120, B: 140, A: 255})
	imgB := clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 100, G: 120, B: 140, A: 255})
	for x := range 4 {
		imgB.SetNRGBA(x, 0, color.NRGBA{R: 220, G: 120, B: 140, A: 255})
	}
	imgAlpha := clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 100, G: 120, B: 140, A: 120})

	clikittest.WriteNRGBA(t, pathA, imgA)
	clikittest.WriteNRGBA(t, pathB, imgB)
	clikittest.WriteNRGBA(t, pathAlpha, imgAlpha)

	// Identical images with -json.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texdiff", pathA, pathA, "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texdiff identical exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tdifResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texdiff" || !doc.Pass || doc.PSNR != 99.99 || doc.MismatchedPixels != 0 {
		t.Fatalf("unexpected identical doc: %+v", doc)
	}

	// Failing diff without -strict exits 0, writes side-by-side PNG (width 3*16=48).
	outSide := filepath.Join(dir, "side.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texdiff", pathA, pathB, "-visual", "side-by-side", "-amplify", "12", "-o", outSide}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texdiff non-strict exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "FAIL") || !strings.Contains(stdout.String(), outSide) {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotSide := clikittest.ReadNRGBA(t, outSide)
	if gotSide.Bounds().Dx() != 48 || gotSide.Bounds().Dy() != 16 {
		t.Fatalf("side-by-side bounds = %v, want 48x16", gotSide.Bounds())
	}

	// Failing diff with -strict and -json exits ExitFailed and writes one JSON doc.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texdiff", pathA, pathB, "-strict", "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("texdiff strict exit %d, want ExitFailed; stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	doc = tdifResult{}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal strict json: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Pass || doc.Error == "" || doc.MismatchedPixels != 4 || doc.MaxChannelDiff != 120 {
		t.Fatalf("unexpected strict doc: %+v", doc)
	}

	// Alpha-only diff passes by default, fails with -compare-alpha -strict.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texdiff", pathA, pathAlpha, "-strict"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texdiff alpha ignored exit %d, stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texdiff", pathA, pathAlpha, "-compare-alpha", "-strict"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("texdiff -compare-alpha -strict exit %d, want ExitFailed", code)
	}

	// -min-psnr failure with -strict even when mismatch pct passes.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texdiff", pathA, pathB, "-max-mismatch-pct", "50", "-min-psnr", "60", "-strict"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("texdiff -min-psnr -strict exit %d, want ExitFailed", code)
	}
}

func TestTexDiffCLIUsageAndDimensionErrors(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "a.png")
	pathSmall := filepath.Join(dir, "small.png")
	clikittest.WriteNRGBA(t, pathA, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 50, G: 50, B: 50, A: 255}))
	clikittest.WriteNRGBA(t, pathSmall, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 50, G: 50, B: 50, A: 255}))

	usageCases := [][]string{
		{"texdiff"},
		{"texdiff", pathA},
		{"texdiff", pathA, pathA, pathA},
		{"texdiff", pathA, pathA, "-tol", "-1"},
		{"texdiff", pathA, pathA, "-tol", "256"},
		{"texdiff", pathA, pathA, "-max-mismatch-pct", "-1"},
		{"texdiff", pathA, pathA, "-max-mismatch-pct", "101"},
		{"texdiff", pathA, pathA, "-min-psnr", "-5"},
		{"texdiff", pathA, pathA, "-amplify", "0.5"},
		{"texdiff", pathA, pathA, "-amplify", "100"},
		{"texdiff", pathA, pathA, "-visual", "invalid"},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Dimension mismatch exits ExitFailed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texdiff", pathA, pathSmall}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("dimension mismatch exit %d, want ExitFailed; stderr=%s", code, stderr.String())
	}
}
