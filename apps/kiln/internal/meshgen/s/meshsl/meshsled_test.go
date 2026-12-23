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

func TestMeshSledCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outFlyer := filepath.Join(dir, "flyer.glb")

	// JSON run for classic Flexible-Flyer wooden sled.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sled",
		"-preset", "flyer",
		"-length", "1.40",
		"-width", "0.56",
		"-height", "0.26",
		"-slats", "6",
		"-curl-radius", "0.13",
		"-cargo=true",
		"-segments", "18",
		"-wood-color", "#c68b4a",
		"-steel-color", "#c8cfd6",
		"-rope-color", "#b89c6f",
		"-accent-color", "#b82924",
		"-seed", "7",
		"-json",
		"-o", outFlyer,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sled flyer exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msledResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outFlyer ||
		doc.Preset != "flyer" || doc.Slats != 6 || !doc.Cargo || doc.Segments != 18 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded sled at Y=0: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outFlyer)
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

	// Plain text run for expedition pulk without cargo.
	outPulk := filepath.Join(dir, "pulk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "sled",
		"-preset", "pulk",
		"-cargo=false",
		"-o", outPulk,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sled pulk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPulk) || !strings.Contains(stdout.String(), "preset=pulk") || !strings.Contains(stdout.String(), "cargo=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSledCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "sled"},
		{"gen", "mesh", "sled", "extra.glb", "-o", outPath},
		{"gen", "mesh", "sled", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "sled", "-length", "0", "-o", outPath},
		{"gen", "mesh", "sled", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "sled", "-height", "0", "-o", outPath},
		{"gen", "mesh", "sled", "-slats", "2", "-o", outPath},
		{"gen", "mesh", "sled", "-slats", "13", "-o", outPath},
		{"gen", "mesh", "sled", "-curl-radius", "-0.1", "-o", outPath},
		{"gen", "mesh", "sled", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "sled", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "sled", "-wood-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wood-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
