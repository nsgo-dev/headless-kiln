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

func TestTexFireCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "thruster.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "fire",
		"-width", "128",
		"-height", "96",
		"-style", "thruster",
		"-palette", "plasma",
		"-intensity", "1.4",
		"-turbulence", "0.8",
		"-phase", "0.25",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex fire exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tfirResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "thruster" || doc.Palette != "plasma" ||
		doc.Width != 128 || doc.Height != 96 || !doc.Alpha || doc.Phase != 0.25 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.BorderMaxAlpha != 0 {
		t.Fatalf("expected borderMaxAlpha == 0, got %+v", doc)
	}
	if doc.MeanIntensity <= 0 || doc.PeakIntensity <= 0.5 {
		t.Fatalf("unexpected intensity metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with -alpha=false (additive RGB on opaque black).
	addOut := filepath.Join(dir, "fireball-additive.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "fire",
		"-width", "64",
		"-height", "64",
		"-style", "fireball",
		"-palette", "fel",
		"-alpha=false",
		"-o", addOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex fire text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), addOut) || !strings.Contains(stdout.String(), "mode=fireball") || !strings.Contains(stdout.String(), "palette=fel") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAdd := clikittest.ReadNRGBA(t, addOut)
	if gotAdd.Bounds().Dx() != 64 || gotAdd.Bounds().Dy() != 64 {
		t.Fatalf("unexpected additive size: %v", gotAdd.Bounds())
	}
	corner := gotAdd.NRGBAAt(0, 0)
	if corner.A != 255 || corner.R != 0 || corner.G != 0 || corner.B != 0 {
		t.Fatalf("expected opaque black corner for -alpha=false, got %+v", corner)
	}
}

func TestTexFireCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "fire"},
		{"gen", "tex", "fire", "extra-arg", "-o", outPath},
		{"gen", "tex", "fire", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "fire", "-palette", "unknown", "-o", outPath},
		{"gen", "tex", "fire", "-width", "16", "-o", outPath},
		{"gen", "tex", "fire", "-width", "5000", "-o", outPath},
		{"gen", "tex", "fire", "-height", "8", "-o", outPath},
		{"gen", "tex", "fire", "-intensity", "0.1", "-o", outPath},
		{"gen", "tex", "fire", "-intensity", "4.0", "-o", outPath},
		{"gen", "tex", "fire", "-turbulence", "-0.1", "-o", outPath},
		{"gen", "tex", "fire", "-turbulence", "2.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid mode with -json returns ExitUsage and a valid JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "fire", "-style", "bad", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("invalid mode json exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
