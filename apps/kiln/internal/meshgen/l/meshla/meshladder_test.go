package meshla

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshLadderCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCaged := filepath.Join(dir, "caged_ladder.glb")

	// JSON caged run with custom dimensions, explicit rungs, and custom colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "ladder",
		"-style", "caged",
		"-height", "4.2",
		"-width", "0.55",
		"-rungs", "14",
		"-brackets=true",
		"-rail-color", "#e0a800",
		"-rung-color", "#55606b",
		"-json",
		"-o", outCaged,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ladder exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mldrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCaged ||
		doc.Style != "caged" || doc.Rungs != 14 || !doc.Brackets ||
		doc.Vertices == 0 || doc.Triangles == 0 || len(doc.Materials) != 3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outCaged)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}

	// Plain text leaned wood ladder run.
	outWood := filepath.Join(dir, "wood_ladder.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "ladder",
		"-style", "wood",
		"-height", "3.0",
		"-lean", "15",
		"-seed", "7",
		"-o", outWood,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ladder wood exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWood) || !strings.Contains(stdout.String(), "style=wood") || !strings.Contains(stdout.String(), "rungs=10") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Step ladder run.
	outStep := filepath.Join(dir, "step_ladder.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "ladder",
		"-style", "step",
		"-height", "1.8",
		"-width", "0.52",
		"-o", outStep,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ladder step exit %d, stderr=%s", code, stderr.String())
	}
	if _, err := os.Stat(outStep); err != nil {
		t.Fatalf("expected step ladder glb: %v", err)
	}
}

func TestMeshLadderCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "ladder"},
		{"gen", "mesh", "ladder", "extra.glb", "-o", outPath},
		{"gen", "mesh", "ladder", "-style", "bamboo", "-o", outPath},
		{"gen", "mesh", "ladder", "-height", "0.1", "-o", outPath},
		{"gen", "mesh", "ladder", "-height", "50", "-o", outPath},
		{"gen", "mesh", "ladder", "-width", "0.1", "-o", outPath},
		{"gen", "mesh", "ladder", "-width", "3.0", "-o", outPath},
		{"gen", "mesh", "ladder", "-rungs", "-1", "-o", outPath},
		{"gen", "mesh", "ladder", "-rungs", "1", "-o", outPath},
		{"gen", "mesh", "ladder", "-rungs", "101", "-o", outPath},
		{"gen", "mesh", "ladder", "-lean", "-2", "-o", outPath},
		{"gen", "mesh", "ladder", "-lean", "30", "-o", outPath},
		{"gen", "mesh", "ladder", "-style", "caged", "-lean", "10", "-o", outPath},
		{"gen", "mesh", "ladder", "-style", "rope", "-lean", "5", "-o", outPath},
		{"gen", "mesh", "ladder", "-style", "step", "-lean", "5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "ladder", "-rail-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
