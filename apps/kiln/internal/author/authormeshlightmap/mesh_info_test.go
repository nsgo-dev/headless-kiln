package authormeshlightmap

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func minfoTestCubeMesh(minP, maxP math3d.Vec3) render3d.Mesh {
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}}},
	}
	m := render3d.Mesh{}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func minfoTestPlaneMesh() render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
		},
		Indices: []uint32{0, 2, 1, 0, 3, 2},
	}
}

type minfoPartSpec struct {
	obj  string
	mat  string
	mesh render3d.Mesh
	pos  math3d.Vec3
}

func minfoBuildScene(specs []minfoPartSpec) *scenemodel.Built {
	root := scene3d.NewNode("root")
	objs := make(map[string]*scene3d.Node)
	drawables := make([]*scenemodel.Drawable, 0, len(specs))
	for i, spec := range specs {
		node := scene3d.NewNode(spec.obj)
		node.SetPosition(spec.pos)
		root.AddChild(node)
		objs[spec.obj] = node
		drawables = append(drawables, &scenemodel.Drawable{
			Node:   node,
			Object: spec.obj,
			Parts: []scenemodel.Part{
				{
					Mesh:       spec.mesh,
					MeshID:     uint32(i),
					MaterialID: uint32(i),
					Material: scenemodel.Material{
						Name:      spec.mat,
						BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
						Roughness: 0.5,
					},
				},
			},
		})
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objs,
		Drawables: drawables,
		Meshes:    len(specs),
		Materials: len(specs),
	}
}

func minfoAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.6f, want %.6f (tol=%.1e)", label, got, want, tol)
	}
}

func TestMeshInfoUnitCube(t *testing.T) {
	cube := minfoTestCubeMesh(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 1, Z: 1})
	built := minfoBuildScene([]minfoPartSpec{{obj: "cube", mat: "steel", mesh: cube}})

	rep, err := InspectMeshBuilt(built, DefaultMeshInfoOptions())
	if err != nil {
		t.Fatalf("InspectMeshBuilt: %v", err)
	}

	if rep.Submeshes != 1 || rep.Vertices != 24 || rep.UniquePositions != 8 || rep.Triangles != 12 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.DegenerateTriangles != 0 {
		t.Fatalf("DegenerateTriangles = %d, want 0", rep.DegenerateTriangles)
	}
	if rep.Edges != 18 || rep.BoundaryEdges != 0 || rep.NonManifoldEdges != 0 {
		t.Fatalf("unexpected edges: edges=%d boundary=%d nonManifold=%d",
			rep.Edges, rep.BoundaryEdges, rep.NonManifoldEdges)
	}
	if !rep.Watertight {
		t.Fatalf("Watertight = false, want true")
	}
	if rep.ConnectedComponents != 1 {
		t.Fatalf("ConnectedComponents = %d, want 1", rep.ConnectedComponents)
	}
	minfoAssertNear(t, "SurfaceArea", rep.SurfaceArea, 6.0, 1e-5)
	minfoAssertNear(t, "SignedVolume", rep.SignedVolume, 1.0, 1e-5)
	minfoAssertNear(t, "AbsVolume", rep.AbsVolume, 1.0, 1e-5)
	if !rep.HasNormals || !rep.HasUVs || rep.HasVertexColors || rep.UVOutOfUnitBox != 0 {
		t.Fatalf("unexpected attributes: normals=%t uvs=%t vcolors=%t uvOut=%d",
			rep.HasNormals, rep.HasUVs, rep.HasVertexColors, rep.UVOutOfUnitBox)
	}
	if rep.Bounds.Size != [3]float64{1, 1, 1} || rep.Bounds.Center != [3]float64{0.5, 0.5, 0.5} {
		t.Fatalf("unexpected bounds: %+v", rep.Bounds)
	}
	if !rep.Pass || len(rep.Violations) != 0 {
		t.Fatalf("expected Pass=true, got Pass=%t Violations=%v", rep.Pass, rep.Violations)
	}
}

