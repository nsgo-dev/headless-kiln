package scene

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func makeSharedCubeMesh(half float32) render3d.Mesh {
	pos := []math3d.Vec3{
		{X: -half, Y: -half, Z: -half}, // 0
		{X: half, Y: -half, Z: -half},  // 1
		{X: half, Y: half, Z: -half},   // 2
		{X: -half, Y: half, Z: -half},  // 3
		{X: -half, Y: -half, Z: half},  // 4
		{X: half, Y: -half, Z: half},   // 5
		{X: half, Y: half, Z: half},    // 6
		{X: -half, Y: half, Z: half},   // 7
	}
	idx := []uint32{
		// -Z
		0, 2, 1, 0, 3, 2,
		// +Z
		4, 5, 6, 4, 6, 7,
		// -Y
		0, 1, 5, 0, 5, 4,
		// +Y
		3, 7, 6, 3, 6, 2,
		// -X
		0, 4, 7, 0, 7, 3,
		// +X
		1, 2, 6, 1, 6, 5,
	}
	uvs := make([]math3d.Vec2, len(pos))
	for i, p := range pos {
		uvs[i] = math3d.Vec2{X: (p.X + half) / (2 * half), Y: (p.Y + half) / (2 * half)}
	}
	return render3d.Mesh{Positions: pos, UVs: uvs, Indices: idx}
}

func makeSplitCubeMesh(half float32) render3d.Mesh {
	shared := makeSharedCubeMesh(half)
	out := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, 24),
		Normals:   make([]math3d.Vec3, 0, 24),
		UVs:       make([]math3d.Vec2, 0, 24),
		Indices:   make([]uint32, 0, 36),
	}
	// 6 faces, 4 unique vertices each = 24 vertices.
	for f := range 6 {
		base := uint32(len(out.Positions))
		i0, i1, i2, i3 := shared.Indices[f*6], shared.Indices[f*6+1], shared.Indices[f*6+2], shared.Indices[f*6+4]
		// Actually read corners from the 2 triangles of each face.
		t0 := [3]uint32{shared.Indices[f*6], shared.Indices[f*6+1], shared.Indices[f*6+2]}
		t1 := [3]uint32{shared.Indices[f*6+3], shared.Indices[f*6+4], shared.Indices[f*6+5]}
		_ = i0
		_ = i1
		_ = i2
		_ = i3
		p0, p1, p2 := shared.Positions[t0[0]], shared.Positions[t0[1]], shared.Positions[t0[2]]
		fn := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
		local := map[uint32]uint32{}
		add := func(v uint32) uint32 {
			if lv, ok := local[v]; ok {
				return lv
			}
			lv := base + uint32(len(local))
			local[v] = lv
			out.Positions = append(out.Positions, shared.Positions[v])
			out.Normals = append(out.Normals, fn)
			out.UVs = append(out.UVs, shared.UVs[v])
			return lv
		}
		out.Indices = append(out.Indices, add(t0[0]), add(t0[1]), add(t0[2]))
		out.Indices = append(out.Indices, add(t1[0]), add(t1[1]), add(t1[2]))
	}
	return out
}

func makeQuadMesh(w, d float32) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: d},
			{X: w, Y: 0, Z: d},
			{X: w, Y: 0, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func wrapSinglePartBuilt(m render3d.Mesh, vc []math3d.Vec4, skin *scenemodel.PartSkin) *scenemodel.Built {
	node := scene3d.NewNode("test_mesh")
	d := &scenemodel.Drawable{
		Object: "test_mesh",
		Node:   node,
		Parts: []scenemodel.Part{
			{
				Mesh:         m,
				MeshID:       1,
				VertexColors: vc,
				Skin:         skin,
			},
		},
	}
	if skin != nil {
		joint := scene3d.NewNode("root")
		d.Skin = &scenemodel.Skin{
			Name:        "rig",
			Joints:      []*scene3d.Node{joint},
			InverseBind: []math3d.Mat4{math3d.Mat4Identity()},
		}
	}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Objects:   map[string]*scene3d.Node{"test_mesh": node},
	}
}

