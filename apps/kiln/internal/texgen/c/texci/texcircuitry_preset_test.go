package texci

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCircuitryPresetBoard(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "cyber.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "circuitry",
		"-width", "128",
		"-height", "96",
		"-preset", "cyber-cyan",
		"-grid", "16",
		"-density", "0.75",
		"-trace-width", "2.0",
		"-chips", "3",
		"-glow", "4.0",
		"-seed", "42",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex circuitry -preset exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res tcrcyResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !res.OK || res.Command != "gen" || res.TexCircuitryReport != nil || res.Circuit == nil {
		t.Fatalf("unexpected envelope: %s", stdout.String())
	}
	doc := res.Circuit
	if doc.Preset != "cyber-cyan" ||
		doc.Width != 128 || doc.Height != 96 || doc.Grid != 16 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.TracesRouted <= 0 || doc.ViasPlaced <= 0 || doc.TraceCoverage <= 0 {
		t.Fatalf("expected routed traces, vias, and coverage, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.12 {
		t.Fatalf("seamlessEdgeDiff too high: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with heightmap and custom hex overrides.
	hmOut := filepath.Join(dir, "heightmap.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "circuitry",
		"-width", "64",
		"-height", "64",
		"-preset", "blueprint",
		"-grid", "12",
		"-chips", "2",
		"-bg-color", "#0A1B2C",
		"-trace-color", "#FFFFFF",
		"-pad-color", "#AACCFF",
		"-mode", "height",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex circuitry -preset text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "preset=blueprint") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	if gotHM.Bounds().Dx() != 64 || gotHM.Bounds().Dy() != 64 {
		t.Fatalf("unexpected heightmap size: %v", gotHM.Bounds())
	}
}

func TestTexCircuitryPresetUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "circuitry", "-preset", "pcb-green"},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "extra-arg", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-width", "8", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-width", "5000", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-height", "4", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-grid", "4", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-grid", "200", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-density", "0.05", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-density", "1.5", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-trace-width", "0.2", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-trace-width", "32", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-chips", "-1", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-chips", "40", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-glow", "-0.5", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-glow", "20", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-mode", "emissive", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-mode", "metallic", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-style", "gold", "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "pcb-green", "-out-height", filepath.Join(dir, "h.png"), "-o", outPath},
		{"gen", "tex", "circuitry", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "circuitry", "-trace-width", "3", "-o", outPath},
		{"gen", "tex", "circuitry", "-glow", "2", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "circuitry", "-preset", "pcb-green", "-trace-color", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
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
