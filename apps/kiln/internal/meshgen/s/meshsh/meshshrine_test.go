package meshsh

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

func TestMeshShrineCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outShinto := filepath.Join(dir, "shinto.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "shrine",
		"-preset", "shinto",
		"-width", "3.4",
		"-depth", "3.8",
		"-height", "3.6",
		"-steps", "4",
		"-lantern-count", "2",
		"-segments", "18",
		"-stone-color", "#98948c",
		"-wood-color", "#c02e20",
		"-roof-color", "#36404a",
		"-glow-color", "#ffbe55",
		"-seed", "7",
		"-json",
		"-o", outShinto,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh shrine shinto exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mshrnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outShinto ||
		doc.Preset != "shinto" || doc.Steps != 4 || doc.LanternCount != 2 || doc.Segments != 18 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-3.6) > 0.05 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outShinto)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for waypoint preset.
	outWaypoint := filepath.Join(dir, "waypoint.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "shrine",
		"-preset", "waypoint",
		"-steps", "2",
		"-lantern-count", "4",
		"-glow-color", "#44e0ff",
		"-o", outWaypoint,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh shrine waypoint exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWaypoint) || !strings.Contains(stdout.String(), "preset=waypoint") || !strings.Contains(stdout.String(), "lanterns=4") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshShrineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "shrine"},
		{"gen", "mesh", "shrine", "extra.glb", "-o", outPath},
		{"gen", "mesh", "shrine", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "shrine", "-width", "0", "-o", outPath},
		{"gen", "mesh", "shrine", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "shrine", "-height", "0", "-o", outPath},
		{"gen", "mesh", "shrine", "-steps", "-1", "-o", outPath},
		{"gen", "mesh", "shrine", "-steps", "9", "-o", outPath},
		{"gen", "mesh", "shrine", "-lantern-count", "7", "-o", outPath},
		{"gen", "mesh", "shrine", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "shrine", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "shrine", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
