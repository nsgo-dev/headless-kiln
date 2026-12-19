package cli

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
)

// aofChain is the autorigged humanoid's aim chain with the right upper arm following, and aofWeights its aim bones' shares.
var (
	aofChain   = "Spine,Chest,Neck,Head,RightUpperArm"
	aofWeights = []float64{0.4, 0.3, 0.2, 0.1}
)

// aofRig is autorig's template humanoid with an idle, the reference its aim offsets turn.
func aofRig(t *testing.T) (dir, rig string) {
	t.Helper()
	dir = t.TempDir()
	rig, _ = rigModel(t, dir, filepath.Join("..", "autorig", "testdata", "clothed.obj"))
	if code, r := clipOn(t, rig, "idle", "-springs", "off"); code != ExitOK {
		t.Fatalf("clip idle: exit %d %s", code, r.Error)
	}
	return dir, rig
}

// aofRun runs clip aimoffset on rig, writing out, and returns its report.
func aofRun(t *testing.T, rig, out string, args ...string) clipResult {
	t.Helper()
	code, st, stderr := runCapture(t, append(append([]string{"clip", "aimoffset"}, args...), "-o", out, "-json", rig)...)
	var r clipResult
	decodeOne(t, st, &r)
	if code != ExitOK || r.AimOffset == nil {
		t.Fatalf("clip aimoffset %v: exit %d %s %+v\n%s", args, code, r.Error, r.Diagnostics, stderr)
	}
	return r
}

// aofPose is a rig's model-space joint transforms for local.
type aofPose struct {
	rig   *anim3d.Rig
	local []math3d.Transform
}

func (p aofPose) global(j int) math3d.Transform {
	if q := p.rig.Parent(j); q >= 0 {
		return p.global(q).Mul(p.local[j])
	}
	return p.local[j]
}

// forward is joint j's turn of the character's forward, +Z, from its rest.
func (p aofPose) forward(rest aofPose, j int) math3d.Vec3 {
	return p.global(j).Rot.Mul(rest.global(j).Rot.Inverse()).RotateVec3(math3d.Vec3{Z: 1}).Norm()
}

// aofAngle is the angle in degrees between rotations or unit directions.
func aofQuatAngle(q math3d.Quat) float64 {
	return 2 * math.Acos(math.Min(1, math.Abs(float64(q.Norm().W)))) * 180 / math.Pi
}

