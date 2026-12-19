package authormeshchair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mrmshTestBuildCube() *scenemodel.Built {
	type faceDef struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []faceDef{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: 0.5}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: -0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: -0.5}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -0.5, Y: 0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: -0.5, Y: -0.5, Z: 0.5}}},
	}
	uvQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	indices := make([]uint32, 0, 36)
	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
			uvs = append(uvs, uvQuad[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "cube",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "cube_mat",
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.4, Z: 0.2, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func mrmshTestBuildQuad(width, height float32, nx, ny int) *scenemodel.Built {
	if nx < 1 {
		nx = 1
	}
	if ny < 1 {
		ny = 1
	}
	positions := make([]math3d.Vec3, 0, (nx+1)*(ny+1))
	normals := make([]math3d.Vec3, 0, (nx+1)*(ny+1))
	uvs := make([]math3d.Vec2, 0, (nx+1)*(ny+1))
	for j := 0; j <= ny; j++ {
		v := float32(j) / float32(ny)
		y := (v - 0.5) * height
		for i := 0; i <= nx; i++ {
			u := float32(i) / float32(nx)
			x := (u - 0.5) * width
			positions = append(positions, math3d.Vec3{X: x, Y: y, Z: 0})
			normals = append(normals, math3d.Vec3{Z: 1})
			uvs = append(uvs, math3d.Vec2{X: u, Y: v})
		}
	}
	indices := make([]uint32, 0, nx*ny*6)
	stride := uint32(nx + 1)
	for j := 0; j < ny; j++ {
		for i := 0; i < nx; i++ {
			a := uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			indices = append(indices, a, b, d, a, d, c)
		}
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("quad")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"quad": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "quad",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "quad_mat",
							BaseColor: math3d.Vec4{X: 0.3, Y: 0.6, Z: 0.9, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func TestMeshRemeshCoarseCube(t *testing.T) {
	built := mrmshTestBuildCube()
	opts := DefaultMeshRemeshOptions()
	opts.TargetEdge = 0.35
	opts.Iterations = 3

	rep, err := RemeshMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("RemeshMeshBuilt: %v", err)
	}
	if rep.PrimitivesProcessed != 1 {
		t.Fatalf("PrimitivesProcessed = %d, want 1", rep.PrimitivesProcessed)
	}
	if rep.EdgesSplit <= 0 {
		t.Fatalf("expected EdgesSplit > 0, got %d", rep.EdgesSplit)
	}
	if rep.TrianglesAfter <= rep.TrianglesBefore {
		t.Fatalf("expected TrianglesAfter (%d) > TrianglesBefore (%d)", rep.TrianglesAfter, rep.TrianglesBefore)
	}
	if rep.MaxEdgeAfter >= 1.0 {
		t.Fatalf("expected MaxEdgeAfter < 1.0, got %v", rep.MaxEdgeAfter)
	}
	if rep.MeanEdgeAfter >= rep.MeanEdgeBefore {
		t.Fatalf("expected MeanEdgeAfter (%v) < MeanEdgeBefore (%v)", rep.MeanEdgeAfter, rep.MeanEdgeBefore)
	}
	// Bounding box of the 1x1x1 cube should be preserved closely.
	for axis := range 3 {
		if math.Abs(rep.BoundsMin[axis]-(-0.5)) > 0.05 {
			t.Fatalf("BoundsMin[%d] = %v, want ~ -0.5", axis, rep.BoundsMin[axis])
		}
		if math.Abs(rep.BoundsMax[axis]-0.5) > 0.05 {
			t.Fatalf("BoundsMax[%d] = %v, want ~ 0.5", axis, rep.BoundsMax[axis])
		}
	}
	mesh := &built.Drawables[0].Parts[0].Mesh
	if len(mesh.Normals) != len(mesh.Positions) {
		t.Fatalf("normals count %d != positions count %d", len(mesh.Normals), len(mesh.Positions))
	}
	if len(mesh.UVs) != len(mesh.Positions) {
		t.Fatalf("uvs count %d != positions count %d", len(mesh.UVs), len(mesh.Positions))
	}
}

func TestMeshRemeshAutoTargetEdge(t *testing.T) {
	built := mrmshTestBuildCube()
	opts := DefaultMeshRemeshOptions() // TargetEdge == 0 -> 0.5 * meanEdgeBefore

	rep, err := RemeshMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("RemeshMeshBuilt auto target: %v", err)
	}
	wantTarget := 0.5 * rep.MeanEdgeBefore
	if math.Abs(rep.TargetEdge-wantTarget) > 1e-9 {
		t.Fatalf("TargetEdge = %v, want 0.5 * MeanEdgeBefore (%v)", rep.TargetEdge, wantTarget)
	}
	if rep.EdgesSplit <= 0 || rep.TrianglesAfter <= rep.TrianglesBefore {
		t.Fatalf("expected auto target to split edges, got %+v", rep)
	}
}

func TestMeshRemeshSliverQuad(t *testing.T) {
	// Elongated 4.0 x 0.25 sliver quad.
	built := mrmshTestBuildQuad(4.0, 0.25, 1, 1)
	opts := DefaultMeshRemeshOptions()
	opts.TargetEdge = 0.4
	opts.Iterations = 4

	rep, err := RemeshMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("RemeshMeshBuilt sliver: %v", err)
	}
	if rep.EdgesSplit <= 0 {
		t.Fatalf("expected long sliver edges to split, got EdgesSplit=%d", rep.EdgesSplit)
	}
	if rep.MaxEdgeAfter >= 1.0 {
		t.Fatalf("expected sliver MaxEdgeAfter < 1.0, got %v", rep.MaxEdgeAfter)
	}
	if rep.TrianglesAfter <= 2 {
		t.Fatalf("expected sliver to subdivide into more triangles, got %d", rep.TrianglesAfter)
	}
}

func TestMeshRemeshPreserveBorders(t *testing.T) {
	// Open 2x2 quad subdivided into a 6x6 grid with short target edge and smoothing.
	built := mrmshTestBuildQuad(2.0, 2.0, 6, 6)
	opts := DefaultMeshRemeshOptions()
	opts.TargetEdge = 0.6
	opts.Iterations = 3
	opts.Smooth = 0.5
	opts.PreserveBorders = true

	rep, err := RemeshMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("RemeshMeshBuilt preserve borders: %v", err)
	}

	// Exact perimeter bounds must be preserved.
	if math.Abs(rep.BoundsMin[0]-(-1.0)) > 1e-5 || math.Abs(rep.BoundsMax[0]-1.0) > 1e-5 ||
		math.Abs(rep.BoundsMin[1]-(-1.0)) > 1e-5 || math.Abs(rep.BoundsMax[1]-1.0) > 1e-5 {
		t.Fatalf("border bounds shifted: min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
	}

	// Every open boundary vertex must lie strictly on the original square perimeter.
	mesh := &built.Drawables[0].Parts[0].Mesh
	edgeCnt := make(map[mrmshEdgeKey]int)
	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		tri := [3]int{int(mesh.Indices[i]), int(mesh.Indices[i+1]), int(mesh.Indices[i+2])}
		for k := range 3 {
			ek := mrmshMakeEdgeKey(tri[k], tri[(k+1)%3])
			edgeCnt[ek]++
		}
	}
	boundaryVerts := 0
	for ek, cnt := range edgeCnt {
		if cnt != 1 {
			continue
		}
		for _, vi := range []int{ek.A, ek.B} {
			boundaryVerts++
			p := mesh.Positions[vi]
			onX := math.Abs(math.Abs(float64(p.X))-1.0) < 1e-4
			onY := math.Abs(math.Abs(float64(p.Y))-1.0) < 1e-4
			if !onX && !onY {
				t.Fatalf("boundary vertex %d moved off perimeter: %+v", vi, p)
			}
			if math.Abs(float64(p.Z)) > 1e-4 {
				t.Fatalf("boundary vertex %d moved off Z=0 plane: %+v", vi, p)
			}
		}
	}
	if boundaryVerts == 0 {
		t.Fatal("expected open quad to retain boundary edges")
	}
}

func TestMeshRemeshShortEdgeCollapse(t *testing.T) {
	// Dense 10x10 grid on a 1x1 quad (edges ~0.1) remeshed with larger target edge 0.4.
	built := mrmshTestBuildQuad(1.0, 1.0, 10, 10)
	opts := DefaultMeshRemeshOptions()
	opts.TargetEdge = 0.4
	opts.Iterations = 3
	opts.PreserveBorders = true

	rep, err := RemeshMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("RemeshMeshBuilt collapse: %v", err)
	}
	if rep.EdgesCollapsed <= 0 {
		t.Fatalf("expected short interior edges to collapse, got EdgesCollapsed=%d", rep.EdgesCollapsed)
	}
	if rep.TrianglesAfter >= rep.TrianglesBefore {
		t.Fatalf("expected TrianglesAfter (%d) < TrianglesBefore (%d)", rep.TrianglesAfter, rep.TrianglesBefore)
	}
}

