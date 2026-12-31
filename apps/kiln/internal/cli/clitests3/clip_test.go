package clitests3

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestClipTravelSpeed(t *testing.T) {
	dir := clitest3.ClipRig(t)
	walk := clitest3.ClipRun(t, dir, "walk", "-travel-speed", "1.07", "-cycles", "2").Gait
	if walk.Speed != 1.07 || math.Abs(2*walk.Stride-1.07*walk.Duration) > 2e-6 || walk.PlantError > 1e-5 {
		t.Fatalf("walk speed after frame rounding: %+v", walk)
	}
	run := clitest3.ClipRun(t, dir, "run", "-travel-speed", "1.9", "-cadence", "167", "-in-place").Gait
	if run.Speed != 0 || run.Frames != 23 || math.Abs(run.Stride-1.9*run.Duration) > 2e-6 {
		t.Fatalf("in-place run: %+v", run)
	}
}

// TestClipWalk generates a travelling walk with flat feet on the skinned template's rig, as walks were before heel-toe roll, and plays it with a cutscene's gltfClip: each ankle holds still for the whole of its contact, the skin's planted vertices drift under 2 mm (the template's skin blend lets the turning shin pull the foot's vertices that much) and never sink, check -anim-contacts finds nothing, the last pose is the first moved one stride forward, the joints match testdata/golden/clip-walk.pose.json at 1e-4, and a 64x36 render of mid-stride matches testdata/golden/clip-walk.png.
func TestClipWalk(t *testing.T) {
	dir := clitest3.ClipRig(t)
	r := clitest3.ClipRun(t, dir, "walk", "-cadence", "120", "-flat-feet")
	g := r.Gait
	if g == nil || r.Clip != "walk" || g.Frames != 31 || g.Duration != 1 || g.Cadence != 120 || g.PlantError > 1e-5 || math.Abs(g.Speed-g.Stride) > 1e-6 || g.FootRoll != 0 {
		t.Fatalf("walk report = %+v, want 31 frames over 1 s at 120 steps/min travelling a stride a second, feet planted", g)
	}
	cut, sc, c := clitest3.PlayClip(t, dir, "walk", time.Second)

	// The left foot is down for the first 60% of the cycle and the right from half way, each for 60%.
	ankle0 := map[string]math3d.Vec3{}
	var golden []clitest4.RetargetPoseAt
	for f := 0; f < 30; f++ {
		at := time.Duration(f) * time.Second / 30
		c.Pose(at)
		j := clitest3.HeroJoints(sc)
		for foot, down := range map[string]bool{"foot_l": f < 18, "foot_r": f >= 15 || f < 3} {
			if !down {
				continue
			}
			key := foot
			if foot == "foot_r" && f < 3 {
				key += "-early"
			}
			if a, ok := ankle0[key]; !ok {
				ankle0[key] = j[foot]
			} else if !j[foot].ApproxEqual(a, 1e-4) {
				t.Errorf("frame %d: planted %s at %v, landed at %v", f, foot, j[foot], a)
			}
		}
		if f%6 == 0 {
			pa := clitest4.RetargetPoseAt{T: at.Seconds()}
			for _, name := range clitest1.ClipJoints {
				p := j[name]
				pa.Nodes = append(pa.Nodes, clitest2.RetargetPoseNode{Name: name, Pos: [3]float32{p.X + 0, p.Y + 0, p.Z + 0}})
			}
			golden = append(golden, pa)
		}
	}
	c.Pose(0)
	first := clitest3.HeroJoints(sc)
	c.Pose(time.Second)
	last := clitest3.HeroJoints(sc)
	for _, name := range clitest1.ClipJoints {
		if want := first[name].Add(math3d.Vec3{Z: float32(g.Stride)}); !last[name].ApproxEqual(want, 1e-4) {
			t.Errorf("%s ends at %v, want its start %v one stride on, %v", name, last[name], first[name], want)
		}
	}
	slip, low := clitest1.GroundContact(t, sc, c)
	t.Logf("walk: stride %.3f m, hip drop %.3f m, planted skin slip %.2g m, lowest vertex %.2g m", g.Stride, g.HipDrop, slip, low)
	if slip > 2e-3 || low < -1e-3 {
		t.Errorf("planted skin slips %.4g m and reaches down to y = %.4g m; want a slip under 2 mm and nothing below -1 mm", slip, low)
	}
	if codes := clitest3.AnimContactCodes(t, dir, cut); len(codes) > 0 {
		t.Errorf("check -anim-contacts:\n%s", strings.Join(codes, "\n"))
	}
	clitest4.AssertPoseGolden(t, filepath.Join("testdata", "golden", "clip-walk.pose.json"), golden)

	png := filepath.Join(dir, "walk.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", filepath.Join(dir, "skinned.scene.yaml"), "-anim", cut, "-t", "0.3", "-size", "64x36", "-device", "cpu", "-o", png); code != clicore.ExitOK {
		t.Fatalf("render: exit %d\n%s", code, stderr)
	}
	goldenPNG := filepath.Join("testdata", "golden", "clip-walk.png")
	got := clitest1.ReadPNG(t, png)
	if *clitest1.Update {
		if err := gametest.WritePNG(goldenPNG, got); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, goldenPNG, got, clitest1.PixelTolerance)
}

// TestClipRunAndIdle generates a run, an in-place run and an idle on the skinned template's rig: the travelling run and the idle pass check -anim-contacts with their skin planted within 2 mm, the in-place run keeps its hips over the origin, and the idle holds both ankles still throughout and ends in its first pose.
func TestClipRunAndIdle(t *testing.T) {
	dir := clitest3.ClipRig(t)
	run := clitest3.ClipRun(t, dir, "run", "-cadence", "150").Gait
	if run.Frames != 25 || run.Duration != 0.8 || run.PlantError > 1e-5 {
		t.Fatalf("run report = %+v, want 25 frames over 0.8 s with the feet planted", run)
	}
	cut, sc, c := clitest3.PlayClip(t, dir, "run", 800*time.Millisecond)
	slip, low := clitest1.GroundContact(t, sc, c)
	t.Logf("run: stride %.3f m, hip drop %.3f m, planted skin slip %.2g m, lowest vertex %.2g m", run.Stride, run.HipDrop, slip, low)
	if slip > 2e-3 || low < -1e-3 {
		t.Errorf("run: planted skin slips %.4g m and reaches down to y = %.4g m; want a slip under 2 mm and nothing below -1 mm", slip, low)
	}
	if codes := clitest3.AnimContactCodes(t, dir, cut); len(codes) > 0 {
		t.Errorf("run: check -anim-contacts:\n%s", strings.Join(codes, "\n"))
	}

	clitest3.ClipRun(t, dir, "run", "-cadence", "150", "-in-place", "-name", "run_in_place")
	_, sc, c = clitest3.PlayClip(t, dir, "run_in_place", 800*time.Millisecond)
	for n := 1; n <= c.Frames; n++ {
		c.Pose(c.Time(n))
		if p := clitest3.HeroJoints(sc)["pelvis"]; math.Abs(float64(p.Z)) > 1e-4 || math.Abs(float64(p.X)) > 0.015 {
			t.Errorf("in-place run frame %d: pelvis at %v, want it over the origin but for its sway", n, p)
		}
	}

	idle := clitest3.ClipRun(t, dir, "idle", "-duration", "2").Gait
	if idle.Frames != 61 || idle.Duration != 2 {
		t.Fatalf("idle report = %+v, want 61 frames over 2 s", idle)
	}
	cut, sc, c = clitest3.PlayClip(t, dir, "idle", 2*time.Second)
	c.Pose(0)
	first := clitest3.HeroJoints(sc)
	for n := 1; n <= c.Frames; n++ {
		c.Pose(c.Time(n))
		j := clitest3.HeroJoints(sc)
		for _, foot := range []string{"foot_l", "foot_r"} {
			if !j[foot].ApproxEqual(first[foot], 1e-4) {
				t.Errorf("idle frame %d: %s at %v, want it held at %v", n, foot, j[foot], first[foot])
			}
		}
	}
	c.Pose(2 * time.Second)
	for name, p := range clitest3.HeroJoints(sc) {
		if !p.ApproxEqual(first[name], 1e-4) {
			t.Errorf("idle ends with %s at %v, want its start %v", name, p, first[name])
		}
	}
	if codes := clitest3.AnimContactCodes(t, dir, cut); len(codes) > 0 {
		t.Errorf("idle: check -anim-contacts:\n%s", strings.Join(codes, "\n"))
	}
}

