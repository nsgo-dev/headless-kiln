package texd

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexDotsCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "studs.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "dots",
		"-width", "128",
		"-height", "96",
		"-pattern", "studs",
		"-cols", "8",
		"-rows", "6",
		"-radius", "0.34",
		"-softness", "0.05",
		"-dot-color", "#E2E8F0",
		"-bg-color", "#0F172A",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex dots exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tdotResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "studs" ||
		doc.Width != 128 || doc.Height != 96 || doc.Cols != 8 || doc.Rows != 6 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.DotCoverage <= 0 || doc.SeamlessEdgeDiff > 0.12 {
		t.Fatalf("unexpected metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with heightmap and rings pattern.
	hmOut := filepath.Join(dir, "rings_hm.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "dots",
		"-width", "96",
		"-height", "96",
		"-pattern", "rings",
		"-cols", "6",
		"-rows", "6",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex dots text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "pattern=rings") || !strings.Contains(stdout.String(), "heightmap=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	if gotHM.Bounds().Dx() != 96 || gotHM.Bounds().Dy() != 96 {
		t.Fatalf("unexpected heightmap size: %v", gotHM.Bounds())
	}
}

func TestTexDotsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "dots"},
		{"gen", "tex", "dots", "extra-arg", "-o", outPath},
		{"gen", "tex", "dots", "-pattern", "unknown", "-o", outPath},
		{"gen", "tex", "dots", "-width", "8", "-o", outPath},
		{"gen", "tex", "dots", "-width", "5000", "-o", outPath},
		{"gen", "tex", "dots", "-height", "4", "-o", outPath},
		{"gen", "tex", "dots", "-cols", "1", "-o", outPath},
		{"gen", "tex", "dots", "-cols", "200", "-o", outPath},
		{"gen", "tex", "dots", "-rows", "1", "-o", outPath},
		{"gen", "tex", "dots", "-rows", "200", "-o", outPath},
		{"gen", "tex", "dots", "-radius", "0.01", "-o", outPath},
		{"gen", "tex", "dots", "-radius", "0.60", "-o", outPath},
		{"gen", "tex", "dots", "-softness", "-0.1", "-o", outPath},
		{"gen", "tex", "dots", "-softness", "0.8", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and writes a valid JSON failure envelope with -json.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "dots", "-dot-color", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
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