func TestMeshRemeshMaxTrianglesCap(t *testing.T) {
	built := mrmshTestBuildCube()
	opts := DefaultMeshRemeshOptions()
	opts.TargetEdge = 0.01 // would explode without cap
	opts.Iterations = 4
	opts.MaxTriangles = 120

	rep, err := RemeshMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("RemeshMeshBuilt cap: %v", err)
	}
	if rep.TrianglesAfter > opts.MaxTriangles {
		t.Fatalf("TrianglesAfter (%d) exceeded MaxTriangles (%d)", rep.TrianglesAfter, opts.MaxTriangles)
	}
	if rep.TrianglesAfter <= rep.TrianglesBefore {
		t.Fatalf("expected some splitting before hitting cap, got tris %d->%d", rep.TrianglesBefore, rep.TrianglesAfter)
	}
}

func TestMeshRemeshDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	cube := mrmshTestBuildCube()
	glb, _, err := sceneexportglb.ExportGLB(cube, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshRemeshOptions()
	opts.TargetEdge = 0.35
	opts.Iterations = 3

	rep1, err := RemeshMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("RemeshMeshGLB run 1: %v", err)
	}
	rep2, err := RemeshMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("RemeshMeshGLB run 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("RemeshMeshGLB output is not deterministic across runs")
	}
	if rep1.TrianglesAfter != rep2.TrianglesAfter || rep1.VerticesAfter != rep2.VerticesAfter || rep1.EdgesSplit != rep2.EdgesSplit {
		t.Fatalf("reports differ across runs: %+v vs %+v", rep1, rep2)
	}

	parsed, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(parsed.Meshes) != 1 || len(parsed.Materials) != 1 {
		t.Fatalf("expected 1 mesh and 1 material, got meshes=%d materials=%d", len(parsed.Meshes), len(parsed.Materials))
	}
	if parsed.Materials[0].Name != "cube_mat" {
		t.Fatalf("material name = %q, want cube_mat", parsed.Materials[0].Name)
	}
}

