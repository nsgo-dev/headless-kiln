package animconstraints

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// rdTestBones are the test skeleton: name, parent and local translation, every rest rotation identity, the Hips a metre up and the feet 5 cm above the floor.
var rdTestBones = []struct {
	name   string
	parent int
	t      [3]float32
}{
	{"Hips", -1, [3]float32{0, 1, 0}},
	{"Spine", 0, [3]float32{0, 0.25, 0}},
	{"Head", 1, [3]float32{0, 0.35, 0}},
	{"LeftUpperArm", 1, [3]float32{0.2, 0.25, 0}},
	{"LeftLowerArm", 3, [3]float32{0.3, 0, 0}},
	{"RightUpperArm", 1, [3]float32{-0.2, 0.25, 0}},
	{"RightLowerArm", 5, [3]float32{-0.3, 0, 0}},
	{"LeftUpperLeg", 0, [3]float32{0.1, -0.05, 0}},
	{"LeftLowerLeg", 7, [3]float32{0, -0.45, 0}},
	{"RightUpperLeg", 0, [3]float32{-0.1, -0.05, 0}},
	{"RightLowerLeg", 9, [3]float32{0, -0.45, 0}},
}

// rdTestGLB builds the test skeleton with the clip "run": the Hips move 3 m along +Z over a second and the left thigh swings 30 degrees about X and back.
func rdTestGLB(t *testing.T) []byte {
	t.Helper()
	var bin []byte
	var views, accessors []map[string]any
	add := func(vals []float32, typ string, minmax bool) int {
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": 4 * len(vals)})
		acc := map[string]any{"bufferView": len(views) - 1, "componentType": 5126, "count": len(vals) / map[string]int{"SCALAR": 1, "VEC3": 3, "VEC4": 4}[typ], "type": typ}
		if minmax {
			acc["min"], acc["max"] = []float32{slices.Min(vals)}, []float32{slices.Max(vals)}
		}
		accessors = append(accessors, acc)
		return len(accessors) - 1
	}
	xq := func(deg float64) []float32 {
		h := deg * math.Pi / 360
		return []float32{float32(math.Sin(h)), 0, 0, float32(math.Cos(h))}
	}
	keys := add([]float32{0, 0.5, 1}, "SCALAR", true)
	hips := add([]float32{0, 1, 0, 0, 1, 1.5, 0, 1, 3}, "VEC3", false)
	thigh := add(slices.Concat(xq(0), xq(-30), xq(0)), "VEC4", false)
	nodes := make([]map[string]any, len(rdTestBones))
	for i, b := range rdTestBones {
		nodes[i] = map[string]any{"name": b.name, "translation": b.t}
		for j, c := range rdTestBones {
			if c.parent == i {
				ch, _ := nodes[i]["children"].([]int)
				nodes[i]["children"] = append(ch, j)
			}
		}
	}
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  nodes,
		"animations": []map[string]any{{
			"name": "run",
			"samplers": []map[string]any{
				{"input": keys, "output": hips, "interpolation": "LINEAR"},
				{"input": keys, "output": thigh, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				{"sampler": 1, "target": map[string]any{"node": 7, "path": "rotation"}},
			},
		}},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": views,
		"accessors":   accessors,
	}
	return asttPackTestGLB(t, doc, bin)
}

