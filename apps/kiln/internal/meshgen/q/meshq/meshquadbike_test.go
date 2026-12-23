package meshq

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

func TestMeshQuadbikeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outUtility := filepath.Join(dir, "utility.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "quadbike",
		"-preset", "utility",
		"-length", "2.20",
		"-width", "1.20",
		"-height", "1.20",
		"-wheel-radius", "0.32",
		"-racks=true",
		"-steer-angle", "15",
		"-segments", "16",
		"-paint-color", "#2c5e34",
		"-frame-color", "#202428",
		"-tire-color", "#1d1f21",
		"-seat-color", "#2c241e",
		"-light-color", "#fff2cc",
		"-seed", "5",
		"-json",
		"-o", outUtility,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh quadbike utility exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mqdbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outUtility ||
		doc.Preset != "utility" || doc.Wheels != 4 || !doc.Racks ||
		doc.SteerAngle != 15 || doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outUtility)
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

	// Plain text run for 6x6 amphibious preset without racks.
	outAmphib := filepath.Join(dir, "amphibious.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "quadbike",
		"-preset", "amphibious",
		"-racks=false",
		"-o", outAmphib,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh quadbike amphibious exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAmphib) ||
		!strings.Contains(stdout.String(), "preset=amphibious") ||
		!strings.Contains(stdout.String(), "wheels=6") ||
		!strings.Contains(stdout.String(), "racks=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshQuadbikeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "quadbike"},
		{"gen", "mesh", "quadbike", "extra.glb", "-o", outPath},
		{"gen", "mesh", "quadbike", "-preset", "snowmobile", "-o", outPath},
		{"gen", "mesh", "quadbike", "-length", "0", "-o", outPath},
		{"gen", "mesh", "quadbike", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "quadbike", "-height", "0", "-o", outPath},
		{"gen", "mesh", "quadbike", "-wheel-radius", "0", "-o", outPath},
		{"gen", "mesh", "quadbike", "-steer-angle", "40", "-o", outPath},
		{"gen", "mesh", "quadbike", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "quadbike", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "quadbike", "-paint-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad paint-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
