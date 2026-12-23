package texsc

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexScratchesCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "cracks.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "scratches",
		"-width", "128",
		"-height", "96",
		"-mode", "cracks",
		"-count", "90",
		"-min-len", "0.05",
		"-max-len", "0.25",
		"-line-width", "1.8",
		"-curvature", "0.4",
		"-alpha-mask",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex scratches exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tscrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "cracks" ||
		doc.Width != 128 || doc.Height != 96 || doc.Count != 90 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.CoverageFraction <= 0.01 || doc.CoverageFraction >= 0.99 {
		t.Fatalf("expected valid coverageFraction, got %+v", doc)
	}
	if doc.MeanIntensity <= 0.005 || doc.MeanIntensity >= 0.95 {
		t.Fatalf("expected valid meanIntensity, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.25 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with directional preset and -invert.
	dirOut := filepath.Join(dir, "brushed.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "scratches",
		"-width", "64",
		"-height", "64",
		"-mode", "directional",
		"-count", "80",
		"-angle", "30",
		"-spread", "10",
		"-invert",
		"-o", dirOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex scratches text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), dirOut) || !strings.Contains(stdout.String(), "mode=directional") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotDir := clikittest.ReadNRGBA(t, dirOut)
	if gotDir.Bounds().Dx() != 64 || gotDir.Bounds().Dy() != 64 {
		t.Fatalf("unexpected directional size: %v", gotDir.Bounds())
	}
}

func TestTexScratchesCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "scratches"},
		{"gen", "tex", "scratches", "extra-arg", "-o", outPath},
		{"gen", "tex", "scratches", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "scratches", "-width", "8", "-o", outPath},
		{"gen", "tex", "scratches", "-width", "5000", "-o", outPath},
		{"gen", "tex", "scratches", "-height", "4", "-o", outPath},
		{"gen", "tex", "scratches", "-count", "0", "-o", outPath},
		{"gen", "tex", "scratches", "-count", "6000", "-o", outPath},
		{"gen", "tex", "scratches", "-min-len", "0", "-o", outPath},
		{"gen", "tex", "scratches", "-max-len", "1.5", "-o", outPath},
		{"gen", "tex", "scratches", "-min-len", "0.5", "-max-len", "0.2", "-o", outPath},
		{"gen", "tex", "scratches", "-line-width", "0.1", "-o", outPath},
		{"gen", "tex", "scratches", "-line-width", "30", "-o", outPath},
		{"gen", "tex", "scratches", "-curvature", "-0.1", "-o", outPath},
		{"gen", "tex", "scratches", "-curvature", "3.0", "-o", outPath},
		{"gen", "tex", "scratches", "-spread", "-1", "-o", outPath},
		{"gen", "tex", "scratches", "-spread", "200", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// JSON failure envelope on usage error with -json.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "scratches", "-mode", "nope", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("invalid mode with -json exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