// rdTestRig is a hand-made ragdoll for the test skeleton, as kiln collision -ragdoll would fit it.
func rdTestRig() animrootmotion.RagdollRig {
	s := math.Sqrt(0.5)
	alongX := [4]float64{0, 0, -s, s} // local Y turned onto +X
	id := [4]float64{0, 0, 0, 1}
	capX := func(bone string, x, mass float64) animrootmotion.RagdollBody {
		return animrootmotion.RagdollBody{Bone: bone, Shape: animrootmotion.RagdollCapsule, Center: [3]float64{x, 1.5, 0}, Rotation: alongX, Radius: 0.05, Height: 0.3, Mass: mass}
	}
	capY := func(bone string, x, y, mass float64) animrootmotion.RagdollBody {
		return animrootmotion.RagdollBody{Bone: bone, Shape: animrootmotion.RagdollCapsule, Center: [3]float64{x, y, 0}, Rotation: id, Radius: 0.06, Height: 0.45, Mass: mass}
	}
	cone := func(p, c string, anchor, axis [3]float64, s1, s2, tmin, tmax float64) animrootmotion.RagdollJoint {
		return animrootmotion.RagdollJoint{Parent: p, Child: c, Type: animrootmotion.RagdollConeTwist, Anchor: anchor, Axis: axis, Swing1Deg: s1, Swing2Deg: s2, TwistMinDeg: tmin, TwistMaxDeg: tmax}
	}
	hinge := func(p, c string, anchor, axis [3]float64, s1 float64) animrootmotion.RagdollJoint {
		return animrootmotion.RagdollJoint{Parent: p, Child: c, Type: animrootmotion.RagdollHinge, Anchor: anchor, Axis: axis, Swing1Deg: s1}
	}
	return animrootmotion.RagdollRig{
		Bodies: []animrootmotion.RagdollBody{
			{Bone: "Hips", Shape: animrootmotion.RagdollBox, Center: [3]float64{0, 1, 0}, Rotation: id, HalfExtents: [3]float64{0.15, 0.08, 0.1}, Mass: 10},
			{Bone: "Spine", Shape: animrootmotion.RagdollBox, Center: [3]float64{0, 1.375, 0}, Rotation: id, HalfExtents: [3]float64{0.15, 0.12, 0.1}, Mass: 15},
			{Bone: "Head", Shape: animrootmotion.RagdollSphere, Center: [3]float64{0, 1.7, 0}, Rotation: id, Radius: 0.1, Mass: 5},
			capX("LeftUpperArm", 0.35, 2), capX("LeftLowerArm", 0.65, 1.5),
			capX("RightUpperArm", -0.35, 2), capX("RightLowerArm", -0.65, 1.5),
			capY("LeftUpperLeg", 0.1, 0.725, 7), capY("LeftLowerLeg", 0.1, 0.275, 4),
			capY("RightUpperLeg", -0.1, 0.725, 7), capY("RightLowerLeg", -0.1, 0.275, 4),
		},
		Joints: []animrootmotion.RagdollJoint{
			cone("Hips", "Spine", [3]float64{0, 1.25, 0}, [3]float64{0, 1, 0}, 30, 25, -25, 25),
			cone("Spine", "Head", [3]float64{0, 1.6, 0}, [3]float64{0, 1, 0}, 40, 30, -45, 45),
			cone("Spine", "LeftUpperArm", [3]float64{0.2, 1.5, 0}, [3]float64{1, 0, 0}, 85, 60, -60, 75),
			hinge("LeftUpperArm", "LeftLowerArm", [3]float64{0.5, 1.5, 0}, [3]float64{0, 1, 0}, 145),
			cone("Spine", "RightUpperArm", [3]float64{-0.2, 1.5, 0}, [3]float64{-1, 0, 0}, 85, 60, -60, 75),
			hinge("RightUpperArm", "RightLowerArm", [3]float64{-0.5, 1.5, 0}, [3]float64{0, 1, 0}, 145),
			cone("Hips", "LeftUpperLeg", [3]float64{0.1, 0.95, 0}, [3]float64{0, -1, 0}, 90, 50, -35, 35),
			hinge("LeftUpperLeg", "LeftLowerLeg", [3]float64{0.1, 0.5, 0}, [3]float64{1, 0, 0}, 135),
			cone("Hips", "RightUpperLeg", [3]float64{-0.1, 0.95, 0}, [3]float64{0, -1, 0}, 90, 50, -35, 35),
			hinge("RightUpperLeg", "RightLowerLeg", [3]float64{-0.1, 0.5, 0}, [3]float64{1, 0, 0}, 135),
		},
	}
}

func rdOpts(o animrootmotion.RagdollBakeOptions) animrootmotion.RagdollBakeOptions {
	o.Rig = rdTestRig()
	o.FPS = cmp.Or(o.FPS, 30)
	o.Substeps = cmp.Or(o.Substeps, 10)
	if o.Duration == 0 {
		o.Duration = 1
	}
	if o.ClipName == "" {
		o.ClipName = "ragdoll"
	}
	return o
}

func rdBake(t *testing.T, o animrootmotion.RagdollBakeOptions) ([]byte, animrootmotion.RagdollBakeReport, *animrootmotion.RagdollTrace) {
	t.Helper()
	out, rep, tr, err := animrootmotion.InternalBakeRagdoll(rdTestGLB(t), rdOpts(o))
	if err != nil {
		t.Fatal(err)
	}
	return out, rep, tr
}

