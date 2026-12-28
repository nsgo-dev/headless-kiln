package clitests10

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func makeCLIMessyOpenCube() render3d.Mesh {
	corners := []math3d.Vec3{
		{X: -0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: 0.5, Z: 0.5},
		{X: -0.5, Y: 0.5, Z: 0.5},
	}
	// 5 faces (omit +X face to create a 4-edge hole), split vertices per face with tiny cracks and inverted winding on 2 faces.
	faces := [][4]int{
		{0, 3, 2, 1}, // -Z
		{4, 5, 6, 7}, // +Z
		{0, 1, 5, 4}, // -Y
		{3, 7, 6, 2}, // +Y
		{0, 4, 7, 3}, // -X
	}
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32

	for fi, f := range faces {
		off := uint32(len(pos))
		jitter := float32(fi) * 0.00005
		for k, ci := range f {
			p := corners[ci]
			pos = append(pos, math3d.Vec3{X: p.X + jitter, Y: p.Y, Z: p.Z})
			nrm = append(nrm, math3d.Vec3{Y: 1})
			uvs = append(uvs, math3d.Vec2{X: float32(k & 1), Y: float32((k >> 1) & 1)})
		}
		if fi == 0 || fi == 2 {
			// Intentionally inverted winding.
			idx = append(idx, off+0, off+2, off+1, off+0, off+3, off+2)
		} else {
			idx = append(idx, off+0, off+1, off+2, off+0, off+2, off+3)
		}
	}
	// Add a duplicate face and a degenerate triangle.
	idx = append(idx, 0, 2, 1, 0, 0, 1)
	// Add an unreferenced loose vertex.
	pos = append(pos, math3d.Vec3{X: 5, Y: 5, Z: 5})
	nrm = append(nrm, math3d.Vec3{Y: 1})
	uvs = append(uvs, math3d.Vec2{})

	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestMeshcleanAllAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "messy-cube.glb")
	outPath := filepath.Join(dir, "repaired-cube.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "cube", makeCLIMessyOpenCube(), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"meshclean", inPath, "-o", outPath, "-all", "-weld-tol", "0.001", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln meshclean -all exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.MeshcleanResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshclean" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.Repair == nil || doc.Repair.Parts != 1 {
		t.Fatalf("repair = %+v, want one part", doc.Repair)
	}
	rep := *doc.Repair
	if doc.VerticesWelded == 0 || doc.VerticesWelded != rep.WeldedVertices || doc.VerticesAfter != rep.After.Vertices || doc.TrianglesAfter != rep.After.Triangles {
		t.Fatalf("expected welded vertices > 0, got %+v", rep)
	}
	if rep.DegenerateRemoved < 1 || rep.DuplicateFacesRemoved < 1 {
		t.Fatalf("expected degenerate and duplicate faces removed, got %+v", rep)
	}
	if rep.HolesFilled != 1 || rep.FillTriangles != 2 {
		t.Fatalf("expected 1 hole filled with 2 tris, got holes=%d fillTris=%d", rep.HolesFilled, rep.FillTriangles)
	}
	if rep.FlippedFaces == 0 {
		t.Fatalf("expected flipped faces > 0, got %+v", rep)
	}
	if rep.HardEdgesSplit != 12 {
		t.Fatalf("expected 12 hard edges split on cube, got %d", rep.HardEdgesSplit)
	}
	if rep.After.Triangles != 12 {
		t.Fatalf("expected 12 triangles on repaired cube, got %d", rep.After.Triangles)
	}

	// Reload output GLB to verify it parses cleanly and has valid geometry.
	reloaded, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload repaired GLB failed: err=%v ds=%v", err, ds)
	}
}

func TestMeshcleanRepairText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-wn.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "cube", makeCLIMessyOpenCube(), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"meshclean", inPath,
		"-o", outPath,
		"-weld-tol", "0.001",
		"-ignore-seams",
		"-fill-holes",
		"-orient",
		"-weighted-normals",
		"-weight-mode", "combined",
		"-weight-power", "2",
		"-hard-angle", "45",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln meshclean exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	out := stdout.String()
	for _, want := range []string{"verts", "tris", "boundary", "welded", "holes", "flipped", "hard-edges"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected text summary to contain %q, got:\n%s", want, out)
		}
	}
}

func TestMeshcleanRepairUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"meshclean"}},
		{"own winding with all", []string{"meshclean", "foo.glb", "-all", "-fix-winding"}},
		{"bad weight mode", []string{"meshclean", "foo.glb", "-weighted-normals", "-weight-mode", "bogus"}},
		{"bad hard angle", []string{"meshclean", "foo.glb", "-weighted-normals", "-hard-angle", "200"}},
		{"bad max hole edges", []string{"meshclean", "foo.glb", "-all", "-max-hole-edges", "2"}},
		{"bad weight power", []string{"meshclean", "foo.glb", "-weighted-normals", "-weight-power", "0"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Fatalf("args=%v: exit=%d, want %d (stderr=%s)", tc.args, code, clicore.ExitUsage, stderr.String())
			}
		})
	}
}

