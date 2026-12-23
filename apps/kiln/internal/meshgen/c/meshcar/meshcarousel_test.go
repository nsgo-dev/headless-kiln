package meshcar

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

func TestMeshCarouselCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVictorian := filepath.Join(dir, "victorian.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "carousel",
		"-preset", "victorian",
		"-radius", "4.5",
		"-height", "5.8",
		"-mounts", "10",
		"-rings", "2",
		"-roof-pitch", "0.45",
		"-spin-angle", "30",
		"-segments", "24",
		"-seed", "7",
		"-canopy-a", "#b8262a",
		"-canopy-b", "#f2e6cf",
		"-gold", "#d8aa3c",
		"-wood", "#7a4a2a",
		"-light", "#ffdfa0",
		"-json",
		"-o", outVictorian,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh carousel victorian exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrsCarResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVictorian ||
		doc.Preset != "victorian" || doc.Mounts != 10 || doc.Rings != 2 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-5.8) > 0.05 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outVictorian)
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

	// Plain text run for steampunk preset using preset-tuned defaults.
	outSteampunk := filepath.Join(dir, "steampunk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "carousel",
		"-preset", "steampunk",
		"-o", outSteampunk,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh carousel steampunk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSteampunk) || !strings.Contains(stdout.String(), "preset=steampunk") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCarouselCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "carousel"},
		{"gen", "mesh", "carousel", "extra.glb", "-o", outPath},
		{"gen", "mesh", "carousel", "-preset", "ferris", "-o", outPath},
		{"gen", "mesh", "carousel", "-radius", "0.2", "-o", outPath},
		{"gen", "mesh", "carousel", "-height", "0", "-o", outPath},
		{"gen", "mesh", "carousel", "-mounts", "1", "-o", outPath},
		{"gen", "mesh", "carousel", "-rings", "4", "-o", outPath},
		{"gen", "mesh", "carousel", "-roof-pitch", "0.01", "-o", outPath},
		{"gen", "mesh", "carousel", "-segments", "8", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "carousel", "-canopy-a", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad canopy-a: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
