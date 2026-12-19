package sceneclothproxy

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// dqsLBS returns the tube posed by pose under linear blend skinning, as the renderer draws it.
func dqsLBS(t *testing.T, pose *scenelod.PoseAsset) []math3d.Vec3 {
	t.Helper()
	b := csTestCylinder(t)
	if err := applyPoseAsset(b, pose); err != nil {
		t.Fatal(err)
	}
	posed, world := b.Drawables[0].PosedMesh(0)
	out := make([]math3d.Vec3, len(posed.Positions))
	for v, p := range posed.Positions {
		out[v] = world.TransformPoint(p)
	}
	return out
}

// dqsRun freezes the tube at pose under dual quaternion skinning.
func dqsRun(t *testing.T, pose *scenelod.PoseAsset, opts DQSOptions) ([]math3d.Vec3, DQSReport) {
	t.Helper()
	b := csTestCylinder(t)
	rep, err := DQSPose(b, CorrectivePose{Pose: pose}, opts)
	if err != nil {
		t.Fatal(err)
	}
	p := b.Drawables[0].Parts[0]
	if p.Skin != nil || b.Drawables[0].Skin != nil {
		t.Fatal("static output keeps its skin")
	}
	return p.Mesh.Positions, rep
}

func TestDQSRestPoseIsIdentity(t *testing.T) {
	b := csTestCylinder(t)
	in := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)
	rep, err := DQSPose(b, CorrectivePose{}, DefaultDQSOptions())
	if err != nil {
		t.Fatal(err)
	}
	for v, q := range b.Drawables[0].Parts[0].Mesh.Positions {
		if d := q.Sub(in[v]).Len(); d > 1e-6 {
			t.Fatalf("vertex %d moved %g at rest", v, d)
		}
	}
	if rep.Vertices != len(in) || rep.Drawables != 1 || rep.Frames != 1 || rep.ScaledJoints != 0 {
		t.Fatalf("report %+v", rep)
	}
}

func TestDQSRigidWholeRigMatchesLBS(t *testing.T) {
	for name, bp := range map[string]scenelod.BonePose{
		"rigid":  {Translation: &[3]float64{0.3, -0.2, 0.7}, Quaternion: quatArr(math3d.Vec3{X: 1, Y: 2, Z: 0.5}.Norm(), 63)},
		"scaled": {Translation: &[3]float64{0.3, -0.2, 0.7}, Quaternion: quatArr(math3d.Vec3{X: 1, Y: 2, Z: 0.5}.Norm(), 63), Scale: &[3]float64{2, 2, 2}},
	} {
		pose := &scenelod.PoseAsset{Bones: map[string]scenelod.BonePose{"j0": bp}}
		want := dqsLBS(t, pose)
		got, rep := dqsRun(t, pose, DefaultDQSOptions())
		for v := range want {
			if d := got[v].Sub(want[v]).Len(); d > 1e-5 {
				t.Fatalf("%s: vertex %d is %g from linear blend skinning", name, v, d)
			}
		}
		if (name == "scaled") != (rep.ScaledJoints > 0) {
			t.Fatalf("%s: scaled joints %d", name, rep.ScaledJoints)
		}
	}
}

func TestDQSTwistKeepsRadius(t *testing.T) {
	for _, deg := range []float64{90, 180} {
		pose := &scenelod.PoseAsset{Bones: map[string]scenelod.BonePose{"j1": {Quaternion: quatArr(math3d.Vec3{Y: 1}, deg)}}}
		lbs := csMidRadius(dqsLBS(t, pose))
		got, rep := dqsRun(t, pose, DefaultDQSOptions())
		dqs := csMidRadius(got)
		t.Logf("%v degrees: mid radius ratio lbs %.3f dqs %.3f (max correction %.3f)", deg, lbs, dqs, rep.MaxCorrection)
		if dqs < 0.9 || dqs > 1.1 || lbs > 0.8 {
			t.Fatalf("%v degrees: mid radius ratio lbs %.3f dqs %.3f, want dqs near 1 where lbs collapses", deg, lbs, dqs)
		}
	}
}

