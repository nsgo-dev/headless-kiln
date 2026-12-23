package meshsl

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

func TestMeshSlotmachineCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVegas := filepath.Join(dir, "vegas.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "slotmachine",
		"-preset", "vegas",
		"-width", "0.64",
		"-depth", "0.58",
		"-height", "1.75",
		"-reels", "3",
		"-lever-angle", "30",
		"-stool=true",
		"-segments", "24",
		"-cabinet-color", "#b81820",
		"-chrome-color", "#e2e6ec",
		"-reel-color", "#f5f0e2",
		"-neon-a", "#ffaa18",
		"-neon-b", "#ff2430",
		"-seed", "7",
		"-json",
		"-o", outVegas,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh slotmachine vegas exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVegas ||
		doc.Preset != "vegas" || doc.Reels != 3 || !doc.Stool || doc.Segments != 24 ||
		doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-1.75) > 2e-2 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outVegas)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 6 {
		t.Fatalf("expected >=6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for pachinko without stool.
	outPachinko := filepath.Join(dir, "pachinko.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "slotmachine",
		"-preset", "pachinko",
		"-stool=false",
		"-o", outPachinko,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh slotmachine pachinko exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPachinko) || !strings.Contains(stdout.String(), "preset=pachinko") || !strings.Contains(stdout.String(), "stool=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSlotmachineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "slotmachine"},
		{"gen", "mesh", "slotmachine", "extra.glb", "-o", outPath},
		{"gen", "mesh", "slotmachine", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "slotmachine", "-width", "0", "-o", outPath},
		{"gen", "mesh", "slotmachine", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "slotmachine", "-height", "0", "-o", outPath},
		{"gen", "mesh", "slotmachine", "-reels", "0", "-o", outPath},
		{"gen", "mesh", "slotmachine", "-reels", "6", "-o", outPath},
		{"gen", "mesh", "slotmachine", "-lever-angle", "-20", "-o", outPath},
		{"gen", "mesh", "slotmachine", "-lever-angle", "80", "-o", outPath},
		{"gen", "mesh", "slotmachine", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "slotmachine", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "slotmachine", "-cabinet-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad cabinet-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
