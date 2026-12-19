package texsm

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSmokeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "explosion.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texsmoke",
		"-width", "128",
		"-height", "96",
		"-mode", "explosion",
		"-density", "0.85",
		"-turbulence", "0.9",
		"-softness", "0.35",
		"-phase", "0.25",
		"-light", "#F1F5F9",
		"-shadow", "#1E293B",
		"-seed", "9",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsmoke exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsmkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texsmoke" || doc.Mode != "explosion" ||
		doc.Width != 128 || doc.Height != 96 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.BorderMaxAlpha != 0 {
		t.Fatalf("expected borderMaxAlpha == 0, got %+v", doc)
	}
	if doc.MeanAlpha <= 0 || doc.PeakAlpha <= 0.3 {
		t.Fatalf("unexpected alpha metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text output mode with plume preset.
	plumeOut := filepath.Join(dir, "plume.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texsmoke",
		"-width", "64",
		"-height", "64",
		"-mode", "plume",
		"-o", plumeOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsmoke text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), plumeOut) || !strings.Contains(stdout.String(), "mode=plume") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotPlume := clikittest.ReadNRGBA(t, plumeOut)
	if gotPlume.Bounds().Dx() != 64 || gotPlume.Bounds().Dy() != 64 {
		t.Fatalf("unexpected plume size: %v", gotPlume.Bounds())
	}
}

func TestTexSmokeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"texsmoke"},
		{"texsmoke", "extra-arg", "-o", outPath},
		{"texsmoke", "-mode", "unknown", "-o", outPath},
		{"texsmoke", "-width", "16", "-o", outPath},
		{"texsmoke", "-width", "5000", "-o", outPath},
		{"texsmoke", "-height", "8", "-o", outPath},
		{"texsmoke", "-density", "0.05", "-o", outPath},
		{"texsmoke", "-density", "1.5", "-o", outPath},
		{"texsmoke", "-turbulence", "-0.1", "-o", outPath},
		{"texsmoke", "-turbulence", "2.5", "-o", outPath},
		{"texsmoke", "-softness", "0.01", "-o", outPath},
		{"texsmoke", "-softness", "1.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texsmoke", "-light", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid color exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texsmoke" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