// dqsTubeVolume returns the volume csTestCylinder's tube encloses at pos once each open end is capped by a fan around its ring's centroid.
func dqsTubeVolume(pos []math3d.Vec3) float64 {
	row := csTestSegs + 1
	tri := func(a, b, c csVec) float64 { return csDot(a, csCross(b, c)) / 6 }
	at := func(r, s int) csVec { return csOf(pos[r*row+s]) }
	var vol float64
	for r := range csTestRings {
		for s := range csTestSegs {
			a, b, c, d := at(r, s), at(r, s+1), at(r+1, s), at(r+1, s+1)
			vol += tri(a, c, b) + tri(b, c, d)
		}
	}
	for _, r := range []int{0, csTestRings} {
		var ctr csVec
		for s := range csTestSegs {
			ctr = csAdd(ctr, at(r, s))
		}
		ctr = csMul(ctr, 1.0/csTestSegs)
		for s := range csTestSegs {
			if r == 0 {
				vol += tri(ctr, at(r, s), at(r, s+1))
			} else {
				vol += tri(ctr, at(r, s+1), at(r, s))
			}
		}
	}
	return math.Abs(vol)
}

func TestDQSBendLosesLessVolume(t *testing.T) {
	rest := dqsTubeVolume(csTestCylinder(t).Drawables[0].Parts[0].Mesh.Positions)
	pose := &scenelod.PoseAsset{Bones: map[string]scenelod.BonePose{"j1": {Quaternion: quatArr(math3d.Vec3{X: 1}, 100)}}}
	lbs := dqsTubeVolume(dqsLBS(t, pose)) / rest
	got, _ := dqsRun(t, pose, DefaultDQSOptions())
	dqs := dqsTubeVolume(got) / rest
	t.Logf("bend 100 degrees: volume ratio lbs %.4f dqs %.4f", lbs, dqs)
	if math.Abs(1-dqs) >= math.Abs(1-lbs) || lbs > 0.99 {
		t.Fatalf("volume ratio lbs %.4f dqs %.4f: want DQS closer to the rest volume", lbs, dqs)
	}
}

func TestDQSBlendAntipodalQuaternions(t *testing.T) {
	rot := func(deg float64) csAffine {
		q := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(deg*math.Pi/180))
		return csAffineOf(q.ToMat4())
	}
	ident := csAffine{m: csIdentity3}
	negate := func(j dqsJoint) dqsJoint {
		for i := range 4 {
			j.q[i], j.d[i] = -j.q[i], -j.d[i]
		}
		return j
	}
	// +170 and -170 degrees about Y lie 20 degrees apart through 180. Written in opposite hemispheres, as a matrix's quaternion can come out, blending them without the flip turns the vertex the long way, to 0 degrees.
	js := []dqsJoint{newDQSJoint(rot(170), ident), newDQSJoint(rot(-170), ident)}
	if js[0].q.Dot(js[1].q) > 0 {
		js[1] = negate(js[1])
	}
	a, ok := dqsBlend([4]uint16{0, 1}, math3d.Vec4{X: 0.5, Y: 0.5}, js)
	if !ok {
		t.Fatal("blend vanished")
	}
	if got := a.Apply(csVec{1, 0, 0}); csLen(csSub(got, csVec{-1, 0, 0})) > 1e-9 {
		t.Fatalf("half way between +170 and -170 degrees maps +X to %v, want -X", got)
	}

	// The same rotation as q and -q blends to that rotation instead of cancelling, whichever joint weighs more.
	same := newDQSJoint(rot(40), ident)
	neg := negate(same)
	for _, w := range []math3d.Vec4{{X: 0.5, Y: 0.5}, {X: 0.2, Y: 0.8}, {X: 0.8, Y: 0.2}} {
		a, ok := dqsBlend([4]uint16{0, 1}, w, []dqsJoint{same, neg})
		if !ok {
			t.Fatalf("weights %v: q and -q cancelled", w)
		}
		want := rot(40)
		for i := range 9 {
			if math.Abs(a.m[i]-want.m[i]) > 1e-6 {
				t.Fatalf("weights %v: blended %v, want %v", w, a.m, want.m)
			}
		}
	}
}

