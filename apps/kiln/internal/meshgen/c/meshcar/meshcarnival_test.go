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

func TestMeshCarnivalCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBooth := filepath.Join(dir, "booth.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "carnival",
		"-preset", "booth",
		"-width", "3.4",
		"-depth", "2.4",
		"-height", "3.6",
		"-bulbs", "18",
		"-stripes", "10",
		"-bays", "3",
		"-segments", "16",
		"-stripe-a", "#d62828",
		"-stripe-b", "#f7f1e1",
		"-wood", "#6d4528",
		"-gold", "#d4a238",
		"-light", "#ffcf60",
		"-seed", "7",
		"-json",
		"-o", outBooth,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh carnival booth exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBooth ||
		doc.Preset != "booth" || doc.Bulbs != 18 || doc.Stripes != 10 || doc.Bays != 3 ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-3.6) > 5e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outBooth)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected >= 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for funhouse preset.
	outFunhouse := filepath.Join(dir, "funhouse.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "carnival",
		"-preset", "funhouse",
		"-width", "4.2",
		"-height", "4.5",
		"-bulbs", "24",
		"-o", outFunhouse,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh carnival funhouse exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outFunhouse) || !strings.Contains(stdout.String(), "preset=funhouse") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCarnivalCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "carnival"},
		{"gen", "mesh", "carnival", "extra.glb", "-o", outPath},
		{"gen", "mesh", "carnival", "-preset", "ferris", "-o", outPath},
		{"gen", "mesh", "carnival", "-width", "0", "-o", outPath},
		{"gen", "mesh", "carnival", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "carnival", "-height", "0", "-o", outPath},
		{"gen", "mesh", "carnival", "-bulbs", "-1", "-o", outPath},
		{"gen", "mesh", "carnival", "-bulbs", "65", "-o", outPath},
		{"gen", "mesh", "carnival", "-stripes", "1", "-o", outPath},
		{"gen", "mesh", "carnival", "-stripes", "33", "-o", outPath},
		{"gen", "mesh", "carnival", "-bays", "0", "-o", outPath},
		{"gen", "mesh", "carnival", "-bays", "9", "-o", outPath},
		{"gen", "mesh", "carnival", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "carnival", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "carnival", "-stripe-a", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stripe-a: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
