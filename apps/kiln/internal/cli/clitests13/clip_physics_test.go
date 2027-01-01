package clitests13

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animphysics"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// physicsFrames samples clip of the rig at path at 30 fps, returning the rig's pose helper, the frame times, every joint's local transform at each frame and the clip's events.
func physicsFrames(t *testing.T, path, clip string) (*animclipedit.RigPose, []float64, [][]math3d.Transform, []anim3d.ClipEvent) {
	t.Helper()
	doc := clitest1.LoadGLTF(t, path)
	rig, err := anim3d.NewRigAllSkins(doc)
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
	dur := p.Duration().Seconds()
	times := animcore.FrameTimes(dur, 30)
	frames := make([][]math3d.Transform, len(times))
	for k, tm := range times {
		p.Seek(time.Duration(math.Round(tm * float64(time.Second))))
		frames[k] = slices.Clone(p.LocalTransforms())
	}
	ai := animcore.FindAnimationIndex(doc, clip)
	c, err := anim3d.ClipFromGLTF(doc, ai)
	if err != nil {
		t.Fatal(err)
	}
	return animclipedit.NewRigPose(rig), times, frames, c.Events
}

// addPhysicsClip writes a copy of the rig at path with clip name keyed from frames at times and carrying events, returning the copy's path.
func addPhysicsClip(t *testing.T, path, name string, rp *animclipedit.RigPose, times []float64, frames [][]math3d.Transform, events []anim3d.ClipEvent) string {
	t.Helper()
	an := rp.Animation(name, animcore.SampledClip{Times: times, Frames: frames})
	for _, ev := range events {
		an.Events = append(an.Events, scenecore2.GLBClipEvent{Time: ev.Time, Name: ev.Name, Payload: ev.Payload})
	}
	glb, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{an})
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(filepath.Dir(path), name+".glb")
	if err := os.WriteFile(dst, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

// eventFrame is the frame of the first event called name.
func eventFrame(t *testing.T, events []anim3d.ClipEvent, name string) int {
	t.Helper()
	for _, ev := range events {
		if ev.Name == name {
			return int(math.Round(float64(ev.Time) * 30))
		}
	}
	t.Fatalf("no %s event in %+v", name, events)
	return -1
}

// moveJoint moves joint j of local by d and turns it by q, both in model space.
func moveJoint(rp *animclipedit.RigPose, local []math3d.Transform, j int, d math3d.Vec3, q math3d.Quat) {
	g := rp.Globals(local)
	w := g[j]
	w.Pos, w.Rot = w.Pos.Add(d), q.Mul(w.Rot).Norm()
	l := rp.ParentG(g, j).Inverse().Mul(w)
	local[j].Pos, local[j].Rot = l.Pos, l.Rot
}

// physicsRig rigs autorig's humanoid and generates the clips ops name on it, returning the rig's path.
func physicsRig(t *testing.T, ops ...string) string {
	t.Helper()
	rig, _ := clitest4.RigModel(t, t.TempDir(), clitest2.RigHuman)
	for _, op := range ops {
		code, st, stderr := clitest1.RunCapture(t, "clip", op, rig, "-o", rig, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("clip %s: exit %d\n%s\n%s", op, code, st, stderr)
		}
	}
	return rig
}

// physicsJump generates the humanoid rig's jump and keys from it jump_bad, whose hips rise late and drift sideways through the flight, and jump_spin, whose hips spin forward and back in mid-air. Both keep the jump's takeoff and land events and its poses at takeoff and landing. It returns the rig's directory and the takeoff and landing frames.
func physicsJump(t *testing.T) (string, int, int) {
	t.Helper()
	rig := physicsRig(t, "jump")
	dir := filepath.Dir(rig)
	rp, times, frames, events := physicsFrames(t, rig, "jump")
	s, e := eventFrame(t, events, "takeoff"), eventFrame(t, events, "land")
	hips, ok := rp.Rig.BoneIndex("Hips")
	if !ok {
		t.Fatal("no Hips")
	}
	bad, spin := make([][]math3d.Transform, len(frames)), make([][]math3d.Transform, len(frames))
	for k := range frames {
		bad[k], spin[k] = slices.Clone(frames[k]), slices.Clone(frames[k])
		if k <= s || k >= e {
			continue
		}
		u := float64(k-s) / float64(e-s)
		bump := math.Sin(math.Pi * u)
		moveJoint(rp, bad[k], hips, math3d.Vec3{X: float32(0.12 * bump), Y: float32(0.1 * bump * (2*u - 0.6))}, math3d.QuatIdentity())
		moveJoint(rp, spin[k], hips, math3d.Vec3{}, math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(1.2*bump*bump*(u-0.3))))
	}
	addPhysicsClip(t, rig, "jump_bad", rp, times, bad, events)
	both := filepath.Join(dir, "jump_bad.glb")
	addPhysicsClip(t, both, "jump_spin", rp, times, spin, events)
	if err := os.Rename(filepath.Join(dir, "jump_spin.glb"), rig); err != nil {
		t.Fatal(err)
	}
	return dir, s, e
}

