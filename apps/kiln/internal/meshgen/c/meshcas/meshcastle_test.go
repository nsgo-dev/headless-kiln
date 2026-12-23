package meshcas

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

func TestMeshCastleCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMedieval := filepath.Join(dir, "medieval.glb")

	// JSON run for medieval castle with custom flags.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "castle",
		"-preset", "medieval",
		"-width", "20",
		"-depth", "18",
		"-wall-height", "6.0",
		"-keep-height", "14.0",
		"-tower-radius", "2.2",
		"-towers", "4",
		"-battlements=true",
		"-segments", "20",
		"-stone-color", "#8a857b",
		"-roof-color", "#3a4a5a",
		"-trim-color", "#66625a",
		"-gate-color", "#4a3525",
		"-banner-color", "#b02020",
		"-seed", "7",
		"-json",
		"-o", outMedieval,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh castle medieval exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMedieval ||
		doc.Preset != "medieval" || doc.Towers != 4 || !doc.Battlements || doc.Segments != 20 ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || doc.BoundsMax[1] < 14.0 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outMedieval)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected >=5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for dread citadel.
	outDread := filepath.Join(dir, "dread.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "castle",
		"-preset", "dread",
		"-towers", "6",
		"-battlements=false",
		"-o", outDread,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh castle dread exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDread) || !strings.Contains(stdout.String(), "preset=dread") || !strings.Contains(stdout.String(), "towers=6") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCastleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "castle"},
		{"gen", "mesh", "castle", "extra.glb", "-o", outPath},
		{"gen", "mesh", "castle", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "castle", "-width", "0", "-o", outPath},
		{"gen", "mesh", "castle", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "castle", "-wall-height", "0", "-o", outPath},
		{"gen", "mesh", "castle", "-keep-height", "-1", "-o", outPath},
		{"gen", "mesh", "castle", "-tower-radius", "0", "-o", outPath},
		{"gen", "mesh", "castle", "-towers", "-1", "-o", outPath},
		{"gen", "mesh", "castle", "-towers", "9", "-o", outPath},
		{"gen", "mesh", "castle", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "castle", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "castle", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
