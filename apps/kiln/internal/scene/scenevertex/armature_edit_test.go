package scenevertex

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func verifySkinIBMsIdentity(t *testing.T, glb []byte) {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	ed, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		t.Fatalf("newGLBEditor: %v", err)
	}
	worlds := ed.WorldMatrices()
	for si, sk := range doc.Skins {
		if len(sk.InverseBindMatrices) != len(sk.Joints) {
			t.Fatalf("skin %d: IBM count %d != joint count %d", si, len(sk.InverseBindMatrices), len(sk.Joints))
		}
		for k, j := range sk.Joints {
			prod := worlds[j].Mul(sk.InverseBindMatrices[k])
			if !prod.ApproxEqual(math3d.Mat4Identity(), 1e-4) {
				t.Errorf("skin %d joint %d (%q): world*IBM != I, got %v", si, k, doc.Nodes[j].Name, prod)
			}
		}
	}
}

func TestArmatureAddBone(t *testing.T) {
	glb := makeTestPoseRigGLB(t, 0.2, false)
	origRep, err := scenelod.InspectBones(glb)
	if err != nil {
		t.Fatalf("InspectBones: %v", err)
	}

	out, rep, err := scenelod.AddBone(glb, scenecore1.AddBoneOptions{
		Name:   "WeaponSocket",
		Parent: "RightLowerArm",
		Pos:    [3]float64{-0.1, 0.05, 0.2},
		Rot:    [3]float64{15, -30, 45},
	})
	if err != nil {
		t.Fatalf("AddBone: %v", err)
	}
	if rep.Name != "WeaponSocket" || rep.Parent != "RightLowerArm" {
		t.Fatalf("unexpected AddBoneReport: %+v", rep)
	}
	if rep.TotalBones != origRep.Total+1 {
		t.Fatalf("want %d total bones, got %d", origRep.Total+1, rep.TotalBones)
	}

	// Verify world position: RightLowerArm is at (-0.5, 1.4, 0), plus (-0.1, 0.05, 0.2) = (-0.6, 1.45, 0.2).
	wantPos := [3]float64{-0.6, 1.45, 0.2}
	for i := range 3 {
		if math.Abs(rep.WorldPosition[i]-wantPos[i]) > 1e-4 {
			t.Errorf("worldPos[%d] = %v, want %v", i, rep.WorldPosition[i], wantPos[i])
		}
	}

	// Verify IBM exactness and preserved animation clip.
	verifySkinIBMsIdentity(t, out)
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("reload glb: %v", err)
	}
	if !slices.ContainsFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == "wave" }) {
		t.Fatal("expected existing wave animation to be preserved")
	}

	// Omitted parent attaches to skeleton root (Hips).
	out2, rep2, err := scenelod.AddBone(out, scenecore1.AddBoneOptions{
		Name: "CameraMount",
		Pos:  [3]float64{0, 0.5, -1.0},
	})
	if err != nil {
		t.Fatalf("AddBone default root: %v", err)
	}
	if rep2.Parent != "Hips" {
		t.Errorf("expected default parent Hips, got %q", rep2.Parent)
	}
	verifySkinIBMsIdentity(t, out2)

	// Duplicate bone name rejected.
	if _, _, err := scenelod.AddBone(out, scenecore1.AddBoneOptions{Name: "WeaponSocket", Parent: "Hips"}); err == nil {
		t.Fatal("expected error for duplicate bone name")
	}
	// Unknown parent rejected.
	if _, _, err := scenelod.AddBone(out, scenecore1.AddBoneOptions{Name: "BadSocket", Parent: "NoSuchBone"}); err == nil {
		t.Fatal("expected error for unknown parent")
	}
}

