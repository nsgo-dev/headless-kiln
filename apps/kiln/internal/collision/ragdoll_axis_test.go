package collision

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// rodPoints samples a rod of radius r from a to b.
func rodPoints(a, b cadcore.Vec3, r float64) []cadcore.Vec3 {
	d := b.Sub(a).Norm()
	u := d.Cross(cadcore.Vec3{Z: 1})
	if u.Len() < 0.1 {
		u = d.Cross(cadcore.Vec3{X: 1})
	}
	u = u.Norm()
	w := d.Cross(u)
	var pts []cadcore.Vec3
	for i := range 9 {
		c := a.Add(b.Sub(a).Scale(float64(i) / 8))
		for k := range 8 {
			s, co := math.Sincos(float64(k) * math.Pi / 4)
			pts = append(pts, c.Add(u.Scale(r*co)).Add(w.Scale(r*s)))
		}
	}
	return pts
}

// posedArmBones returns the sample humanoid with its arms replaced by ones that leave each shoulder at upperDeg below level and bend at the elbow to forearmDir (for the left arm, mirrored for the right).
func posedArmBones(upperDeg float64, forearmDir cadcore.Vec3) []RagdollBone {
	bones := sampleHumanoidBones()
	for side, sx := range map[string]float64{"Left": 1, "Right": -1} {
		mirror := func(v cadcore.Vec3) cadcore.Vec3 { return cadcore.Vec3{X: sx * v.X, Y: v.Y, Z: v.Z} }
		s, c := math.Sincos(upperDeg * math.Pi / 180)
		shoulder := mirror(cadcore.Vec3{X: 0.20, Y: 1.45})
		elbow := shoulder.Add(mirror(cadcore.Vec3{X: c, Y: -s}).Scale(0.26))
		wrist := elbow.Add(mirror(forearmDir.Norm()).Scale(0.24))
		tip := wrist.Add(mirror(forearmDir.Norm()).Scale(0.14))
		for i := range bones {
			switch bones[i].Name {
			case side + "UpperArm":
				bones[i].JointPos, bones[i].Points = shoulder, rodPoints(shoulder, elbow, 0.045)
			case side + "LowerArm":
				bones[i].JointPos, bones[i].Points = elbow, rodPoints(elbow, wrist, 0.038)
			case side + "Hand":
				bones[i].JointPos, bones[i].Points = wrist, rodPoints(wrist, tip, 0.03)
			}
		}
	}
	return bones
}

// checkFlexesToward checks, for a limb straight at rest, that turning the child's own child (the hand, or the foot) about the hinge above child by a positive angle moves it along flexDir, and that 90 degrees of flexion leaves it on flexDir's side of the joint.
func checkFlexesToward(t *testing.T, rag *Ragdoll, child, tip string, flexDir cadcore.Vec3) {
	t.Helper()
	centers := map[string]cadcore.Vec3{}
	for _, b := range rag.Bodies {
		centers[b.Bone] = cadcore.Vec3{X: b.Center[0], Y: b.Center[1], Z: b.Center[2]}
	}
	for _, j := range rag.Joints {
		if j.Child != child {
			continue
		}
		anchor := cadcore.Vec3{X: j.Anchor[0], Y: j.Anchor[1], Z: j.Anchor[2]}
		axis := cadcore.Vec3{X: j.Axis[0], Y: j.Axis[1], Z: j.Axis[2]}
		v := centers[tip].Sub(anchor)
		if d := rotateAbout(v, axis, 10).Sub(v).Norm().Dot(flexDir); d < 0.9 {
			t.Errorf("%s: flexing by +10 deg moves %s %.3f along %v, want at least 0.9 (axis %v)", child, tip, d, flexDir, axis)
		}
		if d := rotateAbout(v, axis, 90).Norm().Dot(flexDir); d < 0.5 {
			t.Errorf("%s: flexed 90 deg, %s lies %.3f along %v from the joint, want at least 0.5 (axis %v)", child, tip, d, flexDir, axis)
		}
		if _, maxDeg := j.HingeLimitsDeg(); maxDeg < 90 {
			t.Errorf("%s: flexes at most %g deg, want at least 90", child, maxDeg)
		}
		return
	}
	t.Fatalf("no joint above %s", child)
}

