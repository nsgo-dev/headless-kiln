package meshbak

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

func TestMeshBakeryCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outParisian := filepath.Join(dir, "parisian.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bakery",
		"-preset", "parisian",
		"-width", "6.8",
		"-depth", "5.0",
		"-height", "4.4",
		"-awning-depth", "1.2",
		"-chimney=true",
		"-tables", "3",
		"-segments", "16",
		"-seed", "7",
		"-wall-color", "#eae0cc",
		"-awning-a-color", "#9e242c",
		"-awning-b-color", "#f5eedc",
		"-roof-color", "#3e4652",
		"-glass-color", "#8db8cc",
		"-glow-color", "#ffbe66",
		"-json",
		"-o", outParisian,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bakery parisian exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbkrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outParisian ||
		doc.Preset != "parisian" || doc.Tables != 3 || doc.Segments != 16 || !doc.Chimney ||
		doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outParisian)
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

	// Plain text run for modern preset without chimney.
	outModern := filepath.Join(dir, "modern.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bakery",
		"-preset", "modern",
		"-chimney=false",
		"-tables", "1",
		"-o", outModern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bakery modern exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outModern) || !strings.Contains(stdout.String(), "preset=modern") || !strings.Contains(stdout.String(), "chimney=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBakeryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bakery"},
		{"gen", "mesh", "bakery", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bakery", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "bakery", "-width", "0", "-o", outPath},
		{"gen", "mesh", "bakery", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "bakery", "-height", "0", "-o", outPath},
		{"gen", "mesh", "bakery", "-awning-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "bakery", "-tables", "-1", "-o", outPath},
		{"gen", "mesh", "bakery", "-tables", "7", "-o", outPath},
		{"gen", "mesh", "bakery", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "bakery", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "bakery", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
