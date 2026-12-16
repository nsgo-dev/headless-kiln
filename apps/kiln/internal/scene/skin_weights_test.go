package scene

import (
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func makeTestSkinnedScene(jointNames []string, positions []math3d.Vec3, indices []uint32, joints [][4]uint16, weights []math3d.Vec4) *scenemodel.Built {
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("char")
	_ = layer.AddChild(root)

	jNodes := make([]*scene3d.Node, len(jointNames))
	ibms := make([]math3d.Mat4, len(jointNames))
	for i, name := range jointNames {
		jn := scene3d.NewNode(name)
		_ = root.AddChild(jn)
		jNodes[i] = jn
		ibms[i] = math3d.Mat4Identity()
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: jNodes, InverseBind: ibms}
	meshNode := scene3d.NewNode("mesh")
	_ = root.AddChild(meshNode)

	d := &scenemodel.Drawable{
		Object: "char",
		Node:   meshNode,
		Skin:   skin,
		Parts: []scenemodel.Part{{
			MeshID:     1,
			MaterialID: 1,
			Mesh: render3d.Mesh{
				Positions: positions,
				Indices:   indices,
			},
			Skin: &scenemodel.PartSkin{
				Joints:  joints,
				Weights: weights,
			},
		}},
	}
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	b.Layers = map[string]*scene3d.Node{"main": layer}
	b.Objects = map[string]*scene3d.Node{"char": root}
	return b
}

func weightSum(w math3d.Vec4) float32 {
	return w.X + w.Y + w.Z + w.W
}

func TestLimitSkinWeights(t *testing.T) {
	b := makeTestSkinnedScene(
		[]string{"J0", "J1", "J2", "J3"},
		[]math3d.Vec3{{X: 0}, {X: 1}, {X: 2}},
		[]uint32{0, 1, 2},
		[][4]uint16{
			{0, 1, 2, 3},
			{1, 1, 2, 3}, // duplicate joint 1 should merge before limiting
			{0, 1, 0, 0},
		},
		[]math3d.Vec4{
			{X: 0.5, Y: 0.3, Z: 0.15, W: 0.05},
			{X: 0.2, Y: 0.3, Z: 0.4, W: 0.1},
			{X: 0.8, Y: 0.2, Z: 0, W: 0},
		},
	)

	if _, err := LimitSkinWeights(b, 0); err == nil {
		t.Fatal("expected error for limit 0")
	}
	if _, err := LimitSkinWeights(b, 5); err == nil {
		t.Fatal("expected error for limit 5")
	}

	rep, err := LimitSkinWeights(b, 2)
	if err != nil {
		t.Fatalf("LimitSkinWeights: %v", err)
	}
	if rep.Vertices != 3 || rep.MaxInfluences != 2 || rep.Limited != 3 {
		t.Fatalf("report = %+v, want vertices=3 maxInfluences=2 limited=3", rep)
	}

	ps := b.Drawables[0].Parts[0].Skin
	// Vertex 0: top 2 are J0 (0.5) and J1 (0.3) -> 0.625, 0.375
	if ps.Joints[0] != [4]uint16{0, 1, 0, 0} {
		t.Errorf("v0 joints = %v, want [0 1 0 0]", ps.Joints[0])
	}
	if math.Abs(float64(ps.Weights[0].X)-0.625) > 1e-5 || math.Abs(float64(ps.Weights[0].Y)-0.375) > 1e-5 || ps.Weights[0].Z != 0 || ps.Weights[0].W != 0 {
		t.Errorf("v0 weights = %v, want (0.625, 0.375, 0, 0)", ps.Weights[0])
	}
	// Vertex 1: J1 merged to 0.5, J2 is 0.4, J3 is 0.1 -> keep J1 (5/9) and J2 (4/9)
	if ps.Joints[1] != [4]uint16{1, 2, 0, 0} {
		t.Errorf("v1 joints = %v, want [1 2 0 0]", ps.Joints[1])
	}
	for v, w := range ps.Weights {
		if math.Abs(float64(weightSum(w))-1.0) > 1e-6 {
			t.Errorf("v%d weight sum = %g, want 1.0", v, weightSum(w))
		}
	}
}

func TestCleanSkinWeights(t *testing.T) {
	b := makeTestSkinnedScene(
		[]string{"J0", "J1", "J2", "J3"},
		[]math3d.Vec3{{X: 0}, {X: 1}, {X: 2}},
		[]uint32{0, 1, 2},
		[][4]uint16{
			{0, 1, 2, 3},
			{2, 1, 0, 0},
			{0, 0, 0, 0},
		},
		[]math3d.Vec4{
			{X: 0.7, Y: 0.25, Z: 0.04, W: 0.01},
			{X: 0.02, Y: 0.01, Z: 0, W: 0}, // strongest < threshold must still be preserved
			{X: 1.0, Y: 0, Z: 0, W: 0},
		},
	)

	if _, err := CleanSkinWeights(b, -0.1); err == nil {
		t.Fatal("expected error for negative threshold")
	}

	rep, err := CleanSkinWeights(b, 0.05)
	if err != nil {
		t.Fatalf("CleanSkinWeights: %v", err)
	}
	if rep.Cleaned != 3 || rep.Vertices != 3 || rep.MaxInfluences != 2 {
		t.Fatalf("report = %+v, want cleaned=3 vertices=3 maxInfluences=2", rep)
	}

	ps := b.Drawables[0].Parts[0].Skin
	if ps.Joints[0] != [4]uint16{0, 1, 0, 0} {
		t.Errorf("v0 joints = %v, want [0 1 0 0]", ps.Joints[0])
	}
	if ps.Joints[1] != [4]uint16{2, 0, 0, 0} || ps.Weights[1].X != 1 {
		t.Errorf("v1 = %v %v, want strongest joint 2 preserved with weight 1", ps.Joints[1], ps.Weights[1])
	}
	for v, w := range ps.Weights {
		if math.Abs(float64(weightSum(w))-1.0) > 1e-6 {
			t.Errorf("v%d weight sum = %g, want 1.0", v, weightSum(w))
		}
	}
}

func TestNormalizeSkinWeights(t *testing.T) {
	b := makeTestSkinnedScene(
		[]string{"J0", "J1", "J2"},
		[]math3d.Vec3{{X: 0}, {X: 1}, {X: 2}},
		[]uint32{0, 1, 2},
		[][4]uint16{
			{0, 1, 2, 0},
			{0, 0, 0, 0},
			{1, 2, 0, 0},
		},
		[]math3d.Vec4{
			{X: 2.0, Y: 1.0, Z: 1.0, W: 0},
			{X: 0, Y: 0, Z: 0, W: 0},                      // zero-weight vertex
			{X: float32(math.NaN()), Y: -0.5, Z: 0, W: 0}, // invalid weights
		},
	)

	rep, err := NormalizeSkinWeights(b)
	if err != nil {
		t.Fatalf("NormalizeSkinWeights: %v", err)
	}
	if rep.Normalized != 3 || rep.Vertices != 3 {
		t.Fatalf("report = %+v", rep)
	}
	ps := b.Drawables[0].Parts[0].Skin
	if math.Abs(float64(ps.Weights[0].X)-0.5) > 1e-6 || math.Abs(float64(ps.Weights[0].Y)-0.25) > 1e-6 || math.Abs(float64(ps.Weights[0].Z)-0.25) > 1e-6 {
		t.Errorf("v0 weights = %v, want (0.5, 0.25, 0.25, 0)", ps.Weights[0])
	}
	if ps.Weights[1].X != 1 || ps.Joints[1][0] != 0 {
		t.Errorf("v1 zero-weight = %v %v, want joint 0 weight 1", ps.Joints[1], ps.Weights[1])
	}
	for v, w := range ps.Weights {
		if math.Abs(float64(weightSum(w))-1.0) > 1e-6 {
			t.Errorf("v%d sum = %g, want 1.0", v, weightSum(w))
		}
	}
}

func TestSmoothSkinWeights(t *testing.T) {
	// Two quads along X (x=0, x=1, x=2) with a UV-seam duplicate at (1, 0, 0).
	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0}, // 0: left
		{X: 1, Y: 0, Z: 0}, // 1: center
		{X: 2, Y: 0, Z: 0}, // 2: right
		{X: 0, Y: 1, Z: 0}, // 3: left top
		{X: 1, Y: 1, Z: 0}, // 4: center top
		{X: 2, Y: 1, Z: 0}, // 5: right top
		{X: 1, Y: 0, Z: 0}, // 6: seam duplicate of vertex 1
	}
	indices := []uint32{
		0, 1, 4, 0, 4, 3,
		6, 2, 5, 6, 5, 4,
	}
	joints := [][4]uint16{
		{0, 0, 0, 0},
		{0, 0, 0, 0},
		{1, 0, 0, 0},
		{0, 0, 0, 0},
		{0, 0, 0, 0},
		{1, 0, 0, 0},
		{0, 0, 0, 0},
	}
	weights := make([]math3d.Vec4, len(positions))
	for i := range weights {
		weights[i] = math3d.Vec4{X: 1}
	}

	b1 := makeTestSkinnedScene([]string{"Left", "Right"}, positions, indices, append([][4]uint16(nil), joints...), append([]math3d.Vec4(nil), weights...))
	b2 := makeTestSkinnedScene([]string{"Left", "Right"}, positions, indices, append([][4]uint16(nil), joints...), append([]math3d.Vec4(nil), weights...))

	rep, err := SmoothSkinWeights(b1, 3, 0.5)
	if err != nil {
		t.Fatalf("SmoothSkinWeights: %v", err)
	}
	if rep.Smoothed != len(positions) || rep.SmoothIterations != 3 {
		t.Fatalf("report = %+v", rep)
	}
	if _, err := SmoothSkinWeights(b2, 3, 0.5); err != nil {
		t.Fatalf("second SmoothSkinWeights: %v", err)
	}

	ps1 := b1.Drawables[0].Parts[0].Skin
	ps2 := b2.Drawables[0].Parts[0].Skin
	// Center vertex (1) should now blend both joint 0 and joint 1.
	w1 := unpackInfluences(ps1.Joints[1], ps1.Weights[1])
	if len(w1) != 2 {
		t.Fatalf("center vertex influences = %+v, want blend of 2 joints", w1)
	}
	// Seam duplicate (6) must have identical weights to vertex (1).
	if ps1.Joints[1] != ps1.Joints[6] || ps1.Weights[1] != ps1.Weights[6] {
		t.Errorf("seam mismatch: v1=%v/%v vs v6=%v/%v", ps1.Joints[1], ps1.Weights[1], ps1.Joints[6], ps1.Weights[6])
	}
	// Deterministic across runs.
	for v := range positions {
		if ps1.Joints[v] != ps2.Joints[v] || ps1.Weights[v] != ps2.Weights[v] {
			t.Errorf("non-deterministic at v%d", v)
		}
		if math.Abs(float64(weightSum(ps1.Weights[v]))-1.0) > 1e-6 {
			t.Errorf("v%d sum = %g, want 1.0", v, weightSum(ps1.Weights[v]))
		}
	}
}

