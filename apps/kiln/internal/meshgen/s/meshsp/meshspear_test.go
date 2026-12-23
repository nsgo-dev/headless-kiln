package meshsp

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

func TestMeshSpearCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSpear := filepath.Join(dir, "spear.glb")

	// JSON run for classic winged spear.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "spear",
		"-style", "spear",
		"-length", "2.3",
		"-blade-color", "#d0d8e0",
		"-shaft-color", "#6e4b30",
		"-grip-color", "#3a2618",
		"-seed", "7",
		"-json",
		"-o", outSpear,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh spear spear exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msprResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSpear ||
		doc.Style != "spear" || doc.Submeshes != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] >= 0 || doc.BoundsMax[1] <= 0 || math.Abs((doc.BoundsMax[1]-doc.BoundsMin[1])-2.3) > 1e-3 {
		t.Fatalf("unexpected grip-centered bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outSpear)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for scifi energy pike.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "spear",
		"-style", "scifi",
		"-length", "2.5",
		"-blade-color", "#38e8ff",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh spear scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "style=scifi") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSpearCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "spear"},
		{"gen", "mesh", "spear", "extra.glb", "-o", outPath},
		{"gen", "mesh", "spear", "-style", "halberd", "-o", outPath},
		{"gen", "mesh", "spear", "-length", "0", "-o", outPath},
		{"gen", "mesh", "spear", "-length", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, flagName := range []string{"-blade-color", "-shaft-color", "-grip-color"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "spear", flagName, "bad", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("bad %s: got exit %d, want ExitFailed (%d); stderr=%s", flagName, code, ExitFailed, stderr.String())
		}
	}
}
