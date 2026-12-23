package meshfe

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

func TestMeshFerrisWheelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCarnival := filepath.Join(dir, "carnival.glb")

	// JSON run for classic carnival Ferris wheel with custom parameters.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "ferriswheel",
		"-preset", "carnival",
		"-radius", "11.0",
		"-hub-height", "14.2",
		"-gondolas", "12",
		"-wheel-angle", "12.5",
		"-spokes", "12",
		"-segments", "12",
		"-frame-color", "#e8e4dc",
		"-rim-color", "#d63228",
		"-gondola-color", "#2563c8",
		"-light-color", "#ffdf85",
		"-deck-color", "#8c6239",
		"-seed", "7",
		"-json",
		"-o", outCarnival,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ferriswheel carnival exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfrwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCarnival ||
		doc.Preset != "carnival" || doc.Radius != 11.0 || doc.HubHeight != 14.2 ||
		doc.Gondolas != 12 || doc.Spokes != 12 || doc.Segments != 12 ||
		doc.Submeshes != 6 || len(doc.Materials) != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCarnival)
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

	// Plain text run for cyberpunk preset.
	outCyber := filepath.Join(dir, "cyberpunk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "ferriswheel",
		"-preset", "cyberpunk",
		"-o", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ferriswheel cyberpunk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCyber) || !strings.Contains(stdout.String(), "preset=cyberpunk") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFerrisWheelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "ferriswheel"},
		{"gen", "mesh", "ferriswheel", "extra.glb", "-o", outPath},
		{"gen", "mesh", "ferriswheel", "-preset", "carousel", "-o", outPath},
		{"gen", "mesh", "ferriswheel", "-radius", "1.0", "-o", outPath},
		{"gen", "mesh", "ferriswheel", "-radius", "90.0", "-o", outPath},
		{"gen", "mesh", "ferriswheel", "-hub-height", "2.0", "-o", outPath},
		{"gen", "mesh", "ferriswheel", "-gondolas", "2", "-o", outPath},
		{"gen", "mesh", "ferriswheel", "-gondolas", "60", "-o", outPath},
		{"gen", "mesh", "ferriswheel", "-spokes", "2", "-o", outPath},
		{"gen", "mesh", "ferriswheel", "-segments", "4", "-o", outPath},
		{"gen", "mesh", "ferriswheel", "-segments", "40", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "ferriswheel", "-rim-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad rim-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