// TestClipAimOffset checks clip aimoffset on the autorigged humanoid: at every grid sample the head looks the sample's yaw and pitch away from the idle within 1°, each aim bone takes its weight's share of the turn and the arm all of it, the (0, 0) pose adds nothing, the NSGo Game graph it writes blends to the target within a few degrees between samples, the output repeats byte for byte, and the rig's own clips are left as they were.
func TestClipAimOffset(t *testing.T) {
	dir, rig := aofRig(t)
	out := filepath.Join(dir, "aim.glb")
	r := aofRun(t, rig, out, "-chain", aofChain, "-weights", "0.4,0.3,0.2,0.1", "-ref", "idle")
	rep := r.AimOffset
	if len(rep.Samples) != 25 || rep.Samples[0].Clip != "aim_y-90_p-60" || rep.Samples[24].Clip != "aim_y90_p60" {
		t.Fatalf("samples %+v, want the 5x5 grid from aim_y-90_p-60 to aim_y90_p60", rep.Samples)
	}
	if !slices.Equal(rep.Aim, []string{"Spine", "Chest", "Neck", "Head"}) || !slices.Equal(rep.Followers, []string{"RightUpperArm"}) || !slices.Equal(rep.Weights, aofWeights) {
		t.Fatalf("aim %v weights %v followers %v", rep.Aim, rep.Weights, rep.Followers)
	}
	if rep.MaxErrorDeg > 1 || rep.GraphMaxErrorDeg == nil || *rep.GraphMaxErrorDeg > 1 {
		t.Fatalf("solver error %g°, graph error %v, want both within 1°", rep.MaxErrorDeg, rep.GraphMaxErrorDeg)
	}
	graph := filepath.Join(dir, "aim.aimoffset.animgraph.yaml")
	if !slices.Equal(r.Sidecars, []string{graph}) {
		t.Fatalf("sidecars %v, want %s", r.Sidecars, graph)
	}

	before, after := loadDoc(t, rig), loadDoc(t, out)
	gr, err := anim3d.NewRigAllSkins(after)
	if err != nil {
		t.Fatal(err)
	}
	bone := func(name string) int {
		j, ok := gr.BoneIndex(name)
		if !ok {
			t.Fatalf("no bone %s", name)
		}
		return j
	}
	rest := aofPose{rig: gr, local: make([]math3d.Transform, gr.JointCount())}
	for j := range rest.local {
		rest.local[j] = gr.RestTransform(j)
	}
	player, err := anim3d.NewPlayer(after)
	if err != nil {
		t.Fatal(err)
	}
	if err := player.Play(slices.IndexFunc(after.Animations, func(a gltf.Animation) bool { return a.Name == "idle" })); err != nil {
		t.Fatal(err)
	}
	player.Seek(0)
	ref := aofPose{rig: gr, local: slices.Clone(player.LocalTransforms())}
	apply := func(clip string) aofPose {
		t.Helper()
		ai := slices.IndexFunc(after.Animations, func(a gltf.Animation) bool { return a.Name == clip })
		c, err := anim3d.ClipFromGLTF(after, ai)
		if err != nil {
			t.Fatal(err)
		}
		posed := anim3d.ApplyAdditivePose(anim3d.Pose{Joints: slices.Clone(ref.local)}, c.Sample(0), 1, nil)
		return aofPose{rig: gr, local: posed.Joints}
	}

	// The character's up and right axes are the hips', which the idle may sway.
	hips := bone("Hips")
	frame := ref.global(hips).Rot.Mul(rest.global(hips).Rot.Inverse()).Inverse()
	angles := func(f math3d.Vec3) (yaw, pitch float64) {
		f = frame.RotateVec3(f)
		return math.Atan2(float64(f.X), float64(f.Z)) * 180 / math.Pi, math.Asin(float64(f.Y)) * 180 / math.Pi
	}
	head := bone("Head")
	refYaw, refPitch := angles(ref.forward(rest, head))
	for _, s := range rep.Samples {
		yaw, pitch := angles(apply(s.Clip).forward(rest, head))
		dy := math.Mod(yaw-refYaw-s.Yaw+540, 360) - 180
		if math.Abs(dy) > 1 || math.Abs(pitch-refPitch-s.Pitch) > 1 {
			t.Errorf("%s: head yaw %.3f pitch %.3f from the idle's %.3f %.3f, want %g %g within 1°", s.Clip, yaw, pitch, refYaw, refPitch, s.Yaw, s.Pitch)
		}
	}

	// A pure yaw splits by the weights along the chain; the arm takes it all.
	turned := apply("aim_y90_p0")
	cum := 0.0
	for i, name := range rep.Aim {
		cum += aofWeights[i]
		j := bone(name)
		got := aofQuatAngle(turned.global(j).Rot.Mul(ref.global(j).Rot.Inverse()))
		if math.Abs(got-90*cum) > 0.5 {
			t.Errorf("%s turns %.3f° in model space, want %.1f°, its cumulative share", name, got, 90*cum)
		}
	}
	arm := bone("RightUpperArm")
	if got := aofQuatAngle(turned.global(arm).Rot.Mul(ref.global(arm).Rot.Inverse())); math.Abs(got-90) > 0.5 {
		t.Errorf("RightUpperArm turns %.3f°, want the whole 90°", got)
	}

	zero := after.Animations[slices.IndexFunc(after.Animations, func(a gltf.Animation) bool { return a.Name == "aim_y0_p0" })]
	for _, ch := range zero.Channels {
		if ch.Path != gltf.PathRotation {
			t.Fatalf("aim_y0_p0 keys %s, want rotations only", ch.Path)
		}
		q := ch.Values[:4]
		if math.Abs(float64(q[3])-1) > 1e-6 || math.Abs(float64(q[0]))+math.Abs(float64(q[1]))+math.Abs(float64(q[2])) > 1e-6 {
			t.Errorf("aim_y0_p0 keys node %d with %v, want the identity", ch.TargetNode, q)
		}
	}

	// Between samples NSGo Game's BlendSpace2D blends the deltas to within a few degrees of the target: under a degree at the cells' centres, where its gradient-band weights are bilinear, and under 5° nearer one sample.
	data, err := os.ReadFile(graph)
	if err != nil {
		t.Fatal(err)
	}
	g, gdoc, ds := animclipedit.CheckGraph(graph, data, "")
	if g == nil {
		t.Fatalf("graph does not load: %+v", ds)
	}
	for _, p := range [][2]float64{{22.5, 15}, {-67.5, -45}, {10, 50}, {-30, 5}, {80, -20}, {67.5, -15}, {80, 0}, {90, -20}} {
		e, err := animimport.AimOffsetGraphError(g, gdoc, rep.AimOffsetReport, p[0], p[1])
		if err != nil {
			t.Fatal(err)
		}
		if e > 5 {
			t.Errorf("graph at yaw %g pitch %g aims %.3f° off, want within 5°", p[0], p[1], e)
		}
	}

	again := filepath.Join(dir, "again.glb")
	aofRun(t, rig, again, "-chain", aofChain, "-weights", "0.4,0.3,0.2,0.1", "-ref", "idle")
	for _, pair := range [][2]string{{out, again}, {graph, filepath.Join(dir, "again.aimoffset.animgraph.yaml")}} {
		a, _ := os.ReadFile(pair[0])
		b, _ := os.ReadFile(pair[1])
		if pair[0] == graph {
			a = bytes.ReplaceAll(a, []byte("aim.glb"), []byte("again.glb"))
		}
		if !bytes.Equal(a, b) {
			t.Errorf("%s and %s differ", pair[0], pair[1])
		}
	}

	if len(after.Animations) != len(before.Animations)+25 {
		t.Fatalf("%d clips, want the rig's %d and 25 aim poses", len(after.Animations), len(before.Animations))
	}
	for i, a := range before.Animations {
		cb, err := anim3d.ClipFromGLTF(before, i)
		if err != nil {
			t.Fatal(err)
		}
		ca, err := anim3d.ClipFromGLTF(after, i)
		if err != nil || after.Animations[i].Name != a.Name {
			t.Fatalf("clip %d: %v, name %q want %q", i, err, after.Animations[i].Name, a.Name)
		}
		for _, at := range []time.Duration{0, cb.Duration / 3, cb.Duration} {
			if pb, pa := cb.Sample(at), ca.Sample(at); !slices.Equal(pb.Joints, pa.Joints) {
				t.Errorf("clip %s changed at %v", a.Name, at)
			}
		}
	}
}

