package meshfo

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

func TestMeshForkliftCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outWarehouse := filepath.Join(dir, "warehouse.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "forklift",
		"-preset", "warehouse",
		"-mast-height", "2.60",
		"-fork-height", "0.45",
		"-fork-spread", "0.58",
		"-tilt-angle", "-3.5",
		"-segments", "24",
		"-paint-color", "#e8a818",
		"-steel-color", "#2c3138",
		"-tire-color", "#1c1e22",
		"-seat-color", "#26282c",
		"-light-color", "#ffaa18",
		"-seed", "7",
		"-json",
		"-o", outWarehouse,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh forklift warehouse exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfrkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outWarehouse ||
		doc.Preset != "warehouse" || doc.Segments != 24 || doc.Submeshes != 6 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outWarehouse)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for container preset.
	outContainer := filepath.Join(dir, "container.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "forklift",
		"-preset", "container",
		"-o", outContainer,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh forklift container exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outContainer) || !strings.Contains(stdout.String(), "preset=container") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshForkliftCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "forklift"},
		{"gen", "mesh", "forklift", "extra.glb", "-o", outPath},
		{"gen", "mesh", "forklift", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "forklift", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "forklift", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "forklift", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "forklift", "-mast-height", "-1", "-o", outPath},
		{"gen", "mesh", "forklift", "-fork-height", "-0.1", "-o", outPath},
		{"gen", "mesh", "forklift", "-fork-spread", "-0.5", "-o", outPath},
		{"gen", "mesh", "forklift", "-tilt-angle", "25", "-o", outPath},
		{"gen", "mesh", "forklift", "-tilt-angle", "-25", "-o", outPath},
		{"gen", "mesh", "forklift", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "forklift", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "forklift", "-paint-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad paint-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