// rdClipPose poses doc with the clip named name at key k and returns the world position of every bone.
func rdClipPose(t *testing.T, doc *gltf.Document, name string, k int) map[string]animrootmotion.V3 {
	t.Helper()
	ai := animcore.FindAnimationIndex(doc, name)
	if ai < 0 {
		t.Fatalf("no clip %q in %v", name, animcore.AvailableClipNames(doc))
	}
	p := animrootmotion.NewDrvPose(doc)
	p.Reset()
	for _, ch := range doc.Animations[ai].Channels {
		p.Set(ch.TargetNode, ch.Path, ch.Values[k*ch.Stride:(k+1)*ch.Stride])
	}
	out := map[string]animrootmotion.V3{}
	for i, nd := range doc.Nodes {
		loc, _, _ := animrootmotion.MatDecompose(p.WorldMatrix(i))
		out[nd.Name] = loc
	}
	return out
}

// TestRagdollDropSettlesOnGround drops the rest pose onto a floor 30 cm below its feet: it falls, comes to rest above the floor, holds every joint together and inside its limits in every frame, and the clip puts every bone where its body says.
func TestRagdollDropSettlesOnGround(t *testing.T) {
	const ground = -0.3
	out, rep, tr := rdBake(t, animrootmotion.RagdollBakeOptions{Ground: true, GroundY: ground, Duration: 6, Seed: 3})
	rig := rdTestRig()
	if rep.Bodies != len(rig.Bodies) || rep.Joints != len(rig.Joints) || rep.Keys != 181 || rep.Root != "Hips" {
		t.Fatalf("report %+v", rep)
	}
	if rep.RootEnd[1] > rep.RootStart[1]-0.5 {
		t.Errorf("root went from %v to %v, want it to fall at least 0.5 m", rep.RootStart, rep.RootEnd)
	}
	if rep.FinalSpeed > 0.05 || rep.FinalAngularSpeed > 0.25 {
		t.Errorf("final speeds %g m/s and %g rad/s, want the ragdoll at rest", rep.FinalSpeed, rep.FinalAngularSpeed)
	}
	last := len(tr.Pos) - 1
	settle := tr.Pos[last-15][0][1] - tr.Pos[last][0][1]
	if math.Abs(settle) > 0.01 {
		t.Errorf("root height moved %g m over the last half second", settle)
	}
	for f, low := range tr.Lowest {
		if low < ground-0.02 {
			t.Fatalf("frame %d: lowest body at %g, below the ground at %g", f, low, ground)
		}
	}
	if rep.LowestPoint > ground+0.02 {
		t.Errorf("lowest point %g never reached the ground at %g", rep.LowestPoint, ground)
	}
	if rep.MaxJointGap > 0.01 || rep.MaxLimitExcessDeg > 2 {
		t.Errorf("joints drifted %g m apart and %g degrees past their limits", rep.MaxJointGap, rep.MaxLimitExcessDeg)
	}

	bone := map[string]int{}
	for i, b := range rig.Bodies {
		bone[b.Bone] = i
	}
	rot0 := tr.Rot[0]
	for f := range tr.Pos {
		pos, rot := tr.Pos[f], tr.Rot[f]
		for _, j := range rig.Joints {
			p, c := bone[j.Parent], bone[j.Child]
			// Joints stay connected: the anchor carried by the child body meets the one carried by the parent body.
			lp := animrootmotion.RotateV3(animrootmotion.QuatConj64(rot0[p]), animrootmotion.V3sub(j.Anchor, tr.Pos[0][p]))
			lc := animrootmotion.RotateV3(animrootmotion.QuatConj64(rot0[c]), animrootmotion.V3sub(j.Anchor, tr.Pos[0][c]))
			ap := animrootmotion.V3add(pos[p], animrootmotion.RotateV3(rot[p], lp))
			ac := animrootmotion.V3add(pos[c], animrootmotion.RotateV3(rot[c], lc))
			if d := animrootmotion.V3len(animrootmotion.V3sub(ap, ac)); d > 0.01 {
				t.Fatalf("frame %d: joint %s-%s anchors %g m apart", f, j.Parent, j.Child, d)
			}
			// Limits hold: a hinge turns no further than its range, a cone-twist no further than its swing and twist together.
			rel := animrootmotion.QuatMul64(animrootmotion.QuatMul64(animrootmotion.QuatConj64(rot[p]), rot[c]), animrootmotion.QuatConj64(animrootmotion.QuatMul64(animrootmotion.QuatConj64(rot0[p]), rot0[c])))
			ang := animrootmotion.V3len(animrootmotion.QuatLog64(rel.Norm())) * 180 / math.Pi
			bound := j.Swing1Deg
			if j.Type == animrootmotion.RagdollConeTwist {
				bound = math.Hypot(max(j.Swing1Deg, j.Swing2Deg), max(-j.TwistMinDeg, j.TwistMaxDeg))
			}
			if ang > bound+2 {
				t.Fatalf("frame %d: joint %s-%s turned %.2f degrees, limit %.2f", f, j.Parent, j.Child, ang, bound)
			}
		}
	}

	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if names := animcore.AvailableClipNames(doc); !slices.Equal(names, []string{"run", "ragdoll"}) {
		t.Fatalf("clips %v, want run kept and ragdoll added", names)
	}
	for _, f := range []int{0, 20, 60, last} {
		world := rdClipPose(t, doc, "ragdoll", f)
		for i, b := range rig.Bodies {
			// The bone's joint as the body carries it, against where the clip puts the bone.
			restJoint := rdTestRestWorld()[b.Bone]
			off := animrootmotion.V3sub(restJoint, tr.Pos[0][i])
			want := animrootmotion.V3add(tr.Pos[f][i], animrootmotion.RotateV3(animrootmotion.QuatMul64(tr.Rot[f][i], animrootmotion.QuatConj64(rot0[i])), off))
			if d := animrootmotion.V3len(animrootmotion.V3sub(world[b.Bone], want)); d > 0.012 {
				t.Errorf("frame %d: clip puts %s at %v, its body at %v (%g m)", f, b.Bone, world[b.Bone], want, d)
			}
		}
	}
}

