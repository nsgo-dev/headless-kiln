package meshro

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

func TestMeshRollercoasterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLoop := filepath.Join(dir, "loop.glb")

	// JSON run for steel looping coaster.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "rollercoaster",
		"-preset", "loop",
		"-length", "40",
		"-height", "16",
		"-loop-radius", "7",
		"-track-width", "1.3",
		"-cars", "5",
		"-supports", "10",
		"-segments", "80",
		"-rail-color", "#d92b2b",
		"-support-color", "#2c5f9e",
		"-car-color", "#f4c430",
		"-footer-color", "#888c90",
		"-light-color", "#fff2c2",
		"-seed", "7",
		"-json",
		"-o", outLoop,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh rollercoaster loop exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrrcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLoop ||
		doc.Preset != "loop" || doc.Cars != 5 || doc.Supports != 10 || doc.Segments != 80 ||
		doc.Submeshes != 5 || !doc.HasEmissive || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outLoop)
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

	// Plain text run for wooden boardwalk coaster.
	outWooden := filepath.Join(dir, "wooden.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "rollercoaster",
		"-preset", "wooden",
		"-cars", "3",
		"-o", outWooden,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh rollercoaster wooden exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWooden) || !strings.Contains(stdout.String(), "preset=wooden") || !strings.Contains(stdout.String(), "cars=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRollercoasterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "rollercoaster"},
		{"gen", "mesh", "rollercoaster", "extra.glb", "-o", outPath},
		{"gen", "mesh", "rollercoaster", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "rollercoaster", "-length", "0", "-o", outPath},
		{"gen", "mesh", "rollercoaster", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "rollercoaster", "-loop-radius", "0", "-o", outPath},
		{"gen", "mesh", "rollercoaster", "-track-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "rollercoaster", "-cars", "-1", "-o", outPath},
		{"gen", "mesh", "rollercoaster", "-cars", "13", "-o", outPath},
		{"gen", "mesh", "rollercoaster", "-supports", "1", "-o", outPath},
		{"gen", "mesh", "rollercoaster", "-supports", "33", "-o", outPath},
		{"gen", "mesh", "rollercoaster", "-segments", "10", "-o", outPath},
		{"gen", "mesh", "rollercoaster", "-segments", "300", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "rollercoaster", "-rail-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad rail-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
