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

func TestMeshCathedralCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGothic := filepath.Join(dir, "gothic.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cathedral",
		"-preset", "gothic",
		"-length", "44",
		"-width", "24",
		"-nave-height", "16",
		"-spire-height", "40",
		"-bays", "6",
		"-buttresses=true",
		"-segments", "16",
		"-stone-color", "#cfc6b6",
		"-roof-color", "#434c58",
		"-glass-color", "#3b6eb5",
		"-trim-color", "#3a2d24",
		"-seed", "5",
		"-json",
		"-o", outGothic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cathedral gothic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcthResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGothic ||
		doc.Preset != "gothic" || doc.Bays != 6 || !doc.Buttresses ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outGothic)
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

	// Plain text run for sanctum preset.
	outSanctum := filepath.Join(dir, "sanctum.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "cathedral",
		"-preset", "sanctum",
		"-buttresses=false",
		"-o", outSanctum,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cathedral sanctum exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSanctum) ||
		!strings.Contains(stdout.String(), "preset=sanctum") ||
		!strings.Contains(stdout.String(), "buttresses=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCathedralCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cathedral"},
		{"gen", "mesh", "cathedral", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cathedral", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "cathedral", "-length", "0", "-o", outPath},
		{"gen", "mesh", "cathedral", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "cathedral", "-nave-height", "0", "-o", outPath},
		{"gen", "mesh", "cathedral", "-spire-height", "10", "-nave-height", "20", "-o", outPath},
		{"gen", "mesh", "cathedral", "-bays", "1", "-o", outPath},
		{"gen", "mesh", "cathedral", "-bays", "13", "-o", outPath},
		{"gen", "mesh", "cathedral", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "cathedral", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "cathedral", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
