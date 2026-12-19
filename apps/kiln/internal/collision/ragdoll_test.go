package collision

import (
	"bytes"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"go.yaml.in/yaml/v3"
)

func boxPoints(c, h cadcore.Vec3) []cadcore.Vec3 {
	pts := make([]cadcore.Vec3, 0, 8)
	for i := range 8 {
		pts = append(pts, cadcore.Vec3{
			X: c.X + sgn(i&1)*h.X,
			Y: c.Y + sgn(i&2)*h.Y,
			Z: c.Z + sgn(i&4)*h.Z,
		})
	}
	return pts
}

func TestFitPointsSphere(t *testing.T) {
	pts := boxPoints(cadcore.Vec3{X: 1, Y: 2, Z: -0.5}, cadcore.Vec3{X: 0.12, Y: 0.14, Z: 0.11})
	s, err := FitPoints(pts, Sphere)
	if err != nil {
		t.Fatalf("FitPoints(Sphere): %v", err)
	}
	if s.Kind != Sphere {
		t.Fatalf("kind = %q, want sphere", s.Kind)
	}
	wantR := math.Sqrt(0.12*0.12 + 0.14*0.14 + 0.11*0.11)
	if math.Abs(s.Radius-wantR) > 1e-6 {
		t.Errorf("radius = %g, want %g", s.Radius, wantR)
	}
	for i, p := range pts {
		if !s.Contains(p) {
			t.Errorf("point %d (%v) outside fitted sphere (c=%v r=%g)", i, p, s.Center, s.Radius)
		}
	}
}

