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

func TestMeshObeliskCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outEgyptian := filepath.Join(dir, "egyptian.glb")

	// JSON run for Egyptian granite obelisk.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "obelisk",
		"-preset", "egyptian",
		"-height", "7.5",
		"-base-width", "1.3",
		"-top-width", "0.75",
		"-pedestal-height", "1.1",
		"-pyramidion-ratio", "0.15",
		"-rune-bands", "5",
		"-damage", "0.15",
		"-stone-color", "#c09a78",
		"-cap-color", "#e4bc48",
		"-glow-color", "#f2c45a",
		"-pedestal-color", "#9b8062",
		"-seed", "11",
		"-json",
		"-o", outEgyptian,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh obelisk egyptian exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc moblResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outEgyptian ||
		doc.Preset != "egyptian" || doc.RuneBands != 5 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 || math.Abs(doc.BoundsMax[1]-7.5) > 1e-2 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outEgyptian)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for floating arcane pylon.
	outPylon := filepath.Join(dir, "pylon.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "obelisk",
		"-preset", "pylon",
		"-height", "8.0",
		"-rune-bands", "3",
		"-o", outPylon,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh obelisk pylon exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPylon) || !strings.Contains(stdout.String(), "preset=pylon") || !strings.Contains(stdout.String(), "runeBands=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshObeliskCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "obelisk"},
		{"gen", "mesh", "obelisk", "extra.glb", "-o", outPath},
		{"gen", "mesh", "obelisk", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "obelisk", "-height", "0", "-o", outPath},
		{"gen", "mesh", "obelisk", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "obelisk", "-base-width", "0", "-o", outPath},
		{"gen", "mesh", "obelisk", "-top-width", "2.0", "-base-width", "1.0", "-o", outPath},
		{"gen", "mesh", "obelisk", "-pedestal-height", "-0.5", "-o", outPath},
		{"gen", "mesh", "obelisk", "-pedestal-height", "5.0", "-height", "6.0", "-o", outPath},
		{"gen", "mesh", "obelisk", "-pyramidion-ratio", "0.02", "-o", outPath},
		{"gen", "mesh", "obelisk", "-pyramidion-ratio", "0.5", "-o", outPath},
		{"gen", "mesh", "obelisk", "-rune-bands", "-1", "-o", outPath},
		{"gen", "mesh", "obelisk", "-rune-bands", "17", "-o", outPath},
		{"gen", "mesh", "obelisk", "-damage", "-0.1", "-o", outPath},
		{"gen", "mesh", "obelisk", "-damage", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "obelisk", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
