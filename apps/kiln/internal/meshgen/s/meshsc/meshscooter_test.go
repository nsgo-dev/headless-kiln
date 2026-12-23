package meshsc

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

func TestMeshScooterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVespa := filepath.Join(dir, "vespa.glb")

	// JSON run for classic Italian Vespa scooter.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "scooter",
		"-preset", "vespa",
		"-length", "1.80",
		"-width", "0.70",
		"-height", "1.14",
		"-wheel-radius", "0.21",
		"-steer-angle", "12",
		"-cargo-box=true",
		"-segments", "24",
		"-seed", "7",
		"-paint-color", "#7ec8c0",
		"-chrome-color", "#dce2e8",
		"-tire-color", "#1d1f22",
		"-seat-color", "#8f562e",
		"-light-color", "#fff0c2",
		"-json",
		"-o", outVespa,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh scooter vespa exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msctScooterResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVespa ||
		doc.Preset != "vespa" || doc.Segments != 24 || !doc.CargoBox ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected ground min Y: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outVespa)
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

	// Plain text run for cyberpunk scooter.
	outCyber := filepath.Join(dir, "cyberpunk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "scooter",
		"-preset", "cyberpunk",
		"-steer-angle", "-20",
		"-o", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh scooter cyberpunk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCyber) || !strings.Contains(stdout.String(), "preset=cyberpunk") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshScooterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "scooter"},
		{"gen", "mesh", "scooter", "extra.glb", "-o", outPath},
		{"gen", "mesh", "scooter", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "scooter", "-length", "0", "-o", outPath},
		{"gen", "mesh", "scooter", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "scooter", "-height", "0", "-o", outPath},
		{"gen", "mesh", "scooter", "-wheel-radius", "0", "-o", outPath},
		{"gen", "mesh", "scooter", "-steer-angle", "60", "-o", outPath},
		{"gen", "mesh", "scooter", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "scooter", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "scooter", "-paint-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad paint-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