// TestClipEdits holds the edits to an in-place walk: its mirror is the walk half a cycle on, which has the other foot leading; reversed, it plays the walk backwards; retimed, it plays the trimmed span at twice the speed; and a loop of a span that does not loop ends in its first pose and leaves the poses before the blend alone.
func TestClipEdits(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120", "-in-place")
	if m := clitest3.ClipMirror(t, dir, "walk", "walk_m"); m.BonePairsSwapped != 4 || len(m.Clips) != 1 || m.Clips[0].OutputName != "walk_m" {
		t.Fatalf("mirror report = %+v, want the arms, thighs, shins and feet swapped in walk_m", m)
	}
	clitest3.ClipReverse(t, dir, "walk", "walk_r")
	clitest3.ClipRetime(t, dir, "walk", "walk_t", 2, 0.2, 0.8)
	clitest3.ClipRetime(t, dir, "walk", "part", 1, 0, 0.7)
	lp := clitest3.ClipLoop(t, dir, "part", "part_loop", "-blend-sec", "0.2")
	if lp.MaxRotSeamDegBefore < 1 || lp.MaxRotSeamDegAfter > 0.1 || lp.Travel != 0 {
		t.Errorf("loop report = %+v, want a seam of more than a degree and no travel kept", lp)
	}

	g := clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
	same := func(what string, got, want map[string]math3d.Vec3) {
		t.Helper()
		for _, name := range clitest1.ClipJoints {
			if !got[name].ApproxEqual(want[name], 1e-4) {
				t.Errorf("%s: %s at %v, want %v", what, name, got[name], want[name])
			}
		}
	}
	for k := range 16 {
		at := float64(k) / 30
		same(fmt.Sprintf("mirror t=%.3f", at), g.Pose(t, "walk_m", at), g.Pose(t, "walk", at+0.5))
		same(fmt.Sprintf("reverse t=%.3f", at), g.Pose(t, "walk_r", at), g.Pose(t, "walk", 1-at))
		if k < 10 {
			same(fmt.Sprintf("retime t=%.3f", at), g.Pose(t, "walk_t", at), g.Pose(t, "walk", 0.2+2*at))
		}
		if at < 0.5 {
			same(fmt.Sprintf("loop t=%.3f", at), g.Pose(t, "part_loop", at), g.Pose(t, "part", at))
		}
	}
	same("loop seam", g.Pose(t, "part_loop", 0.7), g.Pose(t, "part_loop", 0))

	// Use the exported GLB player to check the foot velocity across the wrap, including parent rotations.
	for _, name := range []string{"foot_l", "foot_r"} {
		foot := func(at float64) float32 { return g.Pose(t, "part_loop", at)[name].Z }
		incoming := foot(.7) - foot(.7-1./30)
		outgoing := foot(1./30) - foot(0)
		if outgoing >= -.02 || math.Abs(float64(incoming-outgoing)) > .003 {
			t.Errorf("%s displacement jumped from %g to %g metres per frame", name, incoming, outgoing)
		}
		// Check the entire blend so the discontinuity cannot simply move one frame earlier.
		limit := .086
		if name == "foot_r" {
			limit = .056
		}
		prev, cur := foot(14./30), foot(15./30)
		for k := 16; k <= 21; k++ {
			next := foot(float64(k) / 30)
			if math.Abs(float64(next-2*cur+prev)) > limit {
				t.Errorf("%s displacement changed too abruptly at frame %d: %g", name, k-1, next-2*cur+prev)
			}
			prev, cur = cur, next
		}
	}

	// Refusals.
	rig := filepath.Join(dir, "rig.glb")
	for _, c := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{"walk", "-travel-speed", "0", rig}, clicore.ExitUsage, "-travel-speed"},
		{[]string{"walk", "-travel-speed", "NaN", rig}, clicore.ExitUsage, "-travel-speed"},
		{[]string{"run", "-travel-speed", "1", "-stride", "1", rig}, clicore.ExitUsage, "-stride"},
		{[]string{"idle", "-travel-speed", "1", rig}, clicore.ExitUsage, "does not take -travel-speed"},
		{[]string{"run", "-travel-speed", "100", rig}, clicore.ExitFailed, "lower -travel-speed"},
		{[]string{"walk", "-clip", "walk", rig}, clicore.ExitUsage, "does not take -clip"},
		{[]string{"mirror", rig}, clicore.ExitUsage, "kiln animmirror"},
		{[]string{"join", "-clip", "walk", "-next", "walk", rig}, clicore.ExitUsage, "kiln animconcat"},
		{[]string{"loop", "-clip", "walk", "-anchor", "auto", rig}, clicore.ExitUsage, "kiln animloop"},
		{[]string{"curve", "-clip", "walk", "-step", "2", rig}, clicore.ExitUsage, "kiln fcurve"},
		{[]string{"reverse", "-clip", "walk", rig}, clicore.ExitUsage, "run kiln animreverse"},
		{[]string{"retime", "-clip", "walk", "-trim", "0.5,2", rig}, clicore.ExitUsage, "run kiln animspeed"},
		{[]string{"retime", "-clip", "walk", "-speed", "2", rig}, clicore.ExitUsage, "run kiln animspeed"},
		{[]string{"walk", "-stride", "3", rig}, clicore.ExitFailed, "lower -stride"},
	} {
		code, st, stderr := clitest1.RunCapture(t, append([]string{"clip"}, c.args...)...)
		if code != c.code || !strings.Contains(st+stderr, c.msg) {
			t.Errorf("clip %v: exit %d\n%s%s\nwant exit %d mentioning %q", c.args, code, st, stderr, c.code, c.msg)
		}
	}
	join := func(args ...string) []string {
		return append([]string{"animconcat", rig, "-clips", "walk,walk"}, args...)
	}
	loop := func(args ...string) []string { return append([]string{"animloop", rig, "-mode", "stride"}, args...) }
	for _, c := range []struct {
		args []string
		code int
		msg  string
	}{
		{join("-match", "0.2"), clicore.ExitUsage, "-match"},
		{join("-anchor", "hips", "-match", "NaN"), clicore.ExitUsage, "-match"},
		{join("-anchor", "hips", "-match", "-1"), clicore.ExitUsage, "-match"},
		{join("-anchor", "bad"), clicore.ExitUsage, "-anchor"},
		{join("-anchor", "hips", "-blend-sec", "1.1"), clicore.ExitFailed, "overlap"},
		{join("-anchor", "hips", "-blend-sec", "0.01"), clicore.ExitFailed, "two frame intervals"},
		{join("-anchor", "hips", "-blend-sec", "0"), clicore.ExitUsage, "-blend-sec"},
		{[]string{"animconcat", rig, "-clips", "walk,missing", "-anchor", "hips"}, clicore.ExitUsage, "missing"},
		{loop("-clip", "walk", "-anchor", "velocity"), clicore.ExitUsage, "-anchor"},
		{loop("-clip", "walk", "-anchor", "right"), clicore.ExitFailed, "travelling clip"},
		{loop("-clip", "nope"), clicore.ExitUsage, `"nope"`},
		{[]string{"animloop", rig, "-anchor", "auto"}, clicore.ExitUsage, "-mode stride"},
	} {
		code, st, stderr := clitest1.RunCapture(t, append(c.args, "-o", filepath.Join(dir, "refused.glb"))...)
		if code != c.code || !strings.Contains(st+stderr, c.msg) {
			t.Errorf("%v: exit %d\n%s%s\nwant exit %d mentioning %q", c.args, code, st, stderr, c.code, c.msg)
		}
	}
}

