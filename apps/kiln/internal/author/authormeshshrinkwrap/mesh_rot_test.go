package authormeshshrinkwrap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mrotTestBoxMesh(minP, maxP math3d.Vec3) render3d.Mesh {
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

func mrotTestBuiltBox(minP, maxP math3d.Vec3, withSkin, withLOD bool) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prop")
	root.AddChild(node)

	mesh := mrotTestBoxMesh(minP, maxP)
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
		lods = []scenemodel.PartLOD{{Mesh: mrotTestBoxMesh(minP, maxP)}}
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
					Name:      "metal",
					BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.8, W: 1},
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

func mrotAssertVec3Near(t *testing.T, label string, got, want [3]float64, tol float64) {
	t.Helper()
	for i := range 3 {
		if math.Abs(got[i]-want[i]) > tol {
			t.Fatalf("%s[%d] = %.6f, want %.6f (got=%v want=%v)", label, i, got[i], want[i], got, want)
		}
	}
}

func TestMeshRotParseAndPresets(t *testing.T) {
	presets := MeshRotPresets()
	if len(presets) != 6 {
		t.Fatalf("MeshRotPresets() len = %d, want 6", len(presets))
	}
	for _, p := range presets {
		got, err := ParseMeshRotPreset("  " + string(p) + " ")
		if err != nil || got != p {
			t.Fatalf("ParseMeshRotPreset(%q) = (%q, %v), want (%q, nil)", p, got, err, p)
		}
	}
	if got, err := ParseMeshRotPreset("Z-UP-TO-Y-UP"); err != nil || got != MeshRotPresetZUpToYUp {
		t.Fatalf("ParseMeshRotPreset uppercase failed: (%q, %v)", got, err)
	}
	if _, err := ParseMeshRotPreset(""); err == nil {
		t.Fatalf("expected error for empty preset")
	}
	if _, err := ParseMeshRotPreset("unknown"); err == nil {
		t.Fatalf("expected error for unknown preset")
	}

	pivots := MeshRotPivots()
	if len(pivots) != 3 {
		t.Fatalf("MeshRotPivots() len = %d, want 3", len(pivots))
	}
	for _, pv := range pivots {
		got, err := ParseMeshRotPivot(" " + string(pv) + " ")
		if err != nil || got != pv {
			t.Fatalf("ParseMeshRotPivot(%q) = (%q, %v), want (%q, nil)", pv, got, err, pv)
		}
	}
	if _, err := ParseMeshRotPivot("bogus"); err == nil {
		t.Fatalf("expected error for unknown pivot")
	}
}

