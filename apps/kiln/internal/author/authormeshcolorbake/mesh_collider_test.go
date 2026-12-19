package authormeshcolorbake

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

func mcolMakeBoxBuilt(minX, minY, minZ, maxX, maxY, maxZ float32) *scenemodel.Built {
	positions := []math3d.Vec3{
		{X: minX, Y: minY, Z: minZ},
		{X: maxX, Y: minY, Z: minZ},
		{X: maxX, Y: maxY, Z: minZ},
		{X: minX, Y: maxY, Z: minZ},
		{X: minX, Y: minY, Z: maxZ},
		{X: maxX, Y: minY, Z: maxZ},
		{X: maxX, Y: maxY, Z: maxZ},
		{X: minX, Y: maxY, Z: maxZ},
	}
	indices := []uint32{
		4, 5, 6, 4, 6, 7,
		1, 0, 3, 1, 3, 2,
		5, 1, 2, 5, 2, 6,
		0, 4, 7, 0, 7, 3,
		7, 6, 2, 7, 2, 3,
		0, 1, 5, 0, 5, 4,
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("box")
	_ = root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "box",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Indices:   indices,
				},
				MeshID:     0,
				MaterialID: 0,
				Material:   scenemodel.Material{Name: "mat"},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func mcolMakeLShapeBuilt() (*scenemodel.Built, [][3]float64) {
	// Concave L-shape made of two boxes: [0,2]x[0,1]x[0,1] and [0,1]x[1,3]x[0,1],
	// plus an interior point at (0.5, 0.5, 0.5) to verify internal vertices are excluded.
	b1 := mcolMakeBoxBuilt(0, 0, 0, 2, 1, 1)
	b2 := mcolMakeBoxBuilt(0, 1, 0, 1, 3, 1)
	p1 := b1.Drawables[0].Parts[0]
	p2 := b2.Drawables[0].Parts[0]
	// Add an interior triangle inside the L-shape.
	p1.Mesh.Positions = append(p1.Mesh.Positions,
		math3d.Vec3{X: 0.4, Y: 0.4, Z: 0.4},
		math3d.Vec3{X: 0.6, Y: 0.4, Z: 0.5},
		math3d.Vec3{X: 0.5, Y: 0.6, Z: 0.5},
	)
	base := uint32(len(p1.Mesh.Positions) - 3)
	p1.Mesh.Indices = append(p1.Mesh.Indices, base, base+1, base+2)

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lshape")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lshape": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lshape",
			Parts:  []scenemodel.Part{p1, p2},
		}},
		Meshes:    2,
		Materials: 2,
	}
	var pts [][3]float64
	for _, p := range built.Drawables[0].Parts {
		for _, v := range p.Mesh.Positions {
			pts = append(pts, [3]float64{float64(v.X), float64(v.Y), float64(v.Z)})
		}
	}
	return built, pts
}

