package texca

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCausticCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "prism.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texcaustic",
		"-width", "128",
		"-height", "96",
		"-mode", "prism",
		"-cells", "6",
		"-phase", "0.25",
		"-sharpness", "4.0",
		"-dispersion", "0.02",
		"-brightness", "1.2",
		"-color", "#B8F2FF",
		"-bg", "#000000",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcaustic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texcaustic" || doc.Mode != "prism" ||
		doc.Width != 128 || doc.Height != 96 || doc.Cells != 6 || doc.Phase != 0.25 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanIntensity <= 0 || doc.PeakIntensity <= doc.MeanIntensity {
		t.Fatalf("expected valid intensity stats, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.15 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with ripples preset.
	ripOut := filepath.Join(dir, "ripples.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texcaustic",
		"-width", "64",
		"-height", "64",
		"-mode", "ripples",
		"-cells", "4",
		"-o", ripOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcaustic text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), ripOut) || !strings.Contains(stdout.String(), "mode=ripples") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotRip := clikittest.ReadNRGBA(t, ripOut)
	if gotRip.Bounds().Dx() != 64 || gotRip.Bounds().Dy() != 64 {
		t.Fatalf("unexpected ripples size: %v", gotRip.Bounds())
	}
}

func TestTexCausticCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"texcaustic"},
		{"texcaustic", "extra-arg", "-o", outPath},
		{"texcaustic", "-mode", "unknown", "-o", outPath},
		{"texcaustic", "-width", "8", "-o", outPath},
		{"texcaustic", "-width", "5000", "-o", outPath},
		{"texcaustic", "-height", "4", "-o", outPath},
		{"texcaustic", "-cells", "1", "-o", outPath},
		{"texcaustic", "-cells", "100", "-o", outPath},
		{"texcaustic", "-sharpness", "0.1", "-o", outPath},
		{"texcaustic", "-sharpness", "20", "-o", outPath},
		{"texcaustic", "-dispersion", "-0.01", "-o", outPath},
		{"texcaustic", "-dispersion", "0.5", "-o", outPath},
		{"texcaustic", "-brightness", "0.05", "-o", outPath},
		{"texcaustic", "-brightness", "10", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texcaustic", "-color", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid color exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texcaustic" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
