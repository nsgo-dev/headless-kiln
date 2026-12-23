package meshta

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

func TestMeshTankCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMBT := filepath.Join(dir, "mbt.glb")

	// JSON run for modern MBT with rotated turret and elevated barrel.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "tank",
		"-preset", "mbt",
		"-length", "7.0",
		"-width", "3.7",
		"-height", "2.45",
		"-barrel-length", "5.1",
		"-turret-yaw", "25",
		"-barrel-pitch", "8",
		"-wheel-count", "7",
		"-segments", "16",
		"-armor-color", "#5b634b",
		"-track-color", "#26282a",
		"-gun-color", "#3d4147",
		"-accent-color", "#ffaa33",
		"-seed", "7",
		"-json",
		"-o", outMBT,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tank mbt exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtnkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMBT ||
		doc.Preset != "mbt" || doc.WheelCount != 7 || doc.Segments != 16 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded boundsMin.Y near 0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outMBT)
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

	// Plain text run for sci-fi hover-tank.
	outHover := filepath.Join(dir, "hover.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "tank",
		"-preset", "hover",
		"-turret-yaw", "-15",
		"-o", outHover,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tank hover exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHover) || !strings.Contains(stdout.String(), "preset=hover") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTankCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "tank"},
		{"gen", "mesh", "tank", "extra.glb", "-o", outPath},
		{"gen", "mesh", "tank", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "tank", "-length", "0", "-o", outPath},
		{"gen", "mesh", "tank", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "tank", "-height", "0", "-o", outPath},
		{"gen", "mesh", "tank", "-barrel-length", "-1", "-o", outPath},
		{"gen", "mesh", "tank", "-barrel-pitch", "60", "-o", outPath},
		{"gen", "mesh", "tank", "-barrel-pitch", "-20", "-o", outPath},
		{"gen", "mesh", "tank", "-wheel-count", "2", "-o", outPath},
		{"gen", "mesh", "tank", "-wheel-count", "11", "-o", outPath},
		{"gen", "mesh", "tank", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "tank", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "tank", "-armor-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad armor-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