// TestClipAimOffsetEngines checks the per-engine clips and blend spaces: Unreal's whole poses after the reference, Unity's reference-then-aim keys and Cartesian blend tree on an additive layer, Godot's rest-relative keys, which Godot's base * rest⁻¹ * key blending lands on the aim pose, and its BlendSpace2D.
func TestClipAimOffsetEngines(t *testing.T) {
	dir, rig := aofRig(t)
	args := []string{"-chain", aofChain, "-weights", "0.4,0.3,0.2,0.1", "-yaw", "-45:45:45", "-pitch", "0"}
	nsgo := filepath.Join(dir, "nsgo.glb")
	aofRun(t, rig, nsgo, args...)
	nd := loadDoc(t, nsgo)
	gr, err := anim3d.NewRigAllSkins(nd)
	if err != nil {
		t.Fatal(err)
	}
	player, err := anim3d.NewPlayer(nd)
	if err != nil {
		t.Fatal(err)
	}
	if err := player.Play(slices.IndexFunc(nd.Animations, func(a gltf.Animation) bool { return a.Name == "idle" })); err != nil {
		t.Fatal(err)
	}
	player.Seek(0)
	ref := slices.Clone(player.LocalTransforms())
	rotation := func(doc *gltf.Document, clip string, node int, key int) math3d.Quat {
		t.Helper()
		a := doc.Animations[slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == clip })]
		for _, ch := range a.Channels {
			if ch.TargetNode == node && ch.Path == gltf.PathRotation {
				v := ch.Values[key*4 : key*4+4]
				return math3d.Quat{X: v[0], Y: v[1], Z: v[2], W: v[3]}
			}
		}
		t.Fatalf("%s keys no rotation on node %d", clip, node)
		return math3d.Quat{}
	}
	head, _ := gr.BoneIndex("Head")
	aim := rotation(nd, "aim_y45_p0", head, 0).Mul(ref[head].Rot).Norm()
	near := func(what string, a, b math3d.Quat) {
		t.Helper()
		if d := aofQuatAngle(a.Mul(b.Inverse())); d > 0.05 {
			t.Errorf("%s is %.4f° from the aim pose", what, d)
		}
	}

	unreal := filepath.Join(dir, "unreal.glb")
	r := aofRun(t, rig, unreal, append(args, "-engine", "unreal")...)
	ud := loadDoc(t, unreal)
	near("unreal aim_y45_p0", rotation(ud, "aim_y45_p0", head, 0), aim)
	near("unreal aim_ref", rotation(ud, animimport.AimOffsetRefClip, head, 0), ref[head].Rot)
	py, _ := os.ReadFile(r.Sidecars[0])
	if !strings.HasSuffix(r.Sidecars[0], "unreal.aimoffset.py") || !strings.Contains(string(py), `"clip": "aim_y-45_p0"`) || !strings.Contains(string(py), "AAT_ROTATION_OFFSET_MESH_SPACE") || strings.Contains(string(py), "__") {
		t.Errorf("unreal script %s:\n%s", r.Sidecars[0], py)
	}

	unity := filepath.Join(dir, "unity.glb")
	r = aofRun(t, rig, unity, append(args, "-engine", "unity")...)
	yd := loadDoc(t, unity)
	near("unity aim_y45_p0 at 0", rotation(yd, "aim_y45_p0", head, 0), ref[head].Rot)
	near("unity aim_y45_p0 at its second key", rotation(yd, "aim_y45_p0", head, 1), aim)
	yaml, _ := os.ReadFile(r.Sidecars[0])
	for _, want := range []string{"m_BlendingMode: 1\n", "m_BlendType: 3\n", "m_Position: {x: 45, y: 0}\n", "m_BlendParameterY: aim_pitch\n"} {
		if !strings.Contains(string(yaml), want) {
			t.Errorf("unity fragment lacks %q:\n%s", want, yaml)
		}
	}

	godot := filepath.Join(dir, "godot.glb")
	r = aofRun(t, rig, godot, append(args, "-engine", "godot")...)
	gd := loadDoc(t, godot)
	rest := gr.RestTransform(head).Rot
	near("godot ref * rest⁻¹ * key", ref[head].Rot.Mul(rest.Inverse()).Mul(rotation(gd, "aim_y45_p0", head, 0)), aim)
	tres, _ := os.ReadFile(r.Sidecars[0])
	for _, want := range []string{`[gd_resource type="AnimationNodeBlendSpace2D"`, `animation = &"aim_y-45_p0"`, "blend_point_2/pos = Vector2(45.0, 0.0)\n", "min_space = Vector2(-45.0, -1.0)\n"} {
		if !strings.Contains(string(tres), want) {
			t.Errorf("godot blend space lacks %q:\n%s", want, tres)
		}
	}
}