func TestMeshInfoOpenPlane(t *testing.T) {
	plane := minfoTestPlaneMesh()
	built := minfoBuildScene([]minfoPartSpec{{obj: "plane", mat: "ground", mesh: plane}})

	rep, err := InspectMeshBuilt(built, DefaultMeshInfoOptions())
	if err != nil {
		t.Fatalf("InspectMeshBuilt: %v", err)
	}

	if rep.Triangles != 2 || rep.Edges != 5 || rep.BoundaryEdges != 4 || rep.NonManifoldEdges != 0 {
		t.Fatalf("unexpected plane topology: tris=%d edges=%d boundary=%d nonManifold=%d",
			rep.Triangles, rep.Edges, rep.BoundaryEdges, rep.NonManifoldEdges)
	}
	if rep.Watertight {
		t.Fatalf("Watertight = true, want false")
	}
	if rep.ConnectedComponents != 1 {
		t.Fatalf("ConnectedComponents = %d, want 1", rep.ConnectedComponents)
	}
	minfoAssertNear(t, "SurfaceArea", rep.SurfaceArea, 1.0, 1e-5)
}

func TestMeshInfoDisconnectedComponents(t *testing.T) {
	cube := minfoTestCubeMesh(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 1, Z: 1})
	built := minfoBuildScene([]minfoPartSpec{
		{obj: "cubeA", mat: "matA", mesh: cube, pos: math3d.Vec3{X: 0, Y: 0, Z: 0}},
		{obj: "cubeB", mat: "matB", mesh: cube, pos: math3d.Vec3{X: 5, Y: 0, Z: 0}},
	})

	rep, err := InspectMeshBuilt(built, DefaultMeshInfoOptions())
	if err != nil {
		t.Fatalf("InspectMeshBuilt: %v", err)
	}

	if rep.ConnectedComponents != 2 {
		t.Fatalf("ConnectedComponents = %d, want 2", rep.ConnectedComponents)
	}
	if rep.Triangles != 24 || !rep.Watertight {
		t.Fatalf("unexpected two-cube stats: tris=%d watertight=%t", rep.Triangles, rep.Watertight)
	}
	minfoAssertNear(t, "SurfaceArea", rep.SurfaceArea, 12.0, 1e-5)
	minfoAssertNear(t, "AbsVolume", rep.AbsVolume, 2.0, 1e-5)
}

func TestMeshInfoNonManifoldAndDegenerate(t *testing.T) {
	// Three triangles sharing edge (0, 1), plus one zero-area degenerate triangle.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: -1, Z: 0},
			{X: 2, Y: 0, Z: 0}, // collinear with 0 and 1
		},
		Indices: []uint32{
			0, 1, 2,
			0, 1, 3,
			0, 1, 4,
			0, 1, 5, // collinear degenerate triangle (area = 0)
		},
	}
	built := minfoBuildScene([]minfoPartSpec{{obj: "nm", mat: "m", mesh: m}})

	opts := DefaultMeshInfoOptions()
	opts.NoNonManifold = true
	opts.RequireUVs = true

	rep, err := InspectMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("InspectMeshBuilt: %v", err)
	}
	if rep.NonManifoldEdges != 1 {
		t.Fatalf("NonManifoldEdges = %d, want 1", rep.NonManifoldEdges)
	}
	if rep.DegenerateTriangles != 1 {
		t.Fatalf("DegenerateTriangles = %d, want 1", rep.DegenerateTriangles)
	}
	if rep.Watertight {
		t.Fatalf("Watertight = true, want false")
	}
	if rep.Pass || len(rep.Violations) != 2 {
		t.Fatalf("expected Pass=false with 2 violations, got Pass=%t Violations=%v", rep.Pass, rep.Violations)
	}
}

