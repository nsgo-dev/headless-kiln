package authornormal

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

func msclTestBoxMesh(minP, maxP math3d.Vec3) render3d.Mesh {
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
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	m := render3d.Mesh{}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	_ = m.GenerateTangents()
	return m
}

func msclTestBuiltBox(minP, maxP math3d.Vec3, withSkin, withLOD bool) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prop")
	root.AddChild(node)

	mesh := msclTestBoxMesh(minP, maxP)
	n := len(mesh.Positions)
	vcols := make([]math3d.Vec4, n)
	for i := range n {
		vcols[i] = math3d.Vec4{X: 0.25, Y: 0.5, Z: 0.75, W: 1}
	}
	mesh.LinearColors = append([]math3d.Vec4(nil), vcols...)

	var skin *scenemodel.PartSkin
	if withSkin {
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i := range n {
			joints[i] = [4]uint16{0, 1, 0, 0}
			weights[i] = math3d.Vec4{X: 0.7, Y: 0.3, Z: 0, W: 0}
		}
		skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}
	}

	var lods []scenemodel.PartLOD
	if withLOD {
		lods = []scenemodel.PartLOD{{Mesh: msclTestBoxMesh(minP, maxP)}}
	}

	d := &scenemodel.Drawable{
		Node:   node,
		Object: "prop",
		Parts: []scenemodel.Part{
			{
				Mesh:         mesh,
				VertexColors: vcols,
				LODs:         lods,
				MeshID:       0,
				MaterialID:   0,
				Material: scenemodel.Material{
					Name:      "steel",
					BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.75, W: 1},
					Metallic:  0.8,
					Roughness: 0.3,
				},
				Skin: skin,
			},
		},
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
}

func msclAssertVec3Near(t *testing.T, label string, got, want [3]float64, tol float64) {
	t.Helper()
	for i := range 3 {
		if math.Abs(got[i]-want[i]) > tol {
			t.Fatalf("%s[%d] = %.6f, want %.6f (got=%v want=%v)", label, i, got[i], want[i], got, want)
		}
	}
}

func TestMeshScaleParseAndUnits(t *testing.T) {
	units := MeshScaleUnits()
	if len(units) != 7 {
		t.Fatalf("MeshScaleUnits() len = %d, want 7", len(units))
	}
	for _, u := range units {
		got, err := ParseMeshScaleUnit("  " + string(u) + " ")
		if err != nil || got != u {
			t.Fatalf("ParseMeshScaleUnit(%q) = (%q, %v), want (%q, nil)", u, got, err, u)
		}
	}
	if got, err := ParseMeshScaleUnit("CM-TO-M"); err != nil || got != MeshScaleUnitCMToM {
		t.Fatalf("ParseMeshScaleUnit uppercase failed: (%q, %v)", got, err)
	}
	if _, err := ParseMeshScaleUnit(""); err == nil {
		t.Fatalf("expected error for empty unit")
	}
	if _, err := ParseMeshScaleUnit("km-to-m"); err == nil {
		t.Fatalf("expected error for unknown unit")
	}

	pivots := MeshScalePivots()
	if len(pivots) != 3 {
		t.Fatalf("MeshScalePivots() len = %d, want 3", len(pivots))
	}
	for _, p := range pivots {
		got, err := ParseMeshScalePivot(" " + string(p) + " ")
		if err != nil || got != p {
			t.Fatalf("ParseMeshScalePivot(%q) = (%q, %v), want (%q, nil)", p, got, err, p)
		}
	}
	if _, err := ParseMeshScalePivot("top-center"); err == nil {
		t.Fatalf("expected error for unknown pivot")
	}
}

