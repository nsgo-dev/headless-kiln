package clitests3

import (
	"bytes"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// locoRig is autorig's humanoid with an idle, a walk and a run, the clips its transitions leave from and come to.
func locoRig(t *testing.T) (dir, rig string) {
	t.Helper()
	dir = t.TempDir()
	rig, _ = clitest4.RigModel(t, dir, filepath.Join("..", "character", "autorig", "testdata", "clothed.obj"))
	for _, op := range []string{"idle", "walk", "run"} {
		if code, r := clitest3.ClipOn(t, rig, op, "-springs", "off"); code != clicore.ExitOK {
			t.Fatalf("clip %s: exit %d %s", op, code, r.Error)
		}
	}
	return dir, rig
}

// locoClip is a clip of a rig sampled on its keys: each key's model-space joint transforms.
type locoClip struct {
	rig    *anim3d.Rig
	times  []float64
	frames [][]math3d.Transform
}

// sampleLoco samples clip on doc at its keys.
func sampleLoco(t *testing.T, doc *gltf.Document, clip string) locoClip {
	t.Helper()
	ai := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == clip })
	if ai < 0 {
		t.Fatalf("no clip %s", clip)
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	player, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = player.Play(ai)
	}
	if err != nil {
		t.Fatal(err)
	}
	player.SetLoop(false)
	c := locoClip{rig: rig}
	for _, k := range doc.Animations[ai].Channels[0].Times {
		player.Seek(time.Duration(math.Round(float64(k) * float64(time.Second))))
		p := clitest1.AofPose{Rig: rig, Local: slices.Clone(player.LocalTransforms())}
		g := make([]math3d.Transform, rig.JointCount())
		for j := range g {
			g[j] = p.Global(j)
		}
		c.times = append(c.times, float64(k))
		c.frames = append(c.frames, g)
	}
	return c
}

func (c locoClip) bone(t *testing.T, name string) int {
	t.Helper()
	j, ok := c.rig.BoneIndex(name)
	if !ok {
		t.Fatalf("no bone %s", name)
	}
	return j
}

// velocity is joint j's velocity at key k from the keys on the side dir points to, to second order.
func (c locoClip) velocity(j, k, dir int) math3d.Vec3 {
	dt := float32(c.times[k+dir] - c.times[k])
	p0, p1, p2 := c.frames[k][j].Pos, c.frames[k+dir][j].Pos, c.frames[k+2*dir][j].Pos
	return p1.Scale(4).Sub(p0.Scale(3)).Sub(p2).Scale(1 / (2 * dt))
}

// yaw is the hips' turn about the vertical at frame k, in radians toward the left.
func (c locoClip) yaw(t *testing.T, k int) float64 {
	q := c.frames[k][c.bone(t, "Hips")].Rot.Norm()
	return 2 * math.Atan2(float64(q.Y), float64(q.W))
}

// rootCurves runs rootmotion -mode curve with every distance-matching curve on clip of rig.
func rootCurves(t *testing.T, rig, clip string) animrootmotion.RootMotionCurveManifest {
	t.Helper()
	code, st, stderr := clitest1.RunCapture(t, "rootmotion", rig, "-mode", "curve", "-clip", clip, "-match-curves", "distance-to-stop,distance-from-start,remaining-turn", "-json")
	var r clitintmask.RootmotionResult
	clitest1.DecodeOne(t, st, &r)
	if code != clicore.ExitOK || r.RootMotionCurveManifest == nil {
		t.Fatalf("rootmotion %s: exit %d %s\n%s", clip, code, r.Error, stderr)
	}
	return *r.RootMotionCurveManifest
}

// footContacts runs contact detection on clip with its default thresholds.
func footContacts(t *testing.T, doc *gltf.Document, clip string) []animcore.AnimFootContact {
	t.Helper()
	ai := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == clip })
	contacts, err := animrootmotion.DetectFootContacts(doc, ai, nil, 30, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return contacts
}

// checkPlanted fails when a foot moves more than tol metres while contact detection finds it down within 1 cm of its lowest and moving under 0.1 m/s; the default thresholds, which scale with the clip's highest and fastest step, would also take in the last moments of a low turning step.
func checkPlanted(t *testing.T, doc *gltf.Document, c locoClip, clip string, tol float64) {
	t.Helper()
	ai := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == clip })
	contacts, err := animrootmotion.DetectFootContacts(doc, ai, nil, 30, 0.01, 0.1)
	if err != nil {
		t.Fatal(err)
	}
	for _, ct := range contacts {
		j := c.bone(t, ct.Foot)
		start := ct.Start
		if ct.Onset && start == 0 {
			// A landing on the last frame is reported at 0, as a loop's would be.
			start = ct.End
		}
		var at math3d.Vec3
		for k, tk := range c.times {
			if tk < start-1e-6 || tk > ct.End+1e-6 {
				continue
			}
			p := c.frames[k][j].Pos
			if tk < start+1e-6 {
				at = p
			}
			if d := math.Hypot(float64(p.X-at.X), float64(p.Z-at.Z)); d > tol {
				t.Errorf("%s: %s slides %.4g m at %.3g s in its contact from %.3g s", clip, ct.Foot, d, tk, ct.Start)
				break
			}
		}
	}
}