func TestMeshRotAllPresets(t *testing.T) {
	// Asymmetric box spanning X:[0, 1], Y:[0, 2], Z:[0, 4].
	minP := math3d.Vec3{X: 0, Y: 0, Z: 0}
	maxP := math3d.Vec3{X: 1, Y: 2, Z: 4}

	cases := []struct {
		name     string
		preset   MeshRotPreset
		wantMin  [3]float64
		wantMax  [3]float64
		wantTopN [3]float64 // rotated normal of original +Z face (face index 0, verts 0..3)
	}{
		{
			name:     "none",
			preset:   MeshRotPresetNone,
			wantMin:  [3]float64{0, 0, 0},
			wantMax:  [3]float64{1, 2, 4},
			wantTopN: [3]float64{0, 0, 1},
		},
		{
			// Rx(-90): (x, y, z) -> (x, z, -y). +Z becomes +Y!
			name:     "z-up-to-y-up",
			preset:   MeshRotPresetZUpToYUp,
			wantMin:  [3]float64{0, 0, -2},
			wantMax:  [3]float64{1, 4, 0},
			wantTopN: [3]float64{0, 1, 0},
		},
		{
			// Rx(+90): (x, y, z) -> (x, -z, y). +Z becomes -Y.
			name:     "y-up-to-z-up",
			preset:   MeshRotPresetYUpToZUp,
			wantMin:  [3]float64{0, -4, 0},
			wantMax:  [3]float64{1, 0, 2},
			wantTopN: [3]float64{0, -1, 0},
		},
		{
			// Ry(180): (x, y, z) -> (-x, y, -z). +Z becomes -Z.
			name:     "flip-front",
			preset:   MeshRotPresetFlipFront,
			wantMin:  [3]float64{-1, 0, -4},
			wantMax:  [3]float64{0, 2, 0},
			wantTopN: [3]float64{0, 0, -1},
		},
		{
			// Ry(+90): (x, y, z) -> (z, y, -x). +Z becomes +X.
			name:     "quarter-y",
			preset:   MeshRotPresetQuarterY,
			wantMin:  [3]float64{0, 0, -1},
			wantMax:  [3]float64{4, 2, 0},
			wantTopN: [3]float64{1, 0, 0},
		},
		{
			// Ry(-90): (x, y, z) -> (-z, y, x). +Z becomes -X.
			name:     "neg-quarter-y",
			preset:   MeshRotPresetNegQuarterY,
			wantMin:  [3]float64{-4, 0, 0},
			wantMax:  [3]float64{0, 2, 1},
			wantTopN: [3]float64{-1, 0, 0},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			built := mrotTestBuiltBox(minP, maxP, false, false)
			origW := make([]float32, len(built.Drawables[0].Parts[0].Mesh.Tangents))
			for i, tan := range built.Drawables[0].Parts[0].Mesh.Tangents {
				origW[i] = tan.W
			}

			rep, err := RotateMeshBuilt(built, MeshRotOptions{Preset: tc.preset})
			if err != nil {
				t.Fatalf("RotateMeshBuilt(%s): %v", tc.name, err)
			}
			if rep.Vertices != 24 || rep.Triangles != 12 || rep.Primitives != 1 || rep.Preset != tc.preset {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			mrotAssertVec3Near(t, "MinBefore", rep.MinBefore, [3]float64{0, 0, 0}, 1e-5)
			mrotAssertVec3Near(t, "MaxBefore", rep.MaxBefore, [3]float64{1, 2, 4}, 1e-5)
			mrotAssertVec3Near(t, "MinAfter", rep.MinAfter, tc.wantMin, 1e-5)
			mrotAssertVec3Near(t, "MaxAfter", rep.MaxAfter, tc.wantMax, 1e-5)

			mesh := &built.Drawables[0].Parts[0].Mesh
			n0 := mesh.Normals[0]
			mrotAssertVec3Near(t, "Normal0", [3]float64{float64(n0.X), float64(n0.Y), float64(n0.Z)}, tc.wantTopN, 1e-5)

			for i, tan := range mesh.Tangents {
				if tan.W != origW[i] {
					t.Fatalf("tangent[%d].W changed: got %v want %v", i, tan.W, origW[i])
				}
				tlen := math.Sqrt(float64(tan.X*tan.X + tan.Y*tan.Y + tan.Z*tan.Z))
				if math.Abs(tlen-1.0) > 1e-5 {
					t.Fatalf("tangent[%d] length = %v, want 1", i, tlen)
				}
			}
		})
	}

	// Verify z-up-to-y-up followed by y-up-to-z-up is an exact round-trip.
	built := mrotTestBuiltBox(minP, maxP, false, false)
	if _, err := RotateMeshBuilt(built, MeshRotOptions{Preset: MeshRotPresetZUpToYUp}); err != nil {
		t.Fatalf("z-up-to-y-up: %v", err)
	}
	repBack, err := RotateMeshBuilt(built, MeshRotOptions{Preset: MeshRotPresetYUpToZUp})
	if err != nil {
		t.Fatalf("y-up-to-z-up: %v", err)
	}
	mrotAssertVec3Near(t, "RoundTripMin", repBack.MinAfter, [3]float64{0, 0, 0}, 1e-5)
	mrotAssertVec3Near(t, "RoundTripMax", repBack.MaxAfter, [3]float64{1, 2, 4}, 1e-5)
}