func TestMirrorBoneName(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"UpperArm.L", "UpperArm.R", true},
		{"UpperArm.R", "UpperArm.L", true},
		{"leg.l", "leg.r", true},
		{"Shoulder_L", "Shoulder_R", true},
		{"Shoulder-R", "Shoulder-L", true},
		{"L_Hand", "R_Hand", true},
		{"R.Foot", "L.Foot", true},
		{"l-toe", "r-toe", true},
		{"LeftUpperArm", "RightUpperArm", true},
		{"RightLowerLeg", "LeftLowerLeg", true},
		{"FrontLeftShoulder", "FrontRightShoulder", true},
		{"mixamorig:LeftHand", "mixamorig:RightHand", true},
		{"ArmLeft", "ArmRight", true},
		{"left_thigh", "right_thigh", true},
		{"RIGHT_FOOT", "LEFT_FOOT", true},
		{"Hips", "", false},
		{"Spine", "", false},
		{"Head", "", false},
	}
	for _, tc := range cases {
		got, ok := MirrorBoneName(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("MirrorBoneName(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestMirrorSkinWeights(t *testing.T) {
	// Symmetric two-triangle mesh across X=0:
	// +X side weighted to LeftArm(0.7) + arm.L(0.3), centerline weighted to LeftArm(1.0), -X side weighted to Hips(1.0).
	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},    // 0: center bottom
		{X: 0, Y: 1, Z: 0},    // 1: center top
		{X: 1, Y: 0.5, Z: 0},  // 2: +X
		{X: -1, Y: 0.5, Z: 0}, // 3: -X
	}
	indices := []uint32{
		0, 2, 1,
		0, 1, 3,
	}
	jointNames := []string{"Hips", "LeftArm", "RightArm", "arm.L", "arm.R"}
	joints := [][4]uint16{
		{1, 0, 0, 0}, // center: asymmetric LeftArm
		{0, 0, 0, 0}, // center: Hips
		{1, 3, 0, 0}, // +X: LeftArm 0.7, arm.L 0.3
		{0, 0, 0, 0}, // -X: Hips 1.0 (to be overwritten by mirror)
	}
	weights := []math3d.Vec4{
		{X: 1},
		{X: 1},
		{X: 0.7, Y: 0.3},
		{X: 1},
	}

	b := makeTestSkinnedScene(jointNames, positions, indices, joints, weights)
	rep, err := MirrorSkinWeights(b, MirrorWeightsOptions{Axis: "x", Dir: "+to-"})
	if err != nil {
		t.Fatalf("MirrorSkinWeights: %v", err)
	}
	if rep.MirroredBones != 2 {
		t.Fatalf("MirroredBones = %d, want 2", rep.MirroredBones)
	}

	ps := b.Drawables[0].Parts[0].Skin
	// -X vertex (3) should have RightArm(2) = 0.7 and arm.R(4) = 0.3.
	if ps.Joints[3][0] != 2 || ps.Joints[3][1] != 4 {
		t.Errorf("-X joints = %v, want [2 4 0 0]", ps.Joints[3])
	}
	if math.Abs(float64(ps.Weights[3].X)-0.7) > 1e-5 || math.Abs(float64(ps.Weights[3].Y)-0.3) > 1e-5 {
		t.Errorf("-X weights = %v, want (0.7, 0.3, 0, 0)", ps.Weights[3])
	}
	// Centerline vertex (0) should be symmetrized to LeftArm(1) 0.5 + RightArm(2) 0.5.
	if ps.Joints[0][0] != 1 || ps.Joints[0][1] != 2 || math.Abs(float64(ps.Weights[0].X)-0.5) > 1e-5 || math.Abs(float64(ps.Weights[0].Y)-0.5) > 1e-5 {
		t.Errorf("center vertex = %v %v, want LeftArm/RightArm 50/50", ps.Joints[0], ps.Weights[0])
	}
}