func TestDQSJointSplitsScaleExactly(t *testing.T) {
	q := math3d.QuatFromAxisAngle(math3d.Vec3{X: 0.3, Y: 1, Z: -0.4}.Norm(), 1.3)
	bindQ := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1, Y: 0.2}.Norm(), 0.7)
	bind := csAffineOf(math3d.Translate(math3d.Vec3{X: 0.2, Y: 1.5, Z: -0.3}).Mul(bindQ.ToMat4()))
	for name, s := range map[string]math3d.Vec3{"stretch": {X: 1, Y: 1.8, Z: 1}, "squash": {X: 0.5, Y: 2, Z: 0.7}, "mirror": {X: -1, Y: 1, Z: 1}} {
		m := csAffineOf(math3d.Translate(math3d.Vec3{X: 1, Y: -2, Z: 0.5}).Mul(q.ToMat4()).Mul(math3d.Scale(s)))
		j := newDQSJoint(m, bind)
		if !j.scaled {
			t.Fatalf("%s: joint not split", name)
		}
		a, ok := dqsBlend([4]uint16{0}, math3d.Vec4{X: 1}, []dqsJoint{j})
		if !ok {
			t.Fatalf("%s: blend vanished", name)
		}
		for _, p := range []csVec{{0, 0, 0}, {1, 2, 3}, {-0.5, 0.25, 4}} {
			if d := csLen(csSub(a.Apply(p), m.Apply(p))); d > 1e-9 {
				t.Fatalf("%s: one joint's blend misses its matrix by %g at %v", name, d, p)
			}
		}
	}
}

func TestDQSDeterministicMixAndVGroup(t *testing.T) {
	pose := &scenelod.PoseAsset{Bones: map[string]scenelod.BonePose{"j1": {Quaternion: quatArr(math3d.Vec3{X: 1, Y: 1}.Norm(), 120)}}}
	full, _ := dqsRun(t, pose, DefaultDQSOptions())
	again, _ := dqsRun(t, pose, DefaultDQSOptions())
	for v := range full {
		if full[v] != again[v] {
			t.Fatalf("vertex %d differs between runs", v)
		}
	}
	lbs := dqsLBS(t, pose)
	zero, _ := dqsRun(t, pose, DQSOptions{Mix: 0})
	half, _ := dqsRun(t, pose, DQSOptions{Mix: 0.5})
	for v := range lbs {
		if d := zero[v].Sub(lbs[v]).Len(); d > 1e-6 {
			t.Fatalf("mix 0: vertex %d is %g from linear blend skinning", v, d)
		}
		mid := lbs[v].Add(full[v]).Scale(0.5)
		if d := half[v].Sub(mid).Len(); d > 1e-5 {
			t.Fatalf("mix 0.5: vertex %d is %g from half way", v, d)
		}
	}

	rest := csTestCylinder(t).Drawables[0].Parts[0].Mesh.Positions
	for _, invert := range []bool{false, true} {
		got, _ := dqsRun(t, pose, DQSOptions{Mix: 1, VGroup: "joint:j1", InvertVGroup: invert})
		moved := 0
		for v := range got {
			outside := rest[v].Y < 0.45
			if invert {
				outside = rest[v].Y > 1.55
			}
			d := got[v].Sub(lbs[v]).Len()
			if outside && d > 1e-6 {
				t.Fatalf("invert=%v: vertex %d outside the group moved %g", invert, v, d)
			}
			if d > 1e-4 {
				moved++
			}
		}
		if moved == 0 {
			t.Fatalf("invert=%v: the vertex group changed nothing", invert)
		}
	}
	if _, err := DQSPose(csTestCylinder(t), CorrectivePose{Pose: pose}, DQSOptions{Mix: 1, VGroup: "joint:nope"}); err == nil {
		t.Fatal("unknown vertex group joint accepted")
	}
	if _, err := DQSPose(csTestCylinder(t), CorrectivePose{Pose: pose}, DQSOptions{Mix: 1.5}); err == nil {
		t.Fatal("mix 1.5 accepted")
	}
	b := csTestCylinder(t)
	b.Drawables[0].Parts[0].Skin = nil
	if _, err := DQSPose(b, CorrectivePose{}, DefaultDQSOptions()); err == nil {
		t.Fatal("rigid model accepted")
	}
}