func mcolMakeNoisyCloudBuilt(n int) (*scenemodel.Built, [][3]float64) {
	// Deterministic LCG point cloud inside an ellipsoid.
	state := uint64(0x123456789abcdef)
	nextF := func() float64 {
		state = state*6364136223846793005 + 1442695040888963407
		return float64(state>>33)/float64(1<<31)*2.0 - 1.0
	}
	positions := make([]math3d.Vec3, 0, n)
	pts := make([][3]float64, 0, n)
	for range n {
		x := 1.5*nextF() + 0.3
		y := 2.2*nextF() - 0.5
		z := 0.9*nextF() + 1.1
		positions = append(positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
		pts = append(pts, [3]float64{float64(float32(x)), float64(float32(y)), float64(float32(z))})
	}
	indices := make([]uint32, 0, (n/3)*3)
	for i := 0; i+2 < n; i += 3 {
		indices = append(indices, uint32(i), uint32(i+1), uint32(i+2))
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cloud")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cloud": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cloud",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Indices:   indices,
				},
				MeshID:     0,
				MaterialID: 0,
				Material:   scenemodel.Material{Name: "cloud_mat"},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return built, pts
}

func mcolAssertConvexHullWatertightAndContains(t *testing.T, m *render3d.Mesh, inputPts [][3]float64, tol float64) {
	t.Helper()
	if len(m.Positions) < 4 || len(m.Indices) < 12 || len(m.Indices)%3 != 0 {
		t.Fatalf("invalid hull mesh: verts=%d indices=%d", len(m.Positions), len(m.Indices))
	}

	// Verify topological watertightness (every directed edge has an opposite directed edge, count == 1).
	dirEdges := make(map[[2]uint32]int, len(m.Indices))
	for i := 0; i < len(m.Indices); i += 3 {
		a, b, c := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		dirEdges[[2]uint32{a, b}]++
		dirEdges[[2]uint32{b, c}]++
		dirEdges[[2]uint32{c, a}]++
	}
	for e, cnt := range dirEdges {
		if cnt != 1 {
			t.Fatalf("non-manifold edge %v appears %d times", e, cnt)
		}
		opp := [2]uint32{e[1], e[0]}
		if dirEdges[opp] != 1 {
			t.Fatalf("open boundary edge %v missing opposite edge %v", e, opp)
		}
	}
	// Euler characteristic V - E + F = 2 for closed convex genus-0 polyhedron.
	V := len(m.Positions)
	E := len(dirEdges) / 2
	F := len(m.Indices) / 3
	if V-E+F != 2 {
		t.Fatalf("Euler characteristic V-E+F = %d-%d+%d = %d, want 2", V, E, F, V-E+F)
	}

	// Verify strictly outward face normals and 100% containment of all input vertices.
	for i := 0; i < len(m.Indices); i += 3 {
		p0 := m.Positions[m.Indices[i]]
		p1 := m.Positions[m.Indices[i+1]]
		p2 := m.Positions[m.Indices[i+2]]
		v0 := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
		v1 := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
		v2 := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
		n := mcolNormalize(mcolCross(mcolSub(v1, v0), mcolSub(v2, v0)))

		// Every input point must lie on or behind the face plane.
		for pi, p := range inputPts {
			signed := mcolDot(n, mcolSub(p, v0))
			if signed > tol {
				t.Fatalf("face %d violates containment for input point %d: dot(n, p-v0)=%g > %g", i/3, pi, signed, tol)
			}
		}
		// Every hull vertex must also lie on or behind every face plane (strict convexity).
		for vi, hv := range m.Positions {
			p := [3]float64{float64(hv.X), float64(hv.Y), float64(hv.Z)}
			signed := mcolDot(n, mcolSub(p, v0))
			if signed > tol {
				t.Fatalf("face %d violates convexity for hull vertex %d: dot(n, p-v0)=%g > %g", i/3, vi, signed, tol)
			}
		}
	}

	// Verify unit normals.
	if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
		t.Fatalf("attribute length mismatch: pos=%d norm=%d uv=%d", len(m.Positions), len(m.Normals), len(m.UVs))
	}
	for i, n := range m.Normals {
		ln := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(ln-1.0) > 1e-3 {
			t.Fatalf("vertex %d normal length = %g, want 1", i, ln)
		}
	}
}

func TestMeshColliderHullLShapeAndCloud(t *testing.T) {
	// L-shape convex hull: should exclude interior vertices and bridge the concave notch.
	built, pts := mcolMakeLShapeBuilt()
	opts := DefaultMeshColliderOptions()
	opts.Shape = "hull"
	rep, err := ColliderMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("ColliderMeshBuilt(hull, L-shape) failed: %v", err)
	}
	if rep.Shape != "hull" {
		t.Fatalf("Shape = %q, want hull", rep.Shape)
	}
	if rep.Volume <= 0 {
		t.Fatalf("Volume = %g, want > 0", rep.Volume)
	}
	// L-shape outer hull has 10 extreme corners (excludes the 2 concave inner corners and 3 interior points).
	if rep.VerticesAfter != 10 {
		t.Fatalf("L-shape hull VerticesAfter = %d, want 10", rep.VerticesAfter)
	}
	m := &built.Drawables[0].Parts[0].Mesh
	mcolAssertConvexHullWatertightAndContains(t, m, pts, 1e-4)

	// Noisy 3D point cloud (200 points).
	cloud, cloudPts := mcolMakeNoisyCloudBuilt(200)
	repCloud, err := ColliderMeshBuilt(cloud, opts)
	if err != nil {
		t.Fatalf("ColliderMeshBuilt(hull, cloud) failed: %v", err)
	}
	if repCloud.VerticesAfter >= repCloud.VerticesBefore {
		t.Fatalf("expected hull to discard interior cloud points: before=%d after=%d", repCloud.VerticesBefore, repCloud.VerticesAfter)
	}
	if repCloud.Volume <= 0 {
		t.Fatalf("cloud hull Volume = %g, want > 0", repCloud.Volume)
	}
	mcolAssertConvexHullWatertightAndContains(t, &cloud.Drawables[0].Parts[0].Mesh, cloudPts, 1e-4)

	// Hull with positive margin should inflate and strictly contain all original points with clearance.
	cloudMargin, cloudPts2 := mcolMakeNoisyCloudBuilt(120)
	optsMargin := DefaultMeshColliderOptions()
	optsMargin.Shape = "hull"
	optsMargin.Margin = 0.15
	repMargin, err := ColliderMeshBuilt(cloudMargin, optsMargin)
	if err != nil {
		t.Fatalf("ColliderMeshBuilt(hull, margin) failed: %v", err)
	}
	if repMargin.Margin != 0.15 {
		t.Fatalf("Margin = %g, want 0.15", repMargin.Margin)
	}
	mcolAssertConvexHullWatertightAndContains(t, &cloudMargin.Drawables[0].Parts[0].Mesh, cloudPts2, 1e-4)
}

