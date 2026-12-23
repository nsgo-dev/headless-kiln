package meshv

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

func TestMeshVendingCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDrink := filepath.Join(dir, "drink.glb")

	// JSON run for Japanese drink vending machine.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "vending",
		"-style", "drink",
		"-width", "1.1",
		"-depth", "0.8",
		"-height", "1.9",
		"-lit=true",
		"-stocked=true",
		"-body-color", "#e0342b",
		"-trim-color", "#1f242c",
		"-glow-color", "#55f0ff",
		"-seed", "7",
		"-json",
		"-o", outDrink,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh vending drink exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mvndResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outDrink ||
		doc.Style != "drink" || !doc.Lit || !doc.Stocked ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-1.9) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outDrink)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in stocked drink GLB, got %d", len(g.Materials))
	}

	// Plain text run for unlit scifi vendor.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "vending",
		"-style", "scifi",
		"-lit=false",
		"-stocked=false",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh vending scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "style=scifi") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Verify all remaining styles succeed via CLI.
	for _, style := range []string{"snack", "retro", "kiosk"} {
		out := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{"gen", "mesh", "vending", "-style", style, "-o", out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh vending %s exit %d, stderr=%s", style, code, stderr.String())
		}
	}
}

func TestMeshVendingCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "vending"},
		{"gen", "mesh", "vending", "extra.glb", "-o", outPath},
		{"gen", "mesh", "vending", "-style", "arcade", "-o", outPath},
		{"gen", "mesh", "vending", "-width", "0", "-o", outPath},
		{"gen", "mesh", "vending", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "vending", "-height", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "vending", "-body-color", "bad", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
