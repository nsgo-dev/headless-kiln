package mesho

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

func TestMeshObservatoryCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outModern := filepath.Join(dir, "modern.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "observatory",
		"-preset", "modern",
		"-radius", "5.0",
		"-base-height", "6.0",
		"-dome-radius", "4.6",
		"-slit-open", "0.8",
		"-telescope-pitch", "42",
		"-dome-yaw", "30",
		"-segments", "24",
		"-wall-color", "#e0e2dd",
		"-dome-color", "#cfd5dc",
		"-metal-color", "#2d323a",
		"-glass-color", "#1f4e79",
		"-accent-color", "#5c646d",
		"-seed", "7",
		"-json",
		"-o", outModern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh observatory modern exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mobsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outModern ||
		doc.Preset != "modern" || doc.Segments != 24 || doc.Submeshes != 5 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 || doc.BoundsMax[1] <= 6.0 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outModern)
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

	// Plain text run for radio preset.
	outRadio := filepath.Join(dir, "radio.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "observatory",
		"-preset", "radio",
		"-dome-yaw", "-45",
		"-telescope-pitch", "55",
		"-o", outRadio,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh observatory radio exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRadio) || !strings.Contains(stdout.String(), "preset=radio") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshObservatoryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "observatory"},
		{"gen", "mesh", "observatory", "extra.glb", "-o", outPath},
		{"gen", "mesh", "observatory", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "observatory", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "observatory", "-base-height", "-1", "-o", outPath},
		{"gen", "mesh", "observatory", "-dome-radius", "0", "-o", outPath},
		{"gen", "mesh", "observatory", "-slit-open", "1.5", "-o", outPath},
		{"gen", "mesh", "observatory", "-telescope-pitch", "95", "-o", outPath},
		{"gen", "mesh", "observatory", "-dome-yaw", "400", "-o", outPath},
		{"gen", "mesh", "observatory", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "observatory", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "observatory", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
