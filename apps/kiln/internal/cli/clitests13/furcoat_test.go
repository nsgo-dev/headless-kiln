package clitests13

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestFurOptimized packs a furry model as small as it goes: its coat comes out as it went in, a primitive of shells that later commands know.
func TestFurOptimized(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "pup.sculpt.yaml")
	if err := os.WriteFile(in, []byte("version: 1\nname: pup\nresolution: 40\ntriangles: 2000\nfur: {length: .03, triangles: 20000}\nprimitives:\n- {shape: sphere, pos: [0,.3,0], radius: .3}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	glb := filepath.Join(dir, "pup.glb")
	if code, _, stderr := clitest1.RunCapture(t, "sculpt", in, "-o", glb); code != clicore.ExitOK {
		t.Fatalf("sculpt: exit %d\n%s", code, stderr)
	}
	coats := func(path string) (shells []int) {
		sc, _, err := climesh.LoadMeshInput(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range sc.Built.Drawables {
			for pi := range d.Parts {
				if n := furcoat.Shells(&d.Parts[pi]); n > 0 {
					shells = append(shells, n)
				}
			}
		}
		return shells
	}
	was := coats(glb)
	if len(was) != 1 {
		t.Fatalf("the sculpt has coats of %v shells, want one", was)
	}
	for _, args := range [][]string{{"glbopt", glb}, {"glbopt", glb, "-strip-colors"}, {"optimize", glb}, {"glbopt", glb, "-max-verts", "4000"}} {
		out := filepath.Join(dir, "small.glb")
		if code, _, stderr := clitest1.RunCapture(t, append(args, "-o", out)...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s", args, code, stderr)
		}
		got, total := coats(out), 0
		for _, n := range got {
			total += n
		}
		if total != was[0] || len(got) != 1 && args[len(args)-1] != "4000" {
			t.Errorf("%v leaves coats of %v shells of %v", args[1:], got, was)
		}
	}
}

// TestFurLODs takes a furry, rigged sculpt down a chain of levels: each coarser one wears fewer shells of the same coat, and the farthest none, without a primitive for them.
func TestFurLODs(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "pup.sculpt.yaml")
	if err := os.WriteFile(in, []byte("version: 1\nname: pup\nresolution: 40\ntriangles: 2000\nfur: {length: .03, triangles: 20000}\nmaterials:\n- {name: nose, color: '#201010'}\nbones:\n- {name: body, head: [0,0,0], tail: [0,.3,0]}\nprimitives:\n- {shape: sphere, pos: [0,.3,0], radius: .3, bone: body}\n- {op: paint, shape: sphere, pos: [0,.3,.3], radius: .1, material: nose, colorBlend: 0}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	glb := filepath.Join(dir, "pup.glb")
	if code, _, stderr := clitest1.RunCapture(t, "sculpt", in, "-o", glb); code != clicore.ExitOK {
		t.Fatalf("sculpt: exit %d\n%s", code, stderr)
	}
	if _, stdout, stderr := clitest1.RunCapture(t, "check", glb); strings.Contains(stdout+stderr, "coplanar-overlap") {
		t.Errorf("fur that runs out on the skin counts as z-fighting:\n%s%s", stdout, stderr)
	}
	out := filepath.Join(dir, "lods", "pup.glb")
	if code, _, stderr := clitest1.RunCapture(t, "mesh", glb, "-lods", "1,0.5,0.1", "-o", out); code != clicore.ExitOK {
		t.Fatalf("mesh -lods: exit %d\n%s", code, stderr)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	m, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	fur := map[string]int{}
	for _, n := range m.Nodes {
		if n.Mesh < 0 {
			continue
		}
		fur[n.Name] = 0
		for _, p := range m.Meshes[n.Mesh].Primitives {
			if p.Material >= 0 && strings.Contains(m.Materials[p.Material].Name, "fur_shells") {
				fur[n.Name] = len(p.Indices) / 3
			}
		}
	}
	if len(fur) != 3 || fur["pup"] < 10000 || fur["pup_LOD1"] < fur["pup"]*4/10 || fur["pup_LOD1"] > fur["pup"]*6/10 || fur["pup_LOD2"] != 0 {
		t.Errorf("triangles of fur by level: %v", fur)
	}
}
