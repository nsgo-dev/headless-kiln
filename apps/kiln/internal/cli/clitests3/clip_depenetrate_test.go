package clitests3

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// reachAngle is how far, in degrees about reachAxis, the reach clip swings the left upper arm in from the T-pose at frame k of 31: still for ten frames, in over five, held for five, out over five and still again.
func reachAngle(k int) float64 {
	const peak = -155.0
	switch {
	case k < 10 || k > 24:
		return 0
	case k < 15:
		return peak * float64(k-9) / 5
	case k < 20:
		return peak
	default:
		return peak * float64(25-k) / 5
	}
}

// reachAxis is upright but for a little lean that brings the forearm down onto the chest.
var reachAxis = math3d.Vec3{X: -0.07, Y: 1}

// reachRig rigs autorig's T-pose humanoid and keys two clips on it at 30 fps: reach, which swings the left arm in across the chest so the forearm passes through the torso, and lift, which raises it a little and touches nothing. It returns the rig's path.
func reachRig(t *testing.T) string {
	t.Helper()
	rigged, _ := clitest4.RigModel(t, t.TempDir(), clitest2.RigHuman)
	glb, err := os.ReadFile(rigged)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	ua, ok := rig.BoneIndex("LeftUpperArm")
	if !ok {
		t.Fatal("no LeftUpperArm")
	}
	parent := math3d.QuatIdentity()
	for j := rig.Parent(ua); j >= 0; j = rig.Parent(j) {
		parent = rig.RestTransform(j).Rot.Mul(parent)
	}
	rest := rig.RestTransform(ua).Rot
	clip := func(name string, angle func(k int) float64, axis math3d.Vec3) scenecore4.GLBNodeAnimation {
		an := scenecore4.GLBNodeAnimation{Name: name}
		ch := scenecore2.GLBNodeChannel{Node: ua, Path: "rotation"}
		for k := range 31 {
			an.Times = append(an.Times, float32(k)/30)
			d := math3d.QuatFromAxisAngle(axis, float32(angle(k)*math.Pi/180))
			q := parent.Inverse().Mul(d).Mul(parent).Mul(rest).Norm()
			ch.Values = append(ch.Values, q.X, q.Y, q.Z, q.W)
		}
		an.Channels = []scenecore2.GLBNodeChannel{ch}
		return an
	}
	lift := func(k int) float64 { return 20 * math.Sin(float64(k)*math.Pi/30) }
	out, _, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{clip("reach", reachAngle, reachAxis), clip("lift", lift, math3d.Vec3{Z: 1})})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(filepath.Dir(rigged), "reach.glb")
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// depenetrateJoints are the joints the pose golden and the displacement bound follow.
var depenetrateJoints = []string{"Chest", "LeftUpperArm", "LeftLowerArm", "LeftHand"}

// clipPoses returns every joint's local transform and the world transforms of joints in clip of the rig at path, at each 30 fps frame.
func clipPoses(t *testing.T, path, clip string, joints []string) ([][]math3d.Transform, []map[string]math3d.Mat4) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := anim3d.NewPlayer(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.PlayByName(clip); err != nil {
		t.Fatal(err)
	}
	p.SetLoop(false)
	var locals [][]math3d.Transform
	var worlds []map[string]math3d.Mat4
	for k := range 31 {
		p.Seek(time.Duration(math.Round(float64(k) / 30 * float64(time.Second))))
		locals = append(locals, slices.Clone(p.LocalTransforms()))
		w := map[string]math3d.Mat4{}
		for i, n := range doc.Nodes {
			if slices.Contains(joints, n.Name) {
				w[n.Name] = p.WorldTransform(i)
			}
		}
		worlds = append(worlds, w)
	}
	return locals, worlds
}

// penetrationFindings runs kiln check -anim-penetration on path and returns its anim-penetration diagnostics and report.
func penetrationFindings(t *testing.T, path string) ([]diag.Diagnostic, *animconstraints.PenetrationReport) {
	t.Helper()
	code, st, stderr := clitest1.RunCapture(t, "check", path, "-anim-penetration", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("check: exit %d\n%s\n%s", code, st, stderr)
	}
	var r cliassemble3.CheckResult
	clitest1.DecodeOne(t, st, &r)
	var ds []diag.Diagnostic
	for _, d := range r.Diagnostics {
		if d.Code == diag.CodeAnimPenetration {
			ds = append(ds, d)
		}
	}
	if r.AnimPenetration == nil {
		t.Fatal("check -anim-penetration wrote no animPenetration report")
	}
	return ds, r.AnimPenetration
}

