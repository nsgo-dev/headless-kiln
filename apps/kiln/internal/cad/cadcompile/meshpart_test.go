package cadcompile

import (
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// soupBlock is a 20 x 10 x 20 mm block from the origin, in metres, as a loader hands it over: three vertices per triangle, with the faces in skip left out.
func soupBlock(skip ...int) ([][3]float64, [][3]int32) {
	corner := func(i int) [3]float64 {
		return [3]float64{0.02 * float64(i&1), 0.01 * float64(i>>1&1), 0.02 * float64(i>>2&1)}
	}
	faces := [6][4]int{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}}
	var verts [][3]float64
	var tris [][3]int32
outer:
	for fi, f := range faces {
		for _, s := range skip {
			if s == fi {
				continue outer
			}
		}
		for _, t := range [][3]int{{f[0], f[1], f[2]}, {f[0], f[2], f[3]}} {
			n := int32(len(verts))
			for _, c := range t {
				verts = append(verts, corner(c))
			}
			tris = append(tris, [3]int32{n, n + 1, n + 2})
		}
	}
	return verts, tris
}

func meshTestLoader(path string) ([][3]float64, [][3]int32, error) {
	switch filepath.Base(path) {
	case "block.stl":
		v, t := soupBlock()
		return v, t, nil
	case "open.stl":
		v, t := soupBlock(3)
		return v, t, nil
	}
	return nil, nil, fmt.Errorf("open %s: %w", path, fs.ErrNotExist)
}

func compileMeshSrc(t *testing.T, src string) (*CompiledAssembly, []diag.Diagnostic) {
	t.Helper()
	doc, ds := cadcore.Parse("parts/test.cad.yaml", []byte(src))
	if len(ds) != 0 {
		t.Fatalf("parse: %+v", ds)
	}
	return CompileWith(doc, CompileOptions{LoadMesh: meshTestLoader})
}

func TestMeshPartSubtract(t *testing.T) {
	asm, ds := compileMeshSrc(t, `
version: 1
units: mm
parts:
  - name: block
    primitive: mesh
    file: block.stl
    ops:
      - op: subtract
        part: {primitive: cylinder, radius: 4, height: 30, move: [10, 5, 10]}
`)
	if diag.HasErrors(ds) {
		t.Fatalf("compile: %+v", ds)
	}
	topo := asm.Parts[0].Topology
	hole := 0.5 * 32 * 16 * math.Sin(2*math.Pi/32) * 10
	want := (20*10*20 - hole) * 1e-9
	if !topo.Watertight || topo.Genus != 1 || math.Abs(topo.Volume-want) > 1e-12 {
		t.Fatalf("drilled block: watertight %v genus %d volume %g m^3, want %g", topo.Watertight, topo.Genus, topo.Volume, want)
	}
}

func TestMeshPartRepairAndDiagnostics(t *testing.T) {
	src := func(file string, repair bool) string {
		return fmt.Sprintf("version: 1\nunits: mm\nparts:\n  - {name: box, primitive: mesh, file: %s, repair: %v}\n", file, repair)
	}
	if _, ds := compileMeshSrc(t, src("open.stl", false)); !hasCode(ds, diag.CodeCADNonManifold) {
		t.Errorf("open mesh without repair: %+v, want %s", ds, diag.CodeCADNonManifold)
	}
	asm, ds := compileMeshSrc(t, src("open.stl", true))
	if diag.HasErrors(ds) {
		t.Fatalf("open mesh with repair: %+v", ds)
	}
	if v := asm.Parts[0].Topology.Volume; math.Abs(v-4e-6) > 1e-12 {
		t.Errorf("repaired volume %g m^3, want 4e-6", v)
	}
	if _, ds := compileMeshSrc(t, src("gone.stl", false)); !hasCode(ds, diag.CodeMissingAsset) {
		t.Errorf("missing file: %+v, want %s", ds, diag.CodeMissingAsset)
	}
	doc, _ := cadcore.Parse("test.cad.yaml", []byte(src("block.stl", false)))
	if _, ds := Compile(doc); !hasCode(ds, diag.CodeCADGeometry) {
		t.Errorf("no loader: %+v, want %s", ds, diag.CodeCADGeometry)
	}
	doc, _ = cadcore.Parse("test.cad.yaml", []byte("version: 1\nparts:\n  - {primitive: box, file: block.stl}\n"))
	if _, ds := CompileWith(doc, CompileOptions{LoadMesh: meshTestLoader}); !hasCode(ds, diag.CodeSchema) {
		t.Errorf("file on a box: %+v, want %s", ds, diag.CodeSchema)
	}
}

func hasCode(ds []diag.Diagnostic, code string) bool {
	for _, d := range ds {
		if d.Code == code {
			return true
		}
	}
	return false
}
