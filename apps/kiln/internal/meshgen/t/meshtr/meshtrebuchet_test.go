package meshtr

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

func TestMeshTrebuchetCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCW := filepath.Join(dir, "counterweight.glb")

	// JSON run for counterweight trebuchet.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "trebuchet",
		"-preset", "counterweight",
		"-length", "6.0",
		"-width", "3.0",
		"-height", "5.2",
		"-arm-angle", "30",
		"-segments", "16",
		"-seed", "7",
		"-wood-color", "#6e4c2e",
		"-iron-color", "#3d4248",
		"-stone-color", "#8a867e",
		"-rope-color", "#b59b6d",
		"-json",
		"-o", outCW,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh trebuchet counterweight exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrebResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCW ||
		doc.Preset != "counterweight" || doc.Segments != 16 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCW)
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

	// Plain text run for arcane trebuchet.
	outArcane := filepath.Join(dir, "arcane.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "trebuchet",
		"-preset", "arcane",
		"-arm-angle", "40",
		"-o", outArcane,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh trebuchet arcane exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outArcane) || !strings.Contains(stdout.String(), "preset=arcane") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTrebuchetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "trebuchet"},
		{"gen", "mesh", "trebuchet", "extra.glb", "-o", outPath},
		{"gen", "mesh", "trebuchet", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "trebuchet", "-length", "0.5", "-o", outPath},
		{"gen", "mesh", "trebuchet", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "trebuchet", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "trebuchet", "-arm-angle", "90", "-o", outPath},
		{"gen", "mesh", "trebuchet", "-wheel-radius", "0.05", "-o", outPath},
		{"gen", "mesh", "trebuchet", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "trebuchet", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "trebuchet", "-wood-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wood-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