func TestClassifyBoneRole(t *testing.T) {
	cases := []struct {
		name string
		want BoneRole
	}{
		{"Hips", RoleHips},
		{"mixamorig:Pelvis", RoleHips},
		{"Spine", RoleSpine},
		{"Chest", RoleChest},
		{"mixamorig:Spine2", RoleChest},
		{"Neck", RoleNeck},
		{"Head", RoleHead},
		{"LeftShoulder", RoleShoulder},
		{"FrontLeftShoulder", RoleShoulder},
		{"LeftUpperArm", RoleUpperArm},
		{"DEF-upper_arm.L", RoleUpperArm},
		{"RightLowerArm", RoleLowerArm},
		{"mixamorig:LeftForeArm", RoleLowerArm},
		{"LeftHand", RoleHand},
		{"LeftUpperLeg", RoleUpperLeg},
		{"HindRightUpperLeg", RoleUpperLeg},
		{"RightLowerLeg", RoleLowerLeg},
		{"FrontLeftLowerLeg", RoleLowerLeg},
		{"LeftFoot", RoleFoot},
		{"HindLeftToe", RoleToe},
		{"Tail1", RoleTail},
		{"Hair0_1", RoleGeneric},
	}
	for _, tc := range cases {
		if got := ClassifyBoneRole(tc.name); got != tc.want {
			t.Errorf("ClassifyBoneRole(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func sampleHumanoidBones() []RagdollBone {
	return []RagdollBone{
		{Name: "Hips", Parent: "", JointPos: cadcore.Vec3{Y: 0.95}, Points: boxPoints(cadcore.Vec3{Y: 0.95}, cadcore.Vec3{X: 0.16, Y: 0.08, Z: 0.10})},
		{Name: "Spine", Parent: "Hips", JointPos: cadcore.Vec3{Y: 1.05}, Points: boxPoints(cadcore.Vec3{Y: 1.15}, cadcore.Vec3{X: 0.14, Y: 0.10, Z: 0.09})},
		{Name: "Chest", Parent: "Spine", JointPos: cadcore.Vec3{Y: 1.25}, Points: boxPoints(cadcore.Vec3{Y: 1.38}, cadcore.Vec3{X: 0.17, Y: 0.13, Z: 0.11})},
		{Name: "Neck", Parent: "Chest", JointPos: cadcore.Vec3{Y: 1.52}, Points: boxPoints(cadcore.Vec3{Y: 1.57}, cadcore.Vec3{X: 0.05, Y: 0.05, Z: 0.05})},
		{Name: "Head", Parent: "Neck", JointPos: cadcore.Vec3{Y: 1.62}, Points: boxPoints(cadcore.Vec3{Y: 1.72}, cadcore.Vec3{X: 0.09, Y: 0.11, Z: 0.10})},
		{Name: "LeftShoulder", Parent: "Chest", JointPos: cadcore.Vec3{X: 0.08, Y: 1.46}, Points: boxPoints(cadcore.Vec3{X: 0.14, Y: 1.46}, cadcore.Vec3{X: 0.06, Y: 0.05, Z: 0.05})},
		{Name: "LeftUpperArm", Parent: "LeftShoulder", JointPos: cadcore.Vec3{X: 0.20, Y: 1.45}, Points: boxPoints(cadcore.Vec3{X: 0.33, Y: 1.45}, cadcore.Vec3{X: 0.13, Y: 0.045, Z: 0.045})},
		{Name: "LeftLowerArm", Parent: "LeftUpperArm", JointPos: cadcore.Vec3{X: 0.46, Y: 1.45}, Points: boxPoints(cadcore.Vec3{X: 0.58, Y: 1.45}, cadcore.Vec3{X: 0.12, Y: 0.038, Z: 0.038})},
		{Name: "LeftHand", Parent: "LeftLowerArm", JointPos: cadcore.Vec3{X: 0.70, Y: 1.45}, Points: boxPoints(cadcore.Vec3{X: 0.77, Y: 1.45}, cadcore.Vec3{X: 0.07, Y: 0.03, Z: 0.04})},
		{Name: "RightShoulder", Parent: "Chest", JointPos: cadcore.Vec3{X: -0.08, Y: 1.46}, Points: boxPoints(cadcore.Vec3{X: -0.14, Y: 1.46}, cadcore.Vec3{X: 0.06, Y: 0.05, Z: 0.05})},
		{Name: "RightUpperArm", Parent: "RightShoulder", JointPos: cadcore.Vec3{X: -0.20, Y: 1.45}, Points: boxPoints(cadcore.Vec3{X: -0.33, Y: 1.45}, cadcore.Vec3{X: 0.13, Y: 0.045, Z: 0.045})},
		{Name: "RightLowerArm", Parent: "RightUpperArm", JointPos: cadcore.Vec3{X: -0.46, Y: 1.45}, Points: boxPoints(cadcore.Vec3{X: -0.58, Y: 1.45}, cadcore.Vec3{X: 0.12, Y: 0.038, Z: 0.038})},
		{Name: "RightHand", Parent: "RightLowerArm", JointPos: cadcore.Vec3{X: -0.70, Y: 1.45}, Points: boxPoints(cadcore.Vec3{X: -0.77, Y: 1.45}, cadcore.Vec3{X: 0.07, Y: 0.03, Z: 0.04})},
		{Name: "LeftUpperLeg", Parent: "Hips", JointPos: cadcore.Vec3{X: 0.10, Y: 0.90}, Points: boxPoints(cadcore.Vec3{X: 0.10, Y: 0.68}, cadcore.Vec3{X: 0.07, Y: 0.22, Z: 0.07})},
		{Name: "LeftLowerLeg", Parent: "LeftUpperLeg", JointPos: cadcore.Vec3{X: 0.10, Y: 0.46}, Points: boxPoints(cadcore.Vec3{X: 0.10, Y: 0.26}, cadcore.Vec3{X: 0.055, Y: 0.20, Z: 0.055})},
		{Name: "LeftFoot", Parent: "LeftLowerLeg", JointPos: cadcore.Vec3{X: 0.10, Y: 0.06}, Points: boxPoints(cadcore.Vec3{X: 0.10, Y: 0.03, Z: 0.06}, cadcore.Vec3{X: 0.045, Y: 0.03, Z: 0.11})},
		{Name: "RightUpperLeg", Parent: "Hips", JointPos: cadcore.Vec3{X: -0.10, Y: 0.90}, Points: boxPoints(cadcore.Vec3{X: -0.10, Y: 0.68}, cadcore.Vec3{X: 0.07, Y: 0.22, Z: 0.07})},
		{Name: "RightLowerLeg", Parent: "RightUpperLeg", JointPos: cadcore.Vec3{X: -0.10, Y: 0.46}, Points: boxPoints(cadcore.Vec3{X: -0.10, Y: 0.26}, cadcore.Vec3{X: 0.055, Y: 0.20, Z: 0.055})},
		{Name: "RightFoot", Parent: "RightLowerLeg", JointPos: cadcore.Vec3{X: -0.10, Y: 0.06}, Points: boxPoints(cadcore.Vec3{X: -0.10, Y: 0.03, Z: 0.06}, cadcore.Vec3{X: 0.045, Y: 0.03, Z: 0.11})},
	}
}

func TestBuildRagdollHumanoid(t *testing.T) {
	bones := sampleHumanoidBones()
	rag, err := BuildRagdoll(bones, RagdollOptions{})
	if err != nil {
		t.Fatalf("BuildRagdoll: %v", err)
	}
	if rag.Version != RagdollVersion {
		t.Errorf("version = %d, want %d", rag.Version, RagdollVersion)
	}
	if rag.TotalMass != DefaultRagdollMass {
		t.Errorf("totalMass = %g, want %g", rag.TotalMass, DefaultRagdollMass)
	}
	if len(rag.Bodies) != len(bones) {
		t.Fatalf("bodies = %d, want %d", len(rag.Bodies), len(bones))
	}
	if len(rag.Joints) != len(bones)-1 {
		t.Fatalf("joints = %d, want %d", len(rag.Joints), len(bones)-1)
	}
	if len(rag.IgnorePairs) != len(rag.Joints) {
		t.Fatalf("ignorePairs = %d, want %d", len(rag.IgnorePairs), len(rag.Joints))
	}

	// Verify mass distribution sums to TotalMass and shapes match roles.
	massSum := 0.0
	bodyMap := map[string]RagdollBody{}
	for _, b := range rag.Bodies {
		if b.Mass <= 0 {
			t.Errorf("body %q has non-positive mass %g", b.Bone, b.Mass)
		}
		massSum += b.Mass
		bodyMap[b.Bone] = b
	}
	if math.Abs(massSum-DefaultRagdollMass) > 1e-9 {
		t.Errorf("mass sum = %.12f, want %g", massSum, DefaultRagdollMass)
	}
	if bodyMap["Head"].Shape != Sphere || bodyMap["Head"].Radius <= 0 {
		t.Errorf("Head = %+v, want sphere with radius > 0", bodyMap["Head"])
	}
	for _, boxBone := range []string{"Hips", "Chest", "LeftFoot", "RightFoot"} {
		if b := bodyMap[boxBone]; b.Shape != Box || b.HalfExtents == nil {
			t.Errorf("%s = %+v, want box with halfExtents", boxBone, b)
		}
	}
	for _, capBone := range []string{"Spine", "Neck", "LeftUpperArm", "LeftLowerArm", "LeftUpperLeg", "LeftLowerLeg"} {
		if b := bodyMap[capBone]; b.Shape != Capsule || b.Radius <= 0 || b.Height <= 0 {
			t.Errorf("%s = %+v, want capsule with radius and height", capBone, b)
		}
	}
	if bodyMap["Chest"].Mass <= bodyMap["LeftHand"].Mass {
		t.Errorf("Chest mass (%g) should exceed LeftHand mass (%g)", bodyMap["Chest"].Mass, bodyMap["LeftHand"].Mass)
	}

	// Verify joint types, anatomical limits and exact local anchor roundtrip.
	jointByChild := map[string]RagdollJoint{}
	for i, j := range rag.Joints {
		jointByChild[j.Child] = j
		if rag.IgnorePairs[i] != [2]string{j.Parent, j.Child} {
			t.Errorf("ignorePairs[%d] = %v, want [%s, %s]", i, rag.IgnorePairs[i], j.Parent, j.Child)
		}
		pShape := bodyMap[j.Parent].FittedShape()
		cShape := bodyMap[j.Child].FittedShape()
		anchor := cadcore.Vec3{X: j.Anchor[0], Y: j.Anchor[1], Z: j.Anchor[2]}
		reconstruct := func(s Shape, loc [3]float64) cadcore.Vec3 {
			return s.Center.Add(s.Axes[0].Scale(loc[0])).Add(s.Axes[1].Scale(loc[1])).Add(s.Axes[2].Scale(loc[2]))
		}
		if d := reconstruct(pShape, j.ParentAnchor).Sub(anchor).Len(); d > 1e-9 {
			t.Errorf("joint %s->%s parent anchor roundtrip error %g", j.Parent, j.Child, d)
		}
		if d := reconstruct(cShape, j.ChildAnchor).Sub(anchor).Len(); d > 1e-9 {
			t.Errorf("joint %s->%s child anchor roundtrip error %g", j.Parent, j.Child, d)
		}
	}

	if j := jointByChild["LeftLowerLeg"]; j.Type != JointHinge || j.Swing1Deg != 135 || j.Swing2Deg != 0 {
		t.Errorf("knee joint = %+v, want hinge 135/0", j)
	}
	if j := jointByChild["LeftLowerArm"]; j.Type != JointHinge || j.Swing1Deg != 145 || j.Swing2Deg != 0 {
		t.Errorf("elbow joint = %+v, want hinge 145/0", j)
	}
	if j := jointByChild["LeftUpperArm"]; j.Type != JointConeTwist || j.Swing1Deg != 85 || j.Swing2Deg != 60 {
		t.Errorf("shoulder joint = %+v, want cone-twist 85/60", j)
	}
	if j := jointByChild["Neck"]; j.Type != JointConeTwist || j.Swing1Deg != 45 || j.Swing2Deg != 35 {
		t.Errorf("neck joint = %+v, want cone-twist 45/35", j)
	}

	// Determinism check.
	rag2, err := BuildRagdoll(bones, RagdollOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rag, rag2) {
		t.Error("BuildRagdoll is not deterministic")
	}
}

func TestBuildRagdollSkippedIntermediateAndCustomMass(t *testing.T) {
	bones := sampleHumanoidBones()
	// Remove points from LeftShoulder so it is skipped; LeftUpperArm must reconnect to Chest.
	for i := range bones {
		if bones[i].Name == "LeftShoulder" {
			bones[i].Points = []cadcore.Vec3{{X: 0.14, Y: 1.46}}
		}
	}
	rag, err := BuildRagdoll(bones, RagdollOptions{TotalMass: 85})
	if err != nil {
		t.Fatalf("BuildRagdoll: %v", err)
	}
	if len(rag.SkippedBones) != 1 || rag.SkippedBones[0] != "LeftShoulder" {
		t.Errorf("skippedBones = %v, want [LeftShoulder]", rag.SkippedBones)
	}
	sum := 0.0
	for _, b := range rag.Bodies {
		sum += b.Mass
	}
	if math.Abs(sum-85) > 1e-9 {
		t.Errorf("mass sum = %.12f, want 85", sum)
	}
	found := false
	for _, j := range rag.Joints {
		if j.Child == "LeftUpperArm" {
			found = true
			if j.Parent != "Chest" {
				t.Errorf("LeftUpperArm parent = %q, want Chest", j.Parent)
			}
		}
	}
	if !found {
		t.Error("missing joint for LeftUpperArm")
	}
}

func TestBuildRagdollQuadrupedAndErrors(t *testing.T) {
	quad := []RagdollBone{
		{Name: "Hips", Parent: "", JointPos: cadcore.Vec3{Y: 0.7, Z: -0.4}, Points: boxPoints(cadcore.Vec3{Y: 0.7, Z: -0.4}, cadcore.Vec3{X: 0.15, Y: 0.12, Z: 0.15})},
		{Name: "Tail1", Parent: "Hips", JointPos: cadcore.Vec3{Y: 0.72, Z: -0.55}, Points: boxPoints(cadcore.Vec3{Y: 0.72, Z: -0.70}, cadcore.Vec3{X: 0.04, Y: 0.04, Z: 0.15})},
		{Name: "HindLeftUpperLeg", Parent: "Hips", JointPos: cadcore.Vec3{X: 0.12, Y: 0.65, Z: -0.4}, Points: boxPoints(cadcore.Vec3{X: 0.12, Y: 0.45, Z: -0.4}, cadcore.Vec3{X: 0.06, Y: 0.2, Z: 0.06})},
		{Name: "HindLeftLowerLeg", Parent: "HindLeftUpperLeg", JointPos: cadcore.Vec3{X: 0.12, Y: 0.25, Z: -0.4}, Points: boxPoints(cadcore.Vec3{X: 0.12, Y: 0.12, Z: -0.4}, cadcore.Vec3{X: 0.04, Y: 0.13, Z: 0.04})},
	}
	rag, err := BuildRagdoll(quad, RagdollOptions{TotalMass: 30})
	if err != nil {
		t.Fatalf("quadruped BuildRagdoll: %v", err)
	}
	if len(rag.Bodies) != 4 || len(rag.Joints) != 3 {
		t.Fatalf("quadruped bodies=%d joints=%d, want 4 and 3", len(rag.Bodies), len(rag.Joints))
	}
	for _, j := range rag.Joints {
		if j.Child == "HindLeftLowerLeg" && j.Type != JointHinge {
			t.Errorf("HindLeftLowerLeg joint type = %q, want hinge", j.Type)
		}
		if j.Child == "Tail1" && j.Type != JointConeTwist {
			t.Errorf("Tail1 joint type = %q, want cone-twist", j.Type)
		}
	}

	if _, err := BuildRagdoll(nil, RagdollOptions{}); err == nil {
		t.Error("empty bones: want error")
	}
	if _, err := BuildRagdoll(quad, RagdollOptions{TotalMass: -5}); err == nil {
		t.Error("negative mass: want error")
	}
	if _, err := BuildRagdoll([]RagdollBone{{Name: "Hips", Points: []cadcore.Vec3{{}}}}, RagdollOptions{}); err != ErrNoVolume {
		t.Errorf("degenerate bone: err = %v, want ErrNoVolume", err)
	}
}

// rotateAbout turns v about the unit axis by deg degrees (Rodrigues).
func rotateAbout(v, axis cadcore.Vec3, deg float64) cadcore.Vec3 {
	s, c := math.Sincos(deg * math.Pi / 180)
	return v.Scale(c).Add(axis.Cross(v).Scale(s)).Add(axis.Scale(axis.Dot(v) * (1 - c)))
}

// checkHingeFlex checks that flexing joint j swings the child's centre toward flexDir and that its signed range stays within extendDeg of straight on the far side.
func checkHingeFlex(t *testing.T, rag *Ragdoll, child string, flexDir cadcore.Vec3, extendDeg float64) {
	t.Helper()
	var j RagdollJoint
	for _, jj := range rag.Joints {
		if jj.Child == child {
			j = jj
		}
	}
	if j.Type != JointHinge || j.Bend == nil {
		t.Fatalf("%s joint = %+v, want hinge with a bend range", child, j)
	}
	centers := map[string]cadcore.Vec3{}
	for _, b := range rag.Bodies {
		centers[b.Bone] = cadcore.Vec3{X: b.Center[0], Y: b.Center[1], Z: b.Center[2]}
	}
	anchor := cadcore.Vec3{X: j.Anchor[0], Y: j.Anchor[1], Z: j.Anchor[2]}
	axis := cadcore.Vec3{X: j.Axis[0], Y: j.Axis[1], Z: j.Axis[2]}
	vParent := anchor.Sub(centers[j.Parent])
	vChild := centers[j.Child].Sub(anchor)

	if d := rotateAbout(vChild, axis, 20).Sub(vChild).Dot(flexDir); d <= 0 {
		t.Errorf("%s: flexing by +20 deg moves the child %g along %v, want toward it", child, d, flexDir)
	}
	minDeg, maxDeg := j.HingeLimitsDeg()
	if minDeg > 0 || maxDeg < 90 {
		t.Errorf("%s: range [%g, %g], want min <= 0 and max >= 90", child, minDeg, maxDeg)
	}
	straightest := signedAngleAbout(vParent, rotateAbout(vChild, axis, minDeg), axis) * 180 / math.Pi
	if straightest < -extendDeg-0.1 {
		t.Errorf("%s: at its minimum the joint is %g deg past straight, want at most %g", child, -straightest, extendDeg)
	}
}

func TestBuildRagdollHingeBendDirection(t *testing.T) {
	rag, err := BuildRagdoll(sampleHumanoidBones(), RagdollOptions{})
	if err != nil {
		t.Fatal(err)
	}
	back, front := cadcore.Vec3{Z: -1}, cadcore.Vec3{Z: 1}
	for _, side := range []string{"Left", "Right"} {
		checkHingeFlex(t, rag, side+"LowerLeg", back, 5)
		checkHingeFlex(t, rag, side+"LowerArm", front, 5)
	}

	// A knee bent at rest keeps the side its shin leans toward, and its range counts from that bend.
	bones := sampleHumanoidBones()
	for i := range bones {
		if bones[i].Name == "LeftLowerLeg" {
			bones[i].Points = boxPoints(cadcore.Vec3{X: 0.10, Y: 0.26, Z: -0.10}, cadcore.Vec3{X: 0.055, Y: 0.20, Z: 0.055})
		}
	}
	bent, err := BuildRagdoll(bones, RagdollOptions{})
	if err != nil {
		t.Fatal(err)
	}
	checkHingeFlex(t, bent, "LeftLowerLeg", back, 5)
	for _, j := range bent.Joints {
		if j.Child == "LeftLowerLeg" {
			rest := math.Atan2(0.10, 0.20) * 180 / math.Pi
			if math.Abs(j.Bend.MaxDeg-(135-rest)) > 0.1 || math.Abs(j.Bend.MinDeg+(5+rest)) > 0.1 {
				t.Errorf("bent knee range = %+v, want [%.1f, %.1f]", *j.Bend, -5-rest, 135-rest)
			}
		}
	}

	again, err := BuildRagdoll(bones, RagdollOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(bent, again) {
		t.Error("BuildRagdoll bend ranges are not deterministic")
	}
}

func TestRagdollYAMLBendOptional(t *testing.T) {
	const old = `version: 1
totalMass: 70
bodies: []
joints:
  - parent: LeftUpperLeg
    child: LeftLowerLeg
    role: lowerLeg
    type: hinge
    anchor: [0.1, 0.46, 0]
    parentAnchor: [0, -0.22, 0]
    childAnchor: [0, 0.2, 0]
    axis: [1, 0, 0]
    swing1Deg: 135
    swing2Deg: 0
    twistMinDeg: 0
    twistMaxDeg: 0
ignorePairs: [[LeftUpperLeg, LeftLowerLeg]]
`
	decode := func(data []byte) Ragdoll {
		t.Helper()
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		var r Ragdoll
		if err := dec.Decode(&r); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return r
	}
	r := decode([]byte(old))
	if j := r.Joints[0]; j.Bend != nil {
		t.Errorf("old rig bend = %+v, want nil", *j.Bend)
	}
	if lo, hi := r.Joints[0].HingeLimitsDeg(); lo != -135 || hi != 135 {
		t.Errorf("old rig limits = [%g, %g], want [-135, 135]", lo, hi)
	}

	r.Joints[0].Bend = &HingeRange{MinDeg: -5, MaxDeg: 135}
	out, err := yaml.Marshal(&r)
	if err != nil {
		t.Fatal(err)
	}
	if lo, hi := decode(out).Joints[0].HingeLimitsDeg(); lo != -5 || hi != 135 {
		t.Errorf("round-tripped limits = [%g, %g], want [-5, 135]", lo, hi)
	}
}
