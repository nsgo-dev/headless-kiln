package meshfi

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

func TestMeshFirestationCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBrick := filepath.Join(dir, "brick.glb")

	// JSON run for classic brick firehouse.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "firestation",
		"-preset", "brick",
		"-width", "15.0",
		"-depth", "12.5",
		"-height", "8.4",
		"-bays", "2",
		"-tower-height", "15.2",
		"-door-open", "0.35",
		"-segments", "16",
		"-wall-color", "#9b3a2e",
		"-door-color", "#c8231c",
		"-trim-color", "#c8bfb0",
		"-roof-color", "#3e4248",
		"-light-color", "#ff2a1a",
		"-seed", "7",
		"-json",
		"-o", outBrick,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh firestation brick exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBrick ||
		doc.Preset != "brick" || doc.Bays != 2 || doc.Segments != 16 ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outBrick)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text runs for modern, rural, airport, and victorian presets.
	for _, preset := range []string{"modern", "rural", "airport", "victorian"} {
		out := filepath.Join(dir, preset+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "firestation",
			"-preset", preset,
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh firestation %s exit %d, stderr=%s", preset, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset="+preset) {
			t.Fatalf("unexpected plain stdout for %s: %q", preset, stdout.String())
		}
	}
}

func TestMeshFirestationCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "firestation"},
		{"gen", "mesh", "firestation", "extra.glb", "-o", outPath},
		{"gen", "mesh", "firestation", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "firestation", "-width", "0", "-o", outPath},
		{"gen", "mesh", "firestation", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "firestation", "-height", "0", "-o", outPath},
		{"gen", "mesh", "firestation", "-bays", "0", "-o", outPath},
		{"gen", "mesh", "firestation", "-bays", "7", "-o", outPath},
		{"gen", "mesh", "firestation", "-tower-height", "-1", "-o", outPath},
		{"gen", "mesh", "firestation", "-door-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "firestation", "-door-open", "1.5", "-o", outPath},
		{"gen", "mesh", "firestation", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "firestation", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "firestation", "-wall-color", "nothex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