func makeDeleteTestRigGLB(t *testing.T) []byte {
	t.Helper()
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("char")
	_ = layer.AddChild(root)

	hips := scene3d.NewNode("Hips")
	hips.SetPosition(math3d.Vec3{Y: 1.0})
	_ = root.AddChild(hips)

	spine := scene3d.NewNode("Spine")
	spine.SetPosition(math3d.Vec3{Y: 0.2})
	_ = hips.AddChild(spine)

	lUpper := scene3d.NewNode("LeftUpperArm")
	lUpper.SetPosition(math3d.Vec3{X: 0.2, Y: 0.2})
	lUpper.SetRotation(scenelod.EulerXYZDegToQuat([3]float64{0, 0, 20}))
	_ = spine.AddChild(lUpper)

	lLower := scene3d.NewNode("LeftLowerArm")
	lLower.SetPosition(math3d.Vec3{X: 0.3, Y: 0.05})
	lLower.SetRotation(scenelod.EulerXYZDegToQuat([3]float64{0, 15, 0}))
	_ = lUpper.AddChild(lLower)

	joints := []*scene3d.Node{hips, spine, lUpper, lLower}
	ibms := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		inv, ok := j.WorldMatrix().Inverse()
		if !ok {
			t.Fatalf("joint %s matrix not invertible", j.Name)
		}
		ibms[i] = inv
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: joints, InverseBind: ibms}
	meshNode := scene3d.NewNode("body")
	_ = root.AddChild(meshNode)

	// Vertex 0: 100% LeftUpperArm (2)
	// Vertex 1: 40% Spine (1) + 60% LeftUpperArm (2) -> merges to 100% Spine (1)
	// Vertex 2: 100% LeftLowerArm (3) -> remaps to new joint index 2
	positions := []math3d.Vec3{{X: 0, Y: 1.4, Z: 0}, {X: 0.2, Y: 1.4, Z: 0}, {X: 0.5, Y: 1.5, Z: 0}}
	normals := []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}}
	indices := []uint32{0, 1, 2}
	skinJoints := [][4]uint16{
		{2, 0, 0, 0},
		{1, 2, 0, 0},
		{3, 0, 0, 0},
	}
	skinWeights := []math3d.Vec4{
		{X: 1},
		{X: 0.4, Y: 0.6},
		{X: 1},
	}

	d := &scenemodel.Drawable{
		Object: "char",
		Node:   meshNode,
		Skin:   skin,
		Parts: []scenemodel.Part{{
			MeshID:     1,
			MaterialID: 1,
			Mesh:       render3d.Mesh{Positions: positions, Normals: normals, Indices: indices},
			Skin:       &scenemodel.PartSkin{Joints: skinJoints, Weights: skinWeights},
		}},
	}
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"char": root},
	}
	glb, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}

	// Add animation targeting both Spine and LeftUpperArm.
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	spineIdx, lUpperIdx := -1, -1
	for i, n := range doc.Nodes {
		if n.Name == "Spine" {
			spineIdx = i
		}
		if n.Name == "LeftUpperArm" {
			lUpperIdx = i
		}
	}
	q0 := math3d.QuatIdentity()
	q1 := scenelod.EulerXYZDegToQuat([3]float64{0, 0, 45})
	glb, _, err = scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{{
		Name:  "wave",
		Times: []float32{0, 1},
		Channels: []scenecore2.GLBNodeChannel{
			{Node: spineIdx, Path: "rotation", Interpolation: "LINEAR", Values: []float32{q0.X, q0.Y, q0.Z, q0.W, q1.X, q1.Y, q1.Z, q1.W}},
			{Node: lUpperIdx, Path: "rotation", Interpolation: "LINEAR", Values: []float32{q0.X, q0.Y, q0.Z, q0.W, q1.X, q1.Y, q1.Z, q1.W}},
		},
	}})
	if err != nil {
		t.Fatalf("AppendGLBAnimations: %v", err)
	}
	return glb
}

