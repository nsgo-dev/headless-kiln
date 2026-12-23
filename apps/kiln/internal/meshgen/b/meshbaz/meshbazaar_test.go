package meshbaz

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

func TestMeshBazaarCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSouk := filepath.Join(dir, "souk.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bazaar",
		"-preset", "souk",
		"-length", "14",
		"-width", "7",
		"-height", "4.5",
		"-stalls", "5",
		"-lanterns=true",
		"-awnings=true",
		"-segments", "14",
		"-wall-color", "#d6b88c",
		"-awning-a-color", "#b83a2a",
		"-awning-b-color", "#d89b38",
		"-wood-color", "#6f4a2e",
		"-light-color", "#ffb84d",
		"-seed", "7",
		"-json",
		"-o", outSouk,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bazaar souk exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbzrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSouk ||
		doc.Preset != "souk" || doc.Stalls != 5 || !doc.Lanterns || !doc.Awnings ||
		doc.Segments != 14 || doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded bazaar at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outSouk)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected >=5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for cyberpunk preset without awnings.
	outCyber := filepath.Join(dir, "cyberpunk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bazaar",
		"-preset", "cyberpunk",
		"-stalls", "3",
		"-awnings=false",
		"-o", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bazaar cyberpunk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCyber) || !strings.Contains(stdout.String(), "preset=cyberpunk") || !strings.Contains(stdout.String(), "awnings=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBazaarCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bazaar"},
		{"gen", "mesh", "bazaar", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bazaar", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "bazaar", "-length", "0", "-o", outPath},
		{"gen", "mesh", "bazaar", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "bazaar", "-height", "0", "-o", outPath},
		{"gen", "mesh", "bazaar", "-stalls", "0", "-o", outPath},
		{"gen", "mesh", "bazaar", "-stalls", "13", "-o", outPath},
		{"gen", "mesh", "bazaar", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "bazaar", "-segments", "33", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "bazaar", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
