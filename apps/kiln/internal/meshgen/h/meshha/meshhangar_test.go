package meshha

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshHangarCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outArched := filepath.Join(dir, "arched.glb")

	// JSON run for arched corrugated steel aircraft hangar.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "hangar",
		"-preset", "arched",
		"-length", "26",
		"-width", "22",
		"-height", "10",
		"-door-open", "0.65",
		"-ribs", "7",
		"-segments", "18",
		"-shell-color", "#9aa4ad",
		"-door-color", "#44515e",
		"-floor-color", "#5e6266",
		"-trim-color", "#d8a428",
		"-light-color", "#ffe09a",
		"-seed", "7",
		"-json",
		"-o", outArched,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hangar arched exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhngResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outArched ||
		doc.Preset != "arched" || doc.Ribs != 7 || doc.Segments != 18 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || doc.BoundsMax[1] < 9.5 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outArched)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for starship docking bay preset.
	outStarship := filepath.Join(dir, "starship.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "hangar",
		"-preset", "starship",
		"-door-open", "0.8",
		"-o", outStarship,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hangar starship exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outStarship) || !strings.Contains(stdout.String(), "preset=starship") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHangarCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hangar"},
		{"gen", "mesh", "hangar", "extra.glb", "-o", outPath},
		{"gen", "mesh", "hangar", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "hangar", "-length", "0", "-o", outPath},
		{"gen", "mesh", "hangar", "-width", "-5", "-o", outPath},
		{"gen", "mesh", "hangar", "-height", "0", "-o", outPath},
		{"gen", "mesh", "hangar", "-door-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "hangar", "-door-open", "1.2", "-o", outPath},
		{"gen", "mesh", "hangar", "-ribs", "2", "-o", outPath},
		{"gen", "mesh", "hangar", "-ribs", "17", "-o", outPath},
		{"gen", "mesh", "hangar", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "hangar", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "hangar", "-shell-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad shell-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
