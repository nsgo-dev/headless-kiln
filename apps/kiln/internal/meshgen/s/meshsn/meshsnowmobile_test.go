package meshsn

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

func TestMeshSnowmobileCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSport := filepath.Join(dir, "sport.glb")

	// JSON run for sport snowmobile with explicit steer angle and custom colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "snowmobile",
		"-preset", "sport",
		"-length", "2.90",
		"-width", "1.20",
		"-height", "1.24",
		"-ski-length", "1.08",
		"-track-length", "1.70",
		"-steer-angle", "15",
		"-segments", "18",
		"-paint-color", "#d62420",
		"-light-color", "#f0f8ff",
		"-seed", "7",
		"-json",
		"-o", outSport,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh snowmobile sport exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msnmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSport ||
		doc.Preset != "sport" || doc.Segments != 18 || doc.SteerAngle != 15 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 || math.Abs(doc.BoundsMax[1]-1.24) > 0.05 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outSport)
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

	// Plain text run for rescue preset.
	outRescue := filepath.Join(dir, "rescue.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "snowmobile",
		"-preset", "rescue",
		"-o", outRescue,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh snowmobile rescue exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRescue) || !strings.Contains(stdout.String(), "preset=rescue") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSnowmobileCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "snowmobile"},
		{"gen", "mesh", "snowmobile", "extra.glb", "-o", outPath},
		{"gen", "mesh", "snowmobile", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "snowmobile", "-length", "0", "-o", outPath},
		{"gen", "mesh", "snowmobile", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "snowmobile", "-height", "0", "-o", outPath},
		{"gen", "mesh", "snowmobile", "-ski-length", "0", "-o", outPath},
		{"gen", "mesh", "snowmobile", "-track-length", "0", "-o", outPath},
		{"gen", "mesh", "snowmobile", "-steer-angle", "45", "-o", outPath},
		{"gen", "mesh", "snowmobile", "-steer-angle", "-45", "-o", outPath},
		{"gen", "mesh", "snowmobile", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "snowmobile", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "snowmobile", "-paint-color", "not-hex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad paint-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