func TestMeshRemeshInvalidOptions(t *testing.T) {
	built := mrmshTestBuildCube()
	base := DefaultMeshRemeshOptions()

	if _, err := RemeshMeshBuilt(nil, base); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	cases := []struct {
		name string
		mod  func(*MeshRemeshOptions)
	}{
		{"negative_target", func(o *MeshRemeshOptions) { o.TargetEdge = -0.1 }},
		{"nan_target", func(o *MeshRemeshOptions) { o.TargetEdge = math.NaN() }},
		{"iters_zero", func(o *MeshRemeshOptions) { o.Iterations = 0 }},
		{"iters_high", func(o *MeshRemeshOptions) { o.Iterations = 13 }},
		{"smooth_neg", func(o *MeshRemeshOptions) { o.Smooth = -0.1 }},
		{"smooth_high", func(o *MeshRemeshOptions) { o.Smooth = 0.9 }},
		{"smooth_nan", func(o *MeshRemeshOptions) { o.Smooth = math.NaN() }},
		{"max_tris_low", func(o *MeshRemeshOptions) { o.MaxTriangles = 50 }},
		{"max_tris_high", func(o *MeshRemeshOptions) { o.MaxTriangles = 300000 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mod(&o)
			if _, err := RemeshMeshBuilt(built, o); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := RemeshMeshGLB("", "out.glb", base); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := RemeshMeshGLB("in.glb", "", base); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
