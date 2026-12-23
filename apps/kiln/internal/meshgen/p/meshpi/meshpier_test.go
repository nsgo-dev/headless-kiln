package meshpi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshPierCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outFishing := filepath.Join(dir, "fishing.glb")

	// JSON run for fishing pier.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "pier",
		"-preset", "fishing",
		"-length", "14.0",
		"-width", "3.8",
		"-deck-height", "1.5",
		"-piling-depth", "2.2",
		"-bays", "6",
		"-lantern-count", "3",
		"-segments", "14",
		"-wood-color", "#8c7258",
		"-piling-color", "#443c32",
		"-metal-color", "#4e3d35",
		"-rope-color", "#b89c6c",
		"-light-color", "#ffcf78",
		"-seed", "7",
		"-json",
		"-o", outFishing,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pier fishing exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpirResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outFishing ||
		doc.Preset != "fishing" || doc.Bays != 6 || doc.LanternCount != 3 ||
		doc.Segments != 14 || doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outFishing)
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

	// Plain text run for stone breakwater.
	outStone := filepath.Join(dir, "stone.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "pier",
		"-preset", "stone",
		"-length", "16",
		"-width", "4.5",
		"-o", outStone,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pier stone exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outStone) || !strings.Contains(stdout.String(), "preset=stone") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPierCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "pier"},
		{"gen", "mesh", "pier", "extra.glb", "-o", outPath},
		{"gen", "mesh", "pier", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "pier", "-length", "0", "-o", outPath},
		{"gen", "mesh", "pier", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "pier", "-deck-height", "0", "-o", outPath},
		{"gen", "mesh", "pier", "-piling-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "pier", "-bays", "1", "-o", outPath},
		{"gen", "mesh", "pier", "-bays", "25", "-o", outPath},
		{"gen", "mesh", "pier", "-lantern-count", "-1", "-o", outPath},
		{"gen", "mesh", "pier", "-lantern-count", "17", "-o", outPath},
		{"gen", "mesh", "pier", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "pier", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "pier", "-wood-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wood-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
