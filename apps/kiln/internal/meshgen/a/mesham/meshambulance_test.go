package mesham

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

func TestMeshAmbulanceCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBox := filepath.Join(dir, "box.glb")

	// JSON run for American Type-I box ambulance.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "ambulance",
		"-preset", "box",
		"-length", "7.0",
		"-width", "2.45",
		"-height", "3.0",
		"-door-open", "0.5",
		"-wheel-radius", "0.46",
		"-segments", "24",
		"-paint-color", "#f4f6f8",
		"-stripe-color", "#d01c22",
		"-cross-color", "#e01a24",
		"-tire-color", "#1a1c20",
		"-light-color", "#ff2020",
		"-seed", "7",
		"-json",
		"-o", outBox,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ambulance box exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mambResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBox ||
		doc.Preset != "box" || doc.Segments != 24 || doc.Seed != 7 ||
		doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded ambulance (Y=0): boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outBox)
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

	// Plain text run for cyberpunk VTOL hover-ambulance.
	outCyber := filepath.Join(dir, "cyberpunk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "ambulance",
		"-preset", "cyberpunk",
		"-door-open", "0.75",
		"-o", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ambulance cyberpunk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCyber) || !strings.Contains(stdout.String(), "preset=cyberpunk") || !strings.Contains(stdout.String(), "door-open=0.75") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshAmbulanceCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "ambulance"},
		{"gen", "mesh", "ambulance", "extra.glb", "-o", outPath},
		{"gen", "mesh", "ambulance", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "ambulance", "-length", "0", "-o", outPath},
		{"gen", "mesh", "ambulance", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "ambulance", "-height", "0", "-o", outPath},
		{"gen", "mesh", "ambulance", "-door-open", "-0.2", "-o", outPath},
		{"gen", "mesh", "ambulance", "-door-open", "1.5", "-o", outPath},
		{"gen", "mesh", "ambulance", "-wheel-radius", "0", "-o", outPath},
		{"gen", "mesh", "ambulance", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "ambulance", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "ambulance", "-paint-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad paint-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
