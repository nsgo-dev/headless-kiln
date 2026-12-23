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

func TestMeshShieldCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "paladin_tower.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "shield",
		"-style", "tower",
		"-width", "0.7",
		"-height", "1.1",
		"-curvature", "0.2",
		"-thickness", "0.05",
		"-face-color", "#1f3a60",
		"-rim-color", "#d0d4dc",
		"-grip-color", "#3b2416",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh shield exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mshlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "tower" || doc.Submeshes != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.Width-0.7) > 1e-6 || math.Abs(doc.Height-1.1) > 1e-6 || math.Abs(doc.Curvature-0.2) > 1e-6 {
		t.Fatalf("unexpected dimensions/curvature: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text scifi run with default dimensions.
	outSciFi := filepath.Join(dir, "energy_shield.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "shield",
		"-style", "scifi",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh shield scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "style=scifi") || !strings.Contains(stdout.String(), "submeshes=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshShieldCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "shield"},
		{"gen", "mesh", "shield", "extra.glb", "-o", outPath},
		{"gen", "mesh", "shield", "-style", "buckler", "-o", outPath},
		{"gen", "mesh", "shield", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "shield", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "shield", "-curvature", "-0.1", "-o", outPath},
		{"gen", "mesh", "shield", "-curvature", "0.8", "-o", outPath},
		{"gen", "mesh", "shield", "-thickness", "0", "-o", outPath},
		{"gen", "mesh", "shield", "-thickness", "-0.02", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "shield", "-face-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
