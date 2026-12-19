package sceneperf

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeRemeshTestCube(half float32, omitTopFace bool, withColors bool) *scenemodel.Built {
	v := []math3d.Vec3{
		{X: -half, Y: -half, Z: -half}, // 0
		{X: +half, Y: -half, Z: -half}, // 1
		{X: +half, Y: +half, Z: -half}, // 2
		{X: -half, Y: +half, Z: -half}, // 3
		{X: -half, Y: -half, Z: +half}, // 4
		{X: +half, Y: -half, Z: +half}, // 5
		{X: +half, Y: +half, Z: +half}, // 6
		{X: -half, Y: +half, Z: +half}, // 7
	}
	idx := []uint32{
		// -Z
		0, 2, 1, 0, 3, 2,
		// +Z
		4, 5, 6, 4, 6, 7,
		// -X
		0, 4, 7, 0, 7, 3,
		// +X
		1, 2, 6, 1, 6, 5,
		// -Y
		0, 1, 5, 0, 5, 4,
	}
	if !omitTopFace {
		// +Y
		idx = append(idx, 3, 7, 6, 3, 6, 2)
	}
	normals := make([]math3d.Vec3, len(v))
	for i, p := range v {
		normals[i] = p.Norm()
	}
	m := render3d.Mesh{
		Positions: v,
		Normals:   normals,
		Indices:   idx,
	}
	part := scenemodel.Part{
		Mesh: m,
		Material: scenemodel.Material{
			BaseColor: math3d.Vec4{X: 0.7, Y: 0.5, Z: 0.3, W: 1},
			Roughness: 0.4,
		},
	}
	if withColors {
		cols := make([]math3d.Vec4, len(v))
		for i, p := range v {
			if p.X >= 0 {
				cols[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}
			} else {
				cols[i] = math3d.Vec4{X: 0, Y: 0, Z: 1, W: 1}
			}
		}
		part.VertexColors = cols
	}
	return sceneclothedit2.WrapSculptAsScene("cube", []scenemodel.Part{part}).Built
}

func makeRemeshTestSphere(radius float32, slicesN, stacksN int, offset math3d.Vec3, withColors bool) scenemodel.Part {
	var pos, nrm []math3d.Vec3
	var idx []uint32
	for st := 0; st <= stacksN; st++ {
		phi := math.Pi * float64(st) / float64(stacksN)
		y := math.Cos(phi)
		r := math.Sin(phi)
		for sl := 0; sl <= slicesN; sl++ {
			theta := 2 * math.Pi * float64(sl) / float64(slicesN)
			x := r * math.Cos(theta)
			z := r * math.Sin(theta)
			n := math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
			pos = append(pos, math3d.Vec3{
				X: offset.X + n.X*radius,
				Y: offset.Y + n.Y*radius,
				Z: offset.Z + n.Z*radius,
			})
			nrm = append(nrm, n)
		}
	}
	stride := uint32(slicesN + 1)
	for st := range stacksN {
		for sl := range slicesN {
			a := uint32(st)*stride + uint32(sl)
			b := a + 1
			c := a + stride
			d := c + 1
			if st > 0 {
				idx = append(idx, a, b, c)
			}
			if st < stacksN-1 {
				idx = append(idx, b, d, c)
			}
		}
	}
	part := scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: pos,
			Normals:   nrm,
			Indices:   idx,
		},
		Material: scenemodel.Material{
			BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1},
			Roughness: 0.5,
		},
	}
	if withColors {
		cols := make([]math3d.Vec4, len(pos))
		for i, p := range pos {
			if p.X >= offset.X {
				cols[i] = math3d.Vec4{X: 1, Y: 0.1, Z: 0.1, W: 1}
			} else {
				cols[i] = math3d.Vec4{X: 0.1, Y: 0.2, Z: 1, W: 1}
			}
		}
		part.VertexColors = cols
	}
	return part
}