func rdTestRestWorld() map[string]animrootmotion.V3 {
	out := map[string]animrootmotion.V3{}
	pos := make([]animrootmotion.V3, len(rdTestBones))
	for i, b := range rdTestBones {
		p := animrootmotion.V3{float64(b.t[0]), float64(b.t[1]), float64(b.t[2])}
		if b.parent >= 0 {
			p = animrootmotion.V3add(p, pos[b.parent])
		}
		pos[i] = p
		out[b.name] = p
	}
	return out
}

// TestRagdollImpulseMovesHitSideFirst pushes the left forearm forward: within a few frames the left arm has moved and the right has not.
func TestRagdollImpulseMovesHitSideFirst(t *testing.T) {
	_, _, tr := rdBake(t, animrootmotion.RagdollBakeOptions{Impulses: []animrootmotion.RagdollImpulse{{Bone: "LeftLowerArm", Impulse: [3]float64{0, 0, 4}}}, Duration: 0.2})
	rig := rdTestRig()
	idx := func(name string) int {
		return slices.IndexFunc(rig.Bodies, func(b animrootmotion.RagdollBody) bool { return b.Bone == name })
	}
	l, r := idx("LeftLowerArm"), idx("RightLowerArm")
	f := 3
	dl, dr := tr.Pos[f][l][2]-tr.Pos[0][l][2], tr.Pos[f][r][2]-tr.Pos[0][r][2]
	if dl < 0.05 || dl < 4*math.Abs(dr) {
		t.Errorf("after %d frames the left forearm moved %g m forward and the right %g m", f, dl, dr)
	}
}

