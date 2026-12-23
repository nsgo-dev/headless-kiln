package texsp

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSparkCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "flare.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "spark",
		"-shape", "flare",
		"-size", "96x64",
		"-color", "#33aaff",
		"-core-color", "#ffffff",
		"-softness", "0.4",
		"-noise", "0.2",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex spark exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tspkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Shape != "flare" || doc.Width != 96 || doc.Height != 64 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MaxBorderAlpha != 0 || doc.Coverage <= 0.05 || doc.PeakLuma <= 0.5 {
		t.Fatalf("unexpected spark metrics: cov=%.4f borderAlpha=%.4f peakLuma=%.4f", doc.Coverage, doc.MaxBorderAlpha, doc.PeakLuma)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected image size: %v", got.Bounds())
	}
	if got.Pix[3] != 0 {
		t.Fatalf("expected transparent corner alpha=0, got %d", got.Pix[3])
	}

	// Text mode with rune-ring, -arms, -opaque-bg, and square -size.
	runeOut := filepath.Join(dir, "rune.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "spark",
		"-shape", "rune-ring",
		"-size", "64",
		"-arms", "8",
		"-thickness", "0.2",
		"-angle", "30",
		"-opaque-bg",
		"-o", runeOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex spark text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), runeOut) || !strings.Contains(stdout.String(), "rune-ring 64x64") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	runeImg := clikittest.ReadNRGBA(t, runeOut)
	if runeImg.Pix[3] != 255 {
		t.Fatalf("expected alpha=255 with -opaque-bg, got %d", runeImg.Pix[3])
	}
}

func TestTexSparkCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "spark"},
		{"gen", "tex", "spark", "extra-arg", "-o", outPath},
		{"gen", "tex", "spark", "-shape", "unknown", "-o", outPath},
		{"gen", "tex", "spark", "-width", "8", "-o", outPath},
		{"gen", "tex", "spark", "-height", "4096", "-o", outPath},
		{"gen", "tex", "spark", "-size", "not-a-size", "-o", outPath},
		{"gen", "tex", "spark", "-size", "8x8", "-o", outPath},
		{"gen", "tex", "spark", "-color", "not-hex", "-o", outPath},
		{"gen", "tex", "spark", "-core-color", "#zzzzzz", "-o", outPath},
		{"gen", "tex", "spark", "-softness", "0", "-o", outPath},
		{"gen", "tex", "spark", "-softness", "-0.5", "-o", outPath},
		{"gen", "tex", "spark", "-thickness", "0", "-o", outPath},
		{"gen", "tex", "spark", "-thickness", "1.5", "-o", outPath},
		{"gen", "tex", "spark", "-arms", "2", "-o", outPath},
		{"gen", "tex", "spark", "-arms", "20", "-o", outPath},
		{"gen", "tex", "spark", "-noise", "-0.1", "-o", outPath},
		{"gen", "tex", "spark", "-noise", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