// clipBVH is a small motion capture in centimetres in the CMU layout: a T-pose skeleton whose hips step forward 10 cm a frame while the left thigh swings forward, the right back and the knees bend.
const clipBVH = `HIERARCHY
ROOT Hips
{
	OFFSET 0 0 0
	CHANNELS 6 Xposition Yposition Zposition Zrotation Xrotation Yrotation
	JOINT Spine
	{
		OFFSET 0 10 0
		CHANNELS 3 Zrotation Xrotation Yrotation
		JOINT Head
		{
			OFFSET 0 40 0
			CHANNELS 3 Zrotation Xrotation Yrotation
			End Site
			{
				OFFSET 0 20 0
			}
		}
		JOINT LeftArm
		{
			OFFSET 18 34 0
			CHANNELS 3 Zrotation Xrotation Yrotation
			End Site
			{
				OFFSET 50 0 0
			}
		}
		JOINT RightArm
		{
			OFFSET -18 34 0
			CHANNELS 3 Zrotation Xrotation Yrotation
			End Site
			{
				OFFSET -50 0 0
			}
		}
	}
	JOINT LeftUpLeg
	{
		OFFSET 9 0 0
		CHANNELS 3 Zrotation Xrotation Yrotation
		JOINT LeftLeg
		{
			OFFSET 0 -42 0
			CHANNELS 3 Zrotation Xrotation Yrotation
			JOINT LeftFoot
			{
				OFFSET 0 -40 0
				CHANNELS 3 Zrotation Xrotation Yrotation
				End Site
				{
					OFFSET 0 -4 12
				}
			}
		}
	}
	JOINT RightUpLeg
	{
		OFFSET -9 0 0
		CHANNELS 3 Zrotation Xrotation Yrotation
		JOINT RightLeg
		{
			OFFSET 0 -42 0
			CHANNELS 3 Zrotation Xrotation Yrotation
			JOINT RightFoot
			{
				OFFSET 0 -40 0
				CHANNELS 3 Zrotation Xrotation Yrotation
				End Site
				{
					OFFSET 0 -4 12
				}
			}
		}
	}
}
MOTION
Frames: 3
Frame Time: 0.1
0 86 0  0 0 0  0 0 0  0 0 0  -80 0 0  80 0 0  0 0 0  0 0 0  0 0 0  0 0 0  0 0 0  0 0 0
0 85 10  0 0 5  0 5 0  0 -5 0  -80 0 0  80 0 0  0 -20 0  0 25 0  0 0 0  0 15 0  0 10 0  0 0 0
0 84 20  0 0 10  0 10 0  0 -10 0  -80 0 0  80 0 0  0 -40 0  0 50 0  0 0 0  0 30 0  0 20 0  0 0 0
`

// TestRetargetBVH retargets a BVH motion capture onto the skinned template's rig: the bones the humanoid profile maps point where the capture's bones point at every frame, the hips travel the capture's distance scaled from its 86 cm hip height to the rig's 0.92 m, the clip takes -clip's name, and a malformed file names its line.
func TestRetargetBVH(t *testing.T) {
	dir := clitest3.ClipRig(t)
	bvh := clitest1.WriteTestFile(t, filepath.Join(dir, "mocap.bvh"), clipBVH)
	rig := filepath.Join(dir, "rig.glb")
	out := filepath.Join(dir, "rig-mocap.glb")
	code, st, stderr := clitest1.RunCapture(t, "retarget", "-from", bvh, "-clip", "stride", "-to", rig, "-o", out, "-json")
	var rr clitintmask.RetargetResult
	clitest1.DecodeOne(t, st, &rr)
	if code != clicore.ExitOK || len(rr.Clips) != 1 || rr.Clips[0].Name != "stride" || rr.Clips[0].Frames != 7 {
		t.Fatalf("retarget: exit %d %s %+v\n%s", code, rr.Error, rr.RetargetReport, stderr)
	}
	if math.Abs(rr.HipScale-0.92/86) > 1e-5 {
		t.Errorf("hipScale = %v, want 0.92/86", rr.HipScale)
	}

	// The capture's joints, posed from the parsed file.
	b, err := animbvh.ParseBVH([]byte(clipBVH))
	if err != nil {
		t.Fatal(err)
	}
	brig, err := b.Rig()
	if err != nil {
		t.Fatal(err)
	}
	bclip := b.Clip("stride", brig)
	bpos := func(f int) map[string]math3d.Vec3 {
		local := make([]math3d.Transform, brig.JointCount())
		for _, tr := range bclip.Tracks {
			l := math3d.TransformIdentity()
			l.Rot = tr.Rotations[f].Value
			l.Pos = tr.Translations[min(f, len(tr.Translations)-1)].Value
			local[tr.JointIndex] = l
		}
		g := make([]math3d.Transform, len(local))
		out := map[string]math3d.Vec3{}
		for j := range local {
			if p := brig.Parent(j); p >= 0 {
				g[j] = g[p].Mul(local[j])
			} else {
				g[j] = local[j]
			}
			out[brig.BoneName(j)] = g[j].Pos
		}
		return out
	}
	pairs := []struct{ src, srcNext, dst, dstNext string }{
		{"Hips", "Spine", "pelvis", "spine"},
		{"Spine", "Head", "spine", "head"},
		{"LeftUpLeg", "LeftLeg", "thigh_l", "shin_l"},
		{"LeftLeg", "LeftFoot", "shin_l", "foot_l"},
		{"RightUpLeg", "RightLeg", "thigh_r", "shin_r"},
		{"RightLeg", "RightFoot", "shin_r", "foot_r"},
	}
	g := clitest4.NewGLBPoser(t, out)
	hips0 := g.Pose(t, "stride", 0)["pelvis"]
	for f := range 3 {
		bp, tp := bpos(f), g.Pose(t, "stride", float64(f)/10)
		for _, p := range pairs {
			ds := bp[p.srcNext].Sub(bp[p.src]).Norm()
			dt := tp[p.dstNext].Sub(tp[p.dst]).Norm()
			if ang := math.Acos(math.Min(1, float64(ds.Dot(dt)))); ang > 2e-3 {
				t.Errorf("frame %d: %s points %v, the capture's %s %v (%.4f rad apart)", f, p.dst, dt, p.src, ds, ang)
			}
		}
		want := hips0.Add(math3d.Vec3{Y: -float32(f) * 0.92 / 86, Z: float32(f) * 10 * 0.92 / 86})
		if got := tp["pelvis"]; !got.ApproxEqual(want, 1e-4) {
			t.Errorf("frame %d: pelvis at %v, want %v", f, got, want)
		}
	}

	bad := clitest1.WriteTestFile(t, filepath.Join(dir, "bad.bvh"), strings.Replace(clipBVH, "Frame Time: 0.1\n0 86 0", "Frame Time: 0.1\n0 86 zero", 1))
	code, st, _ = clitest1.RunCapture(t, "retarget", "-from", bad, "-to", rig, "-o", out, "-json")
	clitest1.DecodeOne(t, st, &rr)
	if code != clicore.ExitFailed || !strings.Contains(rr.Error, `line 80: want a number, got "zero"`) {
		t.Errorf("malformed BVH: exit %d, error %q; want the line of the bad value", code, rr.Error)
	}
}