// TestClipAimOffsetRest checks an aim offset from the rest pose with the default humanoid chain: the graph has no base layer, plays from the rest, and the default chain ends at the head.
func TestClipAimOffsetRest(t *testing.T) {
	dir, rig := aofRig(t)
	out := filepath.Join(dir, "rest.glb")
	r := aofRun(t, rig, out, "-ref", "rest", "-yaw", "-60:60:30", "-pitch", "-30:30:30")
	if rep := r.AimOffset; len(rep.Samples) != 15 || rep.Aim[len(rep.Aim)-1] != "Head" || len(rep.Followers) != 0 || *rep.GraphMaxErrorDeg > 1 {
		t.Fatalf("report %+v", rep)
	}
	data, _ := os.ReadFile(r.Sidecars[0])
	if strings.Contains(string(data), "name: base") {
		t.Errorf("a rest graph has a base layer:\n%s", data)
	}
	for _, bad := range [][]string{
		{"-yaw", "0:90:0"},
		{"-pitch", "-95:0:5"},
		{"-ref", "nope"},
		{"-chain", "Head,Spine"},
		{"-chain", "Spine,Head", "-weights", "1,1,1"},
	} {
		code, st, _ := runCapture(t, append(append([]string{"clip", "aimoffset"}, bad...), "-o", out, "-json", rig)...)
		var res clipResult
		decodeOne(t, st, &res)
		if code == ExitOK {
			t.Errorf("clip aimoffset %v succeeded", bad)
		}
	}
}
