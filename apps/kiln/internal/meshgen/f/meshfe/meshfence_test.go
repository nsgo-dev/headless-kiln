package meshfe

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

func TestMeshFenceCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outIron := filepath.Join(dir, "iron_fence.glb")

	// End-to-end JSON run with multi-bay segments and custom colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "fence",
		"-style", "iron",
		"-length", "2.5",
		"-height", "1.6",
		"-segments", "3",
		"-pickets", "12",
		"-panel-color", "#2b3036",
		"-post-color", "#14171a",
		"-json",
		"-o", outIron,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fence exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfncResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outIron ||
		doc.Style != "iron" || doc.Segments != 3 || doc.Submeshes != 2 ||
		math.Abs(doc.TotalLength-7.5) > 1e-9 || math.Abs(doc.BoundsMin[1]) > 1e-5 ||
		math.Abs(doc.BoundsMax[1]-1.6) > 1e-4 || doc.Vertices == 0 || doc.Triangles == 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outIron)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 2 {
		t.Fatalf("expected 2 glTF materials, got %d", len(g.Materials))
	}

	// Plain-text run for barrier style.
	outBarrier := filepath.Join(dir, "jersey_barrier.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "fence",
		"-style", "barrier",
		"-length", "3.0",
		"-height", "1.1",
		"-segments", "2",
		"-o", outBarrier,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fence barrier exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBarrier) ||
		!strings.Contains(stdout.String(), "style=barrier") ||
		!strings.Contains(stdout.String(), "segments=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFenceCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "fence"},
		{"gen", "mesh", "fence", "extra.glb", "-o", outPath},
		{"gen", "mesh", "fence", "-style", "hedge", "-o", outPath},
		{"gen", "mesh", "fence", "-length", "0", "-o", outPath},
		{"gen", "mesh", "fence", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "fence", "-segments", "0", "-o", outPath},
		{"gen", "mesh", "fence", "-segments", "33", "-o", outPath},
		{"gen", "mesh", "fence", "-pickets", "1", "-o", outPath},
		{"gen", "mesh", "fence", "-pickets", "65", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit %d, want ExitUsage (stderr=%s)", args, code, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "fence", "-panel-color", "bad", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color exit %d, want ExitFailed (stderr=%s)", code, stderr.String())
	}
}