func TestWeightedNormalModes(t *testing.T) {
	// Two triangles meeting along edge (0,0,0)-(0,0,1):
	// Tri 0 is a huge horizontal face in XZ (+Y normal), area = 5.0.
	// Tri 1 is a tiny vertical bevel face in YZ (+X normal), area = 0.05.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},    // 0 (shared)
			{X: 0, Y: 0, Z: 1},    // 1 (shared)
			{X: -10, Y: 0, Z: 0},  // 2 (large face, normal +Y)
			{X: 0, Y: -0.1, Z: 0}, // 3 (small bevel, normal +X)
		},
		Indices: []uint32{
			0, 1, 2, // (0,0,1) x (-10,0,0) = (0, 10, 0) -> +Y, area = 5
			0, 3, 1, // (0,-0.1,0) x (0,0,1) = (-0.1, 0, 0) -> -X? Let's orient +X: 0,1,3 -> (0,0,1)x(0,-0.1,0) = (0.1,0,0) -> +X
		},
	}
	m.Indices = []uint32{0, 1, 2, 0, 1, 3}
	// Verify normals: tri0 (p1-p0)x(p2-p0) = (0,0,1)x(-10,0,0) = (0,-10,0)? Wait:
	// (0,0,1) x (-10,0,0) = (0*0-1*0, 1*(-10)-0*0, 0*0-0*(-10)) = (0, -10, 0).
	// Flip tri0 to (0, 2, 1) -> (-10,0,0) x (0,0,1) = (0, +10, 0) -> +Y!
	// Tri1 (0, 1, 3) -> (0,0,1) x (0,-0.1,0) = (+0.1, 0, 0) -> +X!
	m.Indices = []uint32{0, 2, 1, 0, 1, 3}

	areaMesh := weightedNormalsMesh(m, WeightedNormalArea)
	angleMesh := weightedNormalsMesh(m, WeightedNormalAngle)
	bothMesh := weightedNormalsMesh(m, WeightedNormalAreaAngle)

	// At vertex 0, both corners are 90 degrees, so angle mode gives ~45 deg (0.707, 0.707, 0).
	// Area mode weights by 5.0 vs 0.05 (100:1), so Y component must be > 0.99.
	if areaMesh.Normals[0].Y < 0.99 {
		t.Fatalf("area mode normal[0] = %v, want strongly biased toward +Y (>0.99)", areaMesh.Normals[0])
	}
	if math.Abs(float64(angleMesh.Normals[0].Y-angleMesh.Normals[0].X)) > 1e-4 {
		t.Fatalf("angle mode normal[0] = %v, want equal X and Y for 90-degree corners", angleMesh.Normals[0])
	}
	if bothMesh.Normals[0].Y <= angleMesh.Normals[0].Y {
		t.Fatalf("area-angle mode normal[0] = %v, want more +Y than angle-only %v", bothMesh.Normals[0], angleMesh.Normals[0])
	}

	// Determinism check.
	areaMesh2 := weightedNormalsMesh(m, WeightedNormalArea)
	for i := range areaMesh.Normals {
		if areaMesh.Normals[i] != areaMesh2.Normals[i] {
			t.Fatalf("weighted normals not deterministic at %d: %v vs %v", i, areaMesh.Normals[i], areaMesh2.Normals[i])
		}
	}
}

