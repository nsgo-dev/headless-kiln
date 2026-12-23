package meshcon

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

func TestMeshConsoleCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBridge := filepath.Join(dir, "bridge.glb")

	// JSON run for starship bridge console.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "console",
		"-preset", "bridge",
		"-width", "2.10",
		"-depth", "0.95",
		"-height", "1.25",
		"-screens", "3",
		"-buttons", "36",
		"-faders", "4",
		"-segments", "20",
		"-chassis-color", "#262f3a",
		"-trim-color", "#c0c8d2",
		"-screen-color", "#22d3ee",
		"-led-a-color", "#ff9428",
		"-led-b-color", "#38bdf8",
		"-seed", "7",
		"-json",
		"-o", outBridge,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh console bridge exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcnsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBridge ||
		doc.Preset != "bridge" || doc.Screens != 3 || doc.Buttons != 36 || doc.Faders != 4 ||
		doc.Segments != 20 || doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-1.25) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outBridge)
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

	// Plain text run for retro 1980s CRT terminal.
	outRetro := filepath.Join(dir, "retro.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "console",
		"-preset", "retro",
		"-screens", "1",
		"-buttons", "40",
		"-o", outRetro,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh console retro exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRetro) || !strings.Contains(stdout.String(), "preset=retro") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshConsoleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "console"},
		{"gen", "mesh", "console", "extra.glb", "-o", outPath},
		{"gen", "mesh", "console", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "console", "-width", "0", "-o", outPath},
		{"gen", "mesh", "console", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "console", "-height", "0", "-o", outPath},
		{"gen", "mesh", "console", "-screens", "-1", "-o", outPath},
		{"gen", "mesh", "console", "-screens", "7", "-o", outPath},
		{"gen", "mesh", "console", "-buttons", "-1", "-o", outPath},
		{"gen", "mesh", "console", "-buttons", "97", "-o", outPath},
		{"gen", "mesh", "console", "-faders", "-1", "-o", outPath},
		{"gen", "mesh", "console", "-faders", "33", "-o", outPath},
		{"gen", "mesh", "console", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "console", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "console", "-chassis-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad chassis-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
