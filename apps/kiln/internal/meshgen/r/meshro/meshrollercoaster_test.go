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
		"meshrollercoaster",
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
		t.Fatalf("meshrollercoaster loop exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrrcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshrollercoaster" || doc.Output != outLoop ||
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
		"meshrollercoaster",
		"-preset", "wooden",
		"-cars", "3",
		"-o", outWooden,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshrollercoaster wooden exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWooden) || !strings.Contains(stdout.String(), "preset=wooden") || !strings.Contains(stdout.String(), "cars=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRollercoasterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshrollercoaster"},
		{"meshrollercoaster", "extra.glb", "-o", outPath},
		{"meshrollercoaster", "-preset", "unknown", "-o", outPath},
		{"meshrollercoaster", "-length", "0", "-o", outPath},
		{"meshrollercoaster", "-height", "-1", "-o", outPath},
		{"meshrollercoaster", "-loop-radius", "0", "-o", outPath},
		{"meshrollercoaster", "-track-width", "-0.5", "-o", outPath},
		{"meshrollercoaster", "-cars", "-1", "-o", outPath},
		{"meshrollercoaster", "-cars", "13", "-o", outPath},
		{"meshrollercoaster", "-supports", "1", "-o", outPath},
		{"meshrollercoaster", "-supports", "33", "-o", outPath},
		{"meshrollercoaster", "-segments", "10", "-o", outPath},
		{"meshrollercoaster", "-segments", "300", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshrollercoaster", "-rail-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad rail-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