func TestClipJoinMatch(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120", "-in-place")
	clitest3.ClipMirror(t, dir, "walk", "opposite")
	length, seam := clitest3.ClipJoin(t, dir, "walk", "opposite", "joined", "-blend-sec", "0.2", "-match", "0.6")
	if seam.From != .3 || math.Abs(length-1.5) > 1e-5 {
		t.Fatalf("opposite phase: %g s, %+v", length, seam)
	}
	g := clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
	for i := range 20 {
		at := .8 + float64(i)/30
		got, want := g.Pose(t, "joined", at), g.Pose(t, "walk", math.Mod(at, 1))
		for _, joint := range clitest1.ClipJoints {
			if !got[joint].ApproxEqual(want[joint], .0002) {
				t.Fatalf("%s at %.3f got %v want %v", joint, at, got[joint], want[joint])
			}
		}
	}
	clitest3.ClipRun(t, dir, "jump")
	clitest3.ClipRetime(t, dir, "jump", "rise", 1, 0, 0.8)
	clitest3.ClipJoin(t, dir, "rise", "jump", "joined", "-blend-sec", "0.2", "-match", "1")
	events := clitest1.ClipEvents(t, dir, "joined")
	if len(events) != 2 || events[0].Name != "takeoff" || events[1].Name != "land" || math.Abs(float64(events[1].Time)-.9) > 1e-5 {
		t.Fatalf("reconstructed jump events: %+v", events)
	}
	if length, seam := clitest3.ClipJoin(t, dir, "rise", "jump", "limited", "-blend-sec", "0.2", "-match", "0.57"); seam.From > .57 || length < 1.39666 {
		t.Fatalf("search exceeded window: %g s, %+v", length, seam)
	}
	// Each clip contributes a landing at the same instant. The incoming one is exactly on the trim boundary.
	clitest3.ClipRetime(t, dir, "jump", "descent", 1, 0.3, 1.1)
	_, edge := clitest3.ClipJoin(t, dir, "descent", "jump", "edge", "-blend-sec", "0.2", "-match", "2")
	events = clitest1.ClipEvents(t, dir, "edge")
	if edge.From != .9 || len(events) != 3 || events[1].Name != "land" || events[2].Name != "land" || math.Abs(float64(events[2].Time)-.6) > 1e-5 {
		t.Fatalf("boundary: %+v, events %+v", edge, events)
	}
}

func TestClipJoin(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120")
	clitest3.ClipRun(t, dir, "jump")
	if length, seam := clitest3.ClipJoin(t, dir, "walk", "jump", "walk_jump", "-blend-sec", "0.2"); math.Abs(length-2.166667) > 1e-5 || seam.Start != .8 || seam.BlendIn != .2 {
		t.Fatalf("unexpected join: %g s, %+v", length, seam)
	}
	g := clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
	offset := g.Pose(t, "walk", .9)["pelvis"].Sub(g.Pose(t, "jump", .1)["pelvis"])
	offset.Y = 0
	for _, at := range []float64{0, .6, .8, 1, 1.2, 1.5, 2.1} {
		got := g.Pose(t, "walk_jump", at)
		want := g.Pose(t, "walk", min(at, .8))
		if at >= 1 {
			want = g.Pose(t, "jump", at-.8)
			for k, v := range want {
				want[k] = v.Add(offset)
			}
		}
		for _, name := range clitest1.ClipJoints {
			if !got[name].ApproxEqual(want[name], 1e-4) {
				t.Fatalf("join at %.3f %s: %v want %v", at, name, got[name], want[name])
			}
		}
	}
	a, b := g.Pose(t, "walk", .9)["pelvis"], g.Pose(t, "jump", .1)["pelvis"].Add(offset)
	if mid := g.Pose(t, "walk_jump", .9)["pelvis"]; !mid.ApproxEqual(a.Lerp(b, .5), 1e-4) {
		t.Fatalf("midpoint %v, want half of each pose", mid)
	}
	anchor := func(clip, next, name, anchor string) string {
		_, seam := clitest3.ClipJoin(t, dir, clip, next, name, "-blend-sec", "0.2", "-anchor", anchor)
		return seam.Anchor
	}
	clitest3.ClipMirror(t, dir, "walk", "other_walk")
	anchors := map[string]string{
		"planted":       anchor("walk", "jump", "planted", "right"),
		"other_planted": anchor("other_walk", "jump", "other_planted", "left"),
		"auto_right":    anchor("walk", "jump", "auto_right", "auto"),
		"auto_left":     anchor("other_walk", "jump", "auto_left", "auto"),
	}
	if anchors["auto_right"] != "right" || anchors["auto_left"] != "left" {
		t.Errorf("selected %s and %s, want right and left", anchors["auto_right"], anchors["auto_left"])
	}
	clitest3.ClipRetime(t, dir, "jump", "air", 1, 0.5, 0.8)
	for _, pair := range [][2]string{{"air", "jump"}, {"walk", "air"}, {"jump", "jump"}} {
		if got := anchor(pair[0], pair[1], "fallback", "auto"); got != "hips" {
			t.Errorf("%v selected %s, want hips", pair, got)
		}
	}
	for name, side := range anchors {
		cut, sc, c := clitest3.PlayClip(t, dir, name, 2167*time.Millisecond)
		slip, low := clitest1.GroundContact(t, sc, c)
		t.Logf("%s: slide %.6f m, lowest vertex %.6f m", side, slip, low)
		if slip > .005 || low < -.001 {
			t.Errorf("%s: slide %.6f m, lowest vertex %.6f m", side, slip, low)
		}
		if codes := clitest3.AnimContactCodes(t, dir, cut); len(codes) > 0 {
			t.Errorf("%s: %v", name, codes)
		}
	}
	if _, seam := clitest3.ClipJoin(t, dir, "jump", "walk", "auto"); seam.BlendIn != .25 {
		t.Fatalf("unexpected default overlap: %+v", seam)
	}
	clitest3.ClipJoin(t, dir, "jump", "jump", "both", "-blend-sec", "0.3")
	events := clitest1.ClipEvents(t, dir, "both")
	if len(events) != 4 {
		t.Fatalf("lost jump events: %+v", events)
	}
	for i, ev := range events {
		want := []float64{13. / 30, .9, 1.5, .9 + 32./30}[i]
		if ev.Name != []string{"takeoff", "land"}[i%2] || math.Abs(float64(ev.Time)-want) > 1e-5 {
			t.Fatalf("joined event %d: %+v", i, ev)
		}
	}
}

func TestClipTerrain(t *testing.T) {
	dir := clitest3.ClipRig(t)
	path := filepath.Join(dir, "slope.scene.yaml")
	for _, tc := range []struct {
		kind        string
		slope, bank float64
		extra       []string
	}{
		{"walk", 0.18, 0, nil}, {"run", -0.14, 0, []string{"-flat-feet"}},
		{"walk", 0, 0.24, nil}, {"run", 0, -0.2, []string{"-flat-feet"}},
		{"walk", 0.23, -0.19, nil}, {"run", -0.16, 0.17, nil},
	} {
		body := strings.Replace(clitest1.AnimContactsScene, `"y": -0.05`, fmt.Sprintf("\"y\": 0.25\n        rotX: %g\n        rotZ: %g", -tc.slope, tc.bank), 1)
		clitest1.WriteTestFile(t, path, strings.Replace(body, "[4, 0.1, 4]", "[4, 0.1, 12]", 1))
		args := []string{tc.kind, "-cadence", "120", "-stride", "1", "-ground-scene", path, "-ground", "ground"}
		r := clitest3.ClipRun(t, dir, append(args, tc.extra...)...)
		if r.Gait.PlantError > 1e-5 {
			t.Fatalf("%s: plant error %g", tc.kind, r.Gait.PlantError)
		}
		_, sc, c := clitest3.PlayClip(t, dir, tc.kind, time.Second)
		contacts := 0
		for n := 1; n <= c.Frames; n++ {
			c.Pose(c.Time(n))
			low := math.Inf(1)
			for _, m := range sceneclothedit3.WorldMeshes(sc) {
				if m.Object == "hero" {
					for _, v := range m.Verts {
						// Undo the scene's Z then X rotation to measure distance to the top face.
						y := (v[1]-.25)*math.Cos(tc.bank) - v[0]*math.Sin(tc.bank)
						low = min(low, y*math.Cos(tc.slope)-v[2]*math.Sin(tc.slope)-.05)
					}
				}
			}
			if low < -1e-3 {
				t.Fatalf("%s slope %g bank %g frame %d: penetrated ramp by %g", tc.kind, tc.slope, tc.bank, n, -low)
			}
			if low < 1e-3 {
				contacts++
			}
		}
		c.Reset()
		if contacts < c.Frames/2 {
			t.Fatalf("%s: only %d planted frames", tc.kind, contacts)
		}
	}
	rig := filepath.Join(dir, "rig.glb")
	for _, args := range [][]string{{"-ground", "ground"}, {"-ground-scene", path}, {"-ground-scene", path, "-ground", "cam"}, {"-ground-scene", path, "-ground", "ground", "-in-place"}, {"-ground-scene", path, "-ground", "ground", "-cycles", "12"}} {
		code, _, _ := clitest1.RunCapture(t, append(append([]string{"clip", "walk"}, args...), rig)...)
		if code == clicore.ExitOK {
			t.Errorf("accepted %v", args)
		}
	}
	steep := strings.Replace(clitest1.AnimContactsScene, `"y": -0.05`, "rotX: -1.3", 1)
	clitest1.WriteTestFile(t, path, strings.Replace(steep, "[4, 0.1, 4]", "[4, 0.1, 40]", 1))
	code, _, errOut := clitest1.RunCapture(t, "clip", "walk", "-stride", "1.2", "-ground-scene", path, "-ground", "ground", rig)
	if code == clicore.ExitOK || !strings.Contains(errOut, "ankle above") {
		t.Fatalf("steep ramp: exit %d: %s", code, errOut)
	}
}

