package meshre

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

func TestMeshReactorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTokamak := filepath.Join(dir, "tokamak.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "reactorcore",
		"-style", "solenoid-tokamak",
		"-diameter", "3.6",
		"-height", "3.6",
		"-coils", "14",
		"-pipes", "6",
		"-rings", "5",
		"-segments", "24",
		"-seed", "7",
		"-metal-color", "#5a6572",
		"-core-color", "#28d8ff",
		"-trim-color", "#c07a3a",
		"-hazard-color", "#f0b429",
		"-json",
		"-o", outTokamak,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh reactorcore tokamak exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrctResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outTokamak ||
		doc.Preset != "tokamak" || doc.CoilCount != 14 || doc.PipeCount != 6 ||
		doc.Rings != 5 || doc.Segments != 24 || doc.Submeshes != 5 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-3.6) > 1e-2 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outTokamak)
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

	// Plain text run for compact preset.
	outCompact := filepath.Join(dir, "compact.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "reactorcore",
		"-style", "compact",
		"-diameter", "2.4",
		"-height", "1.8",
		"-o", outCompact,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh reactorcore compact exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCompact) || !strings.Contains(stdout.String(), "preset=compact") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshReactorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "reactorcore"},
		{"gen", "mesh", "reactorcore", "extra.glb", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "solenoid-tokamak", "-diameter", "0", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "solenoid-tokamak", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "solenoid-tokamak", "-coils", "3", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "solenoid-tokamak", "-coils", "33", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "solenoid-tokamak", "-pipes", "1", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "solenoid-tokamak", "-pipes", "17", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "solenoid-tokamak", "-rings", "1", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "solenoid-tokamak", "-rings", "17", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "solenoid-tokamak", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "solenoid-tokamak", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "reactorcore", "-style", "solenoid-tokamak", "-core-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad core-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}

func TestMeshReactorFlagsRejectedElsewhere(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "x.glb")
	for _, args := range [][]string{
		{"gen", "mesh", "reactorcore", "-style", "arcane", "-catwalk=false", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "compact", "-material", "copper", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "dilithium-warp", "-lit=false", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-style", "warp", "-rings", "4", "-o", outPath},
		{"gen", "mesh", "reactorcore", "-core-color", "#ff0000", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("%v: exit %d, want usage error; stderr=%s", args, code, stderr.String())
		}
	}
}
