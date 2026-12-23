package meshli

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

func TestMeshLibraryCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outClassical := filepath.Join(dir, "classical.glb")

	// JSON run for Beaux-Arts classical library.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "library",
		"-preset", "classical",
		"-length", "26",
		"-width", "18",
		"-height", "11",
		"-columns", "8",
		"-steps", "7",
		"-segments", "24",
		"-stone-color", "#e0d6c4",
		"-roof-color", "#4b8270",
		"-wood-color", "#5a3c26",
		"-glass-color", "#8bb2c8",
		"-accent-color", "#d4a448",
		"-seed", "9",
		"-json",
		"-o", outClassical,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh library classical exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mlibResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outClassical ||
		doc.Preset != "classical" || doc.Columns != 8 || doc.Steps != 7 || doc.Segments != 24 ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outClassical)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for Victorian readingroom interior.
	outReading := filepath.Join(dir, "readingroom.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "library",
		"-preset", "readingroom",
		"-shelves", "6",
		"-o", outReading,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh library readingroom exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outReading) || !strings.Contains(stdout.String(), "preset=readingroom") || !strings.Contains(stdout.String(), "shelves=6") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLibraryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "library"},
		{"gen", "mesh", "library", "extra.glb", "-o", outPath},
		{"gen", "mesh", "library", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "library", "-length", "0", "-o", outPath},
		{"gen", "mesh", "library", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "library", "-height", "0", "-o", outPath},
		{"gen", "mesh", "library", "-columns", "1", "-o", outPath},
		{"gen", "mesh", "library", "-columns", "17", "-o", outPath},
		{"gen", "mesh", "library", "-steps", "0", "-o", outPath},
		{"gen", "mesh", "library", "-steps", "21", "-o", outPath},
		{"gen", "mesh", "library", "-shelves", "1", "-o", outPath},
		{"gen", "mesh", "library", "-shelves", "13", "-o", outPath},
		{"gen", "mesh", "library", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "library", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "library", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