func TestMeshRemeshCubeWatertightAndDeterministic(t *testing.T) {
	src := makeRemeshTestCube(0.5, false, false)

	sc1, rep1, err := RemeshBuilt(src, scenemesh.RemeshOptions{Resolution: 24, Smooth: 2})
	if err != nil {
		t.Fatalf("RemeshBuilt failed: %v", err)
	}
	if !rep1.Watertight {
		t.Fatalf("expected watertight mesh, got boundary=%d nonManifold=%d", rep1.BoundaryEdges, rep1.NonManifoldEdges)
	}
	if rep1.BeforeTriangles != 12 || rep1.BeforeVertices != 8 {
		t.Fatalf("unexpected before counts: verts=%d tris=%d", rep1.BeforeVertices, rep1.BeforeTriangles)
	}
	if rep1.Triangles < 100 || rep1.Vertices < 50 {
		t.Fatalf("unexpectedly coarse remesh: verts=%d tris=%d", rep1.Vertices, rep1.Triangles)
	}
	if rep1.VoxelSize <= 0 {
		t.Fatalf("expected positive voxel size, got %v", rep1.VoxelSize)
	}
	for a := range 3 {
		if math.Abs(rep1.Bounds.Min[a]-(-0.5)) > rep1.VoxelSize*1.5 {
			t.Errorf("axis %d min bound %v too far from -0.5 (voxel=%v)", a, rep1.Bounds.Min[a], rep1.VoxelSize)
		}
		if math.Abs(rep1.Bounds.Max[a]-0.5) > rep1.VoxelSize*1.5 {
			t.Errorf("axis %d max bound %v too far from 0.5 (voxel=%v)", a, rep1.Bounds.Max[a], rep1.VoxelSize)
		}
	}

	// Second run must be bit-identical.
	sc2, rep2, err := RemeshBuilt(src, scenemesh.RemeshOptions{Resolution: 24, Smooth: 2})
	if err != nil {
		t.Fatalf("second RemeshBuilt failed: %v", err)
	}
	m1 := sc1.Built.Drawables[0].Parts[0].Mesh
	m2 := sc2.Built.Drawables[0].Parts[0].Mesh
	if !slices.Equal(m1.Positions, m2.Positions) || !slices.Equal(m1.Indices, m2.Indices) {
		t.Fatalf("RemeshBuilt is not deterministic across runs")
	}
	if rep1.Triangles != rep2.Triangles || rep1.Vertices != rep2.Vertices {
		t.Fatalf("report mismatch between runs: %+v vs %+v", rep1, rep2)
	}
}

func TestMeshRemeshSharpCreases(t *testing.T) {
	src := makeRemeshTestCube(0.5, false, false)

	scSmooth, _, err := RemeshBuilt(src, scenemesh.RemeshOptions{Resolution: 24, Sharp: false, Smooth: 0})
	if err != nil {
		t.Fatalf("smooth remesh failed: %v", err)
	}
	scSharp, repSharp, err := RemeshBuilt(src, scenemesh.RemeshOptions{Resolution: 24, Sharp: true, Smooth: 0})
	if err != nil {
		t.Fatalf("sharp remesh failed: %v", err)
	}
	if !repSharp.Watertight {
		t.Fatalf("sharp remesh should be watertight when welded, got boundary=%d nonManifold=%d", repSharp.BoundaryEdges, repSharp.NonManifoldEdges)
	}
	if repSharp.FeatureVertices == 0 {
		t.Fatalf("expected sharp remesh on a cube to detect feature vertices, got 0")
	}

	// Measure max corner reach (distance from origin to farthest vertex; true cube corner is sqrt(3)*0.5 ≈ 0.866).
	maxReach := func(m render3d.Mesh) float64 {
		best := 0.0
		for _, p := range m.Positions {
			r := math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z))
			if r > best {
				best = r
			}
		}
		return best
	}
	smoothReach := maxReach(scSmooth.Built.Drawables[0].Parts[0].Mesh)
	sharpReach := maxReach(scSharp.Built.Drawables[0].Parts[0].Mesh)
	if sharpReach <= smoothReach {
		t.Errorf("expected sharp remesh to preserve corners better than smooth: sharpReach=%.4f <= smoothReach=%.4f", sharpReach, smoothReach)
	}
}