// checkMonotone fails unless values never move away from end and finish there, within 1e-6.
func checkMonotone(t *testing.T, what string, values []float64, rising bool) {
	t.Helper()
	for k := 1; k < len(values); k++ {
		if d := values[k] - values[k-1]; (rising && d < -1e-6) || (!rising && d > 1e-6) {
			t.Fatalf("%s turns back at sample %d: %v", what, k, values)
		}
	}
}

// TestClipTurn checks clip turn on the autorigged humanoid: each clip is named by its side and angle, its hips end turned by the angle within 1e-4 rad and the whole body ends in the idle's first pose turned about the point between the feet, each step lifts a foot that contact detection finds and plants it without sliding, remaining-turn falls to 0 without turning back, and the clips repeat byte for byte while the rig's own clips stay as they were.
func TestClipTurn(t *testing.T) {
	dir, rig := locoRig(t)
	out := filepath.Join(dir, "turn.glb")
	run := func(out string) clispatial.ClipResult {
		code, st, stderr := clitest1.RunCapture(t, "clip", "turn", rig, "-angle", "90,180,-90,-180", "-springs", "off", "-o", out, "-json")
		var r clispatial.ClipResult
		clitest1.DecodeOne(t, st, &r)
		if code != clicore.ExitOK {
			t.Fatalf("clip turn: exit %d %s\n%s", code, r.Error, stderr)
		}
		return r
	}
	r := run(out)
	var names []string
	for _, tr := range r.Transitions {
		names = append(names, tr.Clip)
	}
	if !slices.Equal(names, []string{"turn_l90", "turn_l180", "turn_r90", "turn_r180"}) {
		t.Fatalf("clips %v", names)
	}
	before, after := clitest1.LoadDoc(t, rig), clitest1.LoadDoc(t, out)
	idle := sampleLoco(t, after, "idle")
	c0 := idle.frames[0]
	feet := [2]int{idle.bone(t, "LeftFoot"), idle.bone(t, "RightFoot")}
	mid := c0[feet[0]].Pos.Add(c0[feet[1]].Pos).Scale(0.5)
	mid.Y = 0
	for i, tr := range r.Transitions {
		angle := []float64{90, 180, -90, -180}[i] * math.Pi / 180
		t.Logf("%s: %.3g s, %d frames, %d steps, plant error %.2g m, events %v", tr.Clip, tr.Duration, tr.Frames, tr.Steps, tr.PlantError, tr.Events)
		if tr.PlantError > 1e-4 || tr.Steps != []int{2, 4, 2, 4}[i] || len(tr.Events) != tr.Steps {
			t.Errorf("%s: %+v, want planted feet and a footstep each step", tr.Clip, tr.GaitReport)
		}
		c := sampleLoco(t, after, tr.Clip)
		n := len(c.frames)
		if d := c.yaw(t, n-1) - c.yaw(t, 0) - angle; math.Abs(math.Remainder(d, 2*math.Pi)) > 1e-4 {
			t.Errorf("%s: the hips turn %.6g rad, want %.6g", tr.Clip, c.yaw(t, n-1)-c.yaw(t, 0), angle)
		}
		q := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(angle))
		for j, g := range c.frames[n-1] {
			if c.rig.Parent(j) < 0 {
				// The armature's own node stays where it stands.
				continue
			}
			want := mid.Add(q.RotateVec3(c0[j].Pos.Sub(mid)))
			if !g.Pos.ApproxEqual(want, 1e-4) || !g.Pos.ApproxEqual(c.frames[n-2][j].Pos, 1e-6) {
				t.Errorf("%s: %s ends at %v, want the idle's first pose turned, %v, at rest", tr.Clip, c.rig.BoneName(j), g.Pos, want)
				break
			}
		}
		checkPlanted(t, after, c, tr.Clip, 1e-3)
		contacts := footContacts(t, after, tr.Clip)
		var onsets int
		for _, ct := range contacts {
			if !ct.Onset {
				continue
			}
			onsets++
			if !slices.ContainsFunc(tr.Events, func(e animcore.GaitEvent) bool { return math.Abs(e.Time-ct.Start) <= 1.5/30 }) {
				t.Errorf("%s: %s lands at %.3g s with no footstep there: %v", tr.Clip, ct.Foot, ct.Start, tr.Events)
			}
		}
		if onsets != tr.Steps {
			t.Errorf("%s: contact detection finds %d landings, want %d: %+v", tr.Clip, onsets, tr.Steps, contacts)
		}
		m := rootCurves(t, out, tr.Clip)
		var turn []float64
		for _, s := range m.Samples {
			turn = append(turn, *s.RemainingTurnDeg*math.Copysign(1, angle))
		}
		checkMonotone(t, tr.Clip+" remaining-turn", turn, false)
		if turn[0] < math.Abs(angle)*180/math.Pi-1e-3 || turn[len(turn)-1] != 0 {
			t.Errorf("%s: remaining-turn runs %v, want from %g to 0", tr.Clip, turn, angle*180/math.Pi)
		}
	}
	again := filepath.Join(dir, "again.glb")
	run(again)
	if a, b := clitest3.ReadFile(t, out), clitest3.ReadFile(t, again); !bytes.Equal(a, b) {
		t.Error("clip turn is not deterministic")
	}
	sameClips(t, before, after)
}

