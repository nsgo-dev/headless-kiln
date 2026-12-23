package meshj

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

func TestMeshJetskiCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRacing := filepath.Join(dir, "racing.glb")

	// JSON run for racing preset with custom colors and steering.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "jetski",
		"-preset", "racing",
		"-length", "3.20",
		"-width", "1.20",
		"-height", "1.15",
		"-steer-angle", "18",
		"-sponsons=true",
		"-segments", "22",
		"-hull-color", "#1248a8",
		"-deck-color", "#edf2f7",
		"-accent-color", "#ff5a1f",
		"-seat-color", "#1d2128",
		"-trim-color", "#bcc6d0",
		"-seed", "7",
		"-json",
		"-o", outRacing,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh jetski racing exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mjskResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRacing ||
		doc.Preset != "racing" || doc.Segments != 22 || !doc.Sponsons ||
		doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outRacing)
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

	// Plain text run for hydrofoil preset without sponsons.
	outFoil := filepath.Join(dir, "hydrofoil.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "jetski",
		"-preset", "hydrofoil",
		"-sponsons=false",
		"-o", outFoil,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh jetski hydrofoil exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outFoil) || !strings.Contains(stdout.String(), "preset=hydrofoil") || !strings.Contains(stdout.String(), "sponsons=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshJetskiCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "jetski"},
		{"gen", "mesh", "jetski", "extra.glb", "-o", outPath},
		{"gen", "mesh", "jetski", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "jetski", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "jetski", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "jetski", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "jetski", "-steer-angle", "45", "-o", outPath},
		{"gen", "mesh", "jetski", "-steer-angle", "-45", "-o", outPath},
		{"gen", "mesh", "jetski", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "jetski", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "jetski", "-hull-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad hull-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
