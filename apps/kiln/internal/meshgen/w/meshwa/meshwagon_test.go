package meshwa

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

func TestMeshWagonCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCovered := filepath.Join(dir, "covered.glb")

	// JSON run for Conestoga covered wagon.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "wagon",
		"-preset", "covered",
		"-length", "3.6",
		"-width", "1.55",
		"-height", "2.65",
		"-wheel-radius", "0.62",
		"-hoops", "6",
		"-spokes", "12",
		"-cargo=true",
		"-segments", "16",
		"-wood-color", "#7a5230",
		"-canvas-color", "#ebe3cf",
		"-iron-color", "#32353a",
		"-accent-color", "#5a3c22",
		"-light-color", "#ffb85c",
		"-seed", "7",
		"-json",
		"-o", outCovered,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh wagon covered exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwgnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCovered ||
		doc.Preset != "covered" || doc.Hoops != 6 || doc.Spokes != 12 || !doc.Cargo ||
		doc.Submeshes < 4 || !doc.HasEmissive || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 0.02 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outCovered)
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

	// Plain text run for vardo without extra cargo.
	outVardo := filepath.Join(dir, "vardo.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "wagon",
		"-preset", "vardo",
		"-cargo=false",
		"-o", outVardo,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh wagon vardo exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outVardo) || !strings.Contains(stdout.String(), "preset=vardo") || !strings.Contains(stdout.String(), "cargo=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshWagonCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "wagon"},
		{"gen", "mesh", "wagon", "extra.glb", "-o", outPath},
		{"gen", "mesh", "wagon", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "wagon", "-length", "0.5", "-o", outPath},
		{"gen", "mesh", "wagon", "-width", "5.0", "-o", outPath},
		{"gen", "mesh", "wagon", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "wagon", "-wheel-radius", "2.0", "-o", outPath},
		{"gen", "mesh", "wagon", "-hoops", "2", "-o", outPath},
		{"gen", "mesh", "wagon", "-spokes", "30", "-o", outPath},
		{"gen", "mesh", "wagon", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "wagon", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "wagon", "-wood-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wood-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
