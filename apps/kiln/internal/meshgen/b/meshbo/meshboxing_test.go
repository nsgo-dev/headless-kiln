package meshbo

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

func TestMeshBoxingCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRing := filepath.Join(dir, "ring.glb")

	// JSON run for championship boxing ring.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "boxing",
		"-preset", "ring",
		"-size", "6.2",
		"-deck-height", "1.05",
		"-post-height", "1.50",
		"-ropes", "4",
		"-stairs=true",
		"-stools=true",
		"-segments", "16",
		"-canvas-color", "#dcd8cc",
		"-skirt-color", "#1a2846",
		"-red-color", "#cc2226",
		"-blue-color", "#1e4fa8",
		"-white-color", "#f0eee8",
		"-metal-color", "#929ca8",
		"-seed", "7",
		"-json",
		"-o", outRing,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh boxing ring exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbxgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRing ||
		doc.Preset != "ring" || doc.Ropes != 4 || !doc.Stairs || !doc.Stools ||
		doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded ring: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outRing)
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

	// Plain text run for octagon preset without stairs.
	outOctagon := filepath.Join(dir, "octagon.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "boxing",
		"-preset", "octagon",
		"-stairs=false",
		"-stools=false",
		"-o", outOctagon,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh boxing octagon exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outOctagon) || !strings.Contains(stdout.String(), "preset=octagon") || !strings.Contains(stdout.String(), "stairs=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBoxingCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "boxing"},
		{"gen", "mesh", "boxing", "extra.glb", "-o", outPath},
		{"gen", "mesh", "boxing", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "boxing", "-size", "0", "-o", outPath},
		{"gen", "mesh", "boxing", "-deck-height", "-1", "-o", outPath},
		{"gen", "mesh", "boxing", "-post-height", "0", "-o", outPath},
		{"gen", "mesh", "boxing", "-ropes", "1", "-o", outPath},
		{"gen", "mesh", "boxing", "-ropes", "9", "-o", outPath},
		{"gen", "mesh", "boxing", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "boxing", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "boxing", "-canvas-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad canvas-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
