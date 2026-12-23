package meshu

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshUFOCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAbductor := filepath.Join(dir, "abductor.glb")

	// JSON run for abductor preset with volumetric tractor beam.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "ufo",
		"-preset", "abductor",
		"-radius", "3.6",
		"-height", "1.4",
		"-dome-radius", "1.3",
		"-lights-count", "16",
		"-beam-height", "4.8",
		"-leg-count", "3",
		"-segments", "28",
		"-hull-color", "#b6c0cc",
		"-dome-color", "#3a6b8c",
		"-glow-color", "#48ff9c",
		"-accent-color", "#2d333d",
		"-seed", "7",
		"-json",
		"-o", outAbductor,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ufo abductor exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mufoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outAbductor ||
		doc.Preset != "abductor" || doc.Segments != 28 || doc.LightsCount != 16 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outAbductor)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in abductor GLB, got %d", len(g.Materials))
	}

	// Plain text run for tripod preset.
	outTripod := filepath.Join(dir, "tripod.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "ufo",
		"-preset", "tripod",
		"-leg-count", "3",
		"-o", outTripod,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ufo tripod exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTripod) || !strings.Contains(stdout.String(), "preset=tripod") || !strings.Contains(stdout.String(), "legs=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshUFOCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "ufo"},
		{"gen", "mesh", "ufo", "extra.glb", "-o", outPath},
		{"gen", "mesh", "ufo", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "ufo", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "ufo", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "ufo", "-dome-radius", "0", "-o", outPath},
		{"gen", "mesh", "ufo", "-lights-count", "-1", "-o", outPath},
		{"gen", "mesh", "ufo", "-lights-count", "65", "-o", outPath},
		{"gen", "mesh", "ufo", "-beam-height", "-1", "-o", outPath},
		{"gen", "mesh", "ufo", "-leg-count", "1", "-o", outPath},
		{"gen", "mesh", "ufo", "-leg-count", "9", "-o", outPath},
		{"gen", "mesh", "ufo", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "ufo", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "ufo", "-hull-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad hull-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
