package meshsp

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

func TestMeshSpaceportCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTerminal := filepath.Join(dir, "terminal.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "spaceport",
		"-preset", "terminal",
		"-radius", "14",
		"-pad-height", "1.4",
		"-tower-height", "16",
		"-blast-shields=true",
		"-beacons=true",
		"-segments", "24",
		"-concrete-color", "#6e757f",
		"-hull-color", "#e4eaf2",
		"-trim-color", "#2b333e",
		"-glow-color", "#22d8ff",
		"-seed", "7",
		"-json",
		"-o", outTerminal,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh spaceport terminal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msptResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outTerminal ||
		doc.Preset != "terminal" || doc.Segments != 24 || !doc.BlastShields || !doc.Beacons ||
		doc.Submeshes != 5 || doc.Materials != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded bounds, got min=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outTerminal)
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

	// Plain text run for lunar preset without beacons.
	outLunar := filepath.Join(dir, "lunar.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "spaceport",
		"-preset", "lunar",
		"-beacons=false",
		"-o", outLunar,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh spaceport lunar exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLunar) || !strings.Contains(stdout.String(), "preset=lunar") || !strings.Contains(stdout.String(), "beacons=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSpaceportCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "spaceport"},
		{"gen", "mesh", "spaceport", "extra.glb", "-o", outPath},
		{"gen", "mesh", "spaceport", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "spaceport", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "spaceport", "-pad-height", "-1", "-o", outPath},
		{"gen", "mesh", "spaceport", "-tower-height", "0", "-o", outPath},
		{"gen", "mesh", "spaceport", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "spaceport", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "spaceport", "-glow-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad glow-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