func TestClipStairs(t *testing.T) {
	dir := clitest3.ClipRig(t)
	prefix, _, _ := strings.Cut(clitest1.AnimContactsScene, "      - id: ground")
	path := filepath.Join(dir, "route.scene.yaml")
	clitest1.WriteTestFile(t, path, prefix+"      - id: flight\n        model: steps.glb\n")
	for _, tc := range []struct {
		op   string
		rise float64
	}{{"walk", .14}, {"run", -.1}, {"walk", -.14}, {"run", .12}} {
		var body strings.Builder
		body.WriteString(prefix)
		// Place the nominal foot near the next riser so that each plant has to move back.
		for i := -3; i <= 8; i++ {
			fmt.Fprintf(&body, "      - id: step%d\n        posZ: %g\n        \"y\": %g\n        csg: {shape: box, size: [2, 0.6, 0.4]}\n", i+3, float64(i)*.4+.06, float64(i)*tc.rise-.3)
		}
		boxes := clitest1.WriteTestFile(t, filepath.Join(dir, "boxes.scene.yaml"), body.String())
		if code, _, msg := clitest1.RunCapture(t, "export", boxes, "-o", filepath.Join(dir, "steps.glb")); code != clicore.ExitOK {
			t.Fatal(msg)
		}
		args := []string{tc.op, "-fps", "60", "-cadence", "120", "-stride", "0.8", "-cycles", "2", "-ground-scene", path, "-ground", "flight", "-stairs"}
		r := clitest3.ClipRun(t, dir, args...)
		if r.Gait.PlantError > 1e-5 {
			t.Fatalf("%s error %g", tc.op, r.Gait.PlantError)
		}
		_, sc, c := clitest3.PlayClip(t, dir, tc.op, 2*time.Second)
		var lastY float32
		// Sample the flat interval before toe-off, which starts earlier when running.
		mid := 133 * time.Millisecond
		if tc.op == "run" {
			mid = 84 * time.Millisecond
		}
		c.Pose(mid)
		planted := clitest3.HeroJoints(sc)["foot_l"]
		c.Pose(mid + 16*time.Millisecond)
		if clitest3.HeroJoints(sc)["foot_l"].Sub(planted).Len() > 1e-4 {
			t.Fatalf("%s sliding stance", tc.op)
		}
		c.Reset()
		var contacts int
		const frames = 120
		for n := 1; n <= frames; n++ {
			c.Pose(time.Duration(n-1) * time.Second / 60)
			joints := clitest3.HeroJoints(sc)
			y := joints["pelvis"].Y
			if n > 1 && math.Abs(float64(y-lastY)) > .075 {
				t.Fatalf("%s hips popped at %d: %g", tc.op, n, y-lastY)
			}
			lastY = y
			low := math.Inf(1)
			for _, m := range sceneclothedit3.WorldMeshes(sc) {
				if m.Object != "hero" {
					continue
				}
				for _, v := range m.Verts {
					floor := math.Floor((v[2]+.14)/.4) * tc.rise
					low = min(low, v[1]-floor)
				}
			}
			if low < -1e-6 {
				t.Fatalf("%s rise %g frame %d penetrated by %g", tc.op, tc.rise, n, -low)
			}
			if low < .001 {
				contacts++
			}
		}
		c.Reset()
		if contacts < frames/2 {
			t.Fatalf("%s only %d planted frames", tc.op, contacts)
		}
	}
	rig := filepath.Join(dir, "rig.glb")
	if code, _, _ := clitest1.RunCapture(t, "clip", "walk", "-stairs", rig); code != clicore.ExitUsage {
		t.Fatalf("stairs without mesh: exit %d", code)
	}
	clitest1.WriteTestFile(t, path, prefix+"      - id: flight\n        csg: {shape: box, size: [1, 0.2, 0.05]}\n")
	if code, _, msg := clitest1.RunCapture(t, "clip", "walk", "-stairs", "-ground-scene", path, "-ground", "flight", rig); code == clicore.ExitOK || !strings.Contains(msg, "no level tread") {
		t.Fatalf("narrow tread: exit %d: %s", code, msg)
	}
}

func TestClipPlatform(t *testing.T) {
	dir := clitest3.ClipRig(t)
	prefix, _, _ := strings.Cut(clitest1.AnimContactsScene, "      - id: ground")
	scenePath := clitest1.WriteTestFile(t, filepath.Join(dir, "ride.scene.yaml"), prefix+`      - id: deck
        x: 0.35
        "y": -0.05
        csg: {shape: box, size: [5, 0.1, 7]}
`)
	motion := `type: animation
version: 1
length: 1
tracks:
  - property: "x"
    keys: [{time: 0, value: 0.35}, {time: 1, value: 1.35}]
  - property: "y"
    keys: [{time: 0, value: -0.05}, {time: 1, value: 0.45}]
  - property: rotY
    keys: [{time: 0, value: 0}, {time: 1, value: 1.2}]
  - property: rotZ
    keys: [{time: 0, value: 0}, {time: 1, value: 0.16}]
`
	motionPath := clitest1.WriteTestFile(t, filepath.Join(dir, "lift.animation.yaml"), motion)
	cut := `version: 2
kind: timeline
scene: ride.scene.yaml
length: 1s
tracks:
  - id: moving
    kind: animation
    target: deck
    clips:
      - {start: 0s, duration: 1s, animation: lift.animation.yaml}
`
	cutPath := clitest1.WriteTestFile(t, filepath.Join(dir, "ride.cutscene.yaml"), cut)
	args := []string{"walk", "-flat-feet", "-cadence", "120", "-stride", "1", "-ground-scene", scenePath, "-ground", "deck", "-platform-anim", cutPath}
	clitest3.ClipRun(t, dir, args...)
	deck, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatal(err)
	}
	clitest1.WriteTestFile(t, scenePath, string(deck)+`      - id: hero
        model: rig.glb
`)
	clitest1.WriteTestFile(t, cutPath, cut+`  - id: play
    kind: animation
    target: hero
    clips:
      - {start: 0s, duration: 1s, gltfClip: walk}
`)
	sc, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
	if err != nil || diag.HasErrors(ds) {
		t.Fatalf("load: %v %v", err, ds)
	}
	c, ds, err := animimport.Load(cutPath, sc, animimport.Options{FPS: 30})
	if err != nil || diag.HasErrors(ds) {
		t.Fatalf("animation: %v %v", err, ds)
	}
	var planted, world math3d.Vec3
	for n := 1; n <= 18; n++ {
		c.Pose(c.Time(n))
		foot := clitest3.HeroJoints(sc)["foot_l"]
		inv, ok := sc.Built.Objects["deck"].WorldMatrix().Inverse()
		if !ok {
			t.Fatal("singular deck")
		}
		v := inv.TransformPoint(foot)
		if n == 1 {
			planted, world = v, foot
		}
		if v.Sub(planted).Len() > .0001 {
			t.Fatalf("foot slid at %d: %v to %v", n, planted, v)
		}
		if n == 18 && foot.Sub(world).Len() < .35 {
			t.Fatal("deck did not carry foot")
		}
	}
	c.Reset()
	code, out, msg := clitest1.RunCapture(t, "check", scenePath, "-anim", cutPath, "-fps", "30", "-anim-contacts", "-anim-platform", "deck", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("check: %d %s", code, msg)
	}
	var result cliassemble3.CheckResult
	clitest1.DecodeOne(t, out, &result)
	info := result.AnimContacts
	if info == nil || info.Ground != "deck" || len(info.BelowGround)+len(info.Slides) > 0 {
		t.Fatalf("contacts: %+v", info)
	}
	rig := filepath.Join(dir, "rig.glb")
	clitest1.WriteTestFile(t, cutPath, cut)
	cmd := append([]string{"clip"}, args...)
	if code, _, msg := clitest1.RunCapture(t, append(cmd, "-cycles", "2", rig)...); code == clicore.ExitOK || !strings.Contains(msg, "shorter") {
		t.Fatalf("short cut: %d %s", code, msg)
	}
	clitest1.WriteTestFile(t, motionPath, motion+`  - property: scaleX
    keys: [{time: 0, value: 1}, {time: 1, value: 1.5}]
`)
	if code, _, msg := clitest1.RunCapture(t, append(cmd, rig)...); code == clicore.ExitOK || !strings.Contains(msg, "rigid") {
		t.Fatalf("scaled deck: %d %s", code, msg)
	}
}

