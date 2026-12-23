package meshte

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

func TestMeshTempleCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGreek := filepath.Join(dir, "greek.glb")

	// JSON run for Greek Parthenon temple.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "temple",
		"-preset", "greek",
		"-length", "18",
		"-width", "12",
		"-height", "9",
		"-columns-x", "6",
		"-columns-z", "10",
		"-steps", "3",
		"-damage", "0",
		"-segments", "16",
		"-stone-color", "#e8e2d5",
		"-roof-color", "#b85a3a",
		"-trim-color", "#c49a45",
		"-accent-color", "#d96b27",
		"-seed", "7",
		"-json",
		"-o", outGreek,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh temple greek exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtmpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGreek ||
		doc.Preset != "greek" || doc.ColumnsX != 6 || doc.ColumnsZ != 10 || doc.Steps != 3 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-9.0) > 0.15 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outGreek)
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

	// Plain text run for Asian curved-roof shrine temple.
	outAsian := filepath.Join(dir, "asian.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "temple",
		"-preset", "asian",
		"-steps", "4",
		"-o", outAsian,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh temple asian exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAsian) || !strings.Contains(stdout.String(), "preset=asian") || !strings.Contains(stdout.String(), "steps=4") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTempleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "temple"},
		{"gen", "mesh", "temple", "extra.glb", "-o", outPath},
		{"gen", "mesh", "temple", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "temple", "-length", "0", "-o", outPath},
		{"gen", "mesh", "temple", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "temple", "-height", "0", "-o", outPath},
		{"gen", "mesh", "temple", "-columns-x", "1", "-o", outPath},
		{"gen", "mesh", "temple", "-columns-x", "17", "-o", outPath},
		{"gen", "mesh", "temple", "-columns-z", "1", "-o", outPath},
		{"gen", "mesh", "temple", "-columns-z", "25", "-o", outPath},
		{"gen", "mesh", "temple", "-steps", "0", "-o", outPath},
		{"gen", "mesh", "temple", "-steps", "13", "-o", outPath},
		{"gen", "mesh", "temple", "-damage", "-0.1", "-o", outPath},
		{"gen", "mesh", "temple", "-damage", "1.5", "-o", outPath},
		{"gen", "mesh", "temple", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "temple", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "temple", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