func TestMeshRotEulerCompositionAndOrthogonality(t *testing.T) {
	// Verify R^T * R == I and det(R) == +1 for arbitrary preset + Euler angles.
	opts := MeshRotOptions{
		Preset: MeshRotPresetZUpToYUp,
		RX:     33.5,
		RY:     -47.25,
		RZ:     112.0,
	}
	R := mrotComposeMatrix(opts)
	RT := mrotTranspose3(R)
	prod := mrotMul3(RT, R)
	if !mrotIsIdentity(prod) {
		t.Fatalf("R^T * R is not identity: %v", prod)
	}
	det := R[0]*(R[4]*R[8]-R[5]*R[7]) - R[1]*(R[3]*R[8]-R[5]*R[6]) + R[2]*(R[3]*R[7]-R[4]*R[6])
	if math.Abs(det-1.0) > 1e-9 {
		t.Fatalf("det(R) = %.12f, want +1", det)
	}

	// Verify preset applied BEFORE Euler: z-up-to-y-up (-90 X) + rx=+90 should cancel to identity.
	built := mrotTestBuiltBox(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 2, Z: 4}, false, false)
	rep, err := RotateMeshBuilt(built, MeshRotOptions{Preset: MeshRotPresetZUpToYUp, RX: 90})
	if err != nil {
		t.Fatalf("RotateMeshBuilt cancel: %v", err)
	}
	mrotAssertVec3Near(t, "MinAfter", rep.MinAfter, [3]float64{0, 0, 0}, 1e-5)
	mrotAssertVec3Near(t, "MaxAfter", rep.MaxAfter, [3]float64{1, 2, 4}, 1e-5)

	// Verify arbitrary Euler rotation preserves unit normals, unit tangents, orthogonality, and handedness.
	built2 := mrotTestBuiltBox(math3d.Vec3{X: -1, Y: -1, Z: -1}, math3d.Vec3{X: 1, Y: 2, Z: 3}, false, false)
	origW := make([]float32, len(built2.Drawables[0].Parts[0].Mesh.Tangents))
	for i, tan := range built2.Drawables[0].Parts[0].Mesh.Tangents {
		origW[i] = tan.W
	}
	if _, err := RotateMeshBuilt(built2, opts); err != nil {
		t.Fatalf("RotateMeshBuilt arbitrary: %v", err)
	}
	mesh := &built2.Drawables[0].Parts[0].Mesh
	for i := range mesh.Positions {
		n := mesh.Normals[i]
		nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(nLen-1.0) > 1e-5 {
			t.Fatalf("normal[%d] len = %v, want 1", i, nLen)
		}
		tan := mesh.Tangents[i]
		tLen := math.Sqrt(float64(tan.X*tan.X + tan.Y*tan.Y + tan.Z*tan.Z))
		if math.Abs(tLen-1.0) > 1e-5 {
			t.Fatalf("tangent[%d] len = %v, want 1", i, tLen)
		}
		if tan.W != origW[i] {
			t.Fatalf("tangent[%d].W changed: got %v want %v", i, tan.W, origW[i])
		}
		dot := float64(n.X*tan.X + n.Y*tan.Y + n.Z*tan.Z)
		if math.Abs(dot) > 1e-4 {
			t.Fatalf("normal and tangent[%d] no longer orthogonal: dot=%v", i, dot)
		}
	}
}

func TestMeshRotPivots(t *testing.T) {
	// Box spanning X:[2, 4], Y:[1, 5], Z:[-5, -1].
	// Center = (3, 3, -3), BottomCenter = (3, 1, -3).
	// Extents: dx=2, dy=4, dz=4.
	minP := math3d.Vec3{X: 2, Y: 1, Z: -5}
	maxP := math3d.Vec3{X: 4, Y: 5, Z: -1}

	// Rotate +90 around Y using pivot=center:
	// Center stays at (3, 3, -3); X extent becomes 4 ([1, 5]), Z extent becomes 2 ([-4, -2]), Y unchanged ([1, 5]).
	builtCenter := mrotTestBuiltBox(minP, maxP, false, false)
	repCenter, err := RotateMeshBuilt(builtCenter, MeshRotOptions{
		Preset: MeshRotPresetQuarterY,
		Pivot:  MeshRotPivotCenter,
	})
	if err != nil {
		t.Fatalf("RotateMeshBuilt center: %v", err)
	}
	mrotAssertVec3Near(t, "PivotPoint", repCenter.PivotPoint, [3]float64{3, 3, -3}, 1e-5)
	mrotAssertVec3Near(t, "MinAfter", repCenter.MinAfter, [3]float64{1, 1, -4}, 1e-5)
	mrotAssertVec3Near(t, "MaxAfter", repCenter.MaxAfter, [3]float64{5, 5, -2}, 1e-5)

	// Rotate -90 around X using pivot=bottom-center (3, 1, -3):
	// Relative coords before: x in [-1, 1], y in [0, 4], z in [-2, 2].
	// Rx(-90): (x, y, z) -> (x, z, -y) => x in [-1, 1], y in [-2, 2], z in [-4, 0].
	// Add back pivot (3, 1, -3): X:[2, 4], Y:[-1, 3], Z:[-7, -3].
	builtBottom := mrotTestBuiltBox(minP, maxP, false, false)
	repBottom, err := RotateMeshBuilt(builtBottom, MeshRotOptions{
		Preset: MeshRotPresetZUpToYUp,
		Pivot:  MeshRotPivotBottomCenter,
	})
	if err != nil {
		t.Fatalf("RotateMeshBuilt bottom-center: %v", err)
	}
	mrotAssertVec3Near(t, "PivotPoint", repBottom.PivotPoint, [3]float64{3, 1, -3}, 1e-5)
	mrotAssertVec3Near(t, "MinAfter", repBottom.MinAfter, [3]float64{2, -1, -7}, 1e-5)
	mrotAssertVec3Near(t, "MaxAfter", repBottom.MaxAfter, [3]float64{4, 3, -3}, 1e-5)
}