// sameClips fails unless after holds every clip of before first, posing as it did.
func sameClips(t *testing.T, before, after *gltf.Document) {
	t.Helper()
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

// locoRun runs clip op on rig with args, writing out, and returns its report.
func locoRun(t *testing.T, rig, out, op string, args ...string) clispatial.ClipResult {
	t.Helper()
	code, st, stderr := clitest1.RunCapture(t, append(append([]string{"clip", op, rig}, args...), "-springs", "off", "-o", out, "-json")...)
	var r clispatial.ClipResult
	clitest1.DecodeOne(t, st, &r)
	if code != clicore.ExitOK || len(r.Transitions) == 0 {
		t.Fatalf("clip %s %v: exit %d %s\n%s", op, args, code, r.Error, stderr)
	}
	return r
}

// samePose fails unless every joint below the armature's node of frame a, moved into frame by turning yaw radians about the origin and moving by shift, is where frame b has it within tol metres, and turned the same within 10 tol radians, what float32 keys hold.
func samePose(t *testing.T, what string, rig *anim3d.Rig, a, b []math3d.Transform, yaw float64, shift math3d.Vec3, tol float64) {
	t.Helper()
	q := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(yaw))
	for j := range a {
		if rig.Parent(j) < 0 {
			continue
		}
		want := shift.Add(q.RotateVec3(a[j].Pos))
		turn := q.Mul(a[j].Rot).Norm()
		if d := float64(want.Sub(b[j].Pos).Len()); d > tol || clitest1.AofQuatAngle(turn.Mul(b[j].Rot.Inverse()))*math.Pi/180 > 10*tol {
			t.Errorf("%s: %s at %v, want %v (%.3g m off)", what, rig.BoneName(j), b[j].Pos, want, d)
			return
		}
	}
}