func TestMeshScaleUnitConversions(t *testing.T) {
	cases := []struct {
		unit   MeshScaleUnit
		factor float64
	}{
		{MeshScaleUnitNone, 1.0},
		{MeshScaleUnitCMToM, 0.01},
		{MeshScaleUnitMMToM, 0.001},
		{MeshScaleUnitInchToM, 0.0254},
		{MeshScaleUnitFtToM, 0.3048},
		{MeshScaleUnitMToCM, 100.0},
		{MeshScaleUnitMToMM, 1000.0},
	}

	for _, tc := range cases {
		t.Run(string(tc.unit), func(t *testing.T) {
			built := msclTestBuiltBox(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 2, Z: 3}, false, false)
			opts := DefaultMeshScaleOptions()
			opts.Unit = tc.unit
			rep, err := ScaleMeshBuilt(built, opts)
			if err != nil {
				t.Fatalf("ScaleMeshBuilt(%s): %v", tc.unit, err)
			}
			if rep.Unit != tc.unit || rep.Vertices != 24 || rep.Triangles != 12 || rep.Primitives != 1 || rep.WindingFlipped {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			msclAssertVec3Near(t, "AppliedScale", rep.AppliedScale, [3]float64{tc.factor, tc.factor, tc.factor}, 1e-9)
			msclAssertVec3Near(t, "BoundsAfter.Min", rep.BoundsAfter[0], [3]float64{0, 0, 0}, 1e-4*math.Max(1, tc.factor))
			msclAssertVec3Near(t, "BoundsAfter.Max", rep.BoundsAfter[1], [3]float64{tc.factor, 2 * tc.factor, 3 * tc.factor}, 1e-4*math.Max(1, tc.factor))
		})
	}
}

func TestMeshScalePivotsAndOverrides(t *testing.T) {
	// Box spanning X:[2, 4], Y:[1, 5], Z:[-3, -1].
	// Center = (3, 3, -2), bottom-center = (3, 1, -2).
	minP := math3d.Vec3{X: 2, Y: 1, Z: -3}
	maxP := math3d.Vec3{X: 4, Y: 5, Z: -1}

	cases := []struct {
		name      string
		opts      MeshScaleOptions
		wantPivot [3]float64
		wantScale [3]float64
		wantMin   [3]float64
		wantMax   [3]float64
	}{
		{
			name: "origin-uniform",
			opts: MeshScaleOptions{
				Unit:  MeshScaleUnitNone,
				Pivot: MeshScalePivotOrigin,
				Scale: 2.0,
			},
			wantPivot: [3]float64{0, 0, 0},
			wantScale: [3]float64{2, 2, 2},
			wantMin:   [3]float64{4, 2, -6},
			wantMax:   [3]float64{8, 10, -2},
		},
		{
			name: "center-non-uniform",
			opts: MeshScaleOptions{
				Unit:  MeshScaleUnitNone,
				Pivot: MeshScalePivotCenter,
				Scale: 2.0,
				SX:    0.5,
				HasSX: true,
				SZ:    3.0,
				HasSZ: true,
			},
			wantPivot: [3]float64{3, 3, -2},
			wantScale: [3]float64{0.5, 2, 3},
			wantMin:   [3]float64{2.5, -1, -5},
			wantMax:   [3]float64{3.5, 7, 1},
		},
		{
			name: "bottom-center-with-unit",
			opts: MeshScaleOptions{
				Unit:  MeshScaleUnitCMToM,
				Pivot: MeshScalePivotBottomCenter,
				Scale: 100.0,
				SY:    50.0,
				HasSY: true,
			},
			// Effective scale: (1.0, 0.5, 1.0) around (3, 1, -2).
			wantPivot: [3]float64{3, 1, -2},
			wantScale: [3]float64{1, 0.5, 1},
			wantMin:   [3]float64{2, 1, -3},
			wantMax:   [3]float64{4, 3, -1},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			built := msclTestBuiltBox(minP, maxP, false, false)
			rep, err := ScaleMeshBuilt(built, tc.opts)
			if err != nil {
				t.Fatalf("ScaleMeshBuilt(%s): %v", tc.name, err)
			}
			msclAssertVec3Near(t, "PivotPoint", rep.PivotPoint, tc.wantPivot, 1e-5)
			msclAssertVec3Near(t, "AppliedScale", rep.AppliedScale, tc.wantScale, 1e-9)
			msclAssertVec3Near(t, "BoundsAfter.Min", rep.BoundsAfter[0], tc.wantMin, 1e-5)
			msclAssertVec3Near(t, "BoundsAfter.Max", rep.BoundsAfter[1], tc.wantMax, 1e-5)
		})
	}
}

