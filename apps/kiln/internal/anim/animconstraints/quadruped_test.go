package animconstraints

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// quadRig is a small dog-sized quadruped named for NSGo Game's quadruped roles, as kiln rig -template quadruped names its bones: facing +Z, its left on +X, its paws on the ground with elbows bent back, stifles forward and hocks back, and a three-bone tail.
func quadRig(t *testing.T) *gltf.Document {
	t.Helper()
	b := &boneDoc{doc: &gltf.Document{}}
	hips := b.Add("Hips", -1, 0, 0.55, -0.25, 0)
	spine := b.Add("Spine", hips, 0, 0.02, 0.2, 0)
	chest := b.Add("Chest", spine, 0, 0, 0.25, 0)
	neck := b.Add("Neck", chest, 0, 0.08, 0.12, 0)
	b.Add("Head", neck, 0, 0.1, 0.1, 0)
	tail := hips
	for i, n := range []string{"Tail1", "Tail2", "Tail3"} {
		z := float32(-0.1)
		if i == 0 {
			z = -0.08
		}
		tail = b.Add(n, tail, 0, 0.01, z, 0)
	}
	for _, sd := range []struct {
		n string
		x float32
	}{{"Left", 1}, {"Right", -1}} {
		sh := b.Add("Front"+sd.n+"Shoulder", chest, 0.08*sd.x, -0.02, 0.02, 0)
		up := b.Add("Front"+sd.n+"UpperLeg", sh, 0, -0.08, 0, 0)
		low := b.Add("Front"+sd.n+"LowerLeg", up, 0, -0.2, -0.03, 0)
		foot := b.Add("Front"+sd.n+"Foot", low, 0, -0.2, 0.02, 0)
		b.Add("Front"+sd.n+"Toe", foot, 0, -0.04, 0.03, 0)
		up = b.Add("Hind"+sd.n+"UpperLeg", hips, 0.08*sd.x, -0.04, 0, 0)
		low = b.Add("Hind"+sd.n+"LowerLeg", up, 0, -0.2, 0.04, 0)
		foot = b.Add("Hind"+sd.n+"Foot", low, 0, -0.18, -0.06, 0)
		b.Add("Hind"+sd.n+"Toe", foot, 0, -0.1, 0.03, 0)
	}
	if err := b.doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return b.doc
}