func TestMeshRemeshVoxelSize(t *testing.T) {
	src := makeRemeshTestCube(0.5, false, false) // 1.0m span
	_, rep, err := RemeshBuilt(src, scenemesh.RemeshOptions{VoxelSize: 0.05, Smooth: 0})
	if err != nil {
		t.Fatalf("RemeshBuilt with VoxelSize failed: %v", err)
	}
	if !rep.Watertight {
		t.Fatalf("expected watertight mesh")
	}
	if math.Abs(rep.VoxelSize-0.05) > 0.01 {
		t.Errorf("expected voxelSize ~0.05, got %v (res=%d)", rep.VoxelSize, rep.Resolution)
	}
}

func TestMeshRemeshOverlappingAndOpenMesh(t *testing.T) {
	// Overlapping two-sphere union -> single watertight surface.
	s1 := makeRemeshTestSphere(0.4, 16, 12, math3d.Vec3{X: -0.2}, false)
	s2 := makeRemeshTestSphere(0.4, 16, 12, math3d.Vec3{X: +0.2}, false)
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("pair")
	_ = root.AddChild(n)
	pairBuilt := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pair": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "pair",
			Parts:  []scenemodel.Part{s1, s2},
		}},
		Meshes:    2,
		Materials: 1,
	}

	_, repPair, err := RemeshBuilt(pairBuilt, scenemesh.RemeshOptions{Resolution: 24, Smooth: 1})
	if err != nil {
		t.Fatalf("overlapping spheres remesh failed: %v", err)
	}
	if !repPair.Watertight {
		t.Fatalf("overlapping spheres remesh not watertight: boundary=%d nonManifold=%d", repPair.BoundaryEdges, repPair.NonManifoldEdges)
	}

	// Open cube (missing top face) -> generalized winding number still closes it into a watertight mesh.
	openCube := makeRemeshTestCube(0.5, true, false)
	_, repOpen, err := RemeshBuilt(openCube, scenemesh.RemeshOptions{Resolution: 20, Smooth: 1})
	if err != nil {
		t.Fatalf("open cube remesh failed: %v", err)
	}
	if !repOpen.Watertight {
		t.Fatalf("open cube remesh not watertight: boundary=%d nonManifold=%d", repOpen.BoundaryEdges, repOpen.NonManifoldEdges)
	}
}

