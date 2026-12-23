package texcl

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCloudsCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "nebula.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "clouds",
		"-width", "128",
		"-height", "96",
		"-mode", "nebula",
		"-scale", "4",
		"-octaves", "5",
		"-coverage", "0.55",
		"-softness", "0.3",
		"-warp", "0.8",
		"-sky", "#070914",
		"-cloud", "#E879F9",
		"-shadow", "#38BDF8",
		"-alpha-mask",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex clouds exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcldResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "nebula" ||
		doc.Width != 128 || doc.Height != 96 || doc.Scale != 4 || doc.Octaves != 5 || !doc.AlphaMask {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanDensity <= 0.05 || doc.MeanDensity >= 0.95 {
		t.Fatalf("expected valid meanDensity, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.15 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with default cumulus preset.
	cumulusOut := filepath.Join(dir, "cumulus.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "clouds",
		"-width", "64",
		"-height", "64",
		"-mode", "cumulus",
		"-scale", "3",
		"-o", cumulusOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex clouds text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), cumulusOut) || !strings.Contains(stdout.String(), "mode=cumulus") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotCumulus := clikittest.ReadNRGBA(t, cumulusOut)
	if gotCumulus.Bounds().Dx() != 64 || gotCumulus.Bounds().Dy() != 64 {
		t.Fatalf("unexpected cumulus size: %v", gotCumulus.Bounds())
	}
}

func TestTexCloudsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "clouds"},
		{"gen", "tex", "clouds", "extra-arg", "-o", outPath},
		{"gen", "tex", "clouds", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "clouds", "-width", "8", "-o", outPath},
		{"gen", "tex", "clouds", "-width", "5000", "-o", outPath},
		{"gen", "tex", "clouds", "-height", "4", "-o", outPath},
		{"gen", "tex", "clouds", "-scale", "0", "-o", outPath},
		{"gen", "tex", "clouds", "-scale", "64", "-o", outPath},
		{"gen", "tex", "clouds", "-octaves", "0", "-o", outPath},
		{"gen", "tex", "clouds", "-octaves", "12", "-o", outPath},
		{"gen", "tex", "clouds", "-coverage", "0.01", "-o", outPath},
		{"gen", "tex", "clouds", "-coverage", "0.99", "-o", outPath},
		{"gen", "tex", "clouds", "-softness", "0.01", "-o", outPath},
		{"gen", "tex", "clouds", "-softness", "2.0", "-o", outPath},
		{"gen", "tex", "clouds", "-warp", "-0.1", "-o", outPath},
		{"gen", "tex", "clouds", "-warp", "5.0", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "clouds", "-sky", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid sky color exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
