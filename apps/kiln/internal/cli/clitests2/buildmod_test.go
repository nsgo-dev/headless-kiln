package clitests2

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

func TestBuildModCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "assembly.glb")
	clitest1.MexpWriteTestAssemblyGLB(t, in)
	out := filepath.Join(dir, "built.glb")

	run := func() ([]byte, cliassetgraph.BuildModResult) {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"buildmod", in, "-bake-morphs", "-attr", "uv1", "-per", "island", "-order", "axis", "-axis", "x", "-max-targets", "4", "-json", "-o", out}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("buildmod exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc cliassetgraph.BuildModResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("decode: %v\n%s", err, stdout.String())
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return data, doc
	}
	first, doc := run()
	if !doc.OK || doc.BuildModReport == nil || doc.Faces != 24 || doc.Islands != 2 || doc.Pieces != 2 || doc.MorphTargets != 2 || doc.EndFrame != 100 {
		t.Fatalf("unexpected doc: %+v %+v", doc.JSONResult, doc.BuildModReport)
	}
	if second, _ := run(); !bytes.Equal(first, second) {
		t.Fatal("buildmod output is not deterministic")
	}

	sc, _, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), "built.glb", scenecore2.ImportOptions{})
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload: %v", err)
	}
	targets, verts := 0, 0
	for _, d := range sc.Built.Drawables {
		targets = max(targets, len(d.MorphTargetNames()))
		for _, p := range d.Parts {
			verts += len(p.Mesh.Positions)
			if len(p.Mesh.UV2s) != len(p.Mesh.Positions) {
				t.Fatalf("part lost its build attribute: %d uv2s for %d vertices", len(p.Mesh.UV2s), len(p.Mesh.Positions))
			}
		}
	}
	if targets != 2 || verts != 72 {
		t.Fatalf("reloaded %d targets, %d vertices; want 2, 72", targets, verts)
	}
	if clips, _ := scenefbx.ModelClips(sc.Built, 30); len(clips) != 1 {
		t.Fatalf("reloaded %d clips, want the build clip", len(clips))
	}
}

func TestBuildModCLIUsage(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "assembly.glb")
	clitest1.MexpWriteTestAssemblyGLB(t, in)
	for _, args := range [][]string{
		{"buildmod"},
		{"buildmod", in},
		{"buildmod", in, "-bake-morphs", "-order", "spiral"},
		{"buildmod", in, "-bake-morphs", "-randomize", "-order", "distance"},
		{"buildmod", in, "-bake-morphs", "-max-targets", "0"},
		{"buildmod", in, "-attr", "uv1", "-grow", "drop"},
		{"buildmod", in, "-bake-morphs", "-from", "1,2"},
		{"buildmod", in, "-bake-morphs", "-o", filepath.Join(dir, "x.obj")},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d (stderr %s)", args[1:], code, clicore.ExitUsage, stderr.String())
		}
	}
}
