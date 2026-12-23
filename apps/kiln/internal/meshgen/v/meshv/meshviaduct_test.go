package meshv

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

func TestMeshViaductCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRailway := filepath.Join(dir, "railway.glb")

	// JSON run for curved Victorian masonry railway viaduct.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "viaduct",
		"-preset", "railway",
		"-spans", "3",
		"-span-length", "14",
		"-height", "16",
		"-deck-width", "8",
		"-curve-angle", "30",
		"-damage", "0.2",
		"-segments", "16",
		"-stone-color", "#9a8c7a",
		"-deck-color", "#4d4843",
		"-metal-color", "#5e656d",
		"-accent-color", "#ffd480",
		"-seed", "7",
		"-json",
		"-o", outRailway,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh viaduct railway exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mvdcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRailway ||
		doc.Preset != "railway" || doc.Spans != 3 || doc.Segments != 16 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || doc.BoundsMax[1] < 16.0 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outRailway)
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

	// Plain text run for futuristic maglev guideway.
	outMaglev := filepath.Join(dir, "maglev.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "viaduct",
		"-preset", "maglev",
		"-spans", "2",
		"-curve-angle", "-25",
		"-o", outMaglev,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh viaduct maglev exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMaglev) || !strings.Contains(stdout.String(), "preset=maglev") || !strings.Contains(stdout.String(), "spans=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshViaductCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "viaduct"},
		{"gen", "mesh", "viaduct", "extra.glb", "-o", outPath},
		{"gen", "mesh", "viaduct", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "viaduct", "-spans", "0", "-o", outPath},
		{"gen", "mesh", "viaduct", "-spans", "13", "-o", outPath},
		{"gen", "mesh", "viaduct", "-span-length", "0", "-o", outPath},
		{"gen", "mesh", "viaduct", "-height", "-5", "-o", outPath},
		{"gen", "mesh", "viaduct", "-deck-width", "0", "-o", outPath},
		{"gen", "mesh", "viaduct", "-curve-angle", "130", "-o", outPath},
		{"gen", "mesh", "viaduct", "-damage", "1.5", "-o", outPath},
		{"gen", "mesh", "viaduct", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "viaduct", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "viaduct", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
