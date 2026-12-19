package animconstraints

import (
	"encoding/json"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// makeConstraintTestDoc builds a deterministic rigged humanoid gltf.Document with a Weapon bone, an IK target bone, clip events, and morph weights.
func makeConstraintTestDoc(t *testing.T) *gltf.Document {
	t.Helper()
	type boneSpec struct {
		name   string
		parent int
		pos    math3d.Vec3
	}
	specs := []boneSpec{
		{"Hips", -1, math3d.Vec3{Y: 1.0}},                   // 0
		{"Spine", 0, math3d.Vec3{Y: 0.2}},                   // 1
		{"Chest", 1, math3d.Vec3{Y: 0.2}},                   // 2
		{"Head", 2, math3d.Vec3{Y: 0.2}},                    // 3
		{"RightUpperArm", 2, math3d.Vec3{X: -0.2}},          // 4
		{"RightLowerArm", 4, math3d.Vec3{X: -0.25}},         // 5
		{"RightHand", 5, math3d.Vec3{X: -0.25}},             // 6
		{"LeftUpperLeg", 0, math3d.Vec3{X: 0.1, Y: -0.05}},  // 7
		{"LeftLowerLeg", 7, math3d.Vec3{Y: -0.45}},          // 8
		{"LeftFoot", 8, math3d.Vec3{Y: -0.45}},              // 9
		{"Weapon", -1, math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}}, // 10
		{"AimTarget", -1, math3d.Vec3{X: 0, Y: 1.6, Z: 2}},  // 11
	}
	nodes := make([]gltf.Node, len(specs))
	joints := make([]int, len(specs))
	for i, s := range specs {
		nodes[i] = gltf.Node{
			Name:        s.name,
			Translation: s.pos,
			Rotation:    math3d.QuatIdentity(),
			Scale:       math3d.Vec3{X: 1, Y: 1, Z: 1},
			Mesh:        -1,
			Skin:        -1,
		}
		if s.parent >= 0 {
			nodes[s.parent].Children = append(nodes[s.parent].Children, i)
		}
		joints[i] = i
	}
	// Morph targets on Head (node 3).
	nodes[3].Mesh = 0
	meshes := []gltf.Mesh{{
		Name:    "HeadMesh",
		Weights: []float32{0.0, 0.0},
		Primitives: []gltf.Primitive{{
			Targets: make([]gltf.MorphTarget, 2),
		}},
	}}

	rotChan := func(node int, times []float32, quats []math3d.Quat) gltf.AnimationChannel {
		vals := make([]float32, 0, len(quats)*4)
		for _, q := range quats {
			q = q.Norm()
			vals = append(vals, q.X, q.Y, q.Z, q.W)
		}
		return gltf.AnimationChannel{
			TargetNode:    node,
			Path:          gltf.PathRotation,
			Interpolation: gltf.InterpolationLinear,
			Times:         times,
			Values:        vals,
			Stride:        4,
		}
	}
	vecChan := func(node int, path gltf.TargetPath, times []float32, pts []math3d.Vec3) gltf.AnimationChannel {
		vals := make([]float32, 0, len(pts)*3)
		for _, p := range pts {
			vals = append(vals, p.X, p.Y, p.Z)
		}
		return gltf.AnimationChannel{
			TargetNode:    node,
			Path:          path,
			Interpolation: gltf.InterpolationLinear,
			Times:         times,
			Values:        vals,
			Stride:        3,
		}
	}
	evBytes, err := json.Marshal(map[string]any{
		"events": []scenecore2.GLBClipEvent{
			{Time: 0.25, Name: "footstep", Payload: "left"},
			{Time: 0.75, Name: "swing", Payload: "right"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Clip "action": 1.0s.
	// - Hips drops from Y=1.0 to Y=0.6 (so LeftFoot drops from Y=0.05 to Y=-0.35 below floor!)
	// - Head rotates X: 0 -> 80 deg, Y: 0 -> -70 deg
	// - RightHand rotates Y: 0 -> 90 deg, scales 1 -> (2, 1.5, 0.5)
	// - AimTarget moves from (0, 1.6, 2) to (2, 1.6, 0)
	clip := gltf.Animation{
		Name:     "action",
		Duration: 1.0,
		Extras:   evBytes,
		Channels: []gltf.AnimationChannel{
			vecChan(0, gltf.PathTranslation, []float32{0, 1}, []math3d.Vec3{{Y: 1.0}, {Y: 0.6}}),
			rotChan(3, []float32{0, 1}, []math3d.Quat{
				math3d.QuatIdentity(),
				math3d.QuatFromEulerXYZ(float32(80*math.Pi/180), float32(-70*math.Pi/180), 0),
			}),
			rotChan(6, []float32{0, 1}, []math3d.Quat{
				math3d.QuatIdentity(),
				animcore.RotY(90 * math.Pi / 180),
			}),
			vecChan(6, gltf.PathScale, []float32{0, 1}, []math3d.Vec3{
				{X: 1, Y: 1, Z: 1},
				{X: 2, Y: 1.5, Z: 0.5},
			}),
			vecChan(11, gltf.PathTranslation, []float32{0, 1}, []math3d.Vec3{
				{X: 0, Y: 1.6, Z: 2},
				{X: 2, Y: 1.6, Z: 0},
			}),
			{
				TargetNode:    3,
				Path:          gltf.PathWeights,
				Interpolation: gltf.InterpolationLinear,
				Times:         []float32{0, 1},
				Values:        []float32{0.1, 0.2, 0.9, 0.8},
				Stride:        2,
			},
		},
	}

	return &gltf.Document{
		Nodes:      nodes,
		Meshes:     meshes,
		Skins:      []gltf.Skin{{Name: "Body", Joints: joints}},
		Animations: []gltf.Animation{clip},
	}
}

func poseAtKey(doc *gltf.Document, an scenecore4.GLBNodeAnimation, k int) []math3d.Transform {
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		panic(err)
	}
	rp := animclipedit.NewRigPose(rig)
	local := slices.Clone(rp.RestLocal)
	for _, ch := range an.Channels {
		switch ch.Path {
		case "translation":
			local[ch.Node].Pos = animbvh.ReadVec3(ch.Values, k)
		case "rotation":
			local[ch.Node].Rot = animbvh.ReadQuat(ch.Values, k).Norm()
		case "scale":
			local[ch.Node].Scale = animbvh.ReadVec3(ch.Values, k)
		}
	}
	return rp.Globals(local)
}

func f64Ptr(v float64) *float64 { return &v }

func TestConstraintCopyLocationRotationScale(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	an, rep, err := ApplyConstraints(doc, ConstrainOptions{
		Clip: "action",
		FPS:  10,
		Constraints: []BoneConstraint{
			{Type: ConstraintCopyLocation, Bone: "Weapon", Target: "RightHand", Axes: "xz", Influence: f64Ptr(1.0)},
			{Type: ConstraintCopyRotation, Bone: "Weapon", Target: "RightHand", Influence: f64Ptr(0.5)},
			{Type: ConstraintCopyScale, Bone: "Weapon", Target: "RightHand", Influence: f64Ptr(1.0)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertHemisphereContinuity(t, an)
	if rep.Constraints != 3 || !slices.Contains(rep.AffectedBones, "Weapon") {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// At last key (k=10, t=1.0s):
	// RightHand world pos = (-0.7, 1.0, 0), Weapon original pos = (0.5, 0.5, 0.5).
	// With axes="xz", Weapon should be at (-0.7, 0.5, 0.0).
	g := poseAtKey(doc, an, 10)
	wantPos := math3d.Vec3{X: g[6].Pos.X, Y: 0.5, Z: g[6].Pos.Z}
	if !g[10].Pos.ApproxEqual(wantPos, 1e-4) {
		t.Errorf("copy_location xz: Weapon pos = %v, want %v", g[10].Pos, wantPos)
	}
	// Rotation: RightHand is 90 deg Y, influence 0.5 -> Weapon is 45 deg Y.
	if errDeg := quatAngleDeg(g[10].Rot, animcore.RotY(45*math.Pi/180)); errDeg > 0.2 {
		t.Errorf("copy_rotation 0.5: Weapon rot error = %g deg", errDeg)
	}
	// Scale: RightHand is (2, 1.5, 0.5) -> Weapon matches.
	wantScale := math3d.Vec3{X: 2, Y: 1.5, Z: 0.5}
	if !g[10].Scale.ApproxEqual(wantScale, 1e-4) {
		t.Errorf("copy_scale: Weapon scale = %v, want %v", g[10].Scale, wantScale)
	}

	// Verify copy_location with UseOffset=true adds original position.
	anOff, _, err := ApplyConstraints(doc, ConstrainOptions{
		Clip: "action",
		FPS:  10,
		Constraints: []BoneConstraint{
			{Type: ConstraintCopyLocation, Bone: "Weapon", TargetPos: &[3]float64{1, 2, 3}, UseOffset: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	gOff := poseAtKey(doc, anOff, 0)
	wantOff := math3d.Vec3{X: 1.5, Y: 2.5, Z: 3.5}
	if !gOff[10].Pos.ApproxEqual(wantOff, 1e-4) {
		t.Errorf("copy_location offset: got %v, want %v", gOff[10].Pos, wantOff)
	}
}

func TestConstraintLimitRotation(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	an, _, err := ApplyConstraints(doc, ConstrainOptions{
		Clip: "action",
		FPS:  10,
		Constraints: []BoneConstraint{
			{
				Type: ConstraintLimitRotation,
				Bone: "Head",
				Min:  &[3]float64{-30, -25, -15},
				Max:  &[3]float64{30, 25, 15},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertHemisphereContinuity(t, an)
	headCh, ok := findChannel(an, 3, "rotation")
	if !ok {
		t.Fatal("missing Head rotation channel")
	}
	const rad2deg = 180.0 / math.Pi
	for k := range len(an.Times) {
		rx, ry, rz := animbvh.ReadQuat(headCh.Values, k).Norm().ToEulerXYZ()
		dx, dy, dz := float64(rx)*rad2deg, float64(ry)*rad2deg, float64(rz)*rad2deg
		if dx < -30.1 || dx > 30.1 || dy < -25.1 || dy > 25.1 || dz < -15.1 || dz > 15.1 {
			t.Errorf("frame %d: Head Euler (%g, %g, %g) exceeded limits", k, dx, dy, dz)
		}
	}
	// Last key originally (80, -70, 0) -> clamped to (30, -25, 0).
	rx, ry, _ := animbvh.ReadQuat(headCh.Values, 10).Norm().ToEulerXYZ()
	if math.Abs(float64(rx)*rad2deg-30) > 0.2 || math.Abs(float64(ry)*rad2deg-(-25)) > 0.2 {
		t.Errorf("frame 10: expected clamped (30, -25), got (%g, %g)", float64(rx)*rad2deg, float64(ry)*rad2deg)
	}
}

func TestConstraintDampedTrackAndTrackTo(t *testing.T) {
	doc := makeConstraintTestDoc(t)

	// damped_track: Head +z aims at AimTarget.
	anDT, _, err := ApplyConstraints(doc, ConstrainOptions{
		Clip: "action",
		FPS:  10,
		Constraints: []BoneConstraint{
			{Type: ConstraintDampedTrack, Bone: "Head", Target: "AimTarget", AimAxis: "+z"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertHemisphereContinuity(t, anDT)
	for _, k := range []int{0, 5, 10} {
		g := poseAtKey(doc, anDT, k)
		aimDir := g[3].Rot.Norm().RotateVec3(math3d.Vec3{Z: 1}).Norm()
		wantDir := g[11].Pos.Sub(g[3].Pos).Norm()
		if dot := aimDir.Dot(wantDir); dot < 0.999 {
			t.Errorf("damped_track frame %d: aim dot=%g (got %v, want %v)", k, dot, aimDir, wantDir)
		}
	}

	// track_to: Head +z aims at AimTarget, +y stays aligned with world +Y.
	anTT, _, err := ApplyConstraints(doc, ConstrainOptions{
		Clip: "action",
		FPS:  10,
		Constraints: []BoneConstraint{
			{Type: ConstraintTrackTo, Bone: "Head", Target: "AimTarget", AimAxis: "+z", UpAxis: "+y"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertHemisphereContinuity(t, anTT)
	for _, k := range []int{0, 5, 10} {
		g := poseAtKey(doc, anTT, k)
		aimDir := g[3].Rot.Norm().RotateVec3(math3d.Vec3{Z: 1}).Norm()
		wantDir := g[11].Pos.Sub(g[3].Pos).Norm()
		if dot := aimDir.Dot(wantDir); dot < 0.999 {
			t.Errorf("track_to frame %d: aim dot=%g", k, dot)
		}
		upDir := g[3].Rot.Norm().RotateVec3(math3d.Vec3{Y: 1}).Norm()
		// Up must lie in the vertical plane containing world +Y (so upDir.Y > 0.9 for horizontal target).
		if upDir.Y < 0.9 {
			t.Errorf("track_to frame %d: up axis not aligned to world +Y: %v", k, upDir)
		}
	}
}

func TestConstraintFloor(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	an, _, err := ApplyConstraints(doc, ConstrainOptions{
		Clip: "action",
		FPS:  10,
		Constraints: []BoneConstraint{
			{Type: ConstraintFloor, Bone: "LeftFoot", FloorOffset: 0.02},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for k := range len(an.Times) {
		g := poseAtKey(doc, an, k)
		if g[9].Pos.Y < 0.02-1e-4 {
			t.Errorf("floor frame %d: LeftFoot Y=%g dipped below 0.02", k, g[9].Pos.Y)
		}
	}
	// Frame 0 was already at Y=0.05 (> 0.02), so it must stay at 0.05.
	if g0 := poseAtKey(doc, an, 0); math.Abs(float64(g0[9].Pos.Y-0.05)) > 1e-4 {
		t.Errorf("floor frame 0: expected 0.05, got %g", g0[9].Pos.Y)
	}
	// Frame 10 was at Y=-0.35, so it must be clamped to 0.02.
	if g10 := poseAtKey(doc, an, 10); math.Abs(float64(g10[9].Pos.Y-0.02)) > 1e-4 {
		t.Errorf("floor frame 10: expected 0.02, got %g", g10[9].Pos.Y)
	}
}

func TestConstraintTwoBoneIK(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	// Target is reachable from LeftUpperLeg at (0.1, 0.95 -> 0.55, 0) with leg length 0.90.
	target := [3]float64{0.1, 0.2, 0.3}
	pole := [3]float64{0.1, 0.5, 1.0}
	an, rep, err := ApplyConstraints(doc, ConstrainOptions{
		Clip: "action",
		FPS:  10,
		Constraints: []BoneConstraint{
			{
				Type:      ConstraintTwoBoneIK,
				Bone:      "LeftFoot", // auto-derives LeftUpperLeg -> LeftLowerLeg -> LeftFoot
				TargetPos: &target,
				PolePos:   &pole,
				Influence: f64Ptr(1.0),
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertHemisphereContinuity(t, an)
	for _, wantBone := range []string{"LeftUpperLeg", "LeftLowerLeg", "LeftFoot"} {
		if !slices.Contains(rep.AffectedBones, wantBone) {
			t.Errorf("expected %s in affectedBones, got %v", wantBone, rep.AffectedBones)
		}
	}
	wantTarget := math3d.Vec3{X: 0.1, Y: 0.2, Z: 0.3}
	for k := range len(an.Times) {
		g := poseAtKey(doc, an, k)
		u, knee, foot := g[7].Pos, g[8].Pos, g[9].Pos
		// Bone lengths must remain exact (0.45 each).
		if math.Abs(float64(knee.Sub(u).Len()-0.45)) > 1e-4 || math.Abs(float64(foot.Sub(knee).Len()-0.45)) > 1e-4 {
			t.Errorf("frame %d: bone lengths changed: l1=%g, l2=%g", k, knee.Sub(u).Len(), foot.Sub(knee).Len())
		}
		if errDist := foot.Sub(wantTarget).Len(); errDist > 1e-3 {
			t.Errorf("frame %d: LeftFoot at %v, want %v (err %g)", k, foot, wantTarget, errDist)
		}
		// Knee should bend toward +Z pole.
		if knee.Z <= u.Z {
			t.Errorf("frame %d: knee did not bend toward +Z pole: knee=%v upper=%v", k, knee, u)
		}
	}
}

func TestConstraintPreservesEventsMorphsAndDeterminism(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	opts := ConstrainOptions{
		Clip: "action",
		FPS:  10,
		Constraints: []BoneConstraint{
			{Type: ConstraintFloor, Bone: "LeftFoot", FloorOffset: 0.02},
			{Type: ConstraintDampedTrack, Bone: "Head", Target: "AimTarget", AimAxis: "+z"},
		},
	}
	an1, rep1, err := ApplyConstraints(doc, opts)
	if err != nil {
		t.Fatal(err)
	}
	an2, _, err := ApplyConstraints(doc, opts)
	if err != nil {
		t.Fatal(err)
	}
	// Deterministic check.
	if len(an1.Channels) != len(an2.Channels) {
		t.Fatalf("channel count mismatch: %d vs %d", len(an1.Channels), len(an2.Channels))
	}
	for i := range an1.Channels {
		if !slices.Equal(an1.Channels[i].Values, an2.Channels[i].Values) {
			t.Errorf("non-deterministic values on channel %d (%s)", an1.Channels[i].Node, an1.Channels[i].Path)
		}
	}
	// Events preserved.
	if len(an1.Events) != 2 || len(rep1.Events) != 2 || an1.Events[0].Name != "footstep" || an1.Events[1].Name != "swing" {
		t.Fatalf("events not preserved: %+v", an1.Events)
	}
	// Morph weights preserved.
	wCh, ok := findChannel(an1, 3, "weights")
	if !ok {
		t.Fatal("morph weights channel lost")
	}
	if math.Abs(float64(wCh.Values[0]-0.1)) > 1e-4 || math.Abs(float64(wCh.Values[len(wCh.Values)-1]-0.8)) > 1e-4 {
		t.Errorf("morph weights corrupted: first=%g last=%g", wCh.Values[0], wCh.Values[len(wCh.Values)-1])
	}
}

func TestParseConstraintYAMLAndRules(t *testing.T) {
	yamlMapping := `
constraints:
  - type: floor
    bone: LeftFoot
    offset: 0.02
  - type: copy_location
    bone: Weapon
    target: RightHand
    axes: xz
    offset: true
    influence: 0.75
  - type: limit_rotation
    bone: Head
    min: [-30, -45, -15]
    max: [30, 45, 15]
  - type: two_bone_ik
    bone: LeftFoot
    targetPos: [0.1, 0.2, 0.3]
    polePos: [0.1, 0.5, 1.0]
    poleAngle: 15
`
	list, err := ParseConstraintYAML([]byte(yamlMapping))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 4 || list[0].FloorOffset != 0.02 || !list[1].UseOffset || *list[1].Influence != 0.75 || list[3].PoleAngle != 15 {
		t.Fatalf("unexpected parsed YAML mapping: %+v", list)
	}

	yamlSeq := `
- type: copy_rotation
  bone: Weapon
  target: RightHand
  space: local
`
	seqList, err := ParseConstraintYAML([]byte(yamlSeq))
	if err != nil {
		t.Fatal(err)
	}
	if len(seqList) != 1 || seqList[0].Space != ConstraintSpaceLocal {
		t.Fatalf("unexpected parsed YAML sequence: %+v", seqList)
	}

	// Unknown field rejected.
	if _, err := ParseConstraintYAML([]byte("- type: floor\n  bone: LeftFoot\n  bogusKey: 1\n")); err == nil {
		t.Error("expected error for unknown YAML key")
	}

	// Inline rules for all 8 types.
	rules := []string{
		"copy_location:Weapon:RightHand:0.8:xz:world:offset",
		"copy_rotation:Weapon:RightHand:1.0:local",
		"copy_scale:Weapon:RightHand:0.5:xy:world",
		"limit_rotation:Head:-30,30,-45,45,-15,15:1.0",
		"damped_track:Head:AimTarget:+z:0.9",
		"track_to:Head:0,1.6,2:+z:+y:1.0",
		"floor:LeftFoot:0.02:+y:1.0",
		"two_bone_ik:LeftFoot:0.1,0.2,0.3:0.1,0.5,1.0:1.0:10",
	}
	for _, r := range rules {
		if _, err := ParseConstraintRule(r); err != nil {
			t.Errorf("ParseConstraintRule(%q) failed: %v", r, err)
		}
	}
	// Invalid rules.
	for _, bad := range []string{"", "unknown:Head", "floor:", "limit_rotation:Head:10,-10,0,0,0,0"} {
		if _, err := ParseConstraintRule(bad); err == nil {
			t.Errorf("expected error for bad rule %q", bad)
		}
	}
}
