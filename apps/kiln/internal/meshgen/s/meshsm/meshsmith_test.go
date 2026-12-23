package meshsm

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

func TestMeshSmithCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMedieval := filepath.Join(dir, "medieval.glb")

	// JSON run for medieval village blacksmith smithy.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "smith",
		"-preset", "medieval",
		"-length", "6.8",
		"-width", "4.8",
		"-height", "3.1",
		"-roof-pitch", "34",
		"-chimney-height", "5.8",
		"-porch=true",
		"-segments", "16",
		"-stone-color", "#787268",
		"-wood-color", "#624328",
		"-roof-color", "#484442",
		"-iron-color", "#2A2E34",
		"-glow-color", "#FF5C12",
		"-seed", "7",
		"-json",
		"-o", outMedieval,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh smith medieval exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msmtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMedieval ||
		doc.Preset != "medieval" || doc.Segments != 16 || !doc.Porch ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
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
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for arcane smithy without porch.
	outArcane := filepath.Join(dir, "arcane.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "smith",
		"-preset", "arcane",
		"-porch=false",
		"-o", outArcane,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh smith arcane exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outArcane) || !strings.Contains(stdout.String(), "preset=arcane") || !strings.Contains(stdout.String(), "porch=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSmithCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "smith"},
		{"gen", "mesh", "smith", "extra.glb", "-o", outPath},
		{"gen", "mesh", "smith", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "smith", "-length", "0", "-o", outPath},
		{"gen", "mesh", "smith", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "smith", "-height", "0", "-o", outPath},
		{"gen", "mesh", "smith", "-roof-pitch", "3", "-o", outPath},
		{"gen", "mesh", "smith", "-roof-pitch", "70", "-o", outPath},
		{"gen", "mesh", "smith", "-chimney-height", "0", "-o", outPath},
		{"gen", "mesh", "smith", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "smith", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "smith", "-glow-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad glow-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