// quadFrames generates o on doc and returns the report, the pose helper and every key's model-space joints.
func quadFrames(t *testing.T, doc *gltf.Document, o animclipedit.QuadrupedOptions) (animclipedit.QuadrupedReport, *animclipedit.RigPose, [][]math3d.Transform, []float32) {
	t.Helper()
	if o.FPS == 0 {
		o.FPS = 30
	}
	an, rep, err := animclipedit.Quadruped(doc, o)
	if err != nil {
		t.Fatalf("%s: %v", o.Gait, err)
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	rp := animclipedit.NewRigPose(rig)
	frames, err := animbvh.ClipFrames(rp, an)
	if err != nil {
		t.Fatal(err)
	}
	var gl [][]math3d.Transform
	for _, f := range frames {
		gl = append(gl, rp.Globals(f))
	}
	return rep, rp, gl, an.Times
}

var quadGaitNames = []string{animclipedit.QuadWalk, animclipedit.QuadTrot, animclipedit.QuadCanter, animclipedit.QuadGallop, animclipedit.QuadRotaryGallop}

// cycleOf is the report's cycle in seconds unrounded, whole frames at the tests' 30 fps.
func cycleOf(rep animclipedit.QuadrupedReport) float64 { return math.Round(rep.Cycle*30) / 30 }

// stanceAt reports whether foot i is down at t by the report's footfalls and duty factor.
func stanceAt(rep animclipedit.QuadrupedReport, i int, t float64) bool {
	return animcore.Frac(t/cycleOf(rep)-rep.Footfalls[i].Phase+1e-6) < rep.Duty
}

// TestQuadrupedFootfallOrder holds each gait to its footfall sequence: the walk's lateral sequence, the trot's diagonal pairs, the canter's three beats and the gallops' transverse and rotary orders, right lead, with each gait's duty factor and the walk's feet down longer than the gallop's.
func TestQuadrupedFootfallOrder(t *testing.T) {
	doc := quadRig(t)
	// Expected landing phases in QuadrupedFeet order: front left, front right, hind left, hind right.
	want := map[string][4]float64{
		animclipedit.QuadWalk:         {0.25, 0.75, 0, 0.5},
		animclipedit.QuadTrot:         {0.5, 0, 0, 0.5},
		animclipedit.QuadCanter:       {0.3, 0.55, 0, 0.3},
		animclipedit.QuadGallop:       {0.45, 0.57, 0, 0.12},
		animclipedit.QuadRotaryGallop: {0.57, 0.45, 0, 0.12},
	}
	order := map[string]string{
		animclipedit.QuadWalk:         "hind_left front_left hind_right front_right",
		animclipedit.QuadTrot:         "front_right+hind_left front_left+hind_right",
		animclipedit.QuadCanter:       "hind_left front_left+hind_right front_right",
		animclipedit.QuadGallop:       "hind_left hind_right front_left front_right",
		animclipedit.QuadRotaryGallop: "hind_left hind_right front_right front_left",
	}
	prevDuty := 1.0
	for _, gait := range quadGaitNames {
		rep, _, _, _ := quadFrames(t, doc, animclipedit.QuadrupedOptions{Gait: gait, InPlace: true})
		for i, f := range rep.Footfalls {
			if f.Foot != animclipedit.QuadrupedFeet[i] || math.Abs(f.Phase-want[gait][i]) > 1e-9 {
				t.Errorf("%s footfall %d = %+v, want %s at %g", gait, i, f, animclipedit.QuadrupedFeet[i], want[gait][i])
			}
		}
		if rep.Duty >= prevDuty {
			t.Errorf("%s duty %g, want below the slower gait's %g", gait, rep.Duty, prevDuty)
		}
		prevDuty = rep.Duty
		// Group the footstep events by frame into beats.
		var beats []string
		var last float64 = -1
		for _, e := range rep.Events {
			if e.Time == last {
				beats[len(beats)-1] += "+" + e.Payload
				continue
			}
			beats = append(beats, e.Payload)
			last = e.Time
		}
		for k, b := range beats {
			parts := strings.Split(b, "+")
			slices.Sort(parts)
			beats[k] = strings.Join(parts, "+")
		}
		if got := strings.Join(beats, " "); got != order[gait] {
			t.Errorf("%s footfalls = %q, want %q", gait, got, order[gait])
		}
	}
	// A left lead mirrors the sequence.
	rep, _, _, _ := quadFrames(t, doc, animclipedit.QuadrupedOptions{Gait: animclipedit.QuadRotaryGallop, Lead: "left", InPlace: true})
	if rep.Lead != "left" || rep.Footfalls[3].Phase != 0 || rep.Footfalls[0].Phase != 0.45 {
		t.Errorf("left-lead rotary gallop = %+v, want the hind right first and the front left at 0.45", rep.Footfalls)
	}
}

// TestQuadrupedPlantAndClear checks that, travelling, every paw stays where it lands for its whole stance and clears the ground in mid-swing, for every gait.
func TestQuadrupedPlantAndClear(t *testing.T) {
	doc := quadRig(t)
	for _, gait := range quadGaitNames {
		rep, rp, gl, times := quadFrames(t, doc, animclipedit.QuadrupedOptions{Gait: gait, Cycles: 2})
		if rep.PlantError > 1e-4 {
			t.Errorf("%s plant error = %g, want <= 1e-4", gait, rep.PlantError)
		}
		if rep.Clearance < 0.3*rep.StepHeight {
			t.Errorf("%s clearance = %g, want at least 0.3 of the %g step height", gait, rep.Clearance, rep.StepHeight)
		}
		for i, role := range animclipedit.QuadLegRoles {
			toe := boneOf(t, rp, role+"Toe")
			ground := rp.RestG[toe].Pos.Y
			var plant *math3d.Vec3
			lifted := false
			for k, tt := range times {
				at := gl[k][toe].Pos
				if !stanceAt(rep, i, float64(tt)) {
					plant = nil
					ph := animcore.Frac(float64(tt)/cycleOf(rep) - rep.Footfalls[i].Phase)
					if s := (ph - rep.Duty) / (1 - rep.Duty); s > 0.3 && s < 0.7 {
						lifted = true
						if float64(at.Y-ground) < 0.3*rep.StepHeight {
							t.Errorf("%s %s at %.3f s mid-swing is %.4f m up, want at least %.4f", gait, animclipedit.QuadrupedFeet[i], tt, at.Y-ground, 0.3*rep.StepHeight)
						}
					}
					continue
				}
				if math.Abs(float64(at.Y-ground)) > 1e-4 {
					t.Errorf("%s %s at %.3f s planted at height %.5f, want %.5f", gait, animclipedit.QuadrupedFeet[i], tt, at.Y, ground)
				}
				if plant == nil {
					plant = &at
				} else if d := at.Sub(*plant).Len(); d > 1e-4 {
					t.Errorf("%s %s at %.3f s drifted %.5f m from where it landed", gait, animclipedit.QuadrupedFeet[i], tt, d)
				}
			}
			if !lifted {
				t.Errorf("%s %s never swings", gait, animclipedit.QuadrupedFeet[i])
			}
		}
	}
}

// TestQuadrupedKeys checks that without a key rate a small animal's quick gaits are keyed finely enough for its paws to stay off the ground between the keys as well, while an animal whose swings have keys enough at 30 a second, and a rate that is asked for, stay as they are.
func TestQuadrupedKeys(t *testing.T) {
	for _, c := range []struct {
		scale float64
		gaits []string
	}{{0.4, []string{animclipedit.QuadWalk, animclipedit.QuadTrot}}, {3, []string{animclipedit.QuadWalk, animclipedit.QuadGallop}}} {
		doc := quadRig(t)
		for i := range doc.Nodes {
			doc.Nodes[i].Translation = doc.Nodes[i].Translation.Scale(float32(c.scale))
		}
		if err := doc.ComputeWorldMatrices(); err != nil {
			t.Fatal(err)
		}
		rig, err := anim3d.NewRigAllSkins(doc)
		if err != nil {
			t.Fatal(err)
		}
		rp := animclipedit.NewRigPose(rig)
		// sunk is how far a paw gets into the ground halfway between two keys.
		sunk := func(an scenecore4.GLBNodeAnimation) float64 {
			frames, err := animbvh.ClipFrames(rp, an)
			if err != nil {
				t.Fatal(err)
			}
			deepest := 0.0
			for k := 1; k < len(frames); k++ {
				mid := slices.Clone(frames[k-1])
				for j, b := range frames[k] {
					mid[j].Pos, mid[j].Rot = mid[j].Pos.Lerp(b.Pos, 0.5), mid[j].Rot.Slerp(b.Rot, 0.5)
				}
				gl := rp.Globals(mid)
				for _, role := range animclipedit.QuadLegRoles {
					toe := boneOf(t, rp, role+"Toe")
					deepest = math.Max(deepest, float64(rp.RestG[toe].Pos.Y-gl[toe].Pos.Y))
				}
			}
			return deepest
		}
		for _, gait := range c.gaits {
			an, rep, err := animclipedit.Quadruped(doc, animclipedit.QuadrupedOptions{Gait: gait})
			if err != nil {
				t.Fatal(err)
			}
			at30, _, err := animclipedit.Quadruped(doc, animclipedit.QuadrupedOptions{Gait: gait, FPS: 30})
			if err != nil {
				t.Fatal(err)
			}
			if swing := (1 - rep.Duty) * float64(rep.Frames-1); swing < 7.5 {
				t.Errorf("%s at %g times: a swing has %.1f keys, want about 8", gait, c.scale, swing)
			}
			if c.scale > 1 {
				if !reflect.DeepEqual(an, at30) {
					t.Errorf("%s at %g times: differs from the clip at 30 keys a second", gait, c.scale)
				}
				continue
			}
			got, was := sunk(an), sunk(at30)
			t.Logf("%s at %g times: %.4f m into the ground between keys, %.4f m at 30 a second", gait, c.scale, got, was)
			if got > 0.0016 || got > was/2 {
				t.Errorf("%s at %g times: a paw gets %.4f m into the ground between keys, and %.4f m at 30 a second", gait, c.scale, got, was)
			}
		}
	}
}

// TestQuadrupedLoop checks that an in-place cycle's last key equals its first on every joint, and that a travelling one differs only by the hips' travel of a stride per cycle along +Z.
func TestQuadrupedLoop(t *testing.T) {
	doc := quadRig(t)
	for _, gait := range append(slices.Clone(quadGaitNames), animclipedit.QuadIdle) {
		for _, inPlace := range []bool{true, false} {
			rep, rp, gl, _ := quadFrames(t, doc, animclipedit.QuadrupedOptions{Gait: gait, InPlace: inPlace, Cycles: 2})
			first, last := gl[0], gl[len(gl)-1]
			var travel math3d.Vec3
			if !inPlace && gait != animclipedit.QuadIdle {
				travel = math3d.Vec3{Z: float32(2 * rep.Stride)}
			}
			for j := range first {
				posErr, rotErr, _ := animbvh.TransformDelta(math3d.Transform{Pos: first[j].Pos.Add(travel), Rot: first[j].Rot, Scale: first[j].Scale}, last[j])
				if posErr > 1e-4 || rotErr > 1e-2 {
					t.Errorf("%s (in place %v) loop seam on %s: %.5f m, %.4f deg", gait, inPlace, rp.Rig.BoneName(j), posErr, rotErr)
				}
			}
			hips := boneOf(t, rp, "Hips")
			if inPlace || gait == animclipedit.QuadIdle {
				for k := range gl {
					if p := gl[k][hips].Pos; math.Abs(float64(p.Z-first[hips].Pos.Z)) > 0.05 {
						t.Fatalf("%s in place: hips at z %.4f on key %d, want near %.4f", gait, p.Z, k, first[hips].Pos.Z)
					}
				}
			}
		}
	}
}

// TestQuadrupedFootstepEvents checks that each foot marks one footstep per cycle, on the first key at or after it lands.
func TestQuadrupedFootstepEvents(t *testing.T) {
	doc := quadRig(t)
	for _, gait := range quadGaitNames {
		const fps, cycles = 30, 3
		rep, _, _, times := quadFrames(t, doc, animclipedit.QuadrupedOptions{Gait: gait, Cycles: cycles, FPS: fps})
		count := map[string]int{}
		for _, e := range rep.Events {
			if e.Name != "footstep" {
				t.Fatalf("%s event %+v, want footsteps", gait, e)
			}
			count[e.Payload]++
			i := slices.Index(animclipedit.QuadrupedFeet[:], e.Payload)
			onset := cycleOf(rep) * (math.Floor(e.Time/cycleOf(rep)-rep.Footfalls[i].Phase+1e-6) + rep.Footfalls[i].Phase)
			if d := e.Time - onset; d < -1e-6 || d >= 1.0/fps {
				t.Errorf("%s %s footstep at %.4f s, %.4f s after it lands at %.4f s; want within a frame", gait, e.Payload, e.Time, d, onset)
			}
			if !stanceAt(rep, i, e.Time) {
				t.Errorf("%s %s footstep at %.4f s with the paw in the air", gait, e.Payload, e.Time)
			}
			if k := slices.Index(times, float32(e.Time)); k < 0 {
				t.Errorf("%s footstep at %.4f s is on no key", gait, e.Time)
			} else if k > 0 && stanceAt(rep, i, float64(times[k-1])) {
				t.Errorf("%s %s footstep at %.4f s, but the paw was already down on the key before", gait, e.Payload, e.Time)
			}
		}
		for _, f := range animclipedit.QuadrupedFeet {
			if count[f] != cycles {
				t.Errorf("%s %s has %d footsteps over %d cycles", gait, f, count[f], cycles)
			}
		}
	}
	if rep, _, _, _ := quadFrames(t, doc, animclipedit.QuadrupedOptions{Gait: animclipedit.QuadIdle}); len(rep.Events) != 0 {
		t.Errorf("idle events = %+v, want none", rep.Events)
	}
}

// TestQuadrupedSpeed checks the stride's scaling with speed and the auto gait's choice by Froude number, and that a set travel speed is kept after the cycle is rounded to frames.
func TestQuadrupedSpeed(t *testing.T) {
	doc := quadRig(t)
	var prev animclipedit.QuadrupedReport
	for _, gait := range quadGaitNames {
		rep, _, _, _ := quadFrames(t, doc, animclipedit.QuadrupedOptions{Gait: gait})
		if rep.Speed <= prev.Speed || rep.Stride <= prev.Stride {
			t.Errorf("%s speed %g stride %g, want both above the slower gait's %g and %g", gait, rep.Speed, rep.Stride, prev.Speed, prev.Stride)
		}
		if math.Abs(rep.Stride-rep.Speed*rep.Cycle) > 1e-5 {
			t.Errorf("%s stride %g, want speed %g times cycle %g", gait, rep.Stride, rep.Speed, rep.Cycle)
		}
		prev = rep
	}
	S := prev.LegLength
	for _, c := range []struct {
		froude float64
		want   string
	}{{0.2, animclipedit.QuadWalk}, {1, animclipedit.QuadTrot}, {2.5, animclipedit.QuadCanter}, {4, animclipedit.QuadGallop}} {
		v := math.Sqrt(c.froude * 9.81 * S)
		rep, _, _, _ := quadFrames(t, doc, animclipedit.QuadrupedOptions{Gait: animclipedit.QuadAuto, TravelSpeed: v, InPlace: true})
		if rep.Gait != c.want || math.Abs(rep.Speed-v) > 1e-5 {
			t.Errorf("auto at Froude %g: %s at %g m/s, want %s at %g", c.froude, rep.Gait, rep.Speed, c.want, v)
		}
	}
}

// TestQuadrupedBody checks that the gallop flexes and extends the back, the neck nods against the chest and the tail swings behind it.
func TestQuadrupedBody(t *testing.T) {
	doc := quadRig(t)
	_, rp, gl, _ := quadFrames(t, doc, animclipedit.QuadrupedOptions{Gait: animclipedit.QuadRotaryGallop, InPlace: true})
	pitchOf := func(q math3d.Quat) float64 {
		f := q.RotateVec3(math3d.Vec3{Z: 1})
		return math.Atan2(float64(f.Y), float64(f.Z)) * 180 / math.Pi
	}
	span := func(name string, rel string) float64 {
		j := boneOf(t, rp, name)
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, g := range gl {
			p := pitchOf(g[j].Rot.Mul(rp.RestG[j].Rot.Inverse()))
			if rel != "" {
				r := boneOf(t, rp, rel)
				p -= pitchOf(g[r].Rot.Mul(rp.RestG[r].Rot.Inverse()))
			}
			lo, hi = min(lo, p), max(hi, p)
		}
		return hi - lo
	}
	if s := span("Chest", "Hips"); s < 15 {
		t.Errorf("gallop back flexes through %.3g deg, want at least 15", s)
	}
	if s := span("Neck", "Chest"); s < 10 {
		t.Errorf("gallop neck nods %.3g deg against the chest, want at least 10", s)
	}
	if s := span("Tail3", "Hips"); s < 10 {
		t.Errorf("gallop tail tip swings %.3g deg, want at least 10", s)
	}
}

// TestQuadrupedIdleAndDeterminism checks that the idle keeps every paw at rest, and that the same options give the same clip.
func TestQuadrupedIdleAndDeterminism(t *testing.T) {
	doc := quadRig(t)
	rep, rp, gl, _ := quadFrames(t, doc, animclipedit.QuadrupedOptions{Gait: animclipedit.QuadIdle, Duration: 2})
	if rep.Duration != 2 || rep.PlantError > 1e-4 {
		t.Errorf("idle report = %+v", rep)
	}
	for _, role := range animclipedit.QuadLegRoles {
		toe := boneOf(t, rp, role+"Toe")
		for k := range gl {
			if !gl[k][toe].Pos.ApproxEqual(rp.RestG[toe].Pos, 1e-4) {
				t.Fatalf("idle key %d: %sToe at %v, want rest %v", k, role, gl[k][toe].Pos, rp.RestG[toe].Pos)
			}
		}
	}
	for _, gait := range []string{animclipedit.QuadTrot, animclipedit.QuadIdle} {
		a, ra, err := animclipedit.Quadruped(doc, animclipedit.QuadrupedOptions{Gait: gait, FPS: 24, Cycles: 2})
		if err != nil {
			t.Fatal(err)
		}
		b, rb, err := animclipedit.Quadruped(quadRig(t), animclipedit.QuadrupedOptions{Gait: gait, FPS: 24, Cycles: 2})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a, b) || !reflect.DeepEqual(ra, rb) {
			t.Errorf("%s: two runs differ", gait)
		}
	}
}