// TestRagdollFromClipBlendIn starts from the run at 0.5 s: the first key is exactly the run's pose, and the ragdoll carries the run's forward speed.
func TestRagdollFromClipBlendIn(t *testing.T) {
	glb := rdTestGLB(t)
	out, rep, tr := rdBake(t, animrootmotion.RagdollBakeOptions{FromClip: "run", FromTime: 0.5, BlendIn: 0.3, Ground: true, Duration: 0.5})
	if rep.FromClip != "run" || rep.Channels != len(rdTestRig().Bodies)+1 {
		t.Fatalf("report %+v", rep)
	}
	src, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	run := src.Animations[animcore.FindAnimationIndex(src, "run")]
	ai := animcore.FindAnimationIndex(doc, "ragdoll")
	for _, ch := range doc.Animations[ai].Channels {
		got := ch.Values[:ch.Stride]
		nd := src.Nodes[ch.TargetNode]
		want := []float32{nd.Rotation.X, nd.Rotation.Y, nd.Rotation.Z, nd.Rotation.W}
		if ch.Path == gltf.PathTranslation {
			want = []float32{nd.Translation.X, nd.Translation.Y, nd.Translation.Z}
		}
		for _, sc := range run.Channels {
			if sc.TargetNode == ch.TargetNode && sc.Path == ch.Path {
				want = animcore.SampleOrigChannelFlat(sc, 0.5)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s %s at the first key = %v, want the run's %v", nd.Name, ch.Path, got, want)
		}
	}
	if v := (tr.Pos[3][0][2] - tr.Pos[0][0][2]) / 0.1; v < 2 {
		t.Errorf("hips moved forward at %g m/s, want the run's 3 m/s carried on", v)
	}
	if _, _, err := animrootmotion.BakeRagdoll(glb, rdOpts(animrootmotion.RagdollBakeOptions{FromClip: "run", FromTime: 2})); err == nil || !strings.Contains(err.Error(), "past the end") {
		t.Errorf("from-time past the clip: %v", err)
	}
}

// TestRagdollMotorHoldsPose keeps the rest pose with a full-strength motor much closer than a limp ragdoll does.
func TestRagdollMotorHoldsPose(t *testing.T) {
	dev := func(motor float64) float64 {
		_, _, tr := rdBake(t, animrootmotion.RagdollBakeOptions{Motor: motor, Duration: 0.5, Seed: 1})
		rig := rdTestRig()
		bone := map[string]int{}
		for i, b := range rig.Bodies {
			bone[b.Bone] = i
		}
		last, worst := len(tr.Rot)-1, 0.0
		for _, j := range rig.Joints {
			p, c := bone[j.Parent], bone[j.Child]
			rel := animrootmotion.QuatMul64(animrootmotion.QuatConj64(tr.Rot[last][p]), tr.Rot[last][c])
			rel0 := animrootmotion.QuatMul64(animrootmotion.QuatConj64(tr.Rot[0][p]), tr.Rot[0][c])
			worst = max(worst, animrootmotion.V3len(animrootmotion.QuatLog64(animrootmotion.QuatMul64(rel, animrootmotion.QuatConj64(rel0)).Norm())))
		}
		return worst * 180 / math.Pi
	}
	limp, held := dev(0), dev(1)
	if held > 10 || held > limp/3 {
		t.Errorf("worst joint deviation with motor 1 = %.2f degrees, limp %.2f", held, limp)
	}
}

// TestRagdollDeterministic bakes twice to the same bytes.
func TestRagdollDeterministic(t *testing.T) {
	o := animrootmotion.RagdollBakeOptions{Ground: true, Seed: 7, Impulses: []animrootmotion.RagdollImpulse{{Bone: "Head", Impulse: [3]float64{1, 0, 0}}}, Duration: 0.5}
	a, _, _ := rdBake(t, o)
	b, _, _ := rdBake(t, o)
	if !bytes.Equal(a, b) {
		t.Error("two bakes differ")
	}
}

func TestRagdollErrors(t *testing.T) {
	glb := rdTestGLB(t)
	for _, tc := range []struct {
		name string
		edit func(*animrootmotion.RagdollBakeOptions)
		want string
	}{
		{"clip exists", func(o *animrootmotion.RagdollBakeOptions) { o.ClipName = "run" }, "already has a clip"},
		{"no clip", func(o *animrootmotion.RagdollBakeOptions) { o.FromClip = "walk" }, `no clip "walk"`},
		{"unknown bone", func(o *animrootmotion.RagdollBakeOptions) { o.Rig.Bodies[0].Bone = "Pelvis" }, `"Pelvis" is not a node`},
		{"unknown impulse", func(o *animrootmotion.RagdollBakeOptions) {
			o.Impulses = []animrootmotion.RagdollImpulse{{Bone: "Tail"}}
		}, `impulse bone "Tail"`},
		{"blend without clip", func(o *animrootmotion.RagdollBakeOptions) { o.BlendIn = 0.2 }, "need a source clip"},
		{"bad joint", func(o *animrootmotion.RagdollBakeOptions) { o.Rig.Joints[0].Type = "ball" }, "type must be"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := rdOpts(animrootmotion.RagdollBakeOptions{})
			tc.edit(&o)
			if _, _, err := animrootmotion.BakeRagdoll(glb, o); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// rdBentRig is rdTestRig with hinges as kiln collision -ragdoll fits them: each axis turned so a positive angle flexes the joint (a forearm forward, a shin back) and a signed bend range from 5 degrees past straight.
func rdBentRig() animrootmotion.RagdollRig {
	rig := rdTestRig()
	axes := map[string][3]float64{"LeftLowerArm": {0, -1, 0}, "RightLowerArm": {0, 1, 0}, "LeftLowerLeg": {1, 0, 0}, "RightLowerLeg": {1, 0, 0}}
	for i, j := range rig.Joints {
		if ax, ok := axes[j.Child]; ok {
			rig.Joints[i].Axis = ax
			rig.Joints[i].Bend = &animrootmotion.RagdollBend{MinDeg: -5, MaxDeg: j.Swing1Deg}
		}
	}
	return rig
}

// rdWorstHyperextension returns, over every frame of tr, how far in degrees any knee or elbow turned against its flexion (shin forward, forearm back) from the rest pose.
func rdWorstHyperextension(rig animrootmotion.RagdollRig, tr *animrootmotion.RagdollTrace) float64 {
	flexAxes := map[string][3]float64{"LeftLowerArm": {0, -1, 0}, "RightLowerArm": {0, 1, 0}, "LeftLowerLeg": {1, 0, 0}, "RightLowerLeg": {1, 0, 0}}
	idx := map[string]int{}
	for i, b := range rig.Bodies {
		idx[b.Bone] = i
	}
	worst := 0.0
	for _, j := range rig.Joints {
		ax, ok := flexAxes[j.Child]
		if !ok {
			continue
		}
		p, c := idx[j.Parent], idx[j.Child]
		rest := animrootmotion.QuatMul64(animrootmotion.QuatConj64(tr.Rot[0][p]), tr.Rot[0][c])
		localAx := animrootmotion.RotateV3(animrootmotion.QuatConj64(tr.Rot[0][p]), ax)
		for f := range tr.Rot {
			// The child's turn relative to the parent since rest, in the parent's frame, and its twist about the flexion axis.
			d := animrootmotion.QuatMul64(animrootmotion.QuatMul64(animrootmotion.QuatConj64(tr.Rot[f][p]), tr.Rot[f][c]), animrootmotion.QuatConj64(rest))
			ang := 2 * math.Atan2(d.X*localAx[0]+d.Y*localAx[1]+d.Z*localAx[2], d.W)
			if ang > math.Pi {
				ang -= 2 * math.Pi
			} else if ang < -math.Pi {
				ang += 2 * math.Pi
			}
			worst = max(worst, -ang*180/math.Pi)
		}
	}
	return worst
}

// TestRagdollHingesBendOneWay drops the ragdoll onto the floor with hits pushing its shins forward and forearms back: with bend ranges no knee or elbow folds backwards past a few degrees, where the symmetric hinges of older rigs do.
func TestRagdollHingesBendOneWay(t *testing.T) {
	hits := []animrootmotion.RagdollImpulse{
		{Bone: "LeftLowerLeg", Impulse: [3]float64{0, 0, 6}}, {Bone: "RightLowerLeg", Impulse: [3]float64{0, 0, 6}},
		{Bone: "LeftLowerArm", Impulse: [3]float64{0, 0, -3}}, {Bone: "RightLowerArm", Impulse: [3]float64{0, 0, -3}},
	}
	bake := func(rig animrootmotion.RagdollRig) (animrootmotion.RagdollBakeReport, *animrootmotion.RagdollTrace, []byte) {
		o := rdOpts(animrootmotion.RagdollBakeOptions{Ground: true, GroundY: -0.3, Duration: 2, Seed: 5, Impulses: hits})
		o.Rig = rig
		out, rep, tr, err := animrootmotion.InternalBakeRagdoll(rdTestGLB(t), o)
		if err != nil {
			t.Fatal(err)
		}
		return rep, tr, out
	}
	old := rdBentRig()
	for i := range old.Joints {
		old.Joints[i].Bend = nil
	}
	_, oldTr, _ := bake(old)
	if w := rdWorstHyperextension(old, oldTr); w < 20 {
		t.Fatalf("symmetric hinges folded back at most %.1f deg, want the hits to fold them past 20", w)
	}

	rig := rdBentRig()
	rep, tr, out := bake(rig)
	if w := rdWorstHyperextension(rig, tr); w > 8 {
		t.Errorf("a knee or elbow folded back %.1f deg, want at most a few", w)
	}
	if rep.MaxLimitExcessDeg > 5 {
		t.Errorf("max limit excess %g deg", rep.MaxLimitExcessDeg)
	}
	if _, _, again := bake(rig); !bytes.Equal(out, again) {
		t.Error("two bakes with bend ranges differ")
	}
}
