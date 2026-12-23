package meshhe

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

func TestMeshHelipadCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRooftop := filepath.Join(dir, "rooftop.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "helipad",
		"-preset", "rooftop",
		"-radius", "8.0",
		"-deck-height", "2.2",
		"-light-count", "8",
		"-windsock=true",
		"-safety-net=true",
		"-segments", "24",
		"-deck-color", "#4c5259",
		"-marking-color", "#e6b81c",
		"-steel-color", "#606a73",
		"-light-color", "#28e070",
		"-seed", "7",
		"-json",
		"-o", outRooftop,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh helipad rooftop exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhlpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRooftop ||
		doc.Preset != "rooftop" || doc.LightCount != 8 || !doc.Windsock || !doc.SafetyNet ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || doc.BoundsMax[1] <= 2.2 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outRooftop)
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

	// Plain text run for offshore without windsock.
	outOffshore := filepath.Join(dir, "offshore.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "helipad",
		"-preset", "offshore",
		"-radius", "9.0",
		"-deck-height", "2.6",
		"-windsock=false",
		"-o", outOffshore,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh helipad offshore exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outOffshore) || !strings.Contains(stdout.String(), "preset=offshore") || !strings.Contains(stdout.String(), "windsock=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHelipadCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "helipad"},
		{"gen", "mesh", "helipad", "extra.glb", "-o", outPath},
		{"gen", "mesh", "helipad", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "helipad", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "helipad", "-radius", "-2", "-o", outPath},
		{"gen", "mesh", "helipad", "-deck-height", "0", "-o", outPath},
		{"gen", "mesh", "helipad", "-light-count", "-1", "-o", outPath},
		{"gen", "mesh", "helipad", "-light-count", "65", "-o", outPath},
		{"gen", "mesh", "helipad", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "helipad", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "helipad", "-deck-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad deck-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