func TestArmatureDeleteBone(t *testing.T) {
	glb := makeDeleteTestRigGLB(t)

	// Record LeftLowerArm world transform before deletion.
	beforeEd, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		t.Fatal(err)
	}
	beforeWorlds := beforeEd.WorldMatrices()
	lLowerBefore := beforeWorlds[beforeEd.FindJointByName("LeftLowerArm", beforeEd.SkinJointMask())]

	out, rep, err := scenecore8.DeleteBone(glb, scenecore1.DeleteBoneOptions{Name: "LeftUpperArm"})
	if err != nil {
		t.Fatalf("DeleteBone: %v", err)
	}
	if rep.Deleted != "LeftUpperArm" || rep.MergedInto != "Spine" {
		t.Fatalf("unexpected DeleteBoneReport: %+v", rep)
	}
	if !slices.Equal(rep.ReparentedChildren, []string{"LeftLowerArm"}) {
		t.Errorf("ReparentedChildren = %v, want [LeftLowerArm]", rep.ReparentedChildren)
	}
	if rep.ReweightedVertices != 2 {
		t.Errorf("ReweightedVertices = %d, want 2", rep.ReweightedVertices)
	}
	if rep.RemovedChannels != 1 {
		t.Errorf("RemovedChannels = %d, want 1", rep.RemovedChannels)
	}
	if rep.TotalBones != 3 {
		t.Errorf("TotalBones = %d, want 3", rep.TotalBones)
	}

	// Verify LeftLowerArm kept its exact world transform and is now a child of Spine.
	afterEd, err := scenecore8.NewGLBEditor(out)
	if err != nil {
		t.Fatal(err)
	}
	inSkin := afterEd.SkinJointMask()
	if afterEd.FindJointByName("LeftUpperArm", inSkin) >= 0 {
		t.Fatal("LeftUpperArm still present after delete")
	}
	lLowerIdx := afterEd.FindJointByName("LeftLowerArm", inSkin)
	spineIdx := afterEd.FindJointByName("Spine", inSkin)
	if afterEd.ParentMap()[lLowerIdx] != spineIdx {
		t.Errorf("LeftLowerArm parent = %d, want Spine (%d)", afterEd.ParentMap()[lLowerIdx], spineIdx)
	}
	lLowerAfter := afterEd.WorldMatrices()[lLowerIdx]
	if !lLowerBefore.ApproxEqual(lLowerAfter, 1e-4) {
		t.Errorf("LeftLowerArm world transform drifted:\nbefore=%v\nafter =%v", lLowerBefore, lLowerAfter)
	}

	verifySkinIBMsIdentity(t, out)

	// Verify skin weights merged cleanly into Spine (joint 1) and LeftLowerArm shifted to joint 2.
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Joints0) != 3 || len(prim.Weights0) != 3 {
		t.Fatalf("unexpected vertex count: joints=%d weights=%d", len(prim.Joints0), len(prim.Weights0))
	}
	// Vertex 0: 100% Spine (slot 1)
	if prim.Joints0[0][0] != 1 || math.Abs(float64(prim.Weights0[0].X-1.0)) > 1e-5 {
		t.Errorf("v0: got joint=%v weight=%v, want joint 1 weight 1.0", prim.Joints0[0], prim.Weights0[0])
	}
	// Vertex 1: 40% Spine + 60% LeftUpperArm merged to 100% Spine (slot 1)
	if prim.Joints0[1][0] != 1 || math.Abs(float64(prim.Weights0[1].X-1.0)) > 1e-5 {
		t.Errorf("v1: got joint=%v weight=%v, want joint 1 weight 1.0", prim.Joints0[1], prim.Weights0[1])
	}
	// Vertex 2: 100% LeftLowerArm (shifted from slot 3 to slot 2)
	if prim.Joints0[2][0] != 2 || math.Abs(float64(prim.Weights0[2].X-1.0)) > 1e-5 {
		t.Errorf("v2: got joint=%v weight=%v, want joint 2 weight 1.0", prim.Joints0[2], prim.Weights0[2])
	}

	// Verify animation player still loads and targets Spine cleanly.
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 1 {
		t.Fatalf("expected 1 animation with 1 remaining channel, got %d anims", len(doc.Animations))
	}
	if doc.Animations[0].Channels[0].TargetNode != spineIdx {
		t.Errorf("remaining channel target = %d, want Spine (%d)", doc.Animations[0].Channels[0].TargetNode, spineIdx)
	}
	if _, err := anim3d.NewPlayer(doc); err != nil {
		t.Fatalf("anim3d.NewPlayer after delete-bone: %v", err)
	}
}

