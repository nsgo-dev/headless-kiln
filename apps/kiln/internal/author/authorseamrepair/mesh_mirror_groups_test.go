package authorseamrepair

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// skinnedHalfBoxBuilt skins the open half box: the four x == 0 vertices to joint 0 (spine), the four x == 1 vertices half to joint 1 (hand.L) and half to joint 0.
func skinnedHalfBoxBuilt() *scenemodel.Built {
	m := makeOpenHalfBoxMesh()
	ps := &scenemodel.PartSkin{}
	for _, p := range m.Positions {
		if p.X == 0 {
			ps.Joints = append(ps.Joints, [4]uint16{0})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
		} else {
			ps.Joints = append(ps.Joints, [4]uint16{1, 0})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: 0.5, Y: 0.5})
		}
	}
	joints := []*scene3d.Node{scene3d.NewNode("spine"), scene3d.NewNode("hand.L"), scene3d.NewNode("hand.R")}
	skin := &scenemodel.Skin{Name: "body", Joints: joints, InverseBind: make([]math3d.Mat4, len(joints))}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{
			Object: "body", Node: scene3d.NewNode("body"), Skin: skin,
			Parts: []scenemodel.Part{{Mesh: m, Skin: ps}},
		}},
		Skins: []*scenemodel.Skin{skin},
	}
}

func TestMirrorBuiltMirrorGroupsSwapsSideJoints(t *testing.T) {
	opts := authormeshchair.MirrorOptions{Axis: authormeshchair.MirrorAxisX, Side: authormeshchair.MirrorSidePositive, WeldEpsilon: authormeshchair.DefaultMirrorWeldEpsilon, Bones: authormeshchair.MirrorBonesOff}

	plain := skinnedHalfBoxBuilt()
	prep, err := MirrorBuilt(plain, opts)
	if err != nil {
		t.Fatal(err)
	}
	// The default rebinds a copy mirrored across X.
	opts.Bones = authormeshchair.MirrorBonesAuto
	grouped := skinnedHalfBoxBuilt()
	rep, err := MirrorBuilt(grouped, opts)
	if err != nil {
		t.Fatal(err)
	}

	if rep.After.BoundaryEdges != 0 || rep.After.NonManifoldEdges != 0 || rep.WeldedVertices != 4 {
		t.Fatalf("mirror-groups seam = %+v, want watertight with 4 welded", rep)
	}
	if !rep.MirrorGroups || rep.SkinnedParts != 1 || rep.BonePairs != 1 || rep.RemappedVertices != 4 {
		t.Fatalf("mirror-groups report = %+v, want 1 skinned part, 1 bone pair, 4 remapped", rep)
	}
	if prep.SkinnedParts != 1 || prep.BonePairs != 0 || prep.RemappedVertices != 0 || prep.MirrorGroups {
		t.Fatalf("MirrorBonesOff report = %+v, want no joint remapping", prep)
	}

	pp, gp := plain.Drawables[0].Parts[0], grouped.Drawables[0].Parts[0]
	if !slices.Equal(pp.Mesh.Positions, gp.Mesh.Positions) || !slices.Equal(pp.Mesh.Indices, gp.Mesh.Indices) || !slices.Equal(pp.Skin.Weights, gp.Skin.Weights) {
		t.Fatal("-mirror-groups changed geometry or weights; it must only rebind joints")
	}
	for i, p := range gp.Mesh.Positions {
		j := gp.Skin.Joints[i]
		var want [4]uint16
		switch {
		case p.X == 0:
			want = [4]uint16{0}
		case p.X > 0:
			want = [4]uint16{1, 0}
		default:
			want = [4]uint16{2, 0}
		}
		if j != want {
			t.Errorf("vertex %d at %v joints = %v, want %v", i, p, j, want)
		}
		// With MirrorBonesOff the mirrored half stays on the original side's joints.
		if p.X < 0 && pp.Skin.Joints[i] != ([4]uint16{1, 0}) {
			t.Errorf("default vertex %d joints = %v, want the unswapped [1 0 0 0]", i, pp.Skin.Joints[i])
		}
	}

	again := skinnedHalfBoxBuilt()
	if _, err := MirrorBuilt(again, opts); err != nil {
		t.Fatal(err)
	}
	if ap := again.Drawables[0].Parts[0]; !slices.Equal(ap.Skin.Joints, gp.Skin.Joints) || !slices.Equal(ap.Mesh.Positions, gp.Mesh.Positions) {
		t.Fatal("mirror-groups is not deterministic")
	}
}

// perturbedBoxBuilt is a closed box over x in [-1, 1] whose -x corners are nudged off symmetry by up to 4e-4 m; with far set, corner 0 also moves 0.01 m so it has no partner within 1e-3.
func perturbedBoxBuilt(far bool) (*scenemodel.Built, render3d.Mesh) {
	ref := makeClosedBoxMesh(-1, 1, -0.5, 0.5, -0.5, 0.5)
	m := makeClosedBoxMesh(-1, 1, -0.5, 0.5, -0.5, 0.5)
	m.Positions = slices.Clone(m.Positions)
	m.Positions[0].X += 3e-4
	m.Positions[3].Y -= 2e-4
	m.Positions[4].Z += 4e-4
	m.Positions[7].X -= 1e-4
	if far {
		m.Positions[0].Y += 0.01
	}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{Node: scene3d.NewNode("box"), Parts: []scenemodel.Part{{Mesh: m}}}},
	}, ref
}