func TestEdgeSplitAnglesAndAttributes(t *testing.T) {
	cube := makeSharedCubeMesh(0.5)
	vc := make([]math3d.Vec4, len(cube.Positions))
	for i := range vc {
		vc[i] = math3d.Vec4{X: float32(i) / 8, Y: 0.5, Z: 0.25, W: 1}
	}
	skin := &scenemodel.PartSkin{
		Joints:  make([][4]uint16, len(cube.Positions)),
		Weights: make([]math3d.Vec4, len(cube.Positions)),
	}
	for i := range skin.Weights {
		skin.Weights[i] = math3d.Vec4{X: 1}
	}

	// 30 degrees splits all 90-degree cube edges: 8 corners * 3 faces = 24 vertices.
	split, outVC, outSkin := edgeSplitMesh(cube, 30, vertexExtras{Colors: vc}, skin)
	if len(split.Positions) != 24 {
		t.Fatalf("edge-split 30 on shared cube: got %d verts, want 24", len(split.Positions))
	}
	if len(split.Indices) != 36 {
		t.Fatalf("edge-split 30 indices: got %d, want 36", len(split.Indices))
	}
	if len(split.UVs) != 24 || len(outVC) != 24 || outSkin == nil || len(outSkin.Joints) != 24 {
		t.Fatalf("edge-split 30 attributes mismatch: uvs=%d vc=%d skin=%v", len(split.UVs), len(outVC), outSkin != nil)
	}
	// Every normal should be axis-aligned (±1 on one axis).
	for i, n := range split.Normals {
		ax := math.Abs(float64(n.X))
		ay := math.Abs(float64(n.Y))
		az := math.Abs(float64(n.Z))
		if max(ax, max(ay, az)) < 0.999 {
			t.Fatalf("edge-split 30 normal[%d] = %v, want axis-aligned face normal", i, n)
		}
	}

	// 100 degrees keeps all 90-degree edges smooth: stays 8 vertices.
	smooth, _, _ := edgeSplitMesh(cube, 100, vertexExtras{Colors: vc}, skin)
	if len(smooth.Positions) != 8 {
		t.Fatalf("edge-split 100 on shared cube: got %d verts, want 8", len(smooth.Positions))
	}
}

func TestWeldByDistanceAndDegenerates(t *testing.T) {
	splitCube := makeSplitCubeMesh(0.5)
	if len(splitCube.Positions) != 24 {
		t.Fatalf("expected 24 split cube vertices, got %d", len(splitCube.Positions))
	}
	welded, _, _ := weldMeshByDistance(splitCube, 0.001, vertexExtras{}, nil)
	if len(welded.Positions) != 8 {
		t.Fatalf("weld split cube: got %d verts, want 8", len(welded.Positions))
	}
	if len(welded.Indices) != 36 {
		t.Fatalf("weld split cube: got %d indices, want 36", len(welded.Indices))
	}

	// Degenerate triangle collapse: two vertices within 0.05 should drop the sliver triangle.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0.01, Y: 0, Z: 0}, // collapses to v0
		},
		Indices: []uint32{
			0, 1, 2, // kept
			0, 3, 2, // degenerate after weld -> dropped
		},
	}
	w2, _, _ := weldMeshByDistance(m, 0.05, vertexExtras{}, nil)
	if len(w2.Indices) != 3 {
		t.Fatalf("weld degenerate drop: got %d indices (%v), want 3", len(w2.Indices), w2.Indices)
	}
	if len(w2.Positions) != 3 {
		t.Fatalf("weld degenerate compact: got %d verts, want 3", len(w2.Positions))
	}
}

func TestSolidifyShellAndOffsets(t *testing.T) {
	quad := makeQuadMesh(1, 1)
	skin := &scenemodel.PartSkin{
		Joints:  make([][4]uint16, 4),
		Weights: []math3d.Vec4{{X: 1}, {X: 1}, {X: 1}, {X: 1}},
	}

	for _, tc := range []struct {
		name               string
		offset             float64
		wantMinY, wantMaxY float64
	}{
		{"inward", -1, -0.2, 0.0},
		{"centered", 0, -0.1, 0.1},
		{"outward", 1, 0.0, 0.2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, _, outSkin := solidifyMesh(quad, 0.2, tc.offset, vertexExtras{}, skin)
			// 2 outer + 2 inner + 4 boundary edges * 2 rim tris = 12 tris = 36 indices.
			if len(out.Indices) != 36 {
				t.Fatalf("solidify %s: got %d indices, want 36", tc.name, len(out.Indices))
			}
			if outSkin == nil || len(outSkin.Joints) != len(out.Positions) {
				t.Fatalf("solidify %s: skin length mismatch", tc.name)
			}
			minY, maxY := math.Inf(1), math.Inf(-1)
			for _, p := range out.Positions {
				minY = min(minY, float64(p.Y))
				maxY = max(maxY, float64(p.Y))
			}
			if math.Abs(minY-tc.wantMinY) > 1e-4 || math.Abs(maxY-tc.wantMaxY) > 1e-4 {
				t.Fatalf("solidify %s Y bounds = [%v, %v], want [%v, %v]", tc.name, minY, maxY, tc.wantMinY, tc.wantMaxY)
			}
		})
	}
}