func TestMeshColliderHullCoplanarFallbackToBox(t *testing.T) {
	// Flat quad in XZ plane (coplanar -> hull falls back to box).
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("quad")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"quad": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "quad",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: []math3d.Vec3{
						{X: 0, Y: 0, Z: 0},
						{X: 2, Y: 0, Z: 0},
						{X: 2, Y: 0, Z: 2},
						{X: 0, Y: 0, Z: 2},
					},
					Indices: []uint32{0, 1, 2, 0, 2, 3},
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}

	opts := DefaultMeshColliderOptions()
	opts.Shape = "hull"
	rep, err := ColliderMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("coplanar hull fallback failed: %v", err)
	}
	if rep.Shape != "box" || rep.TrianglesAfter != 12 || rep.VerticesAfter != 24 {
		t.Fatalf("unexpected coplanar fallback report: %+v", rep)
	}
	if rep.Volume <= 0 {
		t.Fatalf("fallback box Volume = %g, want > 0", rep.Volume)
	}
}

func TestMeshColliderBoxExactAndMargin(t *testing.T) {
	built := mcolMakeBoxBuilt(0, 0, 0, 2, 3, 4)
	opts := DefaultMeshColliderOptions()
	opts.Shape = "box"
	opts.Margin = 0.5

	rep, err := ColliderMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("ColliderMeshBuilt(box) failed: %v", err)
	}
	if rep.Shape != "box" || rep.TrianglesAfter != 12 || rep.VerticesAfter != 24 {
		t.Fatalf("unexpected box topology: %+v", rep)
	}
	// Expanded box: [-0.5, 2.5] x [-0.5, 3.5] x [-0.5, 4.5] => 3 * 4 * 5 = 60.
	if math.Abs(rep.Volume-60.0) > 1e-4 {
		t.Fatalf("Volume = %g, want 60", rep.Volume)
	}
	wantMin := [3]float64{-0.5, -0.5, -0.5}
	wantMax := [3]float64{2.5, 3.5, 4.5}
	for a := range 3 {
		if math.Abs(rep.BoundsMin[a]-wantMin[a]) > 1e-5 || math.Abs(rep.BoundsMax[a]-wantMax[a]) > 1e-5 {
			t.Fatalf("bounds axis %d = [%g, %g], want [%g, %g]", a, rep.BoundsMin[a], rep.BoundsMax[a], wantMin[a], wantMax[a])
		}
	}
}

func TestMeshColliderSphereContainsAllVertices(t *testing.T) {
	built, pts := mcolMakeNoisyCloudBuilt(150)
	opts := DefaultMeshColliderOptions()
	opts.Shape = "sphere"
	opts.Segments = 20
	opts.Margin = 0.1

	rep, err := ColliderMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("ColliderMeshBuilt(sphere) failed: %v", err)
	}
	if rep.Shape != "sphere" || rep.Volume <= 0 || rep.Radius <= 0 {
		t.Fatalf("unexpected sphere report: %+v", rep)
	}
	for i, p := range pts {
		d := math.Sqrt(mcolDist2(p, rep.Center))
		if d > rep.Radius-opts.Margin+1e-4 {
			t.Fatalf("input point %d at dist %g exceeds inner sphere radius %g", i, d, rep.Radius-opts.Margin)
		}
	}
}

