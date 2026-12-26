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

func TestTexRuneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "arcane.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "rune",
		"-width", "128",
		"-height", "128",
		"-style", "arcane",
		"-points", "5",
		"-line-width", "2.5",
		"-glow", "6",
		"-color", "#38BDF8",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex rune exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc trunResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "arcane" ||
		doc.Width != 128 || doc.Height != 128 || doc.Points != 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.GlyphsDrawn <= 0 || doc.LineCoverage <= 0 {
		t.Fatalf("unexpected rune metrics: %+v", doc)
	}
	if doc.BorderMaxAlpha != 0 {
		t.Fatalf("expected borderMaxAlpha == 0, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 128 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with -transparent=false (opaque background for additive blending).
	addOut := filepath.Join(dir, "holo-opaque.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "rune",
		"-width", "96",
		"-height", "96",
		"-style", "holo",
		"-points", "8",
		"-transparent=false",
		"-bg-color", "#000000",
		"-o", addOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex rune text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), addOut) || !strings.Contains(stdout.String(), "style=holo") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAdd := clikittest.ReadNRGBA(t, addOut)
	if gotAdd.Bounds().Dx() != 96 || gotAdd.Bounds().Dy() != 96 {
		t.Fatalf("unexpected opaque size: %v", gotAdd.Bounds())
	}
	corner := gotAdd.NRGBAAt(0, 0)
	if corner.A != 255 || corner.R != 0 || corner.G != 0 || corner.B != 0 {
		t.Fatalf("expected opaque black corner for -transparent=false, got %+v", corner)
	}
}

func TestTexRuneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "rune"},
		{"gen", "tex", "rune", "extra-arg", "-o", outPath},
		{"gen", "tex", "rune", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "rune", "-width", "32", "-o", outPath},
		{"gen", "tex", "rune", "-width", "5000", "-o", outPath},
		{"gen", "tex", "rune", "-height", "16", "-o", outPath},
		{"gen", "tex", "rune", "-points", "2", "-o", outPath},
		{"gen", "tex", "rune", "-points", "15", "-o", outPath},
		{"gen", "tex", "rune", "-line-width", "0.5", "-o", outPath},
		{"gen", "tex", "rune", "-line-width", "20", "-o", outPath},
		{"gen", "tex", "rune", "-glow", "-1", "-o", outPath},
		{"gen", "tex", "rune", "-glow", "30", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "rune", "-color", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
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
