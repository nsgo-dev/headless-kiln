package meshaq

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

func TestMeshAqueductCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRoman := filepath.Join(dir, "roman.glb")

	// JSON run for Roman two-tier stone aqueduct.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "aqueduct",
		"-preset", "roman",
		"-bays", "4",
		"-tiers", "2",
		"-bay-span", "4.5",
		"-height", "9.0",
		"-width", "2.2",
		"-water-level", "0.75",
		"-damage", "0.1",
		"-segments", "16",
		"-stone-color", "#c9bca4",
		"-trim-color", "#dcd2be",
		"-water-color", "#2a7a96",
		"-moss-color", "#6f7a52",
		"-seed", "7",
		"-json",
		"-o", outRoman,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh aqueduct roman exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc maqdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRoman ||
		doc.Preset != "roman" || doc.Bays != 4 || doc.Tiers != 2 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outRoman)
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

	// Plain text run for arcane fantasy mana aqueduct.
	outArcane := filepath.Join(dir, "arcane.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "aqueduct",
		"-preset", "arcane",
		"-bays", "3",
		"-tiers", "2",
		"-o", outArcane,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh aqueduct arcane exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outArcane) || !strings.Contains(stdout.String(), "preset=arcane") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshAqueductCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "aqueduct"},
		{"gen", "mesh", "aqueduct", "extra.glb", "-o", outPath},
		{"gen", "mesh", "aqueduct", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "aqueduct", "-bays", "0", "-o", outPath},
		{"gen", "mesh", "aqueduct", "-bays", "17", "-o", outPath},
		{"gen", "mesh", "aqueduct", "-tiers", "0", "-o", outPath},
		{"gen", "mesh", "aqueduct", "-tiers", "4", "-o", outPath},
		{"gen", "mesh", "aqueduct", "-bay-span", "0", "-o", outPath},
		{"gen", "mesh", "aqueduct", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "aqueduct", "-width", "0", "-o", outPath},
		{"gen", "mesh", "aqueduct", "-water-level", "1.5", "-o", outPath},
		{"gen", "mesh", "aqueduct", "-damage", "-0.2", "-o", outPath},
		{"gen", "mesh", "aqueduct", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "aqueduct", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "aqueduct", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
