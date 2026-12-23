package texf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexFoliageCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "branch.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "foliage",
		"-width", "128",
		"-height", "128",
		"-type", "branch",
		"-season", "autumn",
		"-density", "20",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex foliage exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tflgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Type != "branch" || doc.Season != "autumn" ||
		doc.Width != 128 || doc.Height != 128 || doc.AlphaMask {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.LeavesDrawn <= 0 || doc.OpaqueFraction <= 0.05 || doc.OpaqueFraction >= 0.95 {
		t.Fatalf("unexpected foliage metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 128 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with -alpha-mask.
	maskOut := filepath.Join(dir, "fern-mask.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "foliage",
		"-width", "96",
		"-height", "96",
		"-type", "fern",
		"-season", "summer",
		"-density", "14",
		"-alpha-mask",
		"-o", maskOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex foliage text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), maskOut) || !strings.Contains(stdout.String(), "type=fern") || !strings.Contains(stdout.String(), "alphaMask=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotMask := clikittest.ReadNRGBA(t, maskOut)
	if gotMask.Bounds().Dx() != 96 || gotMask.Bounds().Dy() != 96 {
		t.Fatalf("unexpected mask size: %v", gotMask.Bounds())
	}
	corner := gotMask.NRGBAAt(0, 0)
	if corner.A != 255 || corner.R != corner.G || corner.G != corner.B {
		t.Fatalf("expected opaque grayscale mask pixel, got %+v", corner)
	}
}

func TestTexFoliageCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "foliage"},
		{"gen", "tex", "foliage", "extra-arg", "-o", outPath},
		{"gen", "tex", "foliage", "-type", "unknown", "-o", outPath},
		{"gen", "tex", "foliage", "-season", "unknown", "-o", outPath},
		{"gen", "tex", "foliage", "-width", "32", "-o", outPath},
		{"gen", "tex", "foliage", "-width", "5000", "-o", outPath},
		{"gen", "tex", "foliage", "-height", "16", "-o", outPath},
		{"gen", "tex", "foliage", "-height", "8192", "-o", outPath},
		{"gen", "tex", "foliage", "-density", "0", "-o", outPath},
		{"gen", "tex", "foliage", "-density", "3", "-o", outPath},
		{"gen", "tex", "foliage", "-density", "200", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Verify -json produces a valid JSON failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "foliage", "-type", "invalid", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("invalid type json exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