// runPhysics runs kiln clip physics with args on the rig at in, writing out, and returns its report.
func runPhysics(t *testing.T, in, out string, args ...string) clispatial.ClipResult {
	t.Helper()
	code, st, stderr := clitest1.RunCapture(t, append([]string{"clip", "physics", in, "-o", out, "-json"}, args...)...)
	var r clispatial.ClipResult
	clitest1.DecodeOne(t, st, &r)
	if code != clicore.ExitOK || r.Physics == nil {
		t.Fatalf("clip physics %v: exit %d %s\n%s", args, code, r.Error, stderr)
	}
	return r
}

func physicsClip(t *testing.T, r clispatial.ClipResult, name string) animphysics.ClipReport {
	t.Helper()
	for _, c := range r.Physics.Clips {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no clip %s in %+v", name, r.Physics.Clips)
	return animphysics.ClipReport{}
}

// onlyFlight returns the one flight phase of c.
func onlyFlight(t *testing.T, c animphysics.ClipReport) animphysics.Phase {
	t.Helper()
	var fl []animphysics.Phase
	for _, p := range c.Phases {
		if p.Kind == animphysics.PhaseFlight {
			fl = append(fl, p)
		}
	}
	if len(fl) != 1 || fl[0].Before == nil || fl[0].After == nil {
		t.Fatalf("clip %s phases = %+v, want one flight with its fits", c.Name, c.Phases)
	}
	return fl[0]
}

// samePose fails unless frame k of clip poses alike in the rigs at a and b, every joint within eps.
func samePose(t *testing.T, a, b, clip string, k int, eps float32) {
	t.Helper()
	_, _, fa, _ := physicsFrames(t, a, clip)
	_, _, fb, _ := physicsFrames(t, b, clip)
	for j := range fa[k] {
		if !fa[k][j].ApproxEqual(fb[k][j], eps) {
			t.Errorf("clip %s frame %d joint %d: %+v, want %+v as before", clip, k+1, j, fb[k][j], fa[k][j])
			return
		}
	}
}

// clipPhysicsPoseTol is how far, in metres, a corrected jump's joints may sit from clitests13/testdata/clip-physics.pose.json.
const clipPhysicsPoseTol = 1e-3

// TestClipPhysicsJump corrects a jump whose hips rise late and drift sideways in the air, and one whose hips spin up and back in mid-air: the flight between the takeoff and land events comes back with its centre of mass on the parabola under 9.81 m/s^2 and its angular momentum held, the takeoff and landing frames pose as before, no foot slides or sinks more than before, the poses match clitests13/testdata/clip-physics.pose.json within 1 mm on every architecture, a second run writes the same file and a run on the corrected rig changes nothing.
func TestClipPhysicsJump(t *testing.T) {
	dir, s, e := physicsJump(t)
	rig := filepath.Join(dir, "human-rigged.glb")
	out := filepath.Join(dir, "fixed.glb")
	r := runPhysics(t, rig, out, "-clips", "jump_bad,jump_spin")
	if !slices.Equal(r.Replaced, []string{"jump_bad", "jump_spin"}) || r.Physics.Source != "skin" || r.Physics.Mass != 70 || len(r.Physics.Segments) == 0 {
		t.Fatalf("report = %+v, want both clips replaced against a 70 kg model fitted to the skin", r)
	}
	for _, name := range []string{"jump_bad", "jump_spin"} {
		c := physicsClip(t, r, name)
		f := onlyFlight(t, c)
		t.Logf("%s: flight %v before %+v after %+v; metrics before %+v after %+v; root %.4g m %.4g deg", name, f.Frames, *f.Before, *f.After, c.Before, c.After, c.MaxRootOffset, c.MaxRootTurn)
		if f.Frames != [2]int{s + 2, e} {
			t.Errorf("%s flight frames %v, want %v between the takeoff and land events", name, f.Frames, [2]int{s + 2, e})
		}
		if !c.Changed || c.Correction[s] != 0 || c.Correction[e] != 0 {
			t.Errorf("%s: changed %v, takeoff and landing moved %g and %g m, want them kept", name, c.Changed, c.Correction[s], c.Correction[e])
		}
		if math.Abs(f.After.Gravity-9.81) > 0.05 || f.After.ComError > 1e-3 {
			t.Errorf("%s: after, the flight falls at %g m/s^2 and strays %g m from its parabola, want 9.81 within 0.05 and 1 mm", name, f.After.Gravity, f.After.ComError)
		}
		if c.After.FootSlide > c.Before.FootSlide+1e-3 || c.After.Penetration > 1e-3 {
			t.Errorf("%s: foot slide %g -> %g m, penetration %g m, want no more slide and nothing under the ground", name, c.Before.FootSlide, c.After.FootSlide, c.After.Penetration)
		}
		samePose(t, rig, out, name, s, 1e-5)
		samePose(t, rig, out, name, e, 1e-5)
	}
	bad, spin := onlyFlight(t, physicsClip(t, r, "jump_bad")), onlyFlight(t, physicsClip(t, r, "jump_spin"))
	if bad.Before.ComError < 0.05 || math.Abs(bad.Before.Gravity-9.81) < 1 {
		t.Errorf("jump_bad before = %+v, want its centre of mass well off the parabola", *bad.Before)
	}
	if spin.Before.MomentumDrift < 5 || spin.After.MomentumDrift > 0.1*spin.Before.MomentumDrift {
		t.Errorf("jump_spin momentum drift %g -> %g kg m^2/s, want it cut to a tenth", spin.Before.MomentumDrift, spin.After.MomentumDrift)
	}

	var golden []clitest4.RetargetPoseAt
	for _, name := range []string{"jump_bad", "jump_spin"} {
		rp, times, frames, _ := physicsFrames(t, out, name)
		for _, k := range []int{s - 3, s + 3, (s + e) / 2, e - 3, e + 3} {
			g := rp.Globals(frames[k])
			pa := clitest4.RetargetPoseAt{T: animcore.R6(times[k])}
			for _, bone := range []string{"Hips", "Head", "LeftFoot", "RightHand"} {
				j, _ := rp.Rig.BoneIndex(bone)
				p := g[j].Pos
				pa.Nodes = append(pa.Nodes, clitest2.RetargetPoseNode{Name: name + "/" + bone, Pos: [3]float32{p.X, p.Y, p.Z}})
			}
			golden = append(golden, pa)
		}
	}
	// The flight is solved iteratively, so amd64 (separate multiplies and adds) lands up to 0.45 mm from the arm64 golden (fused multiply-adds): within 1 mm, where the flight's own parabola check holds it too.
	clitest4.AssertPoseGoldenWithin(t, filepath.Join("clitests13", "testdata", "clip-physics.pose.json"), golden, clipPhysicsPoseTol)

	again := filepath.Join(dir, "again.glb")
	runPhysics(t, rig, again, "-clips", "jump_bad,jump_spin")
	a, _ := os.ReadFile(out)
	b, _ := os.ReadFile(again)
	if !bytes.Equal(a, b) {
		t.Error("a second run wrote a different file")
	}
	twice := filepath.Join(dir, "twice.glb")
	r2 := runPhysics(t, out, twice, "-clips", "jump_bad,jump_spin")
	for _, c := range r2.Physics.Clips {
		t.Logf("again %s: max correction %g", c.Name, c.MaxCorrection())
		if c.Changed || c.MaxCorrection() > 1e-4 {
			t.Errorf("%s corrected again by %g m, want a physical clip left as it is", c.Name, c.MaxCorrection())
		}
	}
	if c, _ := os.ReadFile(twice); !bytes.Equal(a, c) {
		t.Error("correcting a corrected rig changed it")
	}
}

// TestClipPhysicsWalk leans a walk's upper body far to the side, so its balance point leaves the feet: clip physics pulls it back over the support polygon by shifting the hips and turning the spine back, without the feet sliding or sinking more than before, and leaves the walk's other clip, an idle that already balances, as it was.
func TestClipPhysicsWalk(t *testing.T) {
	rig := physicsRig(t, "walk", "idle")
	dir := filepath.Dir(rig)
	rp, times, frames, events := physicsFrames(t, rig, "walk")
	spine, ok := rp.Rig.BoneIndex("Spine")
	if !ok {
		t.Fatal("no Spine")
	}
	for k := range frames {
		moveJoint(rp, frames[k], spine, math3d.Vec3{}, math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 0.45))
	}
	lean := addPhysicsClip(t, rig, "walk_lean", rp, times, frames, events)
	out := filepath.Join(dir, "fixed.glb")
	r := runPhysics(t, lean, out, "-clips", "walk_lean,idle")
	c := physicsClip(t, r, "walk_lean")
	t.Logf("walk_lean: phases %d, before %+v after %+v, root %.4g m", len(c.Phases), c.Before, c.After, c.MaxRootOffset)
	if c.Before.SupportExcursion < 0.03 || c.After.SupportExcursion > 0.005 {
		t.Errorf("balance point outside the support %g -> %g m, want it from over 3 cm to under 5 mm", c.Before.SupportExcursion, c.After.SupportExcursion)
	}
	if c.After.FootSlide > c.Before.FootSlide+1e-3 || c.After.Penetration > 1e-3 {
		t.Errorf("foot slide %g -> %g m, penetration %g m, want no more slide and nothing under the ground", c.Before.FootSlide, c.After.FootSlide, c.After.Penetration)
	}
	for _, p := range c.Phases {
		if p.Kind == animphysics.PhaseFlight {
			t.Errorf("walk phase %+v, want no flight in a walk", p)
		}
	}
	idle := physicsClip(t, r, "idle")
	t.Logf("idle: before %+v, max correction %g", idle.Before, idle.MaxCorrection())
	if idle.Changed || slices.Contains(r.Replaced, "idle") {
		t.Errorf("idle corrected by %g m, want a balanced clip left as it is", idle.MaxCorrection())
	}
}

