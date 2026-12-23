package meshho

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

func TestMeshHospitalCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outModern := filepath.Join(dir, "modern.glb")

	// JSON run for modern urban medical center.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "hospital",
		"-preset", "modern",
		"-width", "26",
		"-depth", "18",
		"-height", "18",
		"-stories", "5",
		"-helipad=true",
		"-canopy=true",
		"-segments", "16",
		"-wall-color", "#e8ecf0",
		"-glass-color", "#386888",
		"-cross-color", "#dc2222",
		"-roof-color", "#707a84",
		"-light-color", "#fff0cc",
		"-seed", "7",
		"-json",
		"-o", outModern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hospital modern exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhspResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outModern ||
		doc.Preset != "modern" || doc.Stories != 5 || !doc.Helipad || !doc.Canopy ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outModern)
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

	// Plain text run for scifi clinic without helipad.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "hospital",
		"-preset", "scifi",
		"-stories", "3",
		"-helipad=false",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hospital scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "preset=scifi") || !strings.Contains(stdout.String(), "helipad=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHospitalCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hospital"},
		{"gen", "mesh", "hospital", "extra.glb", "-o", outPath},
		{"gen", "mesh", "hospital", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "hospital", "-width", "0", "-o", outPath},
		{"gen", "mesh", "hospital", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "hospital", "-height", "0", "-o", outPath},
		{"gen", "mesh", "hospital", "-stories", "0", "-o", outPath},
		{"gen", "mesh", "hospital", "-stories", "13", "-o", outPath},
		{"gen", "mesh", "hospital", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "hospital", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "hospital", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
