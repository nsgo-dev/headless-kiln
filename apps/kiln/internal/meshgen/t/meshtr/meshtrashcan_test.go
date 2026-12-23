package meshtr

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

func TestMeshTrashcanCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDumpster := filepath.Join(dir, "alley_dumpster.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "trashcan",
		"-style", "dumpster",
		"-height", "1.45",
		"-open-angle", "45",
		"-body-color", "#2d5a3c",
		"-lid-color", "#1f2328",
		"-seed", "7",
		"-json",
		"-o", outDumpster,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh trashcan dumpster exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outDumpster ||
		doc.Style != "dumpster" || doc.Submeshes != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 ||
		math.Abs(doc.Height-1.45) > 1e-6 || math.Abs(doc.OpenAngle-45) > 1e-6 || !doc.Lid || doc.Seed != 7 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded Y=0, got %g", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outDumpster)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials for dumpster, got %d", len(g.Materials))
	}

	// Plain text metal run without lid.
	outMetal := filepath.Join(dir, "metal_open.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "trashcan",
		"-style", "metal",
		"-lid=false",
		"-o", outMetal,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh trashcan metal exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMetal) || !strings.Contains(stdout.String(), "style=metal") || !strings.Contains(stdout.String(), "lid=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTrashcanCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "trashcan"},
		{"gen", "mesh", "trashcan", "extra.glb", "-o", outPath},
		{"gen", "mesh", "trashcan", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "trashcan", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "trashcan", "-open-angle", "-5", "-o", outPath},
		{"gen", "mesh", "trashcan", "-open-angle", "130", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "trashcan", "-body-color", "bad-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "trashcan", "-lid-color", "#12345", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad lid-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
