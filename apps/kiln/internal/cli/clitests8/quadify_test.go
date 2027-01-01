package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestQuadifyCLIObjQuadsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "grid.glb")
	grid := clitest2.MakeCLISubdivFlatGrid(3, 3)
	quads := filepath.Join(dir, "quads.glb")
	clitest2.WriteTransformedTestGLB(t, quads, "grid", grid, math3d.TransformIdentity())
	// Named as 18 triangles, the grid is written without the quads it is built from.
	grid.Faces = slices.Repeat([]uint32{3}, 18)
	clitest2.WriteTransformedTestGLB(t, in, "grid", grid, math3d.TransformIdentity())

	run := func(out string) clitintmask.QuadifyResult {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"quadify", "-json", "-o", out, in}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
		}
		var doc clitintmask.QuadifyResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("json: %v\n%s", err, stdout.String())
		}
		return doc
	}

	obj1, obj2 := filepath.Join(dir, "a", "q.obj"), filepath.Join(dir, "b", "q.obj")
	doc := run(obj1)
	if !doc.OK || doc.TrianglesIn != 18 || doc.Quads != 9 || doc.TrianglesLeft != 0 || doc.Faces != 9 || doc.Format != "obj" {
		t.Fatalf("report = %+v", doc)
	}
	run(obj2)
	a, err := os.ReadFile(obj1)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(obj2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("OBJ output is not deterministic")
	}
	var faces int
	for line := range strings.Lines(string(a)) {
		if f, ok := strings.CutPrefix(line, "f "); ok {
			faces++
			if n := len(strings.Fields(f)); n != 4 {
				t.Fatalf("face %q has %d corners, want 4", line, n)
			}
		}
	}
	if faces != 9 {
		t.Fatalf("OBJ has %d faces, want 9", faces)
	}

	// The OBJ reloads as the same 18 triangles.
	sc, ds, err := climesh.LoadMeshInput(obj1)
	if err != nil || len(ds) > 0 || sc == nil || sc.Built == nil {
		t.Fatalf("reload OBJ: err=%v ds=%v", err, ds)
	}
	var tris int
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			tris += len(p.Mesh.Indices) / 3
		}
	}
	if tris != 18 {
		t.Fatalf("reloaded OBJ has %d triangles, want 18", tris)
	}

	glb := filepath.Join(dir, "c.glb")
	if doc := run(glb); doc.Quads != 9 || doc.Format != "glb" || doc.Bytes == 0 {
		t.Fatalf("GLB report = %+v", doc)
	}

	// Quads the model comes with stay as they are.
	in = quads
	if doc := run(filepath.Join(dir, "kept.obj")); doc.Kept != 9 || doc.Faces != 9 || doc.TrianglesIn != 0 || doc.Quads != 0 {
		t.Fatalf("report on a grid of quads = %+v", doc)
	}
}

func TestQuadifyCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "grid.glb")
	clitest2.WriteTransformedTestGLB(t, in, "grid", clitest2.MakeCLISubdivFlatGrid(1, 1), math3d.TransformIdentity())
	for _, args := range [][]string{
		{"quadify"},
		{"quadify", in, in},
		{"quadify", "-face-angle", "-1", in},
		{"quadify", "-shape-angle", "200", in},
		{"quadify", "-o", filepath.Join(dir, "out.txt"), in},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d (%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