// TestClipPhysicsOnly holds -only and -strength: balance alone leaves a jump's flight as it was, and half the ballistic strength leaves the centre of mass halfway to its parabola.
func TestClipPhysicsOnly(t *testing.T) {
	dir, s, e := physicsJump(t)
	rig := filepath.Join(dir, "human-rigged.glb")
	r := runPhysics(t, rig, filepath.Join(dir, "balance.glb"), "-clips", "jump_bad", "-only", "balance")
	c := physicsClip(t, r, "jump_bad")
	for k := s; k <= e; k++ {
		if c.Correction[k] != 0 {
			t.Errorf("-only balance moved flight frame %d by %g m", k+1, c.Correction[k])
		}
	}
	half := runPhysics(t, rig, filepath.Join(dir, "half.glb"), "-clips", "jump_bad", "-only", "ballistic", "-strength", "0.5")
	f := onlyFlight(t, physicsClip(t, half, "jump_bad"))
	if f.After.ComError < 0.35*f.Before.ComError || f.After.ComError > 0.65*f.Before.ComError {
		t.Errorf("-strength 0.5: centre of mass off its parabola %g -> %g m, want about half", f.Before.ComError, f.After.ComError)
	}
	if half.Physics.Strengths != (animphysics.Strengths{Ballistic: 0.5}) {
		t.Errorf("strengths = %+v, want ballistic 0.5 alone", half.Physics.Strengths)
	}
}