func TestMeshScaleNonUniformNormalsAndTangents(t *testing.T) {
	// Single sloped triangle in the XY plane with diagonal normal and tangent.
	invSqrt2 := float32(1.0 / math.Sqrt(2.0))
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("slope")
	root.AddChild(node)

	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 1, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 1},
		},
		Normals: []math3d.Vec3{
			{X: invSqrt2, Y: invSqrt2, Z: 0},
			{X: invSqrt2, Y: invSqrt2, Z: 0},
			{X: invSqrt2, Y: invSqrt2, Z: 0},
		},
		Tangents: []math3d.Vec4{
			{X: invSqrt2, Y: -invSqrt2, Z: 0, W: 1},
			{X: invSqrt2, Y: -invSqrt2, Z: 0, W: 1},
			{X: invSqrt2, Y: -invSqrt2, Z: 0, W: 1},
		},
		Indices: []uint32{0, 1, 2},
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"slope": node},
		Drawables: []*scenemodel.Drawable{
			{Node: node, Object: "slope", Parts: []scenemodel.Part{{Mesh: mesh}}},
		},
		Meshes: 1,
	}

	opts := DefaultMeshScaleOptions()
	opts.SX, opts.HasSX = 2.0, true
	opts.SY, opts.HasSY = 0.5, true
	opts.SZ, opts.HasSZ = 1.0, true

	rep, err := ScaleMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("ScaleMeshBuilt: %v", err)
	}
	if rep.WindingFlipped {
		t.Fatalf("expected WindingFlipped=false for positive scale")
	}

	part := &built.Drawables[0].Parts[0]
	// Inverse-transpose normal: (1/2, 1/0.5, 0) = (0.5, 2, 0), normalized -> (1/sqrt(17), 4/sqrt(17), 0).
	invSqrt17 := 1.0 / math.Sqrt(17.0)
	wantN := [3]float64{invSqrt17, 4 * invSqrt17, 0}
	// Forward tangent: (2, -0.5, 0), normalized -> (4/sqrt(17), -1/sqrt(17), 0), W = 1.
	wantT := [3]float64{4 * invSqrt17, -invSqrt17, 0}

	for i := range 3 {
		gotN := [3]float64{float64(part.Mesh.Normals[i].X), float64(part.Mesh.Normals[i].Y), float64(part.Mesh.Normals[i].Z)}
		gotT := [3]float64{float64(part.Mesh.Tangents[i].X), float64(part.Mesh.Tangents[i].Y), float64(part.Mesh.Tangents[i].Z)}
		msclAssertVec3Near(t, "Normal", gotN, wantN, 1e-5)
		msclAssertVec3Near(t, "Tangent", gotT, wantT, 1e-5)
		if part.Mesh.Tangents[i].W != 1 {
			t.Fatalf("tangent[%d].W = %v, want 1", i, part.Mesh.Tangents[i].W)
		}
		// Transformed normal and tangent must remain orthogonal.
		dot := gotN[0]*gotT[0] + gotN[1]*gotT[1] + gotN[2]*gotT[2]
		if math.Abs(dot) > 1e-5 {
			t.Fatalf("normal and tangent not orthogonal: dot = %v", dot)
		}
	}
}

func TestMeshScaleMirroringFlipsWindingAndTangentHandedness(t *testing.T) {
	cases := []struct {
		name     string
		sx       float64
		sy       float64
		sz       float64
		wantFlip bool
	}{
		{"mirror-x", -1, 1, 1, true},
		{"mirror-xy", -1, -1, 1, false},
		{"mirror-xyz", -1, -1, -1, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			built := msclTestBuiltBox(math3d.Vec3{X: -1, Y: -1, Z: -1}, math3d.Vec3{X: 1, Y: 1, Z: 1}, false, false)
			part := &built.Drawables[0].Parts[0]
			origIndices := append([]uint32(nil), part.Mesh.Indices...)
			origW := make([]float32, len(part.Mesh.Tangents))
			for i, tan := range part.Mesh.Tangents {
				origW[i] = tan.W
			}

			opts := DefaultMeshScaleOptions()
			opts.SX, opts.HasSX = tc.sx, true
			opts.SY, opts.HasSY = tc.sy, true
			opts.SZ, opts.HasSZ = tc.sz, true

			rep, err := ScaleMeshBuilt(built, opts)
			if err != nil {
				t.Fatalf("ScaleMeshBuilt(%s): %v", tc.name, err)
			}
			if rep.WindingFlipped != tc.wantFlip {
				t.Fatalf("WindingFlipped = %v, want %v", rep.WindingFlipped, tc.wantFlip)
			}

			for i := 0; i+2 < len(origIndices); i += 3 {
				if tc.wantFlip {
					if part.Mesh.Indices[i] != origIndices[i] ||
						part.Mesh.Indices[i+1] != origIndices[i+2] ||
						part.Mesh.Indices[i+2] != origIndices[i+1] {
						t.Fatalf("triangle %d indices not flipped", i/3)
					}
				} else {
					if part.Mesh.Indices[i] != origIndices[i] ||
						part.Mesh.Indices[i+1] != origIndices[i+1] ||
						part.Mesh.Indices[i+2] != origIndices[i+2] {
						t.Fatalf("triangle %d indices unexpectedly changed", i/3)
					}
				}

				// Verify geometric face normal agrees with vertex normal (outward-facing).
				p0 := part.Mesh.Positions[part.Mesh.Indices[i]]
				p1 := part.Mesh.Positions[part.Mesh.Indices[i+1]]
				p2 := part.Mesh.Positions[part.Mesh.Indices[i+2]]
				e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
				e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
				fn := math3d.Vec3{
					X: e1.Y*e2.Z - e1.Z*e2.Y,
					Y: e1.Z*e2.X - e1.X*e2.Z,
					Z: e1.X*e2.Y - e1.Y*e2.X,
				}
				vn := part.Mesh.Normals[part.Mesh.Indices[i]]
				dot := fn.X*vn.X + fn.Y*vn.Y + fn.Z*vn.Z
				if dot <= 0 {
					t.Fatalf("triangle %d is inside-out: faceNormal=%v vertexNormal=%v dot=%v", i/3, fn, vn, dot)
				}
			}

			for i, tan := range part.Mesh.Tangents {
				wantW := origW[i]
				if tc.wantFlip {
					wantW = -wantW
				}
				if tan.W != wantW {
					t.Fatalf("tangent[%d].W = %v, want %v", i, tan.W, wantW)
				}
			}
		})
	}
}

