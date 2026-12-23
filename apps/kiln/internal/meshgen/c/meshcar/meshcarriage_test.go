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

func TestMeshCarriageCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLandau := filepath.Join(dir, "landau.glb")

	// JSON run for Victorian Landau carriage.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "carriage",
		"-preset", "landau",
		"-length", "3.6",
		"-width", "1.8",
		"-height", "2.1",
		"-rear-wheel-radius", "0.70",
		"-front-wheel-radius", "0.48",
		"-spokes", "14",
		"-hood-open", "0.6",
		"-lanterns=true",
		"-segments", "16",
		"-body-color", "#141d2e",
		"-trim-color", "#d4af37",
		"-seat-color", "#6b1d28",
		"-wood-color", "#4a2c18",
		"-iron-color", "#25272b",
		"-light-color", "#ffcf75",
		"-seed", "7",
		"-json",
		"-o", outLandau,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh carriage landau exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLandau ||
		doc.Preset != "landau" || doc.Spokes != 14 || !doc.Lanterns ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("carriage not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outLandau)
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

	// Plain text run for imperial gosho-guruma without lanterns.
	outImperial := filepath.Join(dir, "imperial.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "carriage",
		"-preset", "imperial",
		"-spokes", "18",
		"-hood-open", "0.8",
		"-lanterns=false",
		"-o", outImperial,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh carriage imperial exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outImperial) || !strings.Contains(stdout.String(), "preset=imperial") || !strings.Contains(stdout.String(), "lanterns=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCarriageCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "carriage"},
		{"gen", "mesh", "carriage", "extra.glb", "-o", outPath},
		{"gen", "mesh", "carriage", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "carriage", "-length", "0.5", "-o", outPath},
		{"gen", "mesh", "carriage", "-width", "0.3", "-o", outPath},
		{"gen", "mesh", "carriage", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "carriage", "-rear-wheel-radius", "0.1", "-o", outPath},
		{"gen", "mesh", "carriage", "-front-wheel-radius", "0.1", "-o", outPath},
		{"gen", "mesh", "carriage", "-spokes", "4", "-o", outPath},
		{"gen", "mesh", "carriage", "-hood-open", "1.5", "-o", outPath},
		{"gen", "mesh", "carriage", "-segments", "6", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "carriage", "-body-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
