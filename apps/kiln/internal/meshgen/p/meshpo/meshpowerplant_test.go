package meshpo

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

func TestMeshPowerplantCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outNuclear := filepath.Join(dir, "nuclear.glb")

	// JSON run for nuclear cooling-tower power station.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshpowerplant",
		"-preset", "nuclear",
		"-length", "90",
		"-width", "60",
		"-tower-height", "52",
		"-towers", "2",
		"-stacks", "2",
		"-segments", "24",
		"-concrete-color", "#9ea29f",
		"-steel-color", "#68747f",
		"-trim-color", "#3b434b",
		"-warning-color", "#cc2e24",
		"-glow-color", "#ff3b28",
		"-seed", "7",
		"-json",
		"-o", outNuclear,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpowerplant nuclear exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpwpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshpowerplant" || doc.Output != outNuclear ||
		doc.Preset != "nuclear" || doc.Towers != 2 || doc.Stacks != 2 || doc.Segments != 24 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outNuclear)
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

	// Plain text run for solar concentrated mirror tower.
	outSolar := filepath.Join(dir, "solar.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshpowerplant",
		"-preset", "solar",
		"-tower-height", "44",
		"-o", outSolar,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpowerplant solar exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSolar) || !strings.Contains(stdout.String(), "preset=solar") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPowerplantCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshpowerplant"},
		{"meshpowerplant", "extra.glb", "-o", outPath},
		{"meshpowerplant", "-preset", "hydro", "-o", outPath},
		{"meshpowerplant", "-length", "0", "-o", outPath},
		{"meshpowerplant", "-width", "-1", "-o", outPath},
		{"meshpowerplant", "-tower-height", "0", "-o", outPath},
		{"meshpowerplant", "-towers", "0", "-o", outPath},
		{"meshpowerplant", "-towers", "5", "-o", outPath},
		{"meshpowerplant", "-stacks", "0", "-o", outPath},
		{"meshpowerplant", "-stacks", "5", "-o", outPath},
		{"meshpowerplant", "-segments", "11", "-o", outPath},
		{"meshpowerplant", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshpowerplant", "-glow-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad glow-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
