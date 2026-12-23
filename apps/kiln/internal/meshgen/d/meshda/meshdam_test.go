package meshda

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

func TestMeshDamCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outArch := filepath.Join(dir, "arch.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "dam",
		"-preset", "arch",
		"-width", "54",
		"-height", "24",
		"-thickness", "6.5",
		"-curvature", "0.35",
		"-spillways", "4",
		"-water-level", "0.80",
		"-segments", "24",
		"-concrete-color", "#a09d94",
		"-steel-color", "#45505a",
		"-water-color", "#1a617d",
		"-foam-color", "#e2f2f8",
		"-seed", "7",
		"-json",
		"-o", outArch,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh dam arch exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdamResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outArch ||
		doc.Preset != "arch" || doc.Spillways != 4 || doc.Segments != 24 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 || doc.BoundsMax[1] < 24.0 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outArch)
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

	// Plain text run for scifi preset.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "dam",
		"-preset", "scifi",
		"-spillways", "3",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh dam scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "preset=scifi") || !strings.Contains(stdout.String(), "spillways=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDamCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "dam"},
		{"gen", "mesh", "dam", "extra.glb", "-o", outPath},
		{"gen", "mesh", "dam", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "dam", "-width", "0", "-o", outPath},
		{"gen", "mesh", "dam", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "dam", "-thickness", "0", "-o", outPath},
		{"gen", "mesh", "dam", "-curvature", "-0.1", "-o", outPath},
		{"gen", "mesh", "dam", "-curvature", "1.5", "-o", outPath},
		{"gen", "mesh", "dam", "-spillways", "0", "-o", outPath},
		{"gen", "mesh", "dam", "-spillways", "13", "-o", outPath},
		{"gen", "mesh", "dam", "-water-level", "0.05", "-o", outPath},
		{"gen", "mesh", "dam", "-water-level", "0.99", "-o", outPath},
		{"gen", "mesh", "dam", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "dam", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "dam", "-concrete-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad concrete-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