// TestClipDepenetrate keys the left forearm through the chest and fixes it: kiln check -anim-penetration warns on those frames only, clip depenetrate moves the hand out by a few centimetres over them and three frames either side, after which every limb clears every body capsule by the margin at every frame, the frames outside the corrected run pose bit for bit as before, the untouched clip is copied as it was, the corrected poses match testdata/golden/clip-depenetrate.pose.json at 1e-4, and a second run writes the same file.
func TestClipDepenetrate(t *testing.T) {
	path := reachRig(t)
	ds, rep := penetrationFindings(t, path)
	if len(ds) != 1 || ds[0].Object != "LeftLowerArm" || ds[0].Severity != diag.Warning || !slices.Equal(ds[0].Frames, [][2]int{{15, 21}}) || !strings.Contains(ds[0].Message, `clip "reach"`) || !strings.Contains(ds[0].Message, "Chest") {
		t.Fatalf("check before = %+v, want one warning on the reach clip's LeftLowerArm in the chest over frames 15-21", ds)
	}
	if len(rep.Clips) != 2 || rep.Clips[0].Hits[0].Clearance > -0.02 {
		t.Fatalf("report = %+v, want two clips and the forearm well inside the chest", rep.Clips)
	}

	dir := filepath.Dir(path)
	out := filepath.Join(dir, "fixed.glb")
	code, st, stderr := clitest1.RunCapture(t, "clip", "depenetrate", path, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("depenetrate: exit %d\n%s\n%s", code, st, stderr)
	}
	var cr clispatial.ClipResult
	clitest1.DecodeOne(t, st, &cr)
	if !slices.Equal(cr.Replaced, []string{"reach"}) || cr.Depenetrate == nil || len(cr.Diagnostics) != 0 {
		t.Fatalf("depenetrate report = %+v, want reach replaced and nothing left", cr)
	}
	var reach animconstraints.PenetrationClip
	for _, c := range cr.Depenetrate.Clips {
		if c.Name == "reach" {
			reach = c
		} else if len(c.Hits) != 0 || len(c.Corrections) != 0 {
			t.Errorf("clip %s: %+v, want nothing found or changed", c.Name, c)
		}
	}
	if len(reach.Corrections) != 1 || reach.Corrections[0].Limb != "LeftHand" || !slices.Equal(reach.Corrections[0].Frames, [][2]int{{12, 24}}) || len(reach.Remaining) != 0 {
		t.Fatalf("reach = %+v, want the left hand moved over frames 12-24 and nothing remaining", reach)
	}

	if ds, rep := penetrationFindings(t, out); len(ds) != 0 {
		t.Errorf("check after = %+v, want every limb clear of the body by the margin", ds)
	} else {
		for _, c := range rep.Clips {
			if len(c.Hits) != 0 {
				t.Errorf("clip %s still has %+v", c.Name, c.Hits)
			}
		}
	}

	before, beforeW := clipPoses(t, path, "reach", depenetrateJoints)
	after, afterW := clipPoses(t, out, "reach", depenetrateJoints)
	// A frame next to the corrected run is keyed as before, but a player seeking it can land a hair before or after its key and blend in the neighbouring corrected key, so it holds to float precision; the frames beyond hold bit for bit.
	for k := range before {
		switch {
		case k >= 11 && k <= 23:
			if d := afterW[k]["LeftHand"].TransformPoint(math3d.Vec3{}).Sub(beforeW[k]["LeftHand"].TransformPoint(math3d.Vec3{})).Len(); d > 0.15 {
				t.Errorf("frame %d: the hand moved %.3f m, want at most 0.15", k+1, d)
			}
		case k == 10 || k == 24:
			for j := range before[k] {
				if !after[k][j].ApproxEqual(before[k][j], 1e-6) {
					t.Errorf("frame %d joint %d: %+v, want %+v as before", k+1, j, after[k][j], before[k][j])
				}
			}
		default:
			for j := range before[k] {
				if before[k][j] != after[k][j] {
					t.Errorf("frame %d joint %d: %+v, want %+v bit for bit as before", k+1, j, after[k][j], before[k][j])
				}
			}
		}
	}
	// Every key the source had outside the corrected run is kept bit for bit.
	inDoc, outDoc := clitest1.LoadGLTF(t, path), clitest1.LoadGLTF(t, out)
	src, dst := inDoc.Animations[slices.IndexFunc(inDoc.Animations, func(a gltf.Animation) bool { return a.Name == "reach" })], outDoc.Animations[slices.IndexFunc(outDoc.Animations, func(a gltf.Animation) bool { return a.Name == "reach" })]
	for _, ch := range src.Channels {
		i := slices.IndexFunc(dst.Channels, func(c gltf.AnimationChannel) bool { return c.TargetNode == ch.TargetNode && c.Path == ch.Path })
		if i < 0 {
			t.Fatalf("channel %d %s dropped", ch.TargetNode, ch.Path)
		}
		got := dst.Channels[i]
		for k, tm := range ch.Times {
			if k >= 11 && k <= 23 {
				continue
			}
			o := slices.Index(got.Times, tm)
			if o < 0 || !slices.Equal(got.Values[o*ch.Stride:(o+1)*ch.Stride], ch.Values[k*ch.Stride:(k+1)*ch.Stride]) {
				t.Errorf("channel %d %s key %d at %v s: not kept bit for bit", ch.TargetNode, ch.Path, k, tm)
			}
		}
	}
	if d := afterW[16]["LeftHand"].TransformPoint(math3d.Vec3{}).Sub(beforeW[16]["LeftHand"].TransformPoint(math3d.Vec3{})).Len(); d < 0.01 {
		t.Errorf("frame 17: the hand moved %.4f m, want it moved out", d)
	}
	liftBefore, _ := clipPoses(t, path, "lift", nil)
	liftAfter, _ := clipPoses(t, out, "lift", nil)
	for k := range liftBefore {
		if !slices.Equal(liftBefore[k], liftAfter[k]) {
			t.Fatalf("lift frame %d changed", k+1)
		}
	}

	var golden []clitest4.RetargetPoseAt
	for _, k := range []int{0, 11, 14, 16, 19, 21, 23, 30} {
		pa := clitest4.RetargetPoseAt{T: float64(k) / 30}
		for _, name := range depenetrateJoints {
			p := afterW[k][name].TransformPoint(math3d.Vec3{})
			pa.Nodes = append(pa.Nodes, clitest2.RetargetPoseNode{Name: name, Pos: [3]float32{p.X, p.Y, p.Z}})
		}
		golden = append(golden, pa)
	}
	clitest4.AssertPoseGolden(t, filepath.Join("testdata", "golden", "clip-depenetrate.pose.json"), golden)

	again := filepath.Join(dir, "again.glb")
	if code, _, stderr := clitest1.RunCapture(t, "clip", "depenetrate", path, "-o", again); code != clicore.ExitOK {
		t.Fatalf("depenetrate again: exit %d\n%s", code, stderr)
	}
	a, _ := os.ReadFile(out)
	b, _ := os.ReadFile(again)
	if !bytes.Equal(a, b) {
		t.Error("a second run wrote a different file")
	}
}