func TestTransferSkinWeights(t *testing.T) {
	// Source rigged quad in XY plane: y=0 -> 100% Root(0), y=1 -> 100% Tip(1).
	srcPos := []math3d.Vec3{
		{X: -1, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 0},
		{X: 1, Y: 1, Z: 0},
		{X: -1, Y: 1, Z: 0},
	}
	srcIdx := []uint32{0, 1, 2, 0, 2, 3}
	srcJoints := [][4]uint16{{0}, {0}, {1}, {1}}
	srcWeights := []math3d.Vec4{{X: 1}, {X: 1}, {X: 1}, {X: 1}}
	src := makeTestSkinnedScene([]string{"Root", "Tip"}, srcPos, srcIdx, srcJoints, srcWeights)

	// Target unskinned armor piece offset in Z by 0.05 via its node transform, spanning y=0..1 with midpoint y=0.5.
	dstLayer := scene3d.NewNode("main")
	dstNode := scene3d.NewNode("armor")
	dstNode.SetPosition(math3d.Vec3{X: 0, Y: 0, Z: 0.05})
	_ = dstLayer.AddChild(dstNode)
	dst := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{
			Object: "armor",
			Node:   dstNode,
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Mesh: render3d.Mesh{
					Positions: []math3d.Vec3{
						{X: 0, Y: 0, Z: 0},
						{X: 0, Y: 0.5, Z: 0},
						{X: 0, Y: 1, Z: 0},
					},
					Normals: []math3d.Vec3{
						{X: 0, Y: 0, Z: 1},
						{X: 0, Y: 0, Z: 1},
						{X: 0, Y: 0, Z: 1},
					},
					Indices: []uint32{0, 1, 2},
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	dst.Layers = map[string]*scene3d.Node{"main": dstLayer}
	dst.Objects = map[string]*scene3d.Node{"armor": dstNode}

	out, rep, err := TransferSkinWeights(src, dst, TransferWeightsOptions{})
	if err != nil {
		t.Fatalf("TransferSkinWeights: %v", err)
	}
	if rep.Transferred != 3 || rep.Vertices != 3 || rep.FallbackVertices != 0 {
		t.Fatalf("report = %+v", rep)
	}
	if !HasSkin(out) {
		t.Fatal("transferred scene has no skin")
	}
	ps := out.Drawables[0].Parts[0].Skin
	// Midpoint vertex (1) at y=0.5 should get ~0.5 Root + ~0.5 Tip.
	if ps.Joints[1][0] != 0 || ps.Joints[1][1] != 1 {
		t.Errorf("mid joints = %v, want [0 1 0 0]", ps.Joints[1])
	}
	if math.Abs(float64(ps.Weights[1].X)-0.5) > 1e-4 || math.Abs(float64(ps.Weights[1].Y)-0.5) > 1e-4 {
		t.Errorf("mid weights = %v, want (0.5, 0.5, 0, 0)", ps.Weights[1])
	}
	// Node world offset (Z=0.05) must be baked into the bind-space vertex positions.
	for v, pos := range out.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(pos.Z)-0.05) > 1e-5 {
			t.Errorf("v%d pos.Z = %g, want 0.05", v, pos.Z)
		}
	}

	// Verify GLB round-trip export produces a valid skinned glTF.
	glb, err := EncodeGLBFull(out, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Skins) != 1 || len(doc.Skins[0].Joints) != 2 {
		t.Fatalf("exported skins = %+v, want 1 skin with 2 joints", doc.Skins)
	}
}

func TestTransferSkinWeightsFallback(t *testing.T) {
	src := makeTestSkinnedScene(
		[]string{"Root", "Tip"},
		[]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
		[]uint32{0, 1, 2},
		[][4]uint16{{0}, {0}, {1}},
		[]math3d.Vec4{{X: 1}, {X: 1}, {X: 1}},
	)
	dstLayer := scene3d.NewNode("main")
	dstNode := scene3d.NewNode("far")
	_ = dstLayer.AddChild(dstNode)
	dst := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{
			Object: "far",
			Node:   dstNode,
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Mesh: render3d.Mesh{
					Positions: []math3d.Vec3{{X: 0, Y: 0.5, Z: 2.0}},
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	dst.Layers = map[string]*scene3d.Node{"main": dstLayer}
	dst.Objects = map[string]*scene3d.Node{"far": dstNode}

	_, rep, err := TransferSkinWeights(src, dst, TransferWeightsOptions{MaxDistance: 0.5, KNearest: 3})
	if err != nil {
		t.Fatalf("TransferSkinWeights fallback: %v", err)
	}
	if rep.FallbackVertices != 1 || rep.Transferred != 1 {
		t.Fatalf("report = %+v, want fallbackVertices=1 transferred=1", rep)
	}
}
