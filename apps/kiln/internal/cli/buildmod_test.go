package cli

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildModCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "assembly.glb")
	mexpWriteTestAssemblyGLB(t, in)
	out := filepath.Join(dir, "built.glb")

	run := func() ([]byte, buildModResult) {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"buildmod", in, "-anim", "-attr", "uv1", "-per", "island", "-order", "axis", "-axis", "x", "-max-targets", "4", "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("buildmod exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc buildModResult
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
		t.Fatalf("unexpected doc: %+v %+v", doc.result, doc.BuildModReport)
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
	mexpWriteTestAssemblyGLB(t, in)
	for _, args := range [][]string{
		{"buildmod"},
		{"buildmod", in},
		{"buildmod", in, "-anim", "-order", "spiral"},
		{"buildmod", in, "-anim", "-randomize", "-order", "distance"},
		{"buildmod", in, "-anim", "-max-targets", "0"},
		{"buildmod", in, "-attr", "uv1", "-grow", "drop"},
		{"buildmod", in, "-anim", "-from", "1,2"},
		{"buildmod", in, "-anim", "-o", filepath.Join(dir, "x.obj")},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("%v: exit %d, want %d (stderr %s)", args[1:], code, ExitUsage, stderr.String())
		}
	}
}