// TestClipDepenetrateNothing holds a clip that touches nothing: check finds nothing in it, and clip depenetrate copies the rig byte for byte.
func TestClipDepenetrateNothing(t *testing.T) {
	path := reachRig(t)
	out := filepath.Join(filepath.Dir(path), "same.glb")
	code, st, stderr := clitest1.RunCapture(t, "clip", "depenetrate", path, "-clips", "lift", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("depenetrate: exit %d\n%s\n%s", code, st, stderr)
	}
	var cr clispatial.ClipResult
	clitest1.DecodeOne(t, st, &cr)
	if len(cr.Replaced) != 0 || len(cr.Depenetrate.Clips) != 1 || len(cr.Depenetrate.Clips[0].Hits) != 0 {
		t.Fatalf("report = %+v, want lift alone, with nothing found", cr.Depenetrate)
	}
	a, _ := os.ReadFile(path)
	b, _ := os.ReadFile(out)
	if !bytes.Equal(a, b) {
		t.Error("depenetrate changed a rig with nothing to correct")
	}
}

// TestClipDepenetrateUsage holds the refusals of clip depenetrate and check -anim-penetration.
func TestClipDepenetrateUsage(t *testing.T) {
	path := reachRig(t)
	for _, args := range [][]string{
		{"clip", "depenetrate", path, "-blend", "1.5"},
		{"clip", "depenetrate", path, "-blend", "-2"},
		{"clip", "depenetrate", path, "-margin", "-0.01"},
		{"clip", "depenetrate", path, "-name", "x"},
		{"clip", "depenetrate", path, "-springs", "off"},
		{"clip", "walk", path, "-margin", "0.02"},
		{"check", path, "-margin", "0.02"},
		{"check", clitest2.RigHuman, "-anim-penetration"},
		{"check", path, "-anim-penetration", "-margin", "-1"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
	code, st, _ := clitest1.RunCapture(t, "clip", "depenetrate", path, "-clips", "nope", "-o", filepath.Join(filepath.Dir(path), "x.glb"), "-json")
	var cr clispatial.ClipResult
	clitest1.DecodeOne(t, st, &cr)
	if code == clicore.ExitOK || !strings.Contains(cr.Error, `no clip "nope"`) {
		t.Errorf("unknown clip: exit %d, error %q", code, cr.Error)
	}
}

// TestClipDepenetrateLegs crosses the bent left leg over the right: check warns on the shins in the other thigh, and clip depenetrate swings the left knee out about the line from hip to ankle, so both legs clear, the left foot stays where it was and turned as it was, and the right leg is not touched.
func TestClipDepenetrateLegs(t *testing.T) {
	rigged, _ := clitest4.RigModel(t, t.TempDir(), clitest2.RigHuman)
	glb, err := os.ReadFile(rigged)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	// key turns bone by deg(k) degrees about the model axis at frame k.
	key := func(bone string, axis math3d.Vec3, deg func(k int) float64) scenecore2.GLBNodeChannel {
		j, ok := rig.BoneIndex(bone)
		if !ok {
			t.Fatalf("no %s", bone)
		}
		parent := math3d.QuatIdentity()
		for p := rig.Parent(j); p >= 0; p = rig.Parent(p) {
			parent = rig.RestTransform(p).Rot.Mul(parent)
		}
		rest := rig.RestTransform(j).Rot
		ch := scenecore2.GLBNodeChannel{Node: j, Path: "rotation"}
		for k := range 31 {
			d := math3d.QuatFromAxisAngle(axis, float32(deg(k)*math.Pi/180))
			q := parent.Inverse().Mul(d).Mul(parent).Mul(rest).Norm()
			ch.Values = append(ch.Values, q.X, q.Y, q.Z, q.W)
		}
		return ch
	}
	swell := func(peak float64) func(int) float64 {
		return func(k int) float64 { return peak * math.Sin(float64(k)*math.Pi/30) }
	}
	an := scenecore4.GLBNodeAnimation{Name: "cross", Channels: []scenecore2.GLBNodeChannel{key("LeftUpperLeg", math3d.Vec3{Z: 1}, swell(-28)), key("LeftLowerLeg", math3d.Vec3{X: 1}, swell(50))}}
	for k := range 31 {
		an.Times = append(an.Times, float32(k)/30)
	}
	data, _, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{an})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(filepath.Dir(rigged), "cross.glb")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	ds, _ := penetrationFindings(t, path)
	var limbs []string
	for _, d := range ds {
		limbs = append(limbs, d.Object)
	}
	if !slices.Equal(limbs, []string{"LeftLowerLeg", "RightLowerLeg"}) {
		t.Fatalf("check before = %+v, want each shin in the other thigh", ds)
	}
	out := filepath.Join(filepath.Dir(path), "uncrossed.glb")
	code, st, stderr := clitest1.RunCapture(t, "clip", "depenetrate", path, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("depenetrate: exit %d\n%s\n%s", code, st, stderr)
	}
	var cr clispatial.ClipResult
	clitest1.DecodeOne(t, st, &cr)
	if c := cr.Depenetrate.Clips[0]; len(c.Corrections) != 1 || c.Corrections[0].Limb != "LeftLowerLeg" || len(c.Remaining) != 0 {
		t.Fatalf("corrections = %+v, want the left knee moved and nothing left", c)
	}
	if ds, _ := penetrationFindings(t, out); len(ds) != 0 {
		t.Errorf("check after = %+v, want both legs clear", ds)
	}
	legs := []string{"LeftFoot", "RightUpperLeg", "RightLowerLeg", "RightFoot"}
	_, before := clipPoses(t, path, "cross", legs)
	_, after := clipPoses(t, out, "cross", legs)
	for k := range before {
		b, a := before[k]["LeftFoot"], after[k]["LeftFoot"]
		for i := range a {
			if math.Abs(float64(a[i]-b[i])) > 1e-4 {
				t.Errorf("frame %d: left foot %v, want it held at %v", k+1, a, b)
				break
			}
		}
		for _, j := range legs[1:] {
			if before[k][j] != after[k][j] {
				t.Errorf("frame %d: %s moved", k+1, j)
			}
		}
	}
}

// TestClipDepenetrateHeldBlade hangs the arm of a figure with a sword at its side and turns it until the blade goes through the thighs: check names the sword, and clip depenetrate brings it out of them.
func TestClipDepenetrateHeldBlade(t *testing.T) {
	dir := t.TempDir()
	rigged, _ := clitest4.RigModel(t, dir, clitest2.RigHuman)
	sword := filepath.Join(dir, "sword.glb")
	for _, args := range [][]string{{"gen", "mesh", "sword", "-o", sword}, {"socket", rigged, "-attach", sword + ":RightHand", "-o", rigged}} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s", args, code, stderr)
		}
	}
	doc := clitest1.LoadGLTF(t, rigged)
	ua := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == "RightUpperArm" })
	parent := math3d.QuatIdentity()
	for j := doc.Nodes[ua].Parent; j >= 0; j = doc.Nodes[j].Parent {
		parent = doc.Nodes[j].Rotation.Mul(parent)
	}
	an := scenecore4.GLBNodeAnimation{Name: "swing"}
	ch := scenecore2.GLBNodeChannel{Node: ua, Path: "rotation"}
	for k := range 31 {
		an.Times = append(an.Times, float32(k)/30)
		// The arm hangs with the blade ahead, and turns it into the legs and back.
		in := -reachAngle(k) / 155 * 120
		d := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(in*math.Pi/180)).Mul(math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(75*math.Pi/180)))
		q := parent.Inverse().Mul(d).Mul(parent).Mul(doc.Nodes[ua].Rotation).Norm()
		ch.Values = append(ch.Values, q.X, q.Y, q.Z, q.W)
	}
	an.Channels = []scenecore2.GLBNodeChannel{ch}
	glb, err := os.ReadFile(rigged)
	if err != nil {
		t.Fatal(err)
	}
	if glb, _, err = scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{an}); err != nil {
		t.Fatal(err)
	}
	in, out := filepath.Join(dir, "swing.glb"), filepath.Join(dir, "fixed.glb")
	if err := os.WriteFile(in, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	ofSword := func(rep *animconstraints.PenetrationReport) (worst float64) {
		for _, c := range rep.Clips {
			for _, h := range c.Hits {
				if strings.HasPrefix(h.Limb, "sword") {
					worst = min(worst, h.Clearance)
				}
			}
		}
		return worst
	}
	if _, rep := penetrationFindings(t, in); ofSword(rep) > -0.03 {
		t.Fatalf("report before = %+v, want the sword well inside the legs", rep.Clips)
	}
	if code, st, stderr := clitest1.RunCapture(t, "clip", "depenetrate", in, "-o", out); code != clicore.ExitOK {
		t.Fatalf("depenetrate: exit %d\n%s\n%s", code, st, stderr)
	}
	if _, rep := penetrationFindings(t, out); ofSword(rep) < 0 {
		t.Errorf("report after = %+v, want the sword out of the body", rep.Clips)
	}
}