func TestArrayLinearAndRadial(t *testing.T) {
	cube := makeSharedCubeMesh(0.5)
	// Linear array of 3 copies offset by (2, 0, 0).
	lin, _ := arrayMesh(cube, vertexExtras{}, 3, math3d.Vec3{X: 2}, "", 0)
	if len(lin.Positions) != 24 || len(lin.Indices) != 108 {
		t.Fatalf("linear array: got %d verts, %d indices; want 24, 108", len(lin.Positions), len(lin.Indices))
	}
	maxX := float32(-1e9)
	for _, p := range lin.Positions {
		if p.X > maxX {
			maxX = p.X
		}
	}
	if math.Abs(float64(maxX-4.5)) > 1e-4 {
		t.Fatalf("linear array maxX = %v, want 4.5", maxX)
	}

	// Radial array of 4 copies around Y by 90 degrees, starting from a quad offset at X=2..3.
	off := makeQuadMesh(1, 1)
	for i := range off.Positions {
		off.Positions[i].X += 2
	}
	rad, _ := arrayMesh(off, vertexExtras{}, 4, math3d.Vec3{}, "y", 90)
	if len(rad.Positions) != 16 || len(rad.Indices) != 24 {
		t.Fatalf("radial array: got %d verts, %d indices; want 16, 24", len(rad.Positions), len(rad.Indices))
	}
	minX, maxXR := float32(1e9), float32(-1e9)
	for _, p := range rad.Positions {
		minX = min(minX, p.X)
		maxXR = max(maxXR, p.X)
	}
	if math.Abs(float64(minX+3)) > 1e-4 || math.Abs(float64(maxXR-3)) > 1e-4 {
		t.Fatalf("radial array X span = [%v, %v], want [-3, 3]", minX, maxXR)
	}

	// Skinned array must be refused with *MeshModifierError.
	skin := &scenemodel.PartSkin{
		Joints:  make([][4]uint16, len(cube.Positions)),
		Weights: make([]math3d.Vec4, len(cube.Positions)),
	}
	for i := range skin.Weights {
		skin.Weights[i] = math3d.Vec4{X: 1}
	}
	built := wrapSinglePartBuilt(cube, nil, skin)
	_, err := ApplyMeshModifiers(built, MeshProcessOptions{
		Modifiers: MeshModifiersOptions{ArrayCount: 2, ArrayOffset: math3d.Vec3{X: 1}, ArrayOffsetSet: true},
	})
	if _, ok := errors.AsType[*MeshModifierError](err); !ok {
		t.Fatalf("array on skinned part: got err=%v, want *MeshModifierError", err)
	}
}

func TestDisplaceTypesAndDeterminism(t *testing.T) {
	// Subdivide a quad so interior vertices exist and vary across space.
	base := makeQuadMesh(2, 2)
	sub, err := base.Subdivide(2)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []DisplaceKind{DisplaceFBM, DisplaceVoronoi, DisplaceWave} {
		t.Run(string(kind), func(t *testing.T) {
			d1 := displaceMesh(sub, kind, 0.15, 1.5)
			d2 := displaceMesh(sub, kind, 0.15, 1.5)
			if len(d1.Positions) != len(sub.Positions) {
				t.Fatalf("displace %s changed vertex count", kind)
			}
			moved := 0
			for i, p := range d1.Positions {
				if p != d2.Positions[i] {
					t.Fatalf("displace %s not deterministic at %d", kind, i)
				}
				dy := math.Abs(float64(p.Y - sub.Positions[i].Y))
				if dy > 0.15+1e-4 {
					t.Fatalf("displace %s exceeded strength bound: dy=%v", kind, dy)
				}
				if dy > 1e-4 {
					moved++
				}
			}
			if moved == 0 {
				t.Fatalf("displace %s did not move any vertices", kind)
			}
		})
	}
}