// TestClipStartStop checks clip start and stop on the autorigged humanoid, walking and running: a start leaves the idle's first pose, travels with its feet planted and ends on the gait's first frame moved forward by how far it went, at the gait's speed; a stop leaves the gait's first frame and ends at rest in the idle's first pose moved forward, both feet down and the hips' velocity 0; distance-from-start rises from 0 and distance-to-stop falls to 0, and both go into the engine sidecars with the velocity curves; the clips repeat byte for byte.
func TestClipStartStop(t *testing.T) {
	dir, rig := locoRig(t)
	out := filepath.Join(dir, "loco.glb")
	src := rig
	for _, gait := range []string{"walk", "run"} {
		locoRun(t, src, out, "start", "-to", gait)
		locoRun(t, out, out, "stop", "-from", gait)
		src = out
	}
	doc := clitest1.LoadDoc(t, out)
	idle := sampleLoco(t, doc, "idle")
	for _, gait := range []string{"walk", "run"} {
		g := sampleLoco(t, doc, gait)
		start, stop := sampleLoco(t, doc, "start_"+gait), sampleLoco(t, doc, "stop_"+gait)

		// The start ends on the gait's first frame, moved forward by the hips' travel, at the gait's speed.
		sm := rootCurves(t, out, "start_"+gait)
		n := len(start.frames)
		dist := sm.Samples[n-1].Pos[2] - sm.Samples[0].Pos[2]
		samePose(t, "start_"+gait+" first frame", start.rig, idle.frames[0], start.frames[0], 0, math3d.Vec3{}, 1e-4)
		hips := start.bone(t, "Hips")
		// The body also moves over beside the foot that stays, as the gait's feet track closer to the middle than they stand.
		aside := start.frames[n-1][hips].Pos.X - g.frames[0][hips].Pos.X
		if math.Abs(float64(aside)) > 0.05 {
			t.Errorf("start_%s: the hips end %g m aside", gait, aside)
		}
		samePose(t, "start_"+gait+" last frame", start.rig, g.frames[0], start.frames[n-1], 0, math3d.Vec3{X: aside, Z: float32(dist)}, 1e-4)
		vStart := start.velocity(hips, n-1, -1)
		// The gait loops, so its last key arrives at its first pose as the start's does.
		ng := len(g.frames)
		vGait := g.velocity(hips, ng-1, -1)
		t.Logf("start_%s: %.3g s, %.3g m; hips arrive at %v m/s, the %s's at %v m/s", gait, start.times[n-1], dist, vStart, gait, vGait)
		if d := vStart.Sub(vGait).Len(); d > 0.05*vGait.Len() {
			t.Errorf("start_%s: the hips arrive at %v m/s, want the %s's %v", gait, vStart, gait, vGait)
		}
		var from []float64
		for _, s := range sm.Samples {
			from = append(from, *s.DistanceFromStart)
		}
		checkMonotone(t, "start_"+gait+" distance-from-start", from, true)
		if from[0] != 0 || math.Abs(from[n-1]-sm.TotalDistanceXZ) > 1e-5 {
			t.Errorf("start_%s: distance-from-start runs %v, want from 0 to %g", gait, from, sm.TotalDistanceXZ)
		}
		checkPlanted(t, doc, start, "start_"+gait, 2e-3)

		// The stop leaves the gait's first frame and comes to rest in the idle's first pose, moved forward.
		m := rootCurves(t, out, "stop_"+gait)
		n = len(stop.frames)
		samePose(t, "stop_"+gait+" first frame", stop.rig, g.frames[0], stop.frames[0], 0, math3d.Vec3{}, 1e-4)
		vStop := stop.velocity(hips, 0, 1)
		vGait = g.velocity(hips, 0, 1)
		t.Logf("stop_%s: %.3g s; hips leave at %v m/s, the %s's at %v m/s", gait, stop.times[n-1], vStop, gait, vGait)
		if d := vStop.Sub(vGait).Len(); d > 0.05*vGait.Len() {
			t.Errorf("stop_%s: the hips leave at %v m/s, want the %s's %v", gait, vStop, gait, vGait)
		}
		dist = m.Samples[n-1].Pos[2] - m.Samples[0].Pos[2]
		aside = stop.frames[n-1][hips].Pos.X - idle.frames[0][hips].Pos.X
		samePose(t, "stop_"+gait+" last frame", stop.rig, idle.frames[0], stop.frames[n-1], 0, math3d.Vec3{X: aside, Z: float32(dist)}, 1e-4)
		last := m.Samples[n-1]
		if last.Vel != [3]float64{} || last.SpeedXZ != 0 {
			t.Errorf("stop_%s: the hips end moving at %v m/s", gait, last.Vel)
		}
		for _, foot := range []string{"LeftFoot", "RightFoot"} {
			j := stop.bone(t, foot)
			if !stop.frames[n-1][j].Pos.ApproxEqual(stop.frames[n-2][j].Pos, 1e-6) || math.Abs(float64(stop.frames[n-1][j].Pos.Y-idle.frames[0][j].Pos.Y)) > 1e-4 {
				t.Errorf("stop_%s: %s ends at %v, want it down and still", gait, foot, stop.frames[n-1][j].Pos)
			}
		}
		var left []float64
		for _, s := range m.Samples {
			left = append(left, *s.DistanceToStop)
		}
		checkMonotone(t, "stop_"+gait+" distance-to-stop", left, false)
		if left[n-1] != 0 || math.Abs(left[0]-m.TotalDistanceXZ) > 1e-5 {
			t.Errorf("stop_%s: distance-to-stop runs %v, want from %g to 0", gait, left, m.TotalDistanceXZ)
		}
		checkPlanted(t, doc, stop, "stop_"+gait, 1e-3)
	}

	// The distance curves go into each engine's sidecar beside the velocity curves.
	var manifests []string
	for _, clip := range []string{"start_walk", "stop_walk"} {
		m := filepath.Join(dir, clip+".motion.json")
		if code, _, stderr := clitest1.RunCapture(t, "rootmotion", out, "-clip", clip, "-mode", "curve", "-curve", m, "-match-curves", "distance-to-stop,distance-from-start"); code != clicore.ExitOK {
			t.Fatalf("rootmotion -match-curves: exit %d\n%s", code, stderr)
		}
		manifests = append(manifests, m)
	}
	for _, engine := range animimport.Engines {
		side := filepath.Join(dir, "loco.events."+engine+animimport.EngineEventsExt(engine))
		if code, stdout, stderr := clitest1.RunCapture(t, "clip", "events", out, "-engine", engine, "-curves", strings.Join(manifests, ","), "-o", side); code != clicore.ExitOK {
			t.Fatalf("-engine %s -curves: exit %d\n%s\n%s", engine, code, stdout, stderr)
		}
		text := string(clitest3.ReadFile(t, side))
		for _, name := range []string{"root_speed_xz", "distance_to_stop", "distance_from_start"} {
			if strings.Count(text, name) < 2 {
				t.Errorf("%s sidecar carries %s for %d clips, want both", engine, name, strings.Count(text, name))
			}
		}
	}

	a, b := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
	locoRun(t, rig, a, "stop", "-from", "run")
	locoRun(t, rig, b, "stop", "-from", "run")
	if !bytes.Equal(clitest3.ReadFile(t, a), clitest3.ReadFile(t, b)) {
		t.Error("clip stop is not deterministic")
	}
	sameClips(t, clitest1.LoadDoc(t, rig), doc)
}

