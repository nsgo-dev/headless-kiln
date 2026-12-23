package texw

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexWaterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "ocean.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "water",
		"-width", "128",
		"-height", "96",
		"-mode", "ocean",
		"-scale", "6",
		"-phase", "0.25",
		"-choppiness", "0.7",
		"-foam", "0.35",
		"-deep-color", "#062A47",
		"-shallow-color", "#136F8A",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex water exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc twtrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "ocean" ||
		doc.Width != 128 || doc.Height != 96 || doc.Scale != 6 || doc.Phase != 0.25 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath || doc.NormalMap || doc.HeightMap {
		t.Fatalf("unexpected output/kind flags: %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.15 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Normal map mode in text output.
	normOut := filepath.Join(dir, "toon-normal.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "water",
		"-width", "64",
		"-height", "64",
		"-mode", "toon",
		"-scale", "4",
		"-normal-map",
		"-o", normOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex water normal-map exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), normOut) || !strings.Contains(stdout.String(), "kind=normal-map") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotNorm := clikittest.ReadNRGBA(t, normOut)
	if gotNorm.Bounds().Dx() != 64 || gotNorm.Bounds().Dy() != 64 {
		t.Fatalf("unexpected normal map size: %v", gotNorm.Bounds())
	}

	// Heightmap mode with JSON output.
	hmOut := filepath.Join(dir, "rapids-height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "water",
		"-width", "64",
		"-height", "64",
		"-mode", "rapids",
		"-heightmap",
		"-o", hmOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex water heightmap exit %d, stderr=%s", code, stderr.String())
	}
	var hmDoc twtrResult
	if err := json.Unmarshal(stdout.Bytes(), &hmDoc); err != nil {
		t.Fatalf("unmarshal heightmap json: %v\n%s", err, stdout.String())
	}
	if !hmDoc.OK || !hmDoc.HeightMap || hmDoc.NormalMap || hmDoc.Mode != "rapids" {
		t.Fatalf("unexpected heightmap doc: %+v", hmDoc)
	}
}

func TestTexWaterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "water"},
		{"gen", "tex", "water", "extra-arg", "-o", outPath},
		{"gen", "tex", "water", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "water", "-width", "8", "-o", outPath},
		{"gen", "tex", "water", "-width", "5000", "-o", outPath},
		{"gen", "tex", "water", "-height", "4", "-o", outPath},
		{"gen", "tex", "water", "-scale", "1", "-o", outPath},
		{"gen", "tex", "water", "-scale", "64", "-o", outPath},
		{"gen", "tex", "water", "-choppiness", "-0.1", "-o", outPath},
		{"gen", "tex", "water", "-choppiness", "1.5", "-o", outPath},
		{"gen", "tex", "water", "-foam", "-0.1", "-o", outPath},
		{"gen", "tex", "water", "-foam", "1.5", "-o", outPath},
		{"gen", "tex", "water", "-normal-map", "-heightmap", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "water", "-deep-color", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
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