func TestMeshScaleNonIndexedMirroring(t *testing.T) {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("tri")
	root.AddChild(node)
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
	}
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"tri": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "tri", Parts: []scenemodel.Part{{Mesh: mesh}}}},
		Meshes:    1,
	}

	opts := DefaultMeshScaleOptions()
	opts.SX, opts.HasSX = -1, true
	rep, err := ScaleMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("ScaleMeshBuilt: %v", err)
	}
	if !rep.WindingFlipped || rep.Triangles != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	got := built.Drawables[0].Parts[0].Mesh.Indices
	if len(got) != 3 || got[0] != 0 || got[1] != 2 || got[2] != 1 {
		t.Fatalf("expected flipped generated indices [0 2 1], got %v", got)
	}
}

func TestMeshScalePreservesAttributesSkinningAndLODs(t *testing.T) {
	built := msclTestBuiltBox(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 2, Y: 4, Z: 6}, true, true)
	part := &built.Drawables[0].Parts[0]

	origUVs := append([]math3d.Vec2(nil), part.Mesh.UVs...)
	origColors := append([]math3d.Vec4(nil), part.VertexColors...)
	origJoints := append([][4]uint16(nil), part.Skin.Joints...)
	origWeights := append([]math3d.Vec4(nil), part.Skin.Weights...)
	origMat := part.Material

	opts := DefaultMeshScaleOptions()
	opts.Unit = MeshScaleUnitCMToM
	opts.SX, opts.HasSX = -200, true // effective (-2, 0.01, 0.01)

	rep, err := ScaleMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("ScaleMeshBuilt: %v", err)
	}
	if !rep.WindingFlipped {
		t.Fatalf("expected WindingFlipped=true")
	}

	// Verify LOD positions and indices match primary mesh.
	for i := range part.Mesh.Positions {
		if part.Mesh.Positions[i] != part.LODs[0].Mesh.Positions[i] {
			t.Fatalf("LOD position %d mismatch", i)
		}
	}
	for i := range part.Mesh.Indices {
		if part.Mesh.Indices[i] != part.LODs[0].Mesh.Indices[i] {
			t.Fatalf("LOD index %d mismatch", i)
		}
	}

	for i := range origUVs {
		if part.Mesh.UVs[i] != origUVs[i] {
			t.Fatalf("uv %d changed", i)
		}
		if part.VertexColors[i] != origColors[i] {
			t.Fatalf("vertex color %d changed", i)
		}
		if part.Skin.Joints[i] != origJoints[i] || part.Skin.Weights[i] != origWeights[i] {
			t.Fatalf("skin %d changed", i)
		}
	}
	if part.Material != origMat {
		t.Fatalf("material changed: got %+v want %+v", part.Material, origMat)
	}
}