func TestMeshColliderCapsuleAndCylinderAxes(t *testing.T) {
	for _, axis := range []string{"x", "y", "z"} {
		// Capsule test.
		builtCap, ptsCap := mcolMakeNoisyCloudBuilt(100)
		optsCap := DefaultMeshColliderOptions()
		optsCap.Shape = "capsule"
		optsCap.Axis = axis
		optsCap.Segments = 16
		optsCap.Margin = 0.05
		repCap, err := ColliderMeshBuilt(builtCap, optsCap)
		if err != nil {
			t.Fatalf("capsule axis=%s failed: %v", axis, err)
		}
		if repCap.Shape != "capsule" || repCap.Volume <= 0 || repCap.Radius <= 0 || repCap.Height <= 0 {
			t.Fatalf("unexpected capsule report (axis=%s): %+v", axis, repCap)
		}
		_, _, _, uIdx, vIdx, aIdx := mcolAxisFrame(axis)
		halfSpine := max(0.0, 0.5*repCap.Height-repCap.Radius)
		for i, p := range ptsCap {
			du := p[uIdx] - repCap.Center[uIdx]
			dv := p[vIdx] - repCap.Center[vIdx]
			da := p[aIdx] - repCap.Center[aIdx]
			clamped := mcolClamp64(da, -halfSpine, halfSpine)
			dd := da - clamped
			dist := math.Sqrt(du*du + dv*dv + dd*dd)
			if dist > repCap.Radius+1e-4 {
				t.Fatalf("capsule axis=%s point %d dist=%g > radius=%g", axis, i, dist, repCap.Radius)
			}
		}

		// Cylinder test.
		builtCyl, ptsCyl := mcolMakeNoisyCloudBuilt(100)
		optsCyl := DefaultMeshColliderOptions()
		optsCyl.Shape = "cylinder"
		optsCyl.Axis = axis
		optsCyl.Segments = 18
		optsCyl.Margin = 0.05
		repCyl, err := ColliderMeshBuilt(builtCyl, optsCyl)
		if err != nil {
			t.Fatalf("cylinder axis=%s failed: %v", axis, err)
		}
		if repCyl.Shape != "cylinder" || repCyl.TrianglesAfter != 4*optsCyl.Segments || repCyl.Volume <= 0 {
			t.Fatalf("unexpected cylinder report (axis=%s): %+v", axis, repCyl)
		}
		for i, p := range ptsCyl {
			du := p[uIdx] - repCyl.Center[uIdx]
			dv := p[vIdx] - repCyl.Center[vIdx]
			da := math.Abs(p[aIdx] - repCyl.Center[aIdx])
			rad := math.Sqrt(du*du + dv*dv)
			if rad > repCyl.Radius+1e-4 || da > 0.5*repCyl.Height+1e-4 {
				t.Fatalf("cylinder axis=%s point %d outside: rad=%g (max %g), da=%g (max %g)",
					axis, i, rad, repCyl.Radius, da, 0.5*repCyl.Height)
			}
		}
	}
}

func TestMeshColliderGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	built, _ := mcolMakeLShapeBuilt()
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshColliderOptions()
	opts.Shape = "hull"
	opts.Margin = 0.02
	opts.Name = "UCX_lshape"

	rep1, err := ColliderMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("ColliderMeshGLB #1 failed: %v", err)
	}
	rep2, err := ColliderMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("ColliderMeshGLB #2 failed: %v", err)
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
		t.Fatalf("ColliderMeshGLB output is not byte-deterministic")
	}
	if rep1.TrianglesAfter != rep2.TrianglesAfter || rep1.VerticesAfter != rep2.VerticesAfter {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	foundName := false
	for _, n := range doc.Nodes {
		if n.Name == "UCX_lshape" {
			foundName = true
			break
		}
	}
	if !foundName {
		t.Fatalf("exported GLB missing expected node name UCX_lshape")
	}
}

func TestMeshColliderInvalidOptions(t *testing.T) {
	built := mcolMakeBoxBuilt(0, 0, 0, 1, 1, 1)

	if _, err := ColliderMeshBuilt(nil, DefaultMeshColliderOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
	if _, err := ColliderMeshBuilt(&scenemodel.Built{}, DefaultMeshColliderOptions()); err == nil {
		t.Fatalf("expected error for empty scene")
	}

	bad := []func(*MeshColliderOptions){
		func(o *MeshColliderOptions) { o.Shape = "pyramid" },
		func(o *MeshColliderOptions) { o.Margin = -0.1 },
		func(o *MeshColliderOptions) { o.Margin = math.NaN() },
		func(o *MeshColliderOptions) { o.Margin = math.Inf(1) },
		func(o *MeshColliderOptions) { o.Segments = 5 },
		func(o *MeshColliderOptions) { o.Segments = 65 },
		func(o *MeshColliderOptions) { o.Axis = "w" },
	}
	for i, mutate := range bad {
		opts := DefaultMeshColliderOptions()
		mutate(&opts)
		if _, err := ColliderMeshBuilt(built, opts); err == nil {
			t.Fatalf("case %d: expected validation error for %+v", i, opts)
		}
	}

	if _, err := ColliderMeshGLB("", "out.glb", DefaultMeshColliderOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := ColliderMeshGLB("in.glb", "", DefaultMeshColliderOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