func TestMeshRemeshTargetTrisAndProjectDetailsAndUnwrapUV(t *testing.T) {
	spherePart := makeRemeshTestSphere(0.5, 24, 16, math3d.Vec3{}, true)
	src := sceneclothedit2.WrapSculptAsScene("colored_sphere", []scenemodel.Part{spherePart}).Built

	sc, rep, err := RemeshBuilt(src, scenemesh.RemeshOptions{
		Name:            "sphere_remesh",
		Resolution:      28,
		Smooth:          1,
		TargetTriangles: 300,
		ProjectDetails:  true,
		UnwrapUV:        true,
	})
	if err != nil {
		t.Fatalf("RemeshBuilt failed: %v", err)
	}
	if !rep.Watertight {
		t.Fatalf("expected watertight remesh, got boundary=%d nonManifold=%d", rep.BoundaryEdges, rep.NonManifoldEdges)
	}
	if rep.Triangles > 340 {
		t.Errorf("expected decimated triangles near 300, got %d", rep.Triangles)
	}
	if rep.UVCharts <= 0 {
		t.Errorf("expected UVCharts > 0 with UnwrapUV, got %d", rep.UVCharts)
	}
	if !slices.Contains(rep.ProjectedAttrs, "normals") || !slices.Contains(rep.ProjectedAttrs, "colors") {
		t.Errorf("expected projectedAttrs to include normals and colors, got %v", rep.ProjectedAttrs)
	}

	part := sc.Built.Drawables[0].Parts[0]
	if len(part.Mesh.UVs) != len(part.Mesh.Positions) {
		t.Errorf("expected UVs on every vertex: uvs=%d pos=%d", len(part.Mesh.UVs), len(part.Mesh.Positions))
	}
	if len(part.VertexColors) != len(part.Mesh.Positions) {
		t.Fatalf("expected vertex colors on every vertex: colors=%d pos=%d", len(part.VertexColors), len(part.Mesh.Positions))
	}

	// Verify projected colors preserve the +X red / -X blue split.
	var posXRed, negXBlue int
	for i, p := range part.Mesh.Positions {
		c := part.VertexColors[i]
		if p.X > 0.2 && c.X > 0.7 && c.Z < 0.3 {
			posXRed++
		}
		if p.X < -0.2 && c.Z > 0.7 && c.X < 0.3 {
			negXBlue++
		}
	}
	if posXRed == 0 || negXBlue == 0 {
		t.Errorf("projected vertex colors did not preserve +X red (%d) / -X blue (%d) hemispheres", posXRed, negXBlue)
	}
}

func TestMeshRemeshWindingBVHMatchesExact(t *testing.T) {
	part := makeRemeshTestSphere(0.5, 16, 12, math3d.Vec3{}, false)
	src := sceneclothedit2.WrapSculptAsScene("s", []scenemodel.Part{part}).Built
	tris, _, _, _, _, _ := scenemesh.CollectRemeshSource(src)
	bvh := scenecore8.NewSurfaceBVH(tris)
	wbvh := scenemesh.NewWindingBVH(bvh)

	// Build skinSurface for exact reference windingNumber.
	var surf scenelod.InternalSkinSurface
	for _, tri := range tris {
		base := int32(len(surf.Pos))
		surf.Pos = append(surf.Pos, tri[0], tri[1], tri[2])
		surf.Tris = append(surf.Tris, [3]int32{base, base + 1, base + 2})
	}

	probes := [][3]float64{
		{0, 0, 0},
		{0.2, -0.1, 0.15},
		{0.45, 0, 0},
		{0.55, 0, 0},
		{1.5, 0.3, -0.8},
		{-2.0, 2.0, 2.0},
	}
	for _, p := range probes {
		got := wbvh.Eval(p)
		want := scenelod.WindingNumber(p, surf)
		if math.Abs(got-want) > 0.02 {
			t.Errorf("windingBVH(%v) = %.5f, exact = %.5f (diff %.5f)", p, got, want, math.Abs(got-want))
		}
	}
}

func TestMeshRemeshValidation(t *testing.T) {
	src := makeRemeshTestCube(0.5, false, false)
	if _, _, err := RemeshBuilt(nil, scenemesh.RemeshOptions{}); err == nil {
		t.Error("expected error for nil source")
	}
	if _, _, err := RemeshBuilt(&scenemodel.Built{}, scenemesh.RemeshOptions{}); err == nil {
		t.Error("expected error for empty source")
	}
	if _, _, err := RemeshBuilt(src, scenemesh.RemeshOptions{Resolution: 4}); err == nil {
		t.Error("expected error for resolution below minimum")
	}
	if _, _, err := RemeshBuilt(src, scenemesh.RemeshOptions{VoxelSize: -0.1}); err == nil {
		t.Error("expected error for negative voxel-size")
	}
	if _, _, err := RemeshBuilt(src, scenemesh.RemeshOptions{Smooth: -1}); err == nil {
		t.Error("expected error for negative smooth")
	}
	if _, _, err := RemeshBuilt(src, scenemesh.RemeshOptions{TargetTriangles: -5}); err == nil {
		t.Error("expected error for negative target-tris")
	}
}
