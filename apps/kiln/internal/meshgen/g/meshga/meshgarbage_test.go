package meshga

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

func TestMeshGarbageCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRear := filepath.Join(dir, "rearloader.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshgarbage",
		"-preset", "rearloader",
		"-length", "8.6",
		"-width", "2.55",
		"-height", "3.4",
		"-tailgate-angle", "18",
		"-arm-angle", "25",
		"-wheel-radius", "0.52",
		"-segments", "20",
		"-seed", "7",
		"-cab-color", "#eef2ee",
		"-body-color", "#2b7a3d",
		"-steel-color", "#383f47",
		"-tire-color", "#1a1c1f",
		"-glass-color", "#1a2b38",
		"-light-color", "#ff9a14",
		"-json",
		"-o", outRear,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshgarbage rearloader exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgrbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshgarbage" || doc.Output != outRear ||
		doc.Preset != "rearloader" || doc.Segments != 20 ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outRear)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for recycling truck.
	outRecycle := filepath.Join(dir, "recycling.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshgarbage",
		"-preset", "recycling",
		"-arm-angle", "45",
		"-o", outRecycle,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshgarbage recycling exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRecycle) || !strings.Contains(stdout.String(), "preset=recycling") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGarbageCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshgarbage"},
		{"meshgarbage", "extra.glb", "-o", outPath},
		{"meshgarbage", "-preset", "unknown", "-o", outPath},
		{"meshgarbage", "-length", "0", "-o", outPath},
		{"meshgarbage", "-width", "-1", "-o", outPath},
		{"meshgarbage", "-height", "0", "-o", outPath},
		{"meshgarbage", "-tailgate-angle", "-5", "-o", outPath},
		{"meshgarbage", "-tailgate-angle", "90", "-o", outPath},
		{"meshgarbage", "-arm-angle", "-40", "-o", outPath},
		{"meshgarbage", "-arm-angle", "130", "-o", outPath},
		{"meshgarbage", "-wheel-radius", "0", "-o", outPath},
		{"meshgarbage", "-segments", "7", "-o", outPath},
		{"meshgarbage", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshgarbage", "-body-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
