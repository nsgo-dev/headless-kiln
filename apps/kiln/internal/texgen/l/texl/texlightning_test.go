package texl

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexLightningCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "orb.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texlightning",
		"-width", "128",
		"-height", "128",
		"-mode", "orb",
		"-bolts", "4",
		"-branches", "8",
		"-jaggedness", "0.4",
		"-thickness", "2.5",
		"-glow", "12",
		"-color", "#A855F7",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlightning exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tltnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texlightning" || doc.Mode != "orb" ||
		doc.Width != 128 || doc.Height != 128 || doc.Bolts != 4 || !doc.Alpha {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.SegmentsDrawn <= 0 || doc.PeakIntensity <= 0.9 || doc.BorderMaxAlpha != 0 {
		t.Fatalf("unexpected metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 128 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with -alpha=false (additive RGB on opaque black).
	addOut := filepath.Join(dir, "arc-additive.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texlightning",
		"-width", "128",
		"-height", "96",
		"-mode", "arc",
		"-bolts", "2",
		"-branches", "4",
		"-alpha=false",
		"-o", addOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlightning text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), addOut) || !strings.Contains(stdout.String(), "mode=arc") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAdd := clikittest.ReadNRGBA(t, addOut)
	if gotAdd.Bounds().Dx() != 128 || gotAdd.Bounds().Dy() != 96 {
		t.Fatalf("unexpected additive size: %v", gotAdd.Bounds())
	}
	corner := gotAdd.NRGBAAt(0, 0)
	if corner.A != 255 || corner.R != 0 || corner.G != 0 || corner.B != 0 {
		t.Fatalf("expected opaque black corner for -alpha=false, got %+v", corner)
	}
}

func TestTexLightningCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"texlightning"},
		{"texlightning", "extra-arg", "-o", outPath},
		{"texlightning", "-mode", "plasma", "-o", outPath},
		{"texlightning", "-width", "32", "-o", outPath},
		{"texlightning", "-width", "5000", "-o", outPath},
		{"texlightning", "-height", "16", "-o", outPath},
		{"texlightning", "-bolts", "0", "-o", outPath},
		{"texlightning", "-bolts", "32", "-o", outPath},
		{"texlightning", "-branches", "-1", "-o", outPath},
		{"texlightning", "-branches", "64", "-o", outPath},
		{"texlightning", "-jaggedness", "0.01", "-o", outPath},
		{"texlightning", "-jaggedness", "1.5", "-o", outPath},
		{"texlightning", "-thickness", "0.2", "-o", outPath},
		{"texlightning", "-thickness", "20", "-o", outPath},
		{"texlightning", "-glow", "0.5", "-o", outPath},
		{"texlightning", "-glow", "100", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texlightning", "-color", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid color exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texlightning" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