func TestArmatureReparentBone(t *testing.T) {
	glb := makeDeleteTestRigGLB(t)

	beforeEd, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		t.Fatal(err)
	}
	beforeWorlds := beforeEd.WorldMatrices()
	lLowerBefore := beforeWorlds[beforeEd.FindJointByName("LeftLowerArm", beforeEd.SkinJointMask())]

	// Cycle detection: reparent LeftUpperArm under its child LeftLowerArm must fail.
	if _, _, err := scenecore8.ReparentBone(glb, scenecore1.ReparentBoneOptions{Bone: "LeftUpperArm", Parent: "LeftLowerArm"}); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("expected cycle error, got %v", err)
	}
	// Self-reparent must fail.
	if _, _, err := scenecore8.ReparentBone(glb, scenecore1.ReparentBoneOptions{Bone: "LeftUpperArm", Parent: "LeftUpperArm"}); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("expected self-cycle error, got %v", err)
	}

	// Valid reparent: LeftLowerArm -> Spine (skipping rotated LeftUpperArm).
	out, rep, err := scenecore8.ReparentBone(glb, scenecore1.ReparentBoneOptions{Bone: "LeftLowerArm", Parent: "Spine"})
	if err != nil {
		t.Fatalf("ReparentBone: %v", err)
	}
	if rep.OldParent != "LeftUpperArm" || rep.NewParent != "Spine" {
		t.Fatalf("unexpected ReparentBoneReport: %+v", rep)
	}

	afterEd, err := scenecore8.NewGLBEditor(out)
	if err != nil {
		t.Fatal(err)
	}
	inSkin := afterEd.SkinJointMask()
	lLowerIdx := afterEd.FindJointByName("LeftLowerArm", inSkin)
	spineIdx := afterEd.FindJointByName("Spine", inSkin)
	if afterEd.ParentMap()[lLowerIdx] != spineIdx {
		t.Errorf("LeftLowerArm parent = %d, want Spine (%d)", afterEd.ParentMap()[lLowerIdx], spineIdx)
	}
	lLowerAfter := afterEd.WorldMatrices()[lLowerIdx]
	if !lLowerBefore.ApproxEqual(lLowerAfter, 1e-4) {
		t.Errorf("LeftLowerArm world transform drifted after reparent:\nbefore=%v\nafter =%v", lLowerBefore, lLowerAfter)
	}
	verifySkinIBMsIdentity(t, out)
}

