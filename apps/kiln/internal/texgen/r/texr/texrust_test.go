package texr

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexRustCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "peeling.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "rust",
		"-width", "128",
		"-height", "96",
		"-mode", "peeling-paint",
		"-coverage", "0.60",
		"-scale", "6",
		"-drips", "0.5",
		"-base", "#2E4A56",
		"-rust", "#B8471A",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex rust exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc trstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "peeling-paint" ||
		doc.Width != 128 || doc.Height != 96 || doc.MaskOnly {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.ActualRustFraction <= 0.05 || doc.ActualRustFraction >= 0.98 {
		t.Fatalf("expected valid actualRustFraction, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.16 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with grayscale corrosion mask output.
	maskOut := filepath.Join(dir, "verdigris_mask.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "rust",
		"-width", "64",
		"-height", "64",
		"-mode", "verdigris",
		"-scale", "4",
		"-mask",
		"-o", maskOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex rust text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), maskOut) || !strings.Contains(stdout.String(), "mode=verdigris") || !strings.Contains(stdout.String(), "mask=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotMask := clikittest.ReadNRGBA(t, maskOut)
	if gotMask.Bounds().Dx() != 64 || gotMask.Bounds().Dy() != 64 {
		t.Fatalf("unexpected mask size: %v", gotMask.Bounds())
	}
	for i := 0; i < len(gotMask.Pix); i += 4 {
		if gotMask.Pix[i] != gotMask.Pix[i+1] || gotMask.Pix[i+1] != gotMask.Pix[i+2] {
			t.Fatalf("expected grayscale mask pixel, got (%d,%d,%d)", gotMask.Pix[i], gotMask.Pix[i+1], gotMask.Pix[i+2])
		}
	}
}

func TestTexRustCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "rust"},
		{"gen", "tex", "rust", "extra-arg", "-o", outPath},
		{"gen", "tex", "rust", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "rust", "-width", "8", "-o", outPath},
		{"gen", "tex", "rust", "-width", "5000", "-o", outPath},
		{"gen", "tex", "rust", "-height", "4", "-o", outPath},
		{"gen", "tex", "rust", "-coverage", "0.01", "-o", outPath},
		{"gen", "tex", "rust", "-coverage", "0.99", "-o", outPath},
		{"gen", "tex", "rust", "-scale", "0", "-o", outPath},
		{"gen", "tex", "rust", "-scale", "64", "-o", outPath},
		{"gen", "tex", "rust", "-drips", "-0.1", "-o", outPath},
		{"gen", "tex", "rust", "-drips", "1.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "rust", "-base", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid base color exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
