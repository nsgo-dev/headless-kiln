package meshsa

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSatelliteCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outComms := filepath.Join(dir, "comms.glb")

	// JSON run for orbital communications satellite.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "satellite",
		"-preset", "comms",
		"-body-radius", "0.90",
		"-body-length", "1.90",
		"-wing-span", "7.20",
		"-dish-radius", "0.80",
		"-segments", "24",
		"-deploy-angle", "20",
		"-foil-color", "#d4a234",
		"-metal-color", "#b8c0c8",
		"-solar-color", "#182d5a",
		"-accent-color", "#2ad8ff",
		"-roughness", "0.34",
		"-metallic", "0.80",
		"-seed", "7",
		"-json",
		"-o", outComms,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh satellite comms exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msatResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outComms ||
		doc.Preset != "comms" || doc.Segments != 24 || doc.Submeshes != 6 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outComms)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for telescope preset.
	outScope := filepath.Join(dir, "telescope.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "satellite",
		"-preset", "telescope",
		"-deploy-angle", "15",
		"-o", outScope,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh satellite telescope exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outScope) || !strings.Contains(stdout.String(), "preset=telescope") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSatelliteCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "satellite"},
		{"gen", "mesh", "satellite", "extra.glb", "-o", outPath},
		{"gen", "mesh", "satellite", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "satellite", "-body-radius", "0", "-o", outPath},
		{"gen", "mesh", "satellite", "-body-length", "-1", "-o", outPath},
		{"gen", "mesh", "satellite", "-wing-span", "0", "-o", outPath},
		{"gen", "mesh", "satellite", "-dish-radius", "-0.5", "-o", outPath},
		{"gen", "mesh", "satellite", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "satellite", "-segments", "65", "-o", outPath},
		{"gen", "mesh", "satellite", "-deploy-angle", "95", "-o", outPath},
		{"gen", "mesh", "satellite", "-roughness", "0.01", "-o", outPath},
		{"gen", "mesh", "satellite", "-metallic", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "satellite", "-foil-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad foil-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
