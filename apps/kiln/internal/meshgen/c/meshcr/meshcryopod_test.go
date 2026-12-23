package meshcr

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

func TestMeshCryopodCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStasis := filepath.Join(dir, "stasis.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cryopod",
		"-preset", "stasis",
		"-radius", "0.60",
		"-height", "2.40",
		"-lid-open", "0.35",
		"-pipe-count", "4",
		"-segments", "24",
		"-chassis-color", "#4a5562",
		"-glass-color", "#8cd4e8",
		"-fluid-color", "#2be4ff",
		"-accent-color", "#f0a824",
		"-seed", "7",
		"-json",
		"-o", outStasis,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cryopod stasis exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrypResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outStasis ||
		doc.Preset != "stasis" || doc.Segments != 24 || doc.PipeCount != 4 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 || math.Abs(doc.BoundsMax[1]-2.40) > 5e-2 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outStasis)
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

	// Plain text run for horizontal hypersleep chamber with opened canopy.
	outHyper := filepath.Join(dir, "hypersleep.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "cryopod",
		"-preset", "hypersleep",
		"-length", "2.30",
		"-lid-open", "0.60",
		"-pipe-count", "2",
		"-o", outHyper,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cryopod hypersleep exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHyper) ||
		!strings.Contains(stdout.String(), "preset=hypersleep") ||
		!strings.Contains(stdout.String(), "pipes=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCryopodCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cryopod"},
		{"gen", "mesh", "cryopod", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cryopod", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "cryopod", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "cryopod", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "cryopod", "-length", "0", "-o", outPath},
		{"gen", "mesh", "cryopod", "-lid-open", "1.5", "-o", outPath},
		{"gen", "mesh", "cryopod", "-lid-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "cryopod", "-pipe-count", "-1", "-o", outPath},
		{"gen", "mesh", "cryopod", "-pipe-count", "13", "-o", outPath},
		{"gen", "mesh", "cryopod", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "cryopod", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "cryopod", "-chassis-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad chassis-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
