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

func TestTexRadialCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "starburst.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "radial",
		"-width", "128",
		"-height", "96",
		"-shape", "starburst",
		"-falloff", "2.5",
		"-rays", "8",
		"-noise", "0.2",
		"-inner", "#FFFFFF",
		"-outer", "#F97316",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex radial exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tradResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Shape != "starburst" ||
		doc.Width != 128 || doc.Height != 96 || !doc.Alpha {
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
	addOut := filepath.Join(dir, "ring-additive.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "radial",
		"-width", "64",
		"-height", "64",
		"-shape", "ring",
		"-radius", "0.6",
		"-thickness", "0.15",
		"-alpha=false",
		"-o", addOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex radial text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), addOut) || !strings.Contains(stdout.String(), "shape=ring") {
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

func TestTexRadialCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "radial"},
		{"gen", "tex", "radial", "extra-arg", "-o", outPath},
		{"gen", "tex", "radial", "-shape", "unknown", "-o", outPath},
		{"gen", "tex", "radial", "-width", "8", "-o", outPath},
		{"gen", "tex", "radial", "-width", "5000", "-o", outPath},
		{"gen", "tex", "radial", "-height", "4", "-o", outPath},
		{"gen", "tex", "radial", "-falloff", "0.1", "-o", outPath},
		{"gen", "tex", "radial", "-falloff", "20", "-o", outPath},
		{"gen", "tex", "radial", "-radius", "0.01", "-o", outPath},
		{"gen", "tex", "radial", "-radius", "0.99", "-o", outPath},
		{"gen", "tex", "radial", "-thickness", "0.005", "-o", outPath},
		{"gen", "tex", "radial", "-thickness", "0.8", "-o", outPath},
		{"gen", "tex", "radial", "-rays", "0", "-o", outPath},
		{"gen", "tex", "radial", "-rays", "64", "-o", outPath},
		{"gen", "tex", "radial", "-twist", "-25", "-o", outPath},
		{"gen", "tex", "radial", "-twist", "25", "-o", outPath},
		{"gen", "tex", "radial", "-noise", "-0.1", "-o", outPath},
		{"gen", "tex", "radial", "-noise", "1.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "radial", "-inner", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid color exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
