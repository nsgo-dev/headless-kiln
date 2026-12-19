package texn

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexNebulaCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "carina.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texnebula",
		"-width", "128",
		"-height", "64",
		"-preset", "carina",
		"-star-density", "1.5",
		"-nebula-strength", "1.2",
		"-equirect=true",
		"-seed", "42",
		"-out", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texnebula exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tnblNebResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texnebula" || doc.Output != outPath ||
		doc.Width != 128 || doc.Height != 64 || doc.Preset != "carina" ||
		!doc.Equirect || doc.Seed != 42 || doc.StarCount <= 0 || !(doc.PeakLuma > doc.MeanLuma) {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected image size: %v", got.Bounds())
	}

	// Plain text mode with tileable 2D mode (-equirect=false) and zero stars.
	tilePath := filepath.Join(dir, "inferno_tile.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texnebula",
		"-width", "64",
		"-height", "64",
		"-preset", "inferno",
		"-star-density", "0",
		"-equirect=false",
		"-out", tilePath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texnebula text mode exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, tilePath) || !strings.Contains(outText, "preset=inferno") || !strings.Contains(outText, "equirect=false") || !strings.Contains(outText, "stars=0") {
		t.Fatalf("unexpected text output: %q", outText)
	}
}

func TestTexNebulaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"texnebula"},
		{"texnebula", "extra-arg", "-out", outPath},
		{"texnebula", "-width", "16", "-out", outPath},
		{"texnebula", "-width", "5000", "-out", outPath},
		{"texnebula", "-height", "8", "-out", outPath},
		{"texnebula", "-height", "4097", "-out", outPath},
		{"texnebula", "-preset", "unknown", "-out", outPath},
		{"texnebula", "-star-density", "-0.5", "-out", outPath},
		{"texnebula", "-star-density", "6", "-out", outPath},
		{"texnebula", "-nebula-strength", "-1", "-out", outPath},
		{"texnebula", "-nebula-strength", "4", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Verify -json returns a failure JSON envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texnebula", "-preset", "bad", "-out", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage with -json, got %d", code)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("expected valid JSON error document, got %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texnebula" || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}
}
