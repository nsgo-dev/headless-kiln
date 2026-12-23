package meshtr

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTreeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outOak := filepath.Join(dir, "oak.glb")

	// JSON oak run with custom dimensions, colors, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "tree",
		"-species", "oak",
		"-height", "6.5",
		"-trunk-radius", "0.28",
		"-crown-radius", "2.1",
		"-bark-color", "#5a3d2b",
		"-leaf-color", "#2f7a3e",
		"-seed", "11",
		"-json",
		"-o", outOak,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tree oak exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtreResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outOak ||
		doc.Species != "oak" || doc.Seed != 11 || doc.Submeshes != 2 ||
		doc.Vertices == 0 || doc.Triangles == 0 || !doc.WindColors || doc.BoundsMin[1] != 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outOak)
	if err != nil {
		t.Fatalf("read oak glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load oak failed: %v", err)
	}
	if len(g.Materials) != 2 || g.Materials[0].Name != "bark" || g.Materials[1].Name != "foliage" {
		t.Fatalf("unexpected oak glTF materials: %+v", g.Materials)
	}

	// Plain text deadwood run with wind-colors disabled (1 submesh: bark only).
	outDead := filepath.Join(dir, "deadwood.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "tree",
		"-species", "deadwood",
		"-wind-colors=false",
		"-o", outDead,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tree deadwood exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDead) || !strings.Contains(stdout.String(), "species=deadwood") || !strings.Contains(stdout.String(), "submeshes=1") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	deadData, err := os.ReadFile(outDead)
	if err != nil {
		t.Fatalf("read deadwood glb: %v", err)
	}
	gd, err := gltf.Load(deadData, nil)
	if err != nil {
		t.Fatalf("gltf.Load deadwood failed: %v", err)
	}
	if len(gd.Materials) != 1 || gd.Materials[0].Name != "bark" {
		t.Fatalf("unexpected deadwood glTF materials: %+v", gd.Materials)
	}
	if _, ok := gd.Meshes[0].Primitives[0].Attributes["COLOR_0"]; ok {
		t.Fatalf("expected no COLOR_0 when -wind-colors=false")
	}
}

func TestMeshTreeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "tree"},
		{"gen", "mesh", "tree", "extra.glb", "-o", outPath},
		{"gen", "mesh", "tree", "-species", "maple", "-o", outPath},
		{"gen", "mesh", "tree", "-height", "0", "-o", outPath},
		{"gen", "mesh", "tree", "-height", "-3", "-o", outPath},
		{"gen", "mesh", "tree", "-trunk-radius", "0", "-o", outPath},
		{"gen", "mesh", "tree", "-crown-radius", "-1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "tree", "-bark-color", "badcolor", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad bark color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