func TestClipMorphEdits(t *testing.T) {
	dir, node := clitest4.FaceClipRig(t)
	path := filepath.Join(dir, "rig.glb")
	cutPath, sc, _ := clitest3.PlayClip(t, dir, "face", 2*time.Second)
	clitest1.WriteTestFile(t, cutPath, `version: 2
kind: timeline
scene: skinned.scene.yaml
length: 2s
tracks:
  - id: play
    kind: animation
    target: hero
    clips:
      - {start: 0s, duration: 750ms, gltfClip: face, speed: 2, loop: true, easeIn: 500ms, hold: true}
      - {start: 1500ms, duration: 250ms, gltfClip: face, clipOffset: 500ms}
`)
	c, ds, err := animimport.Load(cutPath, sc, animimport.Options{FPS: 30})
	if err != nil || c == nil || diag.HasErrors(ds) {
		t.Fatalf("timeline: %v %v", err, ds)
	}
	di := slices.IndexFunc(sc.Built.Drawables, func(d *scenemodel.Drawable) bool { return d.Node == sc.Built.Models["hero"].Nodes[node] })
	if di < 0 {
		t.Fatal("missing face drawable")
	}
	for _, sample := range []struct {
		ms   int
		left float32
	}{{1000, 1}, {250, .5}, {1500, 1}, {1800, 0}, {625, .5}} {
		c.Pose(time.Duration(sample.ms) * time.Millisecond)
		if got := sc.Built.Drawables[di].MorphWeights()[0]; math.Abs(float64(got-sample.left)) > 1e-5 {
			t.Fatalf("at %dms got %g want %g", sample.ms, got, sample.left)
		}
	}
	c.Reset()
	curve := clitest1.WriteTestFile(t, filepath.Join(dir, "face.animation.yaml"), `type: animation
version: 1
length: 1
tracks:
  - property: morph.jawOpen
    keys: [{time: 0, value: 0}, {time: 0.5, value: 0.8}, {time: 1, value: 0}]
`)
	if code, _, _ := clitest1.RunCapture(t, "clip", "face", path); code != clicore.ExitUsage {
		t.Fatalf("missing expressions: %d", code)
	}
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120")
	for _, tc := range []struct {
		args []string
		at   float32
		want [3]float32
	}{
		{[]string{"face"}, .5, [3]float32{0, 0, .8}},
		{[]string{"reverse", "face -clip"}, .5, [3]float32{1, 0, .8}},
		{[]string{"reverse"}, 0, [3]float32{0, .5, 1}},
		{[]string{"mirror"}, .5, [3]float32{0, 1, .2}},
		{[]string{"retime"}, .25, [3]float32{1, 0, .2}},
		{[]string{"loop"}, 1, [3]float32{}},
		{[]string{"join"}, .9, [3]float32{.1, .2, .42}},
	} {
		switch tc.args[0] {
		case "face":
			clitest3.ClipRun(t, dir, "face", "-expressions", curve, "-fps", "60", "-name", "edited")
		case "reverse":
			clitest3.ClipReverse(t, dir, "face", "edited")
			if len(tc.args) > 1 {
				clitest3.ClipRun(t, dir, "face", "-clip", "edited", "-expressions", curve, "-fps", "60")
			}
		case "mirror":
			clitest3.ClipMirror(t, dir, "face", "edited")
		case "retime":
			clitest3.ClipRetime(t, dir, "face", "edited", 2, 0, 0)
		case "loop":
			clitest3.ClipLoop(t, dir, "face", "edited", "-fps", "60")
		case "join":
			clitest3.ClipJoin(t, dir, "face", "walk", "edited", "-blend-sec", "0.2", "-fps", "60")
		}
		_, sc, timeline := clitest3.PlayClip(t, dir, "edited", time.Second)
		for _, d := range sc.Built.Drawables {
			if d.Node != sc.Built.Models["hero"].Nodes[node] {
				continue
			}
			rest := d.MorphWeights()
			timeline.Pose(time.Second)
			timeline.Pose(time.Duration(float64(tc.at) * float64(time.Second)))
			got := d.MorphWeights()
			if len(got) != 3 {
				t.Fatalf("missing morph weights: %v", got)
			}
			for j, w := range tc.want {
				if math.Abs(float64(got[j]-w)) > 1e-5 {
					t.Fatalf("play %v: got %v want %v", tc.args, got, tc.want)
				}
			}
			timeline.Reset()
			if !slices.Equal(d.MorphWeights(), rest) {
				t.Fatal("reset did not restore facial pose")
			}
		}
		edited := clitest2.LoadGLBDoc(t, path)
		ai := slices.IndexFunc(edited.Animations, func(a gltf.Animation) bool { return a.Name == "edited" })
		if ai < 0 {
			t.Fatal("missing edited animation")
		}
		values, ok := gltf.SampleMorphWeights(edited.Animations[ai], node, tc.at, nil)
		if !ok || len(values) != 3 {
			t.Fatalf("%v dropped weights: %v", tc.args, values)
		}
		for j, w := range tc.want {
			if math.Abs(float64(values[j]-w)) > 1e-5 {
				t.Fatalf("%v at %g: %v, want %v", tc.args, tc.at, values, tc.want)
			}
		}
	}
}

func TestActorModelState(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120", "-flat-feet")
	_, ref, walk := clitest3.PlayClip(t, dir, "walk", time.Second)
	for _, move := range []bool{false, true} {
		action := "state"
		if move {
			action = "move3d, toPos: [2, 0, 0], toYaw: 0"
		}
		file := filepath.Join(dir, "actor.cutscene.yaml")
		clitest1.WriteTestFile(t, file, fmt.Sprintf(`version: 2
kind: timeline
scene: skinned.scene.yaml
length: 1s
tracks:
  - kind: actor
    target: hero
    clips:
      - {start: 0s, duration: 1s, action: %s, state: walk}
`, action))
		sc, ds, err := sceneclothedit1.Load(filepath.Join(dir, "skinned.scene.yaml"), scenecore2.LoadOptions{})
		if err != nil || diag.HasErrors(ds) {
			t.Fatalf("scene: %v %v", err, ds)
		}
		player, ds, err := animimport.Load(file, sc, animimport.Options{FPS: 30})
		if err != nil || player == nil || len(ds) != 0 {
			t.Fatalf("actor: %v %v", err, ds)
		}
		if len(player.Cutscene.Tracks) != 1 {
			t.Fatal("modified authored tracks")
		}
		for _, ms := range []int{750, 250, 750} {
			at := time.Duration(ms) * time.Millisecond
			walk.Pose(at)
			player.Pose(at)
			got := clitest3.HeroJoints(sc)
			if len(got) == 0 {
				t.Fatal("no joints")
			}
			for name, want := range clitest3.HeroJoints(ref) {
				if move {
					want.X += float32(ms) * 0.002
				}
				if got[name].Sub(want).Len() > 1e-4 {
					t.Fatalf("%s at %v: %s = %v, want %v", action, at, name, got[name], want)
				}
			}
		}
	}
}