// TestClipPhysicsUsage holds clip physics' refusals and its text report.
func TestClipPhysicsUsage(t *testing.T) {
	rig := physicsRig(t, "jump")
	dir := filepath.Dir(rig)
	for _, args := range [][]string{
		{"-strength", "2"},
		{"-strength", "balance=x"},
		{"-only", "nope"},
		{"-only", "balance", "-strength", "ballistic=0.5"},
		{"-ground", "low"},
		{"-blend", "1.5"},
		{"-gravity", "0"},
		{"-mass", "-1"},
		{"-name", "x"},
		{"-margin", "0.1"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"clip", "physics", rig}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
	code, st, _ := clitest1.RunCapture(t, "clip", "physics", rig, "-clips", "nope", "-json")
	var cr clispatial.ClipResult
	clitest1.DecodeOne(t, st, &cr)
	if code == clicore.ExitOK || !strings.Contains(cr.Error, `no clip "nope"`) {
		t.Errorf("unknown clip: exit %d, error %q", code, cr.Error)
	}
	out := filepath.Join(dir, "out.glb")
	code, st, stderr := clitest1.RunCapture(t, "clip", "physics", rig, "-o", out, "-ground", "0", "-gravity", "9.81", "-mass", "80")
	if code != clicore.ExitOK || !strings.Contains(st, "physics:") || !strings.Contains(st, "jump: 1 flights") || !strings.Contains(st, "80 kg") {
		t.Errorf("text report: exit %d\n%s\n%s", code, st, stderr)
	}
}

// TestClipArmsHangAlike holds a jump that starts at ease to arms that hang alike: autorig's skeleton stands a few millimetres off the middle of the body, which must not hang one arm farther out than the other.
func TestClipArmsHangAlike(t *testing.T) {
	rp, _, frames, _ := physicsFrames(t, physicsRig(t, "jump"), "jump")
	g := rp.Globals(frames[0])
	lean := func(from, to string, side float64) float64 {
		a, _ := rp.Rig.BoneIndex(from)
		b, _ := rp.Rig.BoneIndex(to)
		d := g[b].Pos.Sub(g[a].Pos)
		return math.Atan2(side*float64(d.X), -float64(d.Y)) * 180 / math.Pi
	}
	for _, part := range [][2]string{{"UpperArm", "LowerArm"}, {"LowerArm", "Hand"}} {
		l, r := lean("Left"+part[0], "Left"+part[1], 1), lean("Right"+part[0], "Right"+part[1], -1)
		if l < 7 || l > 15 || math.Abs(l-r) > 0.5 {
			t.Errorf("%s leans out %.2f degrees on the left and %.2f on the right, want the same and close to the body", part[0], l, r)
		}
	}
}