func TestMeshRotPreservesAttributesAndSkinning(t *testing.T) {
	built := mrotTestBuiltBox(math3d.Vec3{X: 1, Y: 2, Z: 3}, math3d.Vec3{X: 3, Y: 6, Z: 5}, true, true)
	part := &built.Drawables[0].Parts[0]

	origUVs := append([]math3d.Vec2(nil), part.Mesh.UVs...)
	origColors := append([]math3d.Vec4(nil), part.VertexColors...)
	origIndices := append([]uint32(nil), part.Mesh.Indices...)
	origJoints := append([][4]uint16(nil), part.Skin.Joints...)
	origWeights := append([]math3d.Vec4(nil), part.Skin.Weights...)
	origMat := part.Material

	_, err := RotateMeshBuilt(built, MeshRotOptions{
		Preset: MeshRotPresetZUpToYUp,
		RY:     45,
		Pivot:  MeshRotPivotCenter,
	})
	if err != nil {
		t.Fatalf("RotateMeshBuilt: %v", err)
	}

	// Verify LOD positions, normals, and tangents rotated identically to primary mesh.
	for i := range part.Mesh.Positions {
		if part.Mesh.Positions[i] != part.LODs[0].Mesh.Positions[i] {
			t.Fatalf("LOD position %d mismatch", i)
		}
		if part.Mesh.Normals[i] != part.LODs[0].Mesh.Normals[i] {
			t.Fatalf("LOD normal %d mismatch", i)
		}
		if part.Mesh.Tangents[i] != part.LODs[0].Mesh.Tangents[i] {
			t.Fatalf("LOD tangent %d mismatch", i)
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
	for i := range origIndices {
		if part.Mesh.Indices[i] != origIndices[i] {
			t.Fatalf("index %d changed", i)
		}
	}
	if part.Material != origMat {
		t.Fatalf("material changed: got %+v want %+v", part.Material, origMat)
	}
}

func TestMeshRotMultiPrimitiveAndNodeTransform(t *testing.T) {
	root := scene3d.NewNode("root")
	n1 := scene3d.NewNode("part1")
	n1.SetPosition(math3d.Vec3{X: 10, Y: 0, Z: 0})
	n2 := scene3d.NewNode("part2")
	n2.SetPosition(math3d.Vec3{X: 14, Y: 2, Z: 0})
	root.AddChild(n1)
	root.AddChild(n2)

	// World bounds: n1 X:[9,11] Y:[0,2] Z:[-1,1]; n2 X:[13,15] Y:[2,4] Z:[-1,1].
	// Global bounds: X:[9,15] Y:[0,4] Z:[-1,1]. Center = (12, 2, 0).
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"part1": n1, "part2": n2},
		Drawables: []*scenemodel.Drawable{
			{Node: n1, Object: "part1", Parts: []scenemodel.Part{{Mesh: mrotTestBoxMesh(math3d.Vec3{X: -1, Y: 0, Z: -1}, math3d.Vec3{X: 1, Y: 2, Z: 1})}}},
			{Node: n2, Object: "part2", Parts: []scenemodel.Part{{Mesh: mrotTestBoxMesh(math3d.Vec3{X: -1, Y: 0, Z: -1}, math3d.Vec3{X: 1, Y: 2, Z: 1})}}},
		},
		Meshes: 2,
	}

	// Rotate 180 around Y about center (12, 2, 0): bounds should remain X:[9,15], Y:[0,4], Z:[-1,1].
	rep, err := RotateMeshBuilt(built, MeshRotOptions{
		Preset: MeshRotPresetFlipFront,
		Pivot:  MeshRotPivotCenter,
	})
	if err != nil {
		t.Fatalf("RotateMeshBuilt: %v", err)
	}
	if rep.Primitives != 2 || rep.Vertices != 48 || rep.Triangles != 24 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	mrotAssertVec3Near(t, "MinBefore", rep.MinBefore, [3]float64{9, 0, -1}, 1e-5)
	mrotAssertVec3Near(t, "MaxBefore", rep.MaxBefore, [3]float64{15, 4, 1}, 1e-5)
	mrotAssertVec3Near(t, "MinAfter", rep.MinAfter, [3]float64{9, 0, -1}, 1e-5)
	mrotAssertVec3Near(t, "MaxAfter", rep.MaxAfter, [3]float64{15, 4, 1}, 1e-5)
}

func TestMeshRotGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outA := filepath.Join(dir, "out-a.glb")
	outB := filepath.Join(dir, "out-b.glb")

	built := mrotTestBuiltBox(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 2, Z: 4}, false, false)
	raw, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, raw, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := MeshRotOptions{
		Preset: MeshRotPresetZUpToYUp,
		RY:     90,
		Pivot:  MeshRotPivotOrigin,
	}
	repA, err := RotateMeshGLB(inPath, outA, opts)
	if err != nil {
		t.Fatalf("RotateMeshGLB A: %v", err)
	}
	repB, err := RotateMeshGLB(inPath, outB, opts)
	if err != nil {
		t.Fatalf("RotateMeshGLB B: %v", err)
	}
	if repA.Output != outA || repB.Output != outB {
		t.Fatalf("unexpected outputs: %q / %q", repA.Output, repB.Output)
	}
	// First Rx(-90): [0,1]x[0,2]x[0,4] -> [0,1]x[0,4]x[-2,0].
	// Then Ry(+90): (x,y,z) -> (z,y,-x) -> [-2,0]x[0,4]x[-1,0].
	mrotAssertVec3Near(t, "MinAfter", repA.MinAfter, [3]float64{-2, 0, -1}, 1e-5)
	mrotAssertVec3Near(t, "MaxAfter", repA.MaxAfter, [3]float64{0, 4, 0}, 1e-5)

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("RotateMeshGLB output is not deterministic")
	}
	if _, err := gltf.Load(bytesA, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}

func TestMeshRotValidationErrors(t *testing.T) {
	if _, err := RotateMeshBuilt(nil, DefaultMeshRotOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
	built := mrotTestBuiltBox(math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1}, false, false)
	if _, err := RotateMeshBuilt(built, MeshRotOptions{Preset: "bogus"}); err == nil {
		t.Fatalf("expected error for invalid preset")
	}
	if _, err := RotateMeshBuilt(built, MeshRotOptions{Pivot: "bogus"}); err == nil {
		t.Fatalf("expected error for invalid pivot")
	}
	if _, err := RotateMeshBuilt(built, MeshRotOptions{RX: math.NaN()}); err == nil {
		t.Fatalf("expected error for NaN RX")
	}
	if _, err := RotateMeshBuilt(built, MeshRotOptions{RY: math.Inf(1)}); err == nil {
		t.Fatalf("expected error for Inf RY")
	}
	if _, err := RotateMeshBuilt(built, MeshRotOptions{RZ: math.Inf(-1)}); err == nil {
		t.Fatalf("expected error for -Inf RZ")
	}
	if _, err := RotateMeshGLB("", "out.glb", DefaultMeshRotOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := RotateMeshGLB("in.glb", "", DefaultMeshRotOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
