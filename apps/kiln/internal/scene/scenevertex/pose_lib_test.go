package scenevertex

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeTestPoseRigGLB builds a minimal, symmetric humanoid skinned GLB with an animation clip "wave".
func makeTestPoseRigGLB(t *testing.T, leftArmOffsetX float32, extraUnpaired bool) []byte {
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

	head := scene3d.NewNode("Head")
	head.SetPosition(math3d.Vec3{Y: 0.4})
	_ = spine.AddChild(head)

	lUpper := scene3d.NewNode("LeftUpperArm")
	lUpper.SetPosition(math3d.Vec3{X: leftArmOffsetX, Y: 0.2})
	_ = spine.AddChild(lUpper)

	lLower := scene3d.NewNode("LeftLowerArm")
	lLower.SetPosition(math3d.Vec3{X: 0.3})
	_ = lUpper.AddChild(lLower)

	rUpper := scene3d.NewNode("RightUpperArm")
	rUpper.SetPosition(math3d.Vec3{X: -0.2, Y: 0.2})
	_ = spine.AddChild(rUpper)

	rLower := scene3d.NewNode("RightLowerArm")
	rLower.SetPosition(math3d.Vec3{X: -0.3})
	_ = rUpper.AddChild(rLower)

	joints := []*scene3d.Node{hips, spine, head, lUpper, lLower, rUpper, rLower}
	if extraUnpaired {
		prop := scene3d.NewNode("Weapon.L")
		prop.SetPosition(math3d.Vec3{X: 0.1})
		_ = lLower.AddChild(prop)
		joints = append(joints, prop)
	}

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

	// Simple triangle weighted 100% to LeftUpperArm (joint index 3) so rest-pose baking deformation is verifiable.
	positions := []math3d.Vec3{
		{X: leftArmOffsetX, Y: 1.4, Z: 0},
		{X: leftArmOffsetX + 0.3, Y: 1.4, Z: 0},
		{X: leftArmOffsetX + 0.15, Y: 1.5, Z: 0.1},
	}
	normals := []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}}
	indices := []uint32{0, 1, 2}
	skinJoints := [][4]uint16{{3, 0, 0, 0}, {3, 0, 0, 0}, {3, 0, 0, 0}}
	skinWeights := []math3d.Vec4{{X: 1}, {X: 1}, {X: 1}}

	d := &scenemodel.Drawable{
		Object: "char",
		Node:   meshNode,
		Skin:   skin,
		Parts: []scenemodel.Part{{
			MeshID:     1,
			MaterialID: 1,
			Mesh: render3d.Mesh{
				Positions: positions,
				Normals:   normals,
				Indices:   indices,
			},
			Skin: &scenemodel.PartSkin{
				Joints:  skinJoints,
				Weights: skinWeights,
			},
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

	// Find LeftUpperArm node index in exported GLB and append a "wave" clip (0 -> 90 deg Z over 1.0s).
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	lUpperIdx := -1
	for i, n := range doc.Nodes {
		if n.Name == "LeftUpperArm" {
			lUpperIdx = i
			break
		}
	}
	if lUpperIdx < 0 {
		t.Fatal("LeftUpperArm node not found in exported GLB")
	}
	q0 := math3d.QuatIdentity()
	q1 := scenelod.EulerXYZDegToQuat([3]float64{0, 0, 90})
	glb, _, err = scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{{
		Name:  "wave",
		Times: []float32{0, 1},
		Channels: []scenecore2.GLBNodeChannel{{
			Node:          lUpperIdx,
			Path:          "rotation",
			Interpolation: "LINEAR",
			Values:        []float32{q0.X, q0.Y, q0.Z, q0.W, q1.X, q1.Y, q1.Z, q1.W},
		}},
	}})
	if err != nil {
		t.Fatalf("AppendGLBAnimations: %v", err)
	}
	return glb
}

func TestPoseExtractAndRoundTripYAML(t *testing.T) {
	glb := makeTestPoseRigGLB(t, 0.2, false)

	// 1. Rest pose extract.
	restPose, err := scenelod.ExtractPose(glb, scenelod.PoseExtractOptions{Name: "rest", Source: "rig.glb"})
	if err != nil {
		t.Fatalf("ExtractPose rest: %v", err)
	}
	if len(restPose.Bones) != 7 {
		t.Fatalf("rest pose bones = %d, want 7", len(restPose.Bones))
	}
	hips := restPose.Bones["Hips"]
	if hips.Translation == nil || math.Abs(hips.Translation[1]-1.0) > 1e-5 {
		t.Fatalf("Hips translation = %v, want [0 1 0]", hips.Translation)
	}

	// 2. Sampled clip pose at t=0.5s (45 deg Z on LeftUpperArm).
	midPose, err := scenelod.ExtractPose(glb, scenelod.PoseExtractOptions{Name: "wave_mid", Clip: "wave", Time: 0.5})
	if err != nil {
		t.Fatalf("ExtractPose clip: %v", err)
	}
	lua := midPose.Bones["LeftUpperArm"]
	if lua.Rotation == nil || math.Abs(lua.Rotation[2]-45.0) > 0.2 {
		t.Fatalf("LeftUpperArm rotation at t=0.5 = %v, want ~[0 0 45]", lua.Rotation)
	}

	// 3. YAML marshal/unmarshal round-trip is deterministic.
	y1, err := scenelod.MarshalPoseYAML(midPose)
	if err != nil {
		t.Fatalf("MarshalPoseYAML: %v", err)
	}
	y2, err := scenelod.MarshalPoseYAML(midPose)
	if err != nil {
		t.Fatalf("MarshalPoseYAML 2: %v", err)
	}
	if string(y1) != string(y2) {
		t.Fatal("MarshalPoseYAML is not deterministic")
	}
	parsed, err := scenelod.UnmarshalPoseYAML(y1)
	if err != nil {
		t.Fatalf("UnmarshalPoseYAML: %v", err)
	}
	if parsed.Name != "wave_mid" || parsed.Clip != "wave" || len(parsed.Bones) != 7 {
		t.Fatalf("unexpected parsed pose: %+v", parsed)
	}

	// 4. Sampled by 1-based frame (frame 16 at 30fps = 0.5s).
	framePose, err := scenelod.ExtractPose(glb, scenelod.PoseExtractOptions{Clip: "wave", Frame: 16, FPS: 30})
	if err != nil {
		t.Fatalf("ExtractPose frame: %v", err)
	}
	if math.Abs(framePose.Bones["LeftUpperArm"].Rotation[2]-45.0) > 0.2 {
		t.Fatalf("LeftUpperArm rotation at frame 16 = %v, want ~45", framePose.Bones["LeftUpperArm"].Rotation)
	}

	// 5. Unknown clip returns error.
	if _, err := scenelod.ExtractPose(glb, scenelod.PoseExtractOptions{Clip: "nonexistent"}); err == nil {
		t.Fatal("expected error for nonexistent clip")
	}
}

func TestPoseApplyBlendMaskAndEulerOnly(t *testing.T) {
	glb := makeTestPoseRigGLB(t, 0.2, false)

	// Hand-edited Euler-only YAML (no quaternion field).
	eulerYAML := `
version: 1
name: custom_arm
bones:
  LeftUpperArm:
    rotation: [0, 0, 60]
  RightUpperArm:
    rotation: [0, 0, -60]
`
	pose, err := scenelod.UnmarshalPoseYAML([]byte(eulerYAML))
	if err != nil {
		t.Fatalf("UnmarshalPoseYAML: %v", err)
	}

	// Apply with blend=0.5 and mask=["LeftUpperArm"].
	outGLB, rep, err := ApplyPose(glb, pose, scenelod.PoseApplyOptions{
		Blend:        0.5,
		Mask:         []string{"LeftUpperArm"},
		MaskChildren: true,
	})
	if err != nil {
		t.Fatalf("ApplyPose: %v", err)
	}
	if rep.Mode != "pose" || !slices.Equal(rep.AppliedBones, []string{"LeftUpperArm"}) {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// Re-extract rest pose from outGLB and verify LeftUpperArm is at ~30 deg Z while RightUpperArm is untouched (0 deg).
	after, err := scenelod.ExtractPose(outGLB, scenelod.PoseExtractOptions{})
	if err != nil {
		t.Fatalf("ExtractPose after apply: %v", err)
	}
	if math.Abs(after.Bones["LeftUpperArm"].Rotation[2]-30.0) > 0.2 {
		t.Errorf("LeftUpperArm Z = %v, want ~30", after.Bones["LeftUpperArm"].Rotation)
	}
	if math.Abs(after.Bones["RightUpperArm"].Rotation[2]) > 0.1 {
		t.Errorf("RightUpperArm should be masked out, got %v", after.Bones["RightUpperArm"].Rotation)
	}
}

func TestPoseApplyMirror(t *testing.T) {
	glb := makeTestPoseRigGLB(t, 0.2, false)

	poseYAML := `
version: 1
name: left_raise
bones:
  Hips:
    translation: [0.25, 1.0, 0.0]
  LeftUpperArm:
    rotation: [0, 0, 45]
  RightUpperArm:
    rotation: [0, 0, 0]
`
	pose, err := scenelod.UnmarshalPoseYAML([]byte(poseYAML))
	if err != nil {
		t.Fatalf("UnmarshalPoseYAML: %v", err)
	}

	outGLB, rep, err := ApplyPose(glb, pose, scenelod.PoseApplyOptions{
		Blend:  1.0,
		Mirror: true,
	})
	if err != nil {
		t.Fatalf("ApplyPose mirror: %v", err)
	}
	if !rep.Mirrored || rep.MirroredPairs != 2 {
		t.Fatalf("expected 2 mirrored L/R pairs, got %+v", rep)
	}

	after, err := scenelod.ExtractPose(outGLB, scenelod.PoseExtractOptions{})
	if err != nil {
		t.Fatalf("ExtractPose after mirror: %v", err)
	}
	// Hips X translation should flip +0.25 -> -0.25.
	if math.Abs(after.Bones["Hips"].Translation[0]-(-0.25)) > 1e-4 {
		t.Errorf("mirrored Hips translation = %v, want X=-0.25", after.Bones["Hips"].Translation)
	}
	// LeftUpperArm +45 deg Z should mirror onto RightUpperArm as -45 deg Z, and LeftUpperArm returns to 0.
	if math.Abs(after.Bones["RightUpperArm"].Rotation[2]-(-45.0)) > 0.2 {
		t.Errorf("mirrored RightUpperArm rotation = %v, want Z=-45", after.Bones["RightUpperArm"].Rotation)
	}
	if math.Abs(after.Bones["LeftUpperArm"].Rotation[2]) > 0.2 {
		t.Errorf("mirrored LeftUpperArm rotation = %v, want Z=0", after.Bones["LeftUpperArm"].Rotation)
	}
}

func TestPoseApplyAsClipAndBakeRest(t *testing.T) {
	glb := makeTestPoseRigGLB(t, 0.2, false)

	poseYAML := `
version: 1
name: salute
bones:
  LeftUpperArm:
    rotation: [0, 0, 90]
`
	pose, err := scenelod.UnmarshalPoseYAML([]byte(poseYAML))
	if err != nil {
		t.Fatalf("UnmarshalPoseYAML: %v", err)
	}

	// 1. -as-clip mode: rest nodes untouched, clip "salute" plays 90 deg Z.
	clipGLB, repClip, err := ApplyPose(glb, pose, scenelod.PoseApplyOptions{
		Blend:  1.0,
		AsClip: "salute",
	})
	if err != nil {
		t.Fatalf("ApplyPose as-clip: %v", err)
	}
	if repClip.Mode != "clip" || repClip.Clip != "salute" {
		t.Fatalf("unexpected clip report: %+v", repClip)
	}
	doc, err := gltf.Load(clipGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load clipGLB: %v", err)
	}
	ai := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == "salute" })
	if ai < 0 {
		t.Fatal("salute animation not found in clipGLB")
	}
	player, err := anim3d.NewPlayer(doc)
	if err != nil || player.Play(ai) != nil {
		t.Fatalf("play salute clip: %v", err)
	}
	player.Seek(500 * time.Millisecond)
	rig, _ := anim3d.NewRigAllSkins(doc)
	lIdx, _ := rig.BoneIndex("LeftUpperArm")
	euler := scenelod.QuatToEulerXYZDeg(player.LocalTransforms()[lIdx].Rot)
	if math.Abs(euler[2]-90.0) > 0.2 {
		t.Errorf("clip salute LeftUpperArm Z = %v, want ~90", euler)
	}
	// Rest pose should remain 0.
	restAfter, _ := scenelod.ExtractPose(clipGLB, scenelod.PoseExtractOptions{})
	if math.Abs(restAfter.Bones["LeftUpperArm"].Rotation[2]) > 0.1 {
		t.Errorf("as-clip should not alter rest pose, got %v", restAfter.Bones["LeftUpperArm"].Rotation)
	}

	// 2. -bake-rest mode: rest pose is updated AND mesh vertices are deformed to match the 90 deg Z arm raise.
	bakedGLB, repBake, err := ApplyPose(glb, pose, scenelod.PoseApplyOptions{
		Blend:    1.0,
		BakeRest: true,
	})
	if err != nil {
		t.Fatalf("ApplyPose bake-rest: %v", err)
	}
	if repBake.Mode != "bake-rest" {
		t.Fatalf("unexpected bake report: %+v", repBake)
	}
	bakedPose, err := scenelod.ExtractPose(bakedGLB, scenelod.PoseExtractOptions{})
	if err != nil {
		t.Fatalf("ExtractPose bakedGLB: %v", err)
	}
	if math.Abs(bakedPose.Bones["LeftUpperArm"].Rotation[2]-90.0) > 0.2 {
		t.Errorf("baked LeftUpperArm Z = %v, want ~90", bakedPose.Bones["LeftUpperArm"].Rotation)
	}
	// Verify mesh vertex 1 moved from (0.5, 1.4, 0) to (0.2, 1.7, 0) under +90 deg Z around LeftUpperArm at (0.2, 1.4, 0).
	bakedDoc, err := gltf.Load(bakedGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load bakedGLB: %v", err)
	}
	pos := bakedDoc.Meshes[0].Primitives[0].Positions
	if len(pos) < 2 {
		t.Fatalf("unexpected vertex count %d", len(pos))
	}
	if math.Abs(float64(pos[1].X)-0.2) > 1e-3 || math.Abs(float64(pos[1].Y)-1.7) > 1e-3 {
		t.Errorf("baked vertex 1 = %v, want ~(0.2, 1.7, 0)", pos[1])
	}
}