func TestMeshScaleMultiPrimitiveAndNodeTransform(t *testing.T) {
	root := scene3d.NewNode("root")
	n1 := scene3d.NewNode("part1")
	n1.SetPosition(math3d.Vec3{X: 10, Y: 0, Z: 0})
	n2 := scene3d.NewNode("part2")
	n2.SetPosition(math3d.Vec3{X: 14, Y: 2, Z: 0})
	root.AddChild(n1)
	root.AddChild(n2)

	// World bounds: n1 X:[9,11] Y:[0,2] Z:[-1,1]; n2 X:[13,15] Y:[2,4] Z:[-1,1].
	// Global world bounds: X:[9,15] Y:[0,4] Z:[-1,1], center = (12, 2, 0).
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"part1": n1, "part2": n2},
		Drawables: []*scenemodel.Drawable{
			{Node: n1, Object: "part1", Parts: []scenemodel.Part{{Mesh: msclTestBoxMesh(math3d.Vec3{X: -1, Y: 0, Z: -1}, math3d.Vec3{X: 1, Y: 2, Z: 1})}}},
			{Node: n2, Object: "part2", Parts: []scenemodel.Part{{Mesh: msclTestBoxMesh(math3d.Vec3{X: -1, Y: 0, Z: -1}, math3d.Vec3{X: 1, Y: 2, Z: 1})}}},
		},
		Meshes: 2,
	}

	opts := DefaultMeshScaleOptions()
	opts.Pivot = MeshScalePivotCenter
	opts.Scale = 0.5

	rep, err := ScaleMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("ScaleMeshBuilt: %v", err)
	}
	if rep.Primitives != 2 || rep.Vertices != 48 || rep.Triangles != 24 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	msclAssertVec3Near(t, "BoundsBefore.Min", rep.BoundsBefore[0], [3]float64{9, 0, -1}, 1e-5)
	msclAssertVec3Near(t, "BoundsBefore.Max", rep.BoundsBefore[1], [3]float64{15, 4, 1}, 1e-5)
	msclAssertVec3Near(t, "BoundsAfter.Min", rep.BoundsAfter[0], [3]float64{10.5, 1, -0.5}, 1e-5)
	msclAssertVec3Near(t, "BoundsAfter.Max", rep.BoundsAfter[1], [3]float64{13.5, 3, 0.5}, 1e-5)
}

func TestMeshScaleGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outA := filepath.Join(dir, "out-a.glb")
	outB := filepath.Join(dir, "out-b.glb")

	built := msclTestBuiltBox(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 100, Y: 200, Z: 50}, false, false)
	raw, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, raw, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshScaleOptions()
	opts.Unit = MeshScaleUnitCMToM
	opts.SX, opts.HasSX = -1, true

	repA, err := ScaleMeshGLB(inPath, outA, opts)
	if err != nil {
		t.Fatalf("ScaleMeshGLB A: %v", err)
	}
	repB, err := ScaleMeshGLB(inPath, outB, opts)
	if err != nil {
		t.Fatalf("ScaleMeshGLB B: %v", err)
	}
	if repA.Output != outA || repB.Output != outB || !repA.WindingFlipped {
		t.Fatalf("unexpected reports: %+v / %+v", repA, repB)
	}
	msclAssertVec3Near(t, "BoundsAfter.Min", repA.BoundsAfter[0], [3]float64{-1, 0, 0}, 1e-5)
	msclAssertVec3Near(t, "BoundsAfter.Max", repA.BoundsAfter[1], [3]float64{0, 2, 0.5}, 1e-5)

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("ScaleMeshGLB output is not deterministic")
	}
	if _, err := gltf.Load(bytesA, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}

func TestMeshScaleValidationErrors(t *testing.T) {
	if _, err := ScaleMeshBuilt(nil, DefaultMeshScaleOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
	built := msclTestBuiltBox(math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1}, false, false)

	badOpts := []MeshScaleOptions{
		{Scale: 0},
		{Scale: 1e-12},
		{Scale: 1, SX: 0, HasSX: true},
		{Scale: 1, SY: 1e-10, HasSY: true},
		{Scale: 1, SZ: math.NaN(), HasSZ: true},
		{Scale: math.Inf(1)},
		{Scale: 1, Unit: "bogus"},
		{Scale: 1, Pivot: "bogus"},
	}
	for i, opts := range badOpts {
		if _, err := ScaleMeshBuilt(built, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	if _, err := ScaleMeshGLB("", "out.glb", DefaultMeshScaleOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := ScaleMeshGLB("in.glb", "", DefaultMeshScaleOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
