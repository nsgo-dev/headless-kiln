package meshsc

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

func TestMeshScarecrowCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// Pumpkin style defaults glow=true and hat=true when flags are omitted.
	outPumpkin := filepath.Join(dir, "pumpkin.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "scarecrow",
		"-style", "pumpkin",
		"-height", "2.1",
		"-wood-color", "#5a3d24",
		"-cloth-color", "#2d2433",
		"-accent-color", "#e0661a",
		"-seed", "7",
		"-json",
		"-o", outPumpkin,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh scarecrow pumpkin exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mscrwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPumpkin ||
		doc.Style != "pumpkin" || !doc.Hat || !doc.Glow || doc.Seed != 7 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] != 0 || math.Abs(doc.BoundsMax[1]-2.1) > 1e-3 {
		t.Fatalf("unexpected vertical bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	raw, err := os.ReadFile(outPumpkin)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 glTF materials, got %d", len(g.Materials))
	}

	// Explicit -hat=false and -glow=false on pumpkin.
	outDark := filepath.Join(dir, "pumpkin_dark.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "scarecrow",
		"-style", "pumpkin",
		"-hat=false",
		"-glow=false",
		"-json",
		"-o", outDark,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh scarecrow dark pumpkin exit %d, stderr=%s", code, stderr.String())
	}
	var darkDoc mscrwResult
	if err := json.Unmarshal(stdout.Bytes(), &darkDoc); err != nil {
		t.Fatalf("unmarshal dark json: %v", err)
	}
	if darkDoc.Hat || darkDoc.Glow {
		t.Fatalf("expected hat=false and glow=false, got hat=%v glow=%v", darkDoc.Hat, darkDoc.Glow)
	}

	// Plain text run with default farm style.
	outFarm := filepath.Join(dir, "farm.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "scarecrow",
		"-o", outFarm,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh scarecrow plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outFarm) ||
		!strings.Contains(stdout.String(), "style=farm") ||
		!strings.Contains(stdout.String(), "hat=true") ||
		!strings.Contains(stdout.String(), "submeshes=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Verify remaining styles via CLI.
	for _, st := range []string{"dummy", "armorstand", "archery"} {
		out := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{"gen", "mesh", "scarecrow", "-style", st, "-o", out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh scarecrow %s exit %d, stderr=%s", st, code, stderr.String())
		}
	}
}

func TestMeshScarecrowCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "scarecrow"},
		{"gen", "mesh", "scarecrow", "extra.glb", "-o", outPath},
		{"gen", "mesh", "scarecrow", "-style", "golem", "-o", outPath},
		{"gen", "mesh", "scarecrow", "-height", "0", "-o", outPath},
		{"gen", "mesh", "scarecrow", "-height", "-1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	for _, badFlag := range [][]string{
		{"gen", "mesh", "scarecrow", "-wood-color", "invalid", "-o", outPath},
		{"gen", "mesh", "scarecrow", "-cloth-color", "#12345", "-o", outPath},
		{"gen", "mesh", "scarecrow", "-accent-color", "#zzzzzz", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(badFlag, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", badFlag, code, ExitFailed, stderr.String())
		}
	}
}