func TestActorStateKeepsExplicitAnimation(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120")
	file, sc, _ := clitest3.PlayClip(t, dir, "walk", time.Second)
	body, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	clitest1.WriteTestFile(t, file, string(body)+`  - kind: actor
    target: hero
    clips:
      - {start: 0s, duration: 1s, action: state, state: walk}
`)
	player, ds, err := animimport.Load(file, sc, animimport.Options{})
	if err != nil || player == nil || diag.HasErrors(ds) || !clitest2.HasCode(ds, diag.CodeAnimUnsupported) {
		t.Fatalf("expected only the explicit animation to play: %v %v", err, ds)
	}
}

func TestActorTimelineGraph(t *testing.T) {
	dir := clitest4.GraphRig(t)
	file := filepath.Join(dir, "take.cutscene.yaml")
	graph := filepath.Join(dir, "take.hero.animgraph.yaml")
	clitest1.WriteTestFile(t, graph, strings.Replace(clitest1.HeroGraph, "clip: idle\n        transitions:", "clip: run\n        transitions:", 1))
	clitest1.WriteTestFile(t, file, `version: 2
kind: timeline
scene: skinned.scene.yaml
length: 1s
tracks:
  - kind: actor
    target: hero
    clips:
      - {start: 0s, duration: 0.5s, action: state, state: locomotion}
      - {start: 0.5s, duration: 0.5s, action: state, state: resting, crossfade: 200ms}
`)
	sc, ds, err := sceneclothedit1.Load(filepath.Join(dir, "skinned.scene.yaml"), scenecore2.LoadOptions{})
	if err != nil || diag.HasErrors(ds) {
		t.Fatalf("scene %v %v", err, ds)
	}
	doc := sc.Built.Models["hero"].Doc
	c, ds, err := animimport.Load(file, sc, animimport.Options{FPS: 60})
	if err != nil || c == nil || len(ds) > 0 {
		t.Fatalf("load graph %v %v", err, ds)
	}
	if sc.Built.Models["hero"].Doc != doc {
		t.Fatal("leaked playback model")
	}
	c.Pose(800 * time.Millisecond)
	after := clitest3.HeroJoints(sc)
	c.Pose(200 * time.Millisecond)
	before := clitest3.HeroJoints(sc)
	if after["foot_l"].Sub(before["foot_l"]).Len() < 0.01 {
		t.Fatal("state transition did not move the foot")
	}
	c.Pose(800 * time.Millisecond)
	for name, v := range clitest3.HeroJoints(sc) {
		if v != after[name] {
			t.Fatalf("non-deterministic joint %s", name)
		}
	}
	c.Reset()
	clitest1.WriteTestFile(t, graph, strings.ReplaceAll(clitest1.HeroGraph, "resting", "other"))
	if c, ds, _ := animimport.Load(file, sc, animimport.Options{}); c != nil || !diag.HasErrors(ds) {
		t.Fatal("unknown graph state accepted")
	}
}

// Exercise actual skinned vertices between exported LINEAR keys. A clear ankle can still put the heel below the ground.
func TestClipLoopFootClearance(t *testing.T) {
	for _, travel := range []bool{false, true} {
		dir := clitest3.ClipRig(t)
		args := []string{"walk", "-cadence", "120"}
		if !travel {
			args = append(args, "-in-place")
		}
		clitest3.ClipRun(t, dir, args...)
		clitest3.ClipRetime(t, dir, "walk", "short", 1, 0, 0.8)
		rep := clitest3.ClipLoop(t, dir, "short", "cycle", "-blend-sec", "0.2")
		if (rep.Travel > 0) != travel {
			t.Fatalf("unexpected travel %g for travel=%v", rep.Travel, travel)
		}
		_, sc, c := clitest3.PlayClip(t, dir, "cycle", 800*time.Millisecond)
		for k := 72; k <= 96; k++ {
			c.Pose(time.Duration(k) * time.Second / 120)
			low, swing := math.Inf(1), math.Inf(1)
			for _, mesh := range sceneclothedit3.WorldMeshes(sc) {
				if mesh.Object != "hero" {
					continue
				}
				for _, v := range mesh.Verts {
					low = min(low, v[1])
					if v[0] > 0 {
						swing = min(swing, v[1])
					}
				}
			}
			if low < 0 || low > .012 {
				t.Fatalf("travel=%v at %d/120 s: lowest vertex %g m", travel, k, low)
			}
			if k == 84 && (swing < .035 || swing > .1) {
				t.Fatalf("travel=%v: swing foot clearance %g m", travel, swing)
			}
		}
		g := clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
		for _, at := range []float64{0, .6, .65, .7, .75, .8} {
			src, dst := g.Pose(t, "short", at), g.Pose(t, "cycle", at)
			if math.Abs(float64(src["pelvis"].Z-dst["pelvis"].Z)) > .01 && travel {
				t.Errorf("root travel changed at %g", at)
			}
			for _, side := range []string{"_l", "_r"} {
				for _, pair := range [][2]string{{"thigh", "shin"}, {"shin", "foot"}} {
					length := func(p map[string]math3d.Vec3) float32 { return p[pair[0]+side].Sub(p[pair[1]+side]).Len() }
					if math.Abs(float64(length(src)-length(dst))) > 1e-5 {
						t.Fatalf("stretched %s%s at %g", pair[0], side, at)
					}
				}
			}
		}
	}
}

func TestClipLoopAnchor(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120")
	clitest3.ClipRetime(t, dir, "walk", "short", 1, 0, 0.8)
	plain := clitest3.ClipLoop(t, dir, "short", "plain", "-blend-sec", "0.2")
	_, beforeScene, beforeClip := clitest3.PlayClip(t, dir, "plain", 800*time.Millisecond)
	before, _ := clitest1.GroundContact(t, beforeScene, beforeClip)
	for _, mode := range []string{"auto", "right"} {
		rep := clitest3.ClipLoop(t, dir, "short", "locked", "-blend-sec", "0.2", "-anchor", mode)
		if rep.Anchor != "right" || rep.Travel != plain.Travel || rep.DurationAfter != plain.DurationAfter || !reflect.DeepEqual(clitest1.ClipEvents(t, dir, "locked"), clitest1.ClipEvents(t, dir, "plain")) {
			t.Fatalf("anchor, timing or travel changed: %+v", rep)
		}
		_, sc, c := clitest3.PlayClip(t, dir, "locked", 800*time.Millisecond)
		slip, low := clitest1.GroundContact(t, sc, c)
		g := clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
		for k := 0; k <= 24; k++ {
			at := float64(k) / 30
			src, dst := g.Pose(t, "plain", at), g.Pose(t, "locked", at)
			for _, joint := range []string{"pelvis", "foot_l", "shin_l", "head"} {
				if src[joint] != dst[joint] {
					t.Fatalf("%s changed %s at %g", mode, joint, at)
				}
			}
		}
		if slip > .005 || slip >= before*.1 || low < 0 {
			t.Errorf("%s slip %.4f m, floor %.4f m", mode, slip, low)
		}
	}

	clitest3.ClipMirror(t, dir, "short", "mirrored")
	left := clitest3.ClipLoop(t, dir, "mirrored", "left", "-anchor", "auto", "-blend-sec", "0.2")
	if left.Anchor != "left" {
		t.Errorf("mirrored support = %s", left.Anchor)
	}
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120", "-in-place", "-name", "treadmill")
	fallback := clitest3.ClipLoop(t, dir, "treadmill", "stationary", "-anchor", "auto")
	if fallback.Anchor != "hips" || fallback.Travel != 0 {
		t.Errorf("unexpected in-place anchor: %+v", fallback)
	}
}

