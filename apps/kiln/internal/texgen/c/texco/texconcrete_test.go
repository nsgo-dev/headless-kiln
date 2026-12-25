package texco

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexConcreteCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bunker.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "concrete",
		"-width", "96",
		"-height", "64",
		"-mode", "formwork",
		"-finish", "weathered-bunker",
		"-scale", "4",
		"-cracks", "0.35",
		"-grime", "0.45",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex concrete exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcncResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "formwork" || doc.Preset != "weathered-bunker" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 4 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.SeamlessEdgeDiff < 0 || doc.SeamlessEdgeDiff > 0.15 {
		t.Fatalf("unexpected metrics in doc: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with heightmap and asphalt mode.
	hmOut := filepath.Join(dir, "asphalt_h.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "concrete",
		"-width", "64",
		"-height", "64",
		"-mode", "asphalt",
		"-finish", "wet-asphalt",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex concrete heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "mode=asphalt") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	for i := 0; i < len(gotHM.Pix); i += 4 {
		if gotHM.Pix[i] != gotHM.Pix[i+1] || gotHM.Pix[i+1] != gotHM.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHM.Pix[i], gotHM.Pix[i+1], gotHM.Pix[i+2])
		}
	}
}

func TestTexConcreteCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "concrete"},
		{"gen", "tex", "concrete", "extra-arg", "-o", outPath},
		{"gen", "tex", "concrete", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "concrete", "-finish", "unknown", "-o", outPath},
		{"gen", "tex", "concrete", "-width", "8", "-o", outPath},
		{"gen", "tex", "concrete", "-width", "5000", "-o", outPath},
		{"gen", "tex", "concrete", "-height", "4", "-o", outPath},
		{"gen", "tex", "concrete", "-scale", "0", "-o", outPath},
		{"gen", "tex", "concrete", "-scale", "64", "-o", outPath},
		{"gen", "tex", "concrete", "-cracks", "-0.1", "-o", outPath},
		{"gen", "tex", "concrete", "-cracks", "1.5", "-o", outPath},
		{"gen", "tex", "concrete", "-grime", "-0.1", "-o", outPath},
		{"gen", "tex", "concrete", "-grime", "1.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Usage error with -json still emits a single valid JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "concrete", "-mode", "invalid", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("invalid mode -json exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