// TestBuildRagdollHumanoidHingeAxes checks that elbows flex the forearm toward the front and knees the shin toward the back whatever bend the arms have at rest: an A-pose arm bent sideways and a T-pose arm sagging at the elbow, both out of the flexion plane, and an arm bent forward, whose rest bend is real flexion and counts against its range.
func TestBuildRagdollHumanoidHingeAxes(t *testing.T) {
	front, back := cadcore.Vec3{Z: 1}, cadcore.Vec3{Z: -1}
	for name, bones := range map[string][]RagdollBone{
		"t-pose":               sampleHumanoidBones(),
		"a-pose bent sideways": posedArmBones(50, cadcore.Vec3{X: 0.342, Y: -0.940}),
		"t-pose sagging":       posedArmBones(0, cadcore.Vec3{X: 0.966, Y: -0.259}),
	} {
		t.Run(name, func(t *testing.T) {
			rag, err := BuildRagdoll(bones, RagdollOptions{})
			if err != nil {
				t.Fatal(err)
			}
			for _, side := range []string{"Left", "Right"} {
				checkFlexesToward(t, rag, side+"LowerArm", side+"Hand", front)
				checkFlexesToward(t, rag, side+"LowerLeg", side+"Foot", back)
			}
		})
	}

	// An elbow bent 60 degrees forward at rest keeps its bend's own axis, flexes further toward the shoulder and has 60 degrees less range left.
	bent, err := BuildRagdoll(posedArmBones(45, cadcore.Vec3{X: 0.354, Y: -0.354, Z: 0.866}), RagdollOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pos := map[string]cadcore.Vec3{}
	for _, b := range bent.Bodies {
		pos[b.Bone] = cadcore.Vec3{X: b.Center[0], Y: b.Center[1], Z: b.Center[2]}
	}
	for _, j := range bent.Joints {
		pos[j.Child+"@"] = cadcore.Vec3{X: j.Anchor[0], Y: j.Anchor[1], Z: j.Anchor[2]}
	}
	for _, side := range []string{"Left", "Right"} {
		for _, j := range bent.Joints {
			if j.Child != side+"LowerArm" {
				continue
			}
			sx := map[string]float64{"Left": 1, "Right": -1}[side]
			axis := cadcore.Vec3{X: j.Axis[0], Y: j.Axis[1], Z: j.Axis[2]}
			if want := (cadcore.Vec3{X: -1, Y: -sx}).Norm(); axis.Dot(want) < 0.99 {
				t.Errorf("%s bent elbow axis = %v, want about %v", side, axis, want)
			}
			anchor, shoulder := pos[j.Child+"@"], pos[side+"UpperArm@"]
			v := pos[side+"Hand"].Sub(anchor)
			if before, after := anchor.Add(v).Sub(shoulder).Len(), anchor.Add(rotateAbout(v, axis, 10)).Sub(shoulder).Len(); after >= before {
				t.Errorf("%s bent elbow: flexing by +10 deg moves the hand from %.3f to %.3f from the shoulder, want closer", side, before, after)
			}
			if math.Abs(j.Bend.MaxDeg-85) > 2 || j.Bend.MinDeg > -60 {
				t.Errorf("%s bent elbow bend = %+v, want about [-65, 85]", side, *j.Bend)
			}
		}
	}
}

// TestHumanoidFrame checks the up and forward read from the sample humanoid's bones, and that a quadruped, which has no arms, gets none and keeps the hinge axes it always had.
func TestHumanoidFrame(t *testing.T) {
	bones := sampleHumanoidBones()
	rag, err := BuildRagdoll(bones, RagdollOptions{})
	if err != nil {
		t.Fatal(err)
	}
	jointPos := map[string]cadcore.Vec3{}
	for _, b := range bones {
		jointPos[b.Name] = b.JointPos
	}
	f, ok := humanoidFrame(rag.Bodies, jointPos)
	if !ok || f.up.Dot(cadcore.Vec3{Y: 1}) < 0.999 || f.forward.Dot(cadcore.Vec3{Z: 1}) < 0.999 {
		t.Errorf("humanoid frame = %+v, %v, want up +Y and forward +Z", f, ok)
	}

	quad := []RagdollBone{
		{Name: "Hips", JointPos: cadcore.Vec3{Y: 0.7, Z: -0.4}, Points: boxPoints(cadcore.Vec3{Y: 0.7, Z: -0.4}, cadcore.Vec3{X: 0.15, Y: 0.12, Z: 0.15})},
		{Name: "Spine", Parent: "Hips", JointPos: cadcore.Vec3{Y: 0.7, Z: -0.25}, Points: boxPoints(cadcore.Vec3{Y: 0.7, Z: -0.1}, cadcore.Vec3{X: 0.14, Y: 0.11, Z: 0.15})},
		{Name: "HindLeftUpperLeg", Parent: "Hips", JointPos: cadcore.Vec3{X: 0.12, Y: 0.65, Z: -0.4}, Points: boxPoints(cadcore.Vec3{X: 0.12, Y: 0.45, Z: -0.4}, cadcore.Vec3{X: 0.06, Y: 0.2, Z: 0.06})},
		{Name: "HindLeftLowerLeg", Parent: "HindLeftUpperLeg", JointPos: cadcore.Vec3{X: 0.12, Y: 0.25, Z: -0.4}, Points: rodPoints(cadcore.Vec3{X: 0.12, Y: 0.25, Z: -0.4}, cadcore.Vec3{X: 0.2, Y: 0.05, Z: -0.4}, 0.04)},
	}
	qrag, err := BuildRagdoll(quad, RagdollOptions{})
	if err != nil {
		t.Fatal(err)
	}
	qpos := map[string]cadcore.Vec3{}
	for _, b := range quad {
		qpos[b.Name] = b.JointPos
	}
	if f, ok := humanoidFrame(qrag.Bodies, qpos); ok {
		t.Errorf("quadruped frame = %+v, want none", f)
	}
	bodies := map[string]RagdollBody{}
	for _, b := range qrag.Bodies {
		bodies[b.Bone] = b
	}
	for _, j := range qrag.Joints {
		if j.Child == "HindLeftLowerLeg" {
			want := cleanVec3(inferJointAxis(bodies[j.Parent], bodies[j.Child], qpos[j.Child], JointHinge))
			if j.Axis != want {
				t.Errorf("quadruped hind knee axis = %v, want the rest-bend axis %v", j.Axis, want)
			}
		}
	}
}
