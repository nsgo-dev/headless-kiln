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

func TestMeshMonasteryCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAbbey := filepath.Join(dir, "abbey.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "monastery",
		"-preset", "abbey",
		"-width", "20",
		"-depth", "18",
		"-wall-height", "5.0",
		"-tower-height", "16.0",
		"-bays", "6",
		"-roof-pitch", "35",
		"-segments", "16",
		"-wall-color", "#c8bfa8",
		"-roof-color", "#9e4a36",
		"-trim-color", "#948c7a",
		"-wood-color", "#5e3f28",
		"-accent-color", "#b59b52",
		"-seed", "7",
		"-json",
		"-o", outAbbey,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh monastery abbey exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmnsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outAbbey ||
		doc.Preset != "abbey" || doc.Bays != 6 || doc.Segments != 16 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || doc.BoundsMax[1] <= 5.0 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outAbbey)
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

	outZen := filepath.Join(dir, "zen.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "monastery",
		"-preset", "zen",
		"-width", "16",
		"-depth", "16",
		"-o", outZen,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh monastery zen exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outZen) || !strings.Contains(stdout.String(), "preset=zen") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMonasteryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "monastery"},
		{"gen", "mesh", "monastery", "extra.glb", "-o", outPath},
		{"gen", "mesh", "monastery", "-preset", "castle", "-o", outPath},
		{"gen", "mesh", "monastery", "-width", "0", "-o", outPath},
		{"gen", "mesh", "monastery", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "monastery", "-wall-height", "0", "-o", outPath},
		{"gen", "mesh", "monastery", "-tower-height", "-2", "-o", outPath},
		{"gen", "mesh", "monastery", "-bays", "1", "-o", outPath},
		{"gen", "mesh", "monastery", "-bays", "11", "-o", outPath},
		{"gen", "mesh", "monastery", "-roof-pitch", "5", "-o", outPath},
		{"gen", "mesh", "monastery", "-roof-pitch", "70", "-o", outPath},
		{"gen", "mesh", "monastery", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "monastery", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "monastery", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