// TestMeshcleanAllPassesAlone turns the passes of -all off one by one: without filling the open cube keeps its open edges, and only the normals of an untouched mesh change with nothing else left on.
func TestMeshcleanAllPassesAlone(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", makeCLIMessyOpenCube(), math3d.TransformIdentity())
	run := func(flags ...string) clipose.MeshcleanResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args := append([]string{"meshclean", inPath, "-o", filepath.Join(dir, "out.obj"), "-json", "-all"}, flags...)
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s", args, code, stderr.String())
		}
		var doc clipose.MeshcleanResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil || doc.Repair == nil || doc.Format != "obj" {
			t.Fatalf("%v: %v %+v", args, err, doc)
		}
		return doc
	}
	if d := run("-weld-tol", "0.001", "-fill-holes=false"); d.Repair.HolesFilled != 0 || d.Repair.After.BoundaryEdges == 0 {
		t.Fatalf("-fill-holes=false: %+v", d.Repair)
	}
	if d := run("-weld-tol", "0", "-remove-degenerate=false", "-fill-holes=false", "-orient=false"); d.VerticesWelded != 0 || d.DegenerateRemoved != 0 || d.LooseVerticesRemoved != 0 || d.TrianglesAfter != d.TrianglesBefore || d.Repair.FlippedFaces != 0 {
		t.Fatalf("weighted normals alone: %+v %+v", d.MeshCleanReport, d.Repair)
	}
}

// TestMeshcleanFillsHolesAcrossSeams fills the holes of meshes split at their seams, which are no holes themselves: a crate of several materials gains no triangle, and an open box split at every edge only its cap.
func TestMeshcleanFillsHolesAcrossSeams(t *testing.T) {
	dir := t.TempDir()
	run := func(doc any, args ...string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append(args, "-json"), nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s%s", args, code, stdout.String(), stderr.String())
		}
		if err := json.Unmarshal(stdout.Bytes(), doc); err != nil {
			t.Fatal(err)
		}
	}
	crate, box := filepath.Join(dir, "crate.glb"), filepath.Join(dir, "box.glb")
	var made clicore.JSONResult
	run(&made, "gen", "mesh", "crate", "-o", crate)
	clitest2.WriteTransformedTestGLB(t, box, "box", makeCLIMessyOpenCube(), math3d.TransformIdentity())

	for _, flags := range [][]string{{"-all"}, {"-fill-holes"}} {
		var doc clipose.MeshcleanResult
		run(&doc, append([]string{"meshclean", crate, "-o", filepath.Join(dir, "clean.glb")}, flags...)...)
		if doc.Repair.HolesFilled != 0 || doc.TrianglesAfter != doc.TrianglesBefore || doc.Repair.After.NonManifoldEdges != 0 {
			t.Errorf("%v: %d -> %d triangles, repair %+v; want none added", flags, doc.TrianglesBefore, doc.TrianglesAfter, doc.Repair)
		}
	}
	// The box's faces stand up to 0.2 mm apart, so the hole is one only once they are welded.
	var doc clipose.MeshcleanResult
	run(&doc, "meshclean", box, "-o", filepath.Join(dir, "clean.glb"), "-all", "-weld-tol", "0.001")
	if doc.Repair.HolesFilled != 1 || doc.Repair.After.BoundaryEdges != 0 {
		t.Errorf("open box: repair %+v, want its one hole filled", doc.Repair)
	}
}

// TestMeshcleanAllKeepsUVs holds that -all leaves the UV triangles their area, which welding across UV seams takes from them, and does so only when asked to.
func TestMeshcleanAllKeepsUVs(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "chest.glb"), filepath.Join(dir, "clean.glb")
	run := func(args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		cliassetgraph.Run(args, nil, &stdout, &stderr)
		return stdout.String() + stderr.String()
	}
	run("gen", "mesh", "chest", "-o", in)
	if s := run("check", in, "-budget", "mobile"); strings.Contains(s, "zero area") || strings.Contains(s, "non-manifold edge(s)") {
		t.Fatalf("the chest as generated: %s", s)
	}
	run("meshclean", "-all", in, "-o", out)
	if s := run("check", out, "-budget", "mobile"); strings.Contains(s, "zero area") || strings.Contains(s, "non-manifold edge(s)") || !strings.Contains(s, "score") {
		t.Errorf("after -all: %s", s)
	}
	run("meshclean", "-all", "-ignore-seams", in, "-o", out)
	if s := run("check", out, "-budget", "mobile"); !strings.Contains(s, "zero area") {
		t.Errorf("after -all -ignore-seams: %s", s)
	}
}
