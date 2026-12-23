package meshta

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

func TestMeshTavernCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMedieval := filepath.Join(dir, "medieval.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "tavern",
		"-preset", "medieval",
		"-length", "12.0",
		"-width", "8.0",
		"-height", "6.4",
		"-stories", "2",
		"-roof-pitch", "45",
		"-chimney=true",
		"-sign=true",
		"-segments", "16",
		"-wall-color", "#e0d4be",
		"-timber-color", "#4c3220",
		"-roof-color", "#3e4652",
		"-glass-color", "#f5c878",
		"-glow-color", "#ffad42",
		"-seed", "7",
		"-json",
		"-o", outMedieval,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tavern medieval exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtvnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMedieval ||
		doc.Preset != "medieval" || doc.Stories != 2 || !doc.Chimney || !doc.Sign ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outMedieval)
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

	// Plain text runs for remaining presets.
	for _, preset := range []string{"nordic", "saloon", "pirate", "izakaya"} {
		out := filepath.Join(dir, preset+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "tavern",
			"-preset", preset,
			"-chimney=false",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh tavern %s exit %d, stderr=%s", preset, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset="+preset) {
			t.Fatalf("unexpected plain stdout for %s: %q", preset, stdout.String())
		}
	}
}

func TestMeshTavernCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "tavern"},
		{"gen", "mesh", "tavern", "extra.glb", "-o", outPath},
		{"gen", "mesh", "tavern", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "tavern", "-length", "2", "-o", outPath},
		{"gen", "mesh", "tavern", "-width", "1", "-o", outPath},
		{"gen", "mesh", "tavern", "-height", "1", "-o", outPath},
		{"gen", "mesh", "tavern", "-stories", "5", "-o", outPath},
		{"gen", "mesh", "tavern", "-roof-pitch", "10", "-o", outPath},
		{"gen", "mesh", "tavern", "-segments", "4", "-o", outPath},
		{"gen", "mesh", "tavern", "-segments", "64", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "tavern", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