// TestQuadrupedErrors checks that a humanoid rig, an unknown gait, auto without a speed and a stride beyond the legs' reach are refused.
func TestQuadrupedErrors(t *testing.T) {
	if _, _, err := animclipedit.Quadruped(vrmRig(t), animclipedit.QuadrupedOptions{Gait: animclipedit.QuadTrot, FPS: 30}); err == nil || !strings.Contains(err.Error(), "-map") {
		t.Errorf("humanoid rig: %v, want an error asking for -map", err)
	}
	doc := quadRig(t)
	for _, c := range []struct {
		o    animclipedit.QuadrupedOptions
		want string
	}{
		{animclipedit.QuadrupedOptions{Gait: "pace"}, "unknown gait"},
		{animclipedit.QuadrupedOptions{Gait: animclipedit.QuadAuto}, "travel speed"},
		{animclipedit.QuadrupedOptions{Gait: animclipedit.QuadWalk, Stride: 3}, "reach"},
		{animclipedit.QuadrupedOptions{Gait: animclipedit.QuadTrot, Lead: "up"}, "lead"},
		{animclipedit.QuadrupedOptions{Gait: animclipedit.QuadTrot, Map: &anim3d.BoneMap{Profile: anim3d.ProfileHumanoid}}, "quadruped roles"},
	} {
		c.o.FPS = 30
		if _, _, err := animclipedit.Quadruped(doc, c.o); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v, want an error mentioning %q", c.o, err, c.want)
		}
	}
}