// TestAnimLoopCyclesKeepTravel repeats a travelling walk with its root motion kept: the second cycle goes on from where the first ended instead of jumping back to the start.
func TestAnimLoopCyclesKeepTravel(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120")
	for _, tc := range []struct {
		name string
		args []string
	}{{"offset", []string{"-mode", "offset", "-keep-root-translation", "-root-node", "pelvis"}}, {"stride", []string{"-mode", "stride", "-blend-sec", "0.2"}}} {
		clitest3.ClipLoop(t, dir, "walk", tc.name, append([]string{"-cycles", "2"}, tc.args...)...)
		g := clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
		travel := g.Pose(t, "walk", 1)["pelvis"].Z - g.Pose(t, "walk", 0)["pelvis"].Z
		if travel < 0.5 {
			t.Fatalf("the walk travels %g m", travel)
		}
		for _, at := range []float64{0, 0.3, 0.6} {
			first, second := g.Pose(t, tc.name, at), g.Pose(t, tc.name, 1+at)
			for _, joint := range clitest1.ClipJoints {
				if want := first[joint].Add(math3d.Vec3{Z: travel}); !second[joint].ApproxEqual(want, 2e-3) {
					t.Errorf("%s: %s of the second cycle at %g s is at %v, want %v", tc.name, joint, at, second[joint], want)
				}
			}
		}
	}
}

func TestClipLoopSupportTransfer(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120")
	clitest3.ClipRetime(t, dir, "walk", "short", 1, 0, 0.6)
	clitest3.ClipLoop(t, dir, "short", "cycle", "-blend-sec", "0.2", "-anchor", "auto")
	_, sc, c := clitest3.PlayClip(t, dir, "cycle", 600*time.Millisecond)
	if slip, low := clitest1.GroundContact(t, sc, c); slip > .005 || low < 0 {
		t.Fatalf("transfer slip %g m, lowest point %g m", slip, low)
	}
	for k := 48; k <= 72; k++ {
		c.Pose(time.Duration(k) * time.Second / 120)
		low := math.Inf(1)
		for _, mesh := range sceneclothedit3.WorldMeshes(sc) {
			if mesh.Object == "hero" {
				for _, v := range mesh.Verts {
					low = min(low, v[1])
				}
			}
		}
		// The cut blends one foot's landing into the other's, whose toe-off lifts the body between them.
		if low < 0 || low > .04 {
			t.Fatalf("lost floor contact at %d/120 s: %g m", k, low)
		}
	}
}

func TestClipJoinVelocity(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120")
	clitest3.ClipRun(t, dir, "idle", "-duration", "1")
	clitest3.ClipReverse(t, dir, "walk", "back")
	for _, pair := range [][3]string{{"walk", "idle", "0.4"}, {"idle", "walk", "0.4"}, {"walk", "back", "0.4"}, {"walk", "idle", "0.37"}} {
		const base = "aligned"
		length, _ := clitest3.ClipJoin(t, dir, pair[0], pair[1], base, "-blend-sec", pair[2])
		smoothLength, seam := clitest3.ClipJoin(t, dir, pair[0], pair[1], "smooth", "-blend-sec", pair[2], "-anchor", "velocity")
		if seam.Anchor != "velocity" || smoothLength != length || !reflect.DeepEqual(clitest1.ClipEvents(t, dir, "smooth"), clitest1.ClipEvents(t, dir, base)) {
			t.Fatalf("%v: unexpected join of %g s, want %g s, %+v", pair, smoothLength, length, seam)
		}
		g := clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
		var prev, speed float32
		for i := 17; i <= 31; i++ {
			at := float64(i) / 30
			pos := g.Pose(t, "smooth", at)["pelvis"]
			ref := g.Pose(t, base, at)["pelvis"]
			if math.Abs(float64(ref.Y-pos.Y)) > 1e-5 || i == 17 && !pos.ApproxEqual(ref, .0001) || i == 31 && math.Abs(float64(pos.Z-ref.Z)) > .0001 {
				t.Fatalf("%v at %g: got %v, original %v", pair, at, pos, ref)
			}
			v := (pos.Z - prev) * 30
			if i > 18 && (pair[0] == "idle" && v < speed-.0001 || pair[0] == "walk" && v > speed+.0001) {
				t.Fatalf("%v at %g: speed %g after %g", pair, at, v, speed)
			}
			speed, prev = v, pos.Z
		}
		offset := g.Pose(t, "smooth", 1)["pelvis"].Sub(g.Pose(t, base, 1)["pelvis"])
		for _, at := range []float64{.633333, .8, .966667, 1, 1.25, 1.6} {
			got, want := g.Pose(t, "smooth", at), g.Pose(t, base, at)
			delta := got["pelvis"].Sub(want["pelvis"])
			if at >= 1 && !delta.ApproxEqual(offset, 1e-5) {
				t.Fatalf("%v: downstream offset changed at %g", pair, at)
			}
			for _, name := range clitest1.ClipJoints {
				if !got[name].ApproxEqual(want[name].Add(delta), 1e-5) {
					t.Fatalf("%v: changed relative pose of %s at %g", pair, name, at)
				}
			}
		}
	}
}

func TestClipJoinPlantedBraking(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120")
	clitest3.ClipRun(t, dir, "idle", "-duration", "1")
	for _, pair := range [][3]string{{"walk", "idle", "right"}, {"idle", "walk", "left"}} {
		clitest3.ClipJoin(t, dir, pair[0], pair[1], "original", "-blend-sec", "0.4", "-anchor", pair[2])
		if _, seam := clitest3.ClipJoin(t, dir, pair[0], pair[1], "planted", "-blend-sec", "0.4", "-anchor", "auto"); seam.Anchor != pair[2] {
			t.Fatalf("anchor = %s", seam.Anchor)
		}
		g := clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
		_, sc, clip := clitest3.PlayClip(t, dir, "planted", 1600*time.Millisecond)
		for k := 72; k <= 120; k++ {
			clip.Pose(time.Duration(k) * time.Second / 120)
			low := math.Inf(1)
			for _, mesh := range sceneclothedit3.WorldMeshes(sc) {
				if mesh.Object == "hero" {
					for _, v := range mesh.Verts {
						low = min(low, v[1])
					}
				}
			}
			if low < 0 || low > .012 {
				t.Fatalf("%v at %d/120: lowest point %g", pair, k, low)
			}
		}
		prev := g.Pose(t, "planted", .6)["pelvis"]
		for i := 19; i <= 30; i++ {
			at := float64(i) / 30
			a, b := g.Pose(t, "original", at), g.Pose(t, "planted", at)
			v := (b["pelvis"].Z - prev.Z) * 30
			if v < -.005 || v > 1.12 {
				t.Fatalf("%v at %g: velocity %g", pair, at, v)
			}
			for _, joint := range []string{"foot_l", "foot_r"} {
				if !a[joint].ApproxEqual(b[joint], .0001) {
					t.Fatalf("%s moved at %g", joint, at)
				}
			}
			prev = b["pelvis"]
		}
	}
}

// TestClipWalkNeedsLegs rigs the robot on treads, a model without legs, and holds clip walk to an error that names the leg chains and the landmarks to set, instead of the hundreds of steps a minute a walk on the stubs the rig put at its base would take.
func TestClipWalkNeedsLegs(t *testing.T) {
	dir := t.TempDir()
	robot, rig := filepath.Join(dir, "robot.glb"), filepath.Join(dir, "robot_rig.glb")
	for _, args := range [][]string{{"gen", "mesh", "robot", "-o", robot}, {"rig", robot, "-o", rig}} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s", strings.Join(args, " "), code, stderr)
		}
	}
	code, _, stderr := clitest1.RunCapture(t, "clip", "walk", rig)
	if code == clicore.ExitOK || !strings.Contains(stderr, "the rig found no legs on the model") || !strings.Contains(stderr, "knee.L") {
		t.Fatalf("clip walk of the legless robot: exit %d, stderr %q; want a failure naming the leg chains and landmarks", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "robot_rig.clips.glb")); err == nil {
		t.Errorf("clip walk of the legless robot wrote robot_rig.clips.glb")
	}
}
