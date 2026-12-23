package meshcat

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

func TestMeshCatwalkCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStraight := filepath.Join(dir, "straight.glb")

	// JSON run for straight catwalk with stairs and ladder.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "catwalk",
		"-preset", "straight",
		"-length", "4.5",
		"-width", "1.5",
		"-deck-height", "3.2",
		"-rail-height", "1.1",
		"-bays", "4",
		"-stairs=true",
		"-ladder=true",
		"-segments", "12",
		"-steel-color", "#4c5560",
		"-grate-color", "#262b31",
		"-rail-color", "#e2b422",
		"-accent-color", "#28d8ff",
		"-seed", "7",
		"-json",
		"-o", outStraight,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh catwalk straight exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mctwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outStraight ||
		doc.Preset != "straight" || doc.Bays != 4 || !doc.Stairs || !doc.Ladder ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outStraight)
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

	// Plain text run for sci-fi preset.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "catwalk",
		"-preset", "scifi",
		"-length", "5.0",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh catwalk scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "preset=scifi") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCatwalkCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "catwalk"},
		{"gen", "mesh", "catwalk", "extra.glb", "-o", outPath},
		{"gen", "mesh", "catwalk", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "catwalk", "-length", "0", "-o", outPath},
		{"gen", "mesh", "catwalk", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "catwalk", "-deck-height", "0", "-o", outPath},
		{"gen", "mesh", "catwalk", "-rail-height", "-0.5", "-o", outPath},
		{"gen", "mesh", "catwalk", "-bays", "0", "-o", outPath},
		{"gen", "mesh", "catwalk", "-bays", "17", "-o", outPath},
		{"gen", "mesh", "catwalk", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "catwalk", "-segments", "33", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "catwalk", "-steel-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad steel-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