func TestPoseRenameBones(t *testing.T) {
	glb := makeTestPoseRigGLB(t, 0.2, false)

	// 1. Custom map with simultaneous swap (LeftUpperArm <-> RightUpperArm).
	swappedGLB, rep, err := scenelod.RenameBones(glb, scenelod.BoneRenameOptions{
		Map: map[string]string{
			"LeftUpperArm":  "RightUpperArm",
			"RightUpperArm": "LeftUpperArm",
		},
	})
	if err != nil {
		t.Fatalf("RenameBones swap: %v", err)
	}
	if len(rep.Renamed) != 2 || rep.AffectedSkins != 1 || rep.AffectedChannels != 1 {
		t.Fatalf("unexpected rename report: %+v", rep)
	}

	// 2. Rename to Mixamo names, then apply mixamo-to-vrm preset, then vrm-to-unity preset.
	mixGLB, _, err := scenelod.RenameBones(swappedGLB, scenelod.BoneRenameOptions{
		Map: map[string]string{
			"Hips":          "mixamorig:Hips",
			"Spine":         "mixamorig:Spine1",
			"LeftUpperArm":  "mixamorig:LeftArm",
			"LeftLowerArm":  "mixamorig:LeftForeArm",
			"RightUpperArm": "mixamorig:RightArm",
			"RightLowerArm": "mixamorig:RightForeArm",
		},
	})
	if err != nil {
		t.Fatalf("RenameBones to mixamo: %v", err)
	}
	vrmGLB, vrmRep, err := scenelod.RenameBones(mixGLB, scenelod.BoneRenameOptions{Preset: scenelod.RenamePresetMixamoToVRM})
	if err != nil {
		t.Fatalf("RenameBones mixamo-to-vrm: %v", err)
	}
	if len(vrmRep.Renamed) != 6 {
		t.Fatalf("mixamo-to-vrm renamed %d, want 6: %+v", len(vrmRep.Renamed), vrmRep.Renamed)
	}
	vrmDoc, err := gltf.Load(vrmGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load vrmGLB: %v", err)
	}
	var names []string
	for _, n := range vrmDoc.Nodes {
		names = append(names, n.Name)
	}
	for _, want := range []string{"Hips", "Chest", "LeftUpperArm", "LeftLowerArm", "RightUpperArm", "RightLowerArm"} {
		if !slices.Contains(names, want) {
			t.Errorf("missing expected VRM bone %q in %v", want, names)
		}
	}

	// 3. Test vrm-to-unity preset on lowerCamelCase VRM thumb names.
	thumbGLB, _, err := scenelod.RenameBones(vrmGLB, scenelod.BoneRenameOptions{
		Map: map[string]string{
			"LeftLowerArm":  "leftThumbMetacarpal",
			"RightLowerArm": "leftThumbProximal",
		},
	})
	if err != nil {
		t.Fatalf("RenameBones thumb setup: %v", err)
	}
	unityGLB, unityRep, err := scenelod.RenameBones(thumbGLB, scenelod.BoneRenameOptions{Preset: scenelod.RenamePresetVRMToUnity})
	if err != nil {
		t.Fatalf("RenameBones vrm-to-unity: %v", err)
	}
	if len(unityRep.Renamed) != 2 {
		t.Fatalf("vrm-to-unity renamed %d, want 2: %+v", len(unityRep.Renamed), unityRep.Renamed)
	}
	unityDoc, _ := gltf.Load(unityGLB, nil)
	var uNames []string
	for _, n := range unityDoc.Nodes {
		uNames = append(uNames, n.Name)
	}
	if !slices.Contains(uNames, "LeftThumbProximal") || !slices.Contains(uNames, "LeftThumbIntermediate") {
		t.Errorf("expected Unity thumb bone names in %v", uNames)
	}

	// 4. Duplicate target name must error.
	if _, _, err := scenelod.RenameBones(glb, scenelod.BoneRenameOptions{
		Map: map[string]string{"Spine": "Hips"},
	}); err == nil {
		t.Fatal("expected duplicate bone name error")
	}
}