// TestArmatureReparentBoneSocket holds that a bone holding a mesh is not hung from a socket, below which NSGo Game would not draw the mesh, while a bone without one may be.
func TestArmatureReparentBoneSocket(t *testing.T) {
	glb, _, err := scenelod.AddBone(makeDeleteTestRigGLB(t), scenecore1.AddBoneOptions{Name: "socket_chest", Parent: "Spine"})
	if err != nil {
		t.Fatal(err)
	}
	opts := scenecore1.ReparentBoneOptions{Bone: "LeftLowerArm", Parent: "socket_chest"}
	if _, _, err := scenecore8.ReparentBone(glb, opts); err != nil {
		t.Errorf("reparenting a bone without a mesh: %v", err)
	}
	doc, bin, err := scenecore3.UnpackGLB(glb)
	if err != nil {
		t.Fatal(err)
	}
	var nodes []map[string]any
	if err := json.Unmarshal(doc["nodes"], &nodes); err != nil {
		t.Fatal(err)
	}
	for i, n := range nodes {
		if n["name"] == "LeftLowerArm" {
			n["children"] = []int{len(nodes)}
			nodes = append(nodes[:len(nodes):len(nodes)], map[string]any{"name": "Bracer", "mesh": 0})
			nodes[i] = n
			break
		}
	}
	if doc["nodes"], err = json.Marshal(nodes); err != nil {
		t.Fatal(err)
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := scenecore8.ReparentBone(scenecore1.PackGLB(js, bin), opts); err == nil || !strings.Contains(err.Error(), `reparent it to "Spine"`) {
		t.Errorf("reparenting a bone with a mesh: %v, want an error naming Spine", err)
	}
}

func TestArmatureSymmetrize(t *testing.T) {
	// Asymmetric rig: LeftUpperArm at X=+0.25, RightUpperArm at X=-0.20, plus unilateral Weapon.L.
	glb := makeTestPoseRigGLB(t, 0.25, true)

	out, rep, err := scenelod.SymmetrizeRig(glb, scenecore1.SymmetrizeRigOptions{Dir: "+to-"})
	if err != nil {
		t.Fatalf("SymmetrizeRig(+to-): %v", err)
	}
	if !slices.Contains(rep.Created, "Weapon.R") {
		t.Errorf("expected Weapon.R in Created, got %v", rep.Created)
	}
	if !slices.Contains(rep.Aligned, "RightUpperArm") {
		t.Errorf("expected RightUpperArm in Aligned, got %v", rep.Aligned)
	}

	skel, err := scenelod.InspectBones(out)
	if err != nil {
		t.Fatalf("InspectBones: %v", err)
	}
	if !skel.Symmetry.Symmetric {
		t.Errorf("expected fully symmetric skeleton after SymmetrizeRig, got %+v", skel.Symmetry)
	}
	if len(skel.Symmetry.Unpaired) != 0 {
		t.Errorf("expected 0 unpaired bones, got %v", skel.Symmetry.Unpaired)
	}
	verifySkinIBMsIdentity(t, out)

	// Verify -to+ aligns LeftUpperArm to X=+0.20 (mirror of RightUpperArm at -0.20).
	out2, rep2, err := scenelod.SymmetrizeRig(glb, scenecore1.SymmetrizeRigOptions{Dir: "-to+"})
	if err != nil {
		t.Fatalf("SymmetrizeRig(-to+): %v", err)
	}
	if !slices.Contains(rep2.Aligned, "LeftUpperArm") {
		t.Errorf("expected LeftUpperArm in Aligned for -to+, got %v", rep2.Aligned)
	}
	skel2, err := scenelod.InspectBones(out2)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range skel2.Bones {
		if b.Name == "LeftUpperArm" && math.Abs(b.Head[0]-0.20) > 1e-4 {
			t.Errorf("LeftUpperArm Head.X = %v, want 0.20", b.Head[0])
		}
	}
	verifySkinIBMsIdentity(t, out2)
}

func TestArmatureAlignRoll(t *testing.T) {
	glb := makeDeleteTestRigGLB(t)

	beforeEd, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		t.Fatal(err)
	}
	beforeTrs := beforeEd.WorldTransforms()
	inSkinBefore := beforeEd.SkinJointMask()

	for _, axis := range []string{"+y", "+z"} {
		out, rep, err := scenecore8.AlignBoneRoll(glb, scenecore1.AlignBoneRollOptions{Axis: axis})
		if err != nil {
			t.Fatalf("AlignBoneRoll(%s): %v", axis, err)
		}
		if rep.Axis != axis || len(rep.AlignedBones) != 4 {
			t.Fatalf("unexpected AlignBoneRollReport(%s): %+v", axis, rep)
		}
		verifySkinIBMsIdentity(t, out)

		afterEd, err := scenecore8.NewGLBEditor(out)
		if err != nil {
			t.Fatal(err)
		}
		afterTrs := afterEd.WorldTransforms()

		// Every bone's world head position must be preserved identically.
		for i := range beforeTrs {
			if !inSkinBefore[i] {
				continue
			}
			if !beforeTrs[i].Pos.ApproxEqual(afterTrs[i].Pos, 1e-4) {
				t.Errorf("axis %s bone %q head moved: before=%v after=%v", axis, afterEd.NodeName(i), beforeTrs[i].Pos, afterTrs[i].Pos)
			}
		}

		// Check LeftUpperArm -> LeftLowerArm direction matches local +Y or +Z axis.
		lUpper := afterEd.FindJointByName("LeftUpperArm", inSkinBefore)
		lLower := afterEd.FindJointByName("LeftLowerArm", inSkinBefore)
		wantDir := afterTrs[lLower].Pos.Sub(afterTrs[lUpper].Pos).Norm()
		localPrimary := math3d.Vec3{Y: 1}
		if axis == "+z" {
			localPrimary = math3d.Vec3{Z: 1}
		}
		gotDir := afterTrs[lUpper].Rot.RotateVec3(localPrimary).Norm()
		if dot := gotDir.Dot(wantDir); dot < 0.9999 {
			t.Errorf("axis %s LeftUpperArm primary axis dot wantDir = %v (got=%v want=%v)", axis, dot, gotDir, wantDir)
		}
	}
}