// TestClipPivot checks clip pivot on the autorigged humanoid, walking and running: it leaves the gait's first frame and ends on it turned by the angle, the hips within 1e-4 rad, its plants do not slide, remaining-turn falls to 0 without turning back, and it repeats byte for byte.
func TestClipPivot(t *testing.T) {
	dir, rig := locoRig(t)
	out := filepath.Join(dir, "pivot.glb")
	r := locoRun(t, rig, out, "pivot", "-angle", "90,-180")
	first := clitest3.ReadFile(t, out)
	locoRun(t, out, out, "pivot", "-gait", "run", "-angle", "-90")
	doc := clitest1.LoadDoc(t, out)
	for _, x := range []struct {
		clip, gait string
		angle      float64
	}{{"pivot_walk_l90", "walk", 90}, {"pivot_walk_r180", "walk", -180}, {"pivot_run_r90", "run", -90}} {
		g, c := sampleLoco(t, doc, x.gait), sampleLoco(t, doc, x.clip)
		n := len(c.frames)
		angle := x.angle * math.Pi / 180
		if d := c.yaw(t, n-1) - c.yaw(t, 0) - angle; math.Abs(math.Remainder(d, 2*math.Pi)) > 1e-4 {
			t.Errorf("%s: the hips turn %.6g rad, want %.6g", x.clip, c.yaw(t, n-1)-c.yaw(t, 0), angle)
		}
		samePose(t, x.clip+" first frame", c.rig, g.frames[0], c.frames[0], 0, math3d.Vec3{}, 1e-4)
		hips := c.bone(t, "Hips")
		q := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(angle))
		shift := c.frames[n-1][hips].Pos.Sub(q.RotateVec3(g.frames[0][hips].Pos))
		samePose(t, x.clip+" last frame", c.rig, g.frames[0], c.frames[n-1], angle, shift, 1e-4)
		checkPlanted(t, doc, c, x.clip, 2e-3)
		m := rootCurves(t, out, x.clip)
		var turn []float64
		for _, s := range m.Samples {
			turn = append(turn, *s.RemainingTurnDeg*math.Copysign(1, angle))
		}
		checkMonotone(t, x.clip+" remaining-turn", turn, false)
		if turn[0] < math.Abs(x.angle)-1e-3 || turn[n-1] != 0 {
			t.Errorf("%s: remaining-turn runs %v, want from %g to 0", x.clip, turn, x.angle)
		}
	}
	for _, tr := range r.Transitions {
		t.Logf("%s: %.3g s, %d steps, %.3g m, plant error %.2g m, events %v", tr.Clip, tr.Duration, tr.Steps, tr.Distance, tr.PlantError, tr.Events)
		if tr.PlantError > 1e-4 {
			t.Errorf("%s: plant error %g m", tr.Clip, tr.PlantError)
		}
	}
	again := filepath.Join(dir, "again.glb")
	locoRun(t, rig, again, "pivot", "-angle", "90,-180")
	if !bytes.Equal(clitest3.ReadFile(t, again), first) {
		t.Error("clip pivot is not deterministic")
	}
}