func TestShrinkwrapProjectionAndOffset(t *testing.T) {
	// Target: flat horizontal plane at Y = 1.0 facing +Y.
	targetTris := [][3][3]float64{
		{{-5, 1, -5}, {-5, 1, 5}, {5, 1, 5}},
		{{-5, 1, -5}, {5, 1, 5}, {5, 1, -5}},
	}
	// Source: quad at Y = 3.0.
	src := makeQuadMesh(1, 1)
	for i := range src.Positions {
		src.Positions[i].Y = 3.0
	}

	built := wrapSinglePartBuilt(src, nil, nil)
	if _, err := ApplyMeshModifiers(built, MeshProcessOptions{
		Modifiers: MeshModifiersOptions{
			ShrinkwrapTris:   targetTris,
			ShrinkwrapOffset: 0.05,
		},
	}); err != nil {
		t.Fatal(err)
	}
	for i, p := range built.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(p.Y-1.05)) > 1e-4 {
			t.Fatalf("shrinkwrap vert[%d].Y = %v, want 1.05", i, p.Y)
		}
	}

	// Also test loading target from an STL file on disk.
	stlPath := filepath.Join(t.TempDir(), "plane.stl")
	// Note: STL loader converts mm -> m (x0.001) and Z-up -> Y-up; write a simple flat plane.
	stl := fmt.Sprintf(`solid plane
 facet normal 0 0 1
  outer loop
   vertex -5000 -5000 1000
   vertex 5000 -5000 1000
   vertex 5000 5000 1000
  endloop
 endfacet
 facet normal 0 0 1
  outer loop
   vertex -5000 -5000 1000
   vertex 5000 5000 1000
   vertex -5000 5000 1000
  endloop
 endfacet
endsolid plane
`)
	if err := os.WriteFile(stlPath, []byte(stl), 0o644); err != nil {
		t.Fatal(err)
	}
	built2 := wrapSinglePartBuilt(src, nil, nil)
	if _, err := ApplyMeshModifiers(built2, MeshProcessOptions{
		Modifiers: MeshModifiersOptions{ShrinkwrapTarget: stlPath},
	}); err != nil {
		t.Fatal(err)
	}
	for i, p := range built2.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(p.Y-1.0)) > 1e-3 {
			t.Fatalf("shrinkwrap from STL vert[%d].Y = %v, want 1.0", i, p.Y)
		}
	}
}

func TestApplyMeshModifiersCombinedPipeline(t *testing.T) {
	// Start with a split-vertex open quad (6 unshared vertices, 2 tris), weld -> solidify -> edge-split -> weighted-normal.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0},
		},
	}
	built := wrapSinglePartBuilt(m, nil, nil)
	rep, err := ApplyMeshModifiers(built, MeshProcessOptions{
		Modifiers: MeshModifiersOptions{
			WeldDistance:       0.001,
			SolidifyThickness:  0.1,
			SolidifyOffset:     -1,
			EdgeSplit:          true,
			EdgeSplitAngle:     30,
			WeightedNormal:     true,
			WeightedNormalMode: WeightedNormalAreaAngle,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeforeTriangles != 2 || rep.AfterTriangles != 12 {
		t.Fatalf("combined pipeline tris: before=%d after=%d, want 2 -> 12", rep.BeforeTriangles, rep.AfterTriangles)
	}
	out := built.Drawables[0].Parts[0].Mesh
	if len(out.Normals) != len(out.Positions) || len(out.Positions) == 0 {
		t.Fatalf("combined pipeline normals missing: pos=%d norm=%d", len(out.Positions), len(out.Normals))
	}
}
