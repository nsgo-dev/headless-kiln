package meshmo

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

func TestMeshMosqueCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outOttoman := filepath.Join(dir, "ottoman.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mosque",
		"-preset", "ottoman",
		"-width", "16",
		"-depth", "16",
		"-hall-height", "8.5",
		"-dome-radius", "4.8",
		"-minarets", "4",
		"-minaret-height", "22",
		"-segments", "20",
		"-wall-color", "#ded6c6",
		"-dome-color", "#6a747e",
		"-tile-color", "#245c8a",
		"-gold-color", "#d8a836",
		"-trim-color", "#54483e",
		"-seed", "7",
		"-json",
		"-o", outOttoman,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mosque ottoman exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmsqResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outOttoman ||
		doc.Preset != "ottoman" || doc.Minarets != 4 || doc.Segments != 20 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outOttoman)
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

	// Plain text run for Sahel desert adobe mosque.
	outSahel := filepath.Join(dir, "sahel.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "mosque",
		"-preset", "sahel",
		"-minarets", "3",
		"-o", outSahel,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mosque sahel exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSahel) || !strings.Contains(stdout.String(), "preset=sahel") || !strings.Contains(stdout.String(), "minarets=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMosqueCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mosque"},
		{"gen", "mesh", "mosque", "extra.glb", "-o", outPath},
		{"gen", "mesh", "mosque", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "mosque", "-width", "0", "-o", outPath},
		{"gen", "mesh", "mosque", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "mosque", "-hall-height", "0", "-o", outPath},
		{"gen", "mesh", "mosque", "-dome-radius", "-1", "-o", outPath},
		{"gen", "mesh", "mosque", "-minarets", "-1", "-o", outPath},
		{"gen", "mesh", "mosque", "-minarets", "5", "-o", outPath},
		{"gen", "mesh", "mosque", "-minaret-height", "0", "-o", outPath},
		{"gen", "mesh", "mosque", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "mosque", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "mosque", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