func TestPoseInspectBones(t *testing.T) {
	// 1. Symmetric rig.
	symGLB := makeTestPoseRigGLB(t, 0.2, false)
	rep, err := scenelod.InspectBones(symGLB)
	if err != nil {
		t.Fatalf("InspectBones symmetric: %v", err)
	}
	if rep.Total != 7 || rep.Skins != 1 {
		t.Fatalf("unexpected counts: total=%d skins=%d", rep.Total, rep.Skins)
	}
	if !rep.Symmetry.Symmetric || len(rep.Symmetry.Pairs) != 2 || len(rep.Symmetry.Center) != 3 || len(rep.Symmetry.Unpaired) != 0 {
		t.Fatalf("unexpected symmetry report: %+v", rep.Symmetry)
	}
	tree := scenelod.FormatSkeletonTree(rep)
	if !strings.Contains(tree, "LeftUpperArm") || !strings.Contains(tree, "<-> RightUpperArm") || !strings.Contains(tree, "symmetric=true") {
		t.Errorf("unexpected tree output:\n%s", tree)
	}

	// 2. Asymmetric rig with unpaired bone.
	asymGLB := makeTestPoseRigGLB(t, 0.35, true)
	repAsym, err := scenelod.InspectBones(asymGLB)
	if err != nil {
		t.Fatalf("InspectBones asymmetric: %v", err)
	}
	if repAsym.Symmetry.Symmetric {
		t.Fatalf("expected symmetric=false for asymmetric rig: %+v", repAsym.Symmetry)
	}
	if !slices.Contains(repAsym.Symmetry.Unpaired, "Weapon.L") {
		t.Errorf("expected Weapon.L in unpaired list, got %v", repAsym.Symmetry.Unpaired)
	}
}
