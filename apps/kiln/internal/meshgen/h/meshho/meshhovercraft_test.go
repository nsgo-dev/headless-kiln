package meshho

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

func TestMeshHovercraftCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMilitary := filepath.Join(dir, "military.glb")

	// JSON run for military LCAC hovercraft.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "hovercraft",
		"-preset", "military",
		"-length", "22.0",
		"-width", "11.5",
		"-height", "5.0",
		"-skirt-height", "1.3",
		"-fan-count", "2",
		"-segments", "24",
		"-hull-color", "#5a6368",
		"-skirt-color", "#1b1d20",
		"-glass-color", "#1e3240",
		"-accent-color", "#d4902a",
		"-seed", "7",
		"-json",
		"-o", outMilitary,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hovercraft military exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhvcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMilitary ||
		doc.Preset != "military" || doc.FanCount != 2 || doc.Segments != 24 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-5.0) > 0.05 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outMilitary)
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

	// Plain text run for sci-fi desert repulsor skiff.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "hovercraft",
		"-preset", "scifi",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hovercraft scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "preset=scifi") || !strings.Contains(stdout.String(), "fans=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHovercraftCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hovercraft"},
		{"gen", "mesh", "hovercraft", "extra.glb", "-o", outPath},
		{"gen", "mesh", "hovercraft", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "hovercraft", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "hovercraft", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "hovercraft", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "hovercraft", "-skirt-height", "-0.5", "-o", outPath},
		{"gen", "mesh", "hovercraft", "-fan-count", "5", "-o", outPath},
		{"gen", "mesh", "hovercraft", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "hovercraft", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "hovercraft", "-hull-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad hull-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
