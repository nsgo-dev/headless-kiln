package texg

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexGridCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "reticle.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "grid",
		"-width", "128",
		"-height", "96",
		"-mode", "reticle",
		"-cells", "6",
		"-subdivisions", "3",
		"-line-width", "2.5",
		"-minor-width", "1.0",
		"-glow", "4.0",
		"-major", "#38BDF8FF",
		"-minor", "#1E4E6EFF",
		"-transparent",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex grid exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tgrdGridResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "reticle" ||
		doc.Width != 128 || doc.Height != 96 || doc.Cells != 6 || doc.Subdivisions != 3 || !doc.Transparent {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.LineCoverage <= 0 {
		t.Fatalf("expected positive lineCoverage, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with blueprint preset.
	bpOut := filepath.Join(dir, "blueprint.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "grid",
		"-width", "96",
		"-height", "96",
		"-mode", "blueprint",
		"-cells", "4",
		"-subdivisions", "4",
		"-o", bpOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex grid text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), bpOut) || !strings.Contains(stdout.String(), "mode=blueprint") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotBP := clikittest.ReadNRGBA(t, bpOut)
	if gotBP.Bounds().Dx() != 96 || gotBP.Bounds().Dy() != 96 {
		t.Fatalf("unexpected blueprint size: %v", gotBP.Bounds())
	}
}

func TestTexGridCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "grid"},
		{"gen", "tex", "grid", "extra-arg", "-o", outPath},
		{"gen", "tex", "grid", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "grid", "-width", "8", "-o", outPath},
		{"gen", "tex", "grid", "-width", "5000", "-o", outPath},
		{"gen", "tex", "grid", "-height", "4", "-o", outPath},
		{"gen", "tex", "grid", "-cells", "0", "-o", outPath},
		{"gen", "tex", "grid", "-cells", "200", "-o", outPath},
		{"gen", "tex", "grid", "-subdivisions", "0", "-o", outPath},
		{"gen", "tex", "grid", "-subdivisions", "64", "-o", outPath},
		{"gen", "tex", "grid", "-line-width", "0", "-o", outPath},
		{"gen", "tex", "grid", "-line-width", "80", "-o", outPath},
		{"gen", "tex", "grid", "-minor-width", "-1", "-o", outPath},
		{"gen", "tex", "grid", "-glow", "-0.5", "-o", outPath},
		{"gen", "tex", "grid", "-glow", "20", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "grid", "-major", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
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