func TestMeshInfoBudgetGates(t *testing.T) {
	plane := minfoTestPlaneMesh()
	plane.UVs[1] = math3d.Vec2{X: 1.5, Y: 0.5}
	built := minfoBuildScene([]minfoPartSpec{{obj: "plane", mat: "ground", mesh: plane}})

	opts := MeshInfoOptions{
		MaxTriangles:      1,
		MaxVertices:       3,
		RequireWatertight: true,
		RequireUVs:        true,
		RequireUnitUV:     true,
	}
	rep, err := InspectMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("InspectMeshBuilt: %v", err)
	}

	if rep.Pass {
		t.Fatalf("expected Pass=false")
	}
	if rep.UVOutOfUnitBox != 1 {
		t.Fatalf("UVOutOfUnitBox = %d, want 1", rep.UVOutOfUnitBox)
	}
	if len(rep.Violations) != 4 {
		t.Fatalf("expected 4 violations (max-tris, max-verts, watertight, unit-uv), got %d: %v",
			len(rep.Violations), rep.Violations)
	}
	joined := strings.Join(rep.Violations, "\n")
	for _, want := range []string{"max-tris", "max-verts", "watertight", "[0, 1]"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("violations missing %q: %v", want, rep.Violations)
		}
	}
}

func TestMeshInfoGLBRoundTripAndDeterminism(t *testing.T) {
	cube := minfoTestCubeMesh(math3d.Vec3{X: -0.5, Y: 0, Z: -0.5}, math3d.Vec3{X: 0.5, Y: 1, Z: 0.5})
	built := minfoBuildScene([]minfoPartSpec{{obj: "crate", mat: "oak", mesh: cube}})

	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	inPath := filepath.Join(t.TempDir(), "crate.glb")
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}

	opts := MeshInfoOptions{
		MaxTriangles:      12,
		RequireWatertight: true,
		RequireUVs:        true,
		RequireUnitUV:     true,
		NoNonManifold:     true,
	}
	rep1, err := InspectMeshGLB(inPath, opts)
	if err != nil {
		t.Fatalf("InspectMeshGLB run 1: %v", err)
	}
	rep2, err := InspectMeshGLB(inPath, opts)
	if err != nil {
		t.Fatalf("InspectMeshGLB run 2: %v", err)
	}

	if !reflect.DeepEqual(rep1, rep2) {
		t.Fatalf("InspectMeshGLB not deterministic:\nrep1=%+v\nrep2=%+v", rep1, rep2)
	}
	if !rep1.Pass {
		t.Fatalf("expected Pass=true, got violations=%v", rep1.Violations)
	}
	if rep1.FileBytes != int64(len(glb)) {
		t.Fatalf("FileBytes = %d, want %d", rep1.FileBytes, len(glb))
	}
	if rep1.Materials != 1 || len(rep1.MaterialNames) != 1 || rep1.MaterialNames[0] != "oak" {
		t.Fatalf("unexpected GLB materials: count=%d names=%v", rep1.Materials, rep1.MaterialNames)
	}
	minfoAssertNear(t, "SurfaceArea", rep1.SurfaceArea, 6.0, 1e-4)
	minfoAssertNear(t, "AbsVolume", rep1.AbsVolume, 1.0, 1e-4)
}

func TestMeshInfoErrors(t *testing.T) {
	if _, err := InspectMeshBuilt(nil, DefaultMeshInfoOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}
	if _, err := InspectMeshGLB("", DefaultMeshInfoOptions()); err == nil {
		t.Fatal("expected error for empty path")
	}
	if _, err := InspectMeshGLB("/nonexistent/mesh.glb", DefaultMeshInfoOptions()); err == nil {
		t.Fatal("expected error for missing file")
	}
	cube := minfoTestCubeMesh(math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1})
	built := minfoBuildScene([]minfoPartSpec{{obj: "c", mat: "m", mesh: cube}})
	if _, err := InspectMeshBuilt(built, MeshInfoOptions{MaxTriangles: -1}); err == nil {
		t.Fatal("expected error for negative MaxTriangles")
	}
	if _, err := InspectMeshBuilt(built, MeshInfoOptions{MaxVertices: -1}); err == nil {
		t.Fatal("expected error for negative MaxVertices")
	}
}