func TestSnapBuiltSymmetryExactPositions(t *testing.T) {
	b, ref := perturbedBoxBuilt(false)
	before := b.Drawables[0].Parts[0].Mesh
	opts := authormeshchair.SymmetrySnapOptions{Axis: authormeshchair.MirrorAxisX, Side: authormeshchair.MirrorSidePositive, Tolerance: 1e-3}
	rep, err := authormeshchair.SnapBuiltSymmetry(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	got := b.Drawables[0].Parts[0].Mesh
	if !slices.Equal(got.Positions, ref.Positions) {
		t.Fatalf("snapped positions = %v, want the exact symmetric box %v", got.Positions, ref.Positions)
	}
	if rep.Snapped != 4 || rep.Centered != 0 || rep.Unmatched != 0 || rep.Vertices != 8 || rep.Parts != 1 {
		t.Fatalf("snap report = %+v, want 4 snapped of 8", rep)
	}
	if rep.MaxMove < 3.9e-4 || rep.MaxMove > 4.1e-4 {
		t.Fatalf("max move = %v, want about 4e-4", rep.MaxMove)
	}
	if !slices.Equal(got.Indices, before.Indices) || !slices.Equal(got.Normals, before.Normals) || !slices.Equal(got.UVs, before.UVs) {
		t.Fatal("snap changed topology or attributes other than positions")
	}
	if before.Positions[0] == got.Positions[0] {
		t.Fatal("snap mutated the input's shared position slice instead of a copy")
	}
	audit, err := authormeshchair.AuditMeshSymmetry(got, authormeshchair.SymmetryAuditOptions{Axis: authormeshchair.MirrorAxisX})
	if err != nil || !audit.Passed || audit.MaxAsymmetry != 0 {
		t.Fatalf("audit after snap = %+v (%v), want exact symmetry", audit, err)
	}
	if seam := measureSeamMetrics(&authormeshchair.SeamMesh{Positions: got.Positions, Tris: mirrorTestTris(got.Indices)}); seam.BoundaryEdges != 0 || seam.NonManifoldEdges != 0 {
		t.Fatalf("snapped box seam = %+v, want watertight", seam)
	}

	// Snapping again moves nothing, and a second run on fresh input matches byte for byte.
	again, err := authormeshchair.SnapBuiltSymmetry(b, opts)
	if err != nil || again.Snapped != 0 || again.Centered != 0 || again.MaxMove != 0 {
		t.Fatalf("second snap = %+v (%v), want no moves", again, err)
	}
	b2, _ := perturbedBoxBuilt(false)
	if _, err := authormeshchair.SnapBuiltSymmetry(b2, opts); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(b2.Drawables[0].Parts[0].Mesh.Positions, got.Positions) {
		t.Fatal("snap is not deterministic")
	}
}

func TestSnapBuiltSymmetryUnmatchedCentreAndSide(t *testing.T) {
	b, ref := perturbedBoxBuilt(true)
	rep, err := authormeshchair.SnapBuiltSymmetry(b, authormeshchair.SymmetrySnapOptions{Axis: authormeshchair.MirrorAxisX, Side: authormeshchair.MirrorSidePositive, Tolerance: 1e-3})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Snapped != 3 || rep.Unmatched != 1 {
		t.Fatalf("snap report = %+v, want 3 snapped and 1 unmatched", rep)
	}
	if p := b.Drawables[0].Parts[0].Mesh.Positions[0]; p == ref.Positions[0] {
		t.Fatalf("unmatched vertex moved to %v", p)
	}

	// With -side - the -x corners are the source and the +x corners follow them.
	b, _ = perturbedBoxBuilt(false)
	src := slices.Clone(b.Drawables[0].Parts[0].Mesh.Positions)
	if _, err := authormeshchair.SnapBuiltSymmetry(b, authormeshchair.SymmetrySnapOptions{Axis: authormeshchair.MirrorAxisX, Side: authormeshchair.MirrorSideNegative, Tolerance: 1e-3}); err != nil {
		t.Fatal(err)
	}
	got := b.Drawables[0].Parts[0].Mesh.Positions
	for _, pair := range [][2]int{{0, 1}, {3, 2}, {4, 5}, {7, 6}} {
		s, d := src[pair[0]], got[pair[1]]
		if got[pair[0]] != s || d != (math3d.Vec3{X: -s.X, Y: s.Y, Z: s.Z}) {
			t.Errorf("side - pair %v: source %v target %v, want the target at the exact mirror", pair, got[pair[0]], d)
		}
	}

	// A vertex within the tolerance of the plane lands on it.
	cb := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: scene3d.NewNode("c"), Parts: []scenemodel.Part{{
		Mesh: render3d.Mesh{Positions: []math3d.Vec3{{X: 2e-4, Y: 1}, {X: 0.5}, {X: -0.5}}, Indices: []uint32{0, 1, 2}},
	}}}}}
	rep, err = authormeshchair.SnapBuiltSymmetry(cb, authormeshchair.SymmetrySnapOptions{Axis: authormeshchair.MirrorAxisX, Tolerance: 1e-3, PlaneOffset: 0})
	if err != nil {
		t.Fatal(err)
	}
	if p := cb.Drawables[0].Parts[0].Mesh.Positions[0]; p != (math3d.Vec3{Y: 1}) || rep.Centered != 1 {
		t.Fatalf("centre vertex = %v, report %+v, want it on the plane", p, rep)
	}
}

func mirrorTestTris(idx []uint32) [][3]uint32 {
	out := make([][3]uint32, 0, len(idx)/3)
	for i := 0; i+2 < len(idx); i += 3 {
		out = append(out, [3]uint32{idx[i], idx[i+1], idx[i+2]})
	}
	return out
}
