package meshgl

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

func TestMeshGliderCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSailplane := filepath.Join(dir, "sailplane.glb")

	// JSON run for competition sailplane.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "glider",
		"-preset", "sailplane",
		"-wingspan", "16.0",
		"-length", "7.0",
		"-dihedral", "5.0",
		"-sweep-angle", "8.0",
		"-winglets=true",
		"-segments", "24",
		"-wing-color", "#f4f6f9",
		"-accent-color", "#d93025",
		"-glass-color", "#1a2b3c",
		"-seed", "7",
		"-json",
		"-o", outSailplane,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh glider sailplane exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgldResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSailplane ||
		doc.Preset != "sailplane" || doc.Segments != 24 || !doc.Winglets ||
		doc.Submeshes < 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outSailplane)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for sci-fi exo-glider without winglets.
	outScifi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "glider",
		"-preset", "scifi",
		"-winglets=false",
		"-glow-color", "#00f0ff",
		"-o", outScifi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh glider scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outScifi) || !strings.Contains(stdout.String(), "preset=scifi") || !strings.Contains(stdout.String(), "winglets=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGliderCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "glider"},
		{"gen", "mesh", "glider", "extra.glb", "-o", outPath},
		{"gen", "mesh", "glider", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "glider", "-wingspan", "-2", "-o", outPath},
		{"gen", "mesh", "glider", "-wingspan", "50", "-o", outPath},
		{"gen", "mesh", "glider", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "glider", "-dihedral", "45", "-o", outPath},
		{"gen", "mesh", "glider", "-sweep-angle", "60", "-o", outPath},
		{"gen", "mesh", "glider", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "glider", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "glider", "-wing-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wing-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
