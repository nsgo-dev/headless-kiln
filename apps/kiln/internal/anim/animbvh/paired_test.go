package animbvh

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// scaledMoveRig is moveRig shrunk to s of its size about the ground under it.
func scaledMoveRig(t *testing.T, s float32) *gltf.Document {
	t.Helper()
	doc := moveRig(t)
	for i := range doc.Nodes {
		doc.Nodes[i].Translation = doc.Nodes[i].Translation.Scale(s)
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return doc
}

// pairRun is a generated pair with each clip's frames, local and in the pair's world, B placed by the report's offset.
type pairRun struct {
	anims  [2]scenecore4.GLBNodeAnimation
	rep    PairReport
	docs   [2]*gltf.Document
	local  [2][][]math3d.Transform
	world  [2][][]math3d.Transform
	bodies [2]*pairBody
}

func genPair(t *testing.T, kind string, scaleB float32) pairRun {
	t.Helper()
	r := pairRun{docs: [2]*gltf.Document{moveRig(t), scaledMoveRig(t, scaleB)}}
	var err error
	r.anims, r.rep, err = Pair(r.docs[0], r.docs[1], PairOptions{Kind: kind, FPS: 30})
	if err != nil {
		t.Fatalf("%s at %g: %v", kind, scaleB, err)
	}
	off := r.rep.Offset
	q := math3d.Quat{X: float32(off.Rotation[0]), Y: float32(off.Rotation[1]), Z: float32(off.Rotation[2]), W: float32(off.Rotation[3])}
	offs := [2]math3d.Transform{math3d.TransformIdentity(), {Pos: math3d.Vec3{X: float32(off.Translation[0]), Y: float32(off.Translation[1]), Z: float32(off.Translation[2])}, Rot: q, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}}
	for i, doc := range r.docs {
		gp, _, _, err := PrepareGait(doc, animcore.GaitOptions{Kind: animcore.GaitIdle, FPS: 30, Duration: 1})
		if err != nil {
			t.Fatal(err)
		}
		if r.bodies[i], err = newPairBody(doc, gp); err != nil {
			t.Fatal(err)
		}
		r.bodies[i].off = offs[i]
		frames, err := ClipFrames(gp.rp, r.anims[i])
		if err != nil {
			t.Fatal(err)
		}
		r.local[i] = frames
		for _, fr := range frames {
			gl := gp.rp.Globals(fr)
			for j := range gl {
				gl[j] = offs[i].Mul(gl[j])
			}
			r.world[i] = append(r.world[i], gl)
		}
	}
	return r
}

// setFrame poses both bodies on frame f of the written clips.
func (r pairRun) setFrame(f int) {
	for i, b := range r.bodies {
		b.local = r.local[i][f]
		b.world = r.world[i][f]
	}
}

// touch is where the touching point of hand of character i is on frame f, in the pair's world.
func (r pairRun) touch(i, hand, f int) math3d.Vec3 {
	b := r.bodies[i]
	rp := b.g.rp
	arm := b.arms[hand]
	gl := rp.Globals(r.local[i][f])
	turn := gl[arm.Hand].Rot.Mul(rp.RestG[arm.Hand].Rot.Inverse())
	pm := b.palms[hand]
	return b.at(gl[arm.Hand].Pos.Add(turn.RotateVec3(pm.v0)).Add(turn.RotateVec3(pm.n).Scale(float32(pm.h))))
}

func (r pairRun) eventFrame(t *testing.T, name string) int {
	t.Helper()
	for _, e := range r.rep.Events {
		if e.Name == name {
			return int(math.Round(e.Time * float64(r.rep.FPS)))
		}
	}
	t.Fatalf("%s: no %s event in %+v", r.rep.Kind, name, r.rep.Events)
	return 0
}

// pairScales are B's sizes against A the pair tests run: the same rig, and one 0.85 of its height.
var pairScales = []float32{1, 0.85}

// TestPairTiming keeps both clips the same length on the same frames, with the shared events on both at the same times.
func TestPairTiming(t *testing.T) {
	want := map[string][]string{
		PairHandshake: {"contact", "release"},
		PairHighFive:  {"contact", "release"},
		PairHug:       {"contact", "release"},
		PairTakedown:  {"contact", "impact", "release", "fall_impact"},
		PairThrow:     {"grab", "throw", "release", "fall_impact"},
		PairLift:      {"grab", "lift", "land", "release"},
	}
	for _, kind := range PairKinds {
		for _, s := range pairScales {
			r := genPair(t, kind, s)
			label := fmt.Sprintf("%s at %g", kind, s)
			if !slices.Equal(r.anims[0].Times, r.anims[1].Times) || len(r.anims[0].Times) != r.rep.Frames {
				t.Errorf("%s: %d and %d keys, report %d frames", label, len(r.anims[0].Times), len(r.anims[1].Times), r.rep.Frames)
			}
			var names []string
			for _, e := range r.rep.Events {
				names = append(names, e.Name)
				if f := e.Time * float64(r.rep.FPS); math.Abs(f-math.Round(f)) > 1e-3 || e.Time < 0 || e.Time > r.rep.Duration {
					t.Errorf("%s: %s at %g s is off the frames", label, e.Name, e.Time)
				}
			}
			if !slices.Equal(names, want[kind]) {
				t.Errorf("%s: shared events %v, want %v", label, names, want[kind])
			}
			for i := 1; i < len(r.rep.Events); i++ {
				if r.rep.Events[i].Time < r.rep.Events[i-1].Time {
					t.Errorf("%s: events out of order %+v", label, r.rep.Events)
				}
			}
			for _, e := range r.rep.Events {
				for i, an := range r.anims {
					found := false
					for _, ce := range an.Events {
						found = found || (ce.Name == e.Name && ce.Time == float32(e.Time))
					}
					if !found {
						t.Errorf("%s: clip %d lacks %s at %g s", label, i, e.Name, e.Time)
					}
				}
			}
		}
	}
}

// TestPairContacts holds every hand on what it holds within 1 cm at the events that start and end the hold, in the written clips with B placed by the report's offset, on the same rig and on a smaller B; the report agrees.
func TestPairContacts(t *testing.T) {
	for _, kind := range PairKinds {
		for _, s := range pairScales {
			r := genPair(t, kind, s)
			label := fmt.Sprintf("%s at %g", kind, s)
			if r.rep.ContactError > 0.01 || len(r.rep.Contacts) == 0 {
				t.Errorf("%s: contact error %g over %d contacts", label, r.rep.ContactError, len(r.rep.Contacts))
			}
			for _, c := range r.rep.Contacts {
				if c.AtEvents > 0.01 {
					t.Errorf("%s: %s %s hand on the %s %.3g m off at its events", label, c.Holder, c.Hand, c.Target, c.AtEvents)
				}
			}
			N := r.rep.Frames - 1
			at := func(frac float64) float64 { return math.Round(frac*float64(N)) / float64(r.rep.FPS) }
			plan := *pairPlans[kind]
			cs := plan.contacts(r.bodies, at, r.rep.Duration)
			for ci, c := range cs {
				for _, ev := range []string{c.onEvent, c.offEvent} {
					f := r.eventFrame(t, ev)
					r.setFrame(f)
					p, _, _ := c.target(r.bodies, float64(f)/float64(r.rep.FPS))
					got := r.touch(c.holder, c.hand, f)
					if d := float64(got.Sub(p).Len()); d > 0.01 {
						t.Errorf("%s: contact %d (%s hand %d) %.3g m from its point at %s, frame %d", label, ci, "ab"[c.holder:c.holder+1], c.hand, d, ev, f)
					}
				}
			}
			if kind == PairHandshake || kind == PairHighFive {
				// The two right palms meet each other, not only the meeting point.
				for _, ev := range []string{"contact", "release"} {
					f := r.eventFrame(t, ev)
					if d := float64(r.touch(0, 1, f).Sub(r.touch(1, 1, f)).Len()); d > 0.01 {
						t.Errorf("%s: the right palms are %.3g m apart at %s", label, d, ev)
					}
				}
			}
		}
	}
}

// TestPairAboveGround keeps every joint of both characters above the ground less 2 cm on every frame.
func TestPairAboveGround(t *testing.T) {
	for _, kind := range PairKinds {
		for _, s := range pairScales {
			r := genPair(t, kind, s)
			for i := range r.world {
				assertAboveGround(t, fmt.Sprintf("%s at %g, %s", kind, s, "ab"[i:i+1]), r.bodies[i].g.rp, r.world[i], -0.02)
			}
			for i, role := range r.rep.Roles {
				if role.PlantError > 1e-3 {
					t.Errorf("%s at %g: %s's planted feet slip %g m", kind, s, "ab"[i:i+1], role.PlantError)
				}
			}
		}
	}
}

// TestPairAlignment places B by the offset facing A, Distance along +Z, both standing at rest on frame 0, with the chests and bellies clear of each other at every frame of a pair that does not hug.
func TestPairAlignment(t *testing.T) {
	for _, kind := range PairKinds {
		for _, s := range pairScales {
			r := genPair(t, kind, s)
			label := fmt.Sprintf("%s at %g", kind, s)
			off := r.rep.Offset
			if off.Yaw != 180 || math.Abs(off.Rotation[1]-1) > 1e-6 || off.Translation[0] != 0 || off.Translation[1] != 0 || off.Translation[2] != r.rep.Distance || r.rep.Distance <= 0 {
				t.Errorf("%s: offset %+v distance %g", label, off, r.rep.Distance)
			}
			hips := func(i int) (math3d.Vec3, math3d.Vec3) {
				b := r.bodies[i]
				h := r.world[i][0][b.g.hips]
				return h.Pos, h.Rot.Mul(b.g.rp.RestG[b.g.hips].Rot.Inverse()).RotateVec3(math3d.Vec3{Z: 1})
			}
			pa, fa := hips(0)
			pb, fb := hips(1)
			if math.Abs(float64(pa.X)) > 1e-3 || math.Abs(float64(pa.Z)) > 1e-3 || math.Abs(float64(pb.X)) > 1e-3 || math.Abs(float64(pb.Z)-r.rep.Distance) > 1e-3 {
				t.Errorf("%s: hips at %v and %v on frame 0, want over (0, 0) and (0, %g)", label, pa, pb, r.rep.Distance)
			}
			if fa.Z < 0.99 || fb.Z > -0.99 {
				t.Errorf("%s: facing %v and %v on frame 0, want +Z and -Z", label, fa, fb)
			}
			if kind == PairHug {
				continue
			}
			for f := range r.world[0] {
				r.setFrame(f)
				if g := pairGap(r.bodies); g < 0 {
					t.Errorf("%s: the bodies overlap by %.3g m on frame %d", label, -g, f)
					break
				}
			}
		}
	}
}

// TestPairDeterministic generates each pair twice to the same keys within 1e-4 and refuses unknown kinds and rigs without arms.
func TestPairDeterministic(t *testing.T) {
	for _, kind := range PairKinds {
		a := genPair(t, kind, 0.85)
		b := genPair(t, kind, 0.85)
		for i := range a.anims {
			for c, ch := range a.anims[i].Channels {
				for k, v := range ch.Values {
					if math.Abs(float64(v-b.anims[i].Channels[c].Values[k])) > 1e-4 {
						t.Fatalf("%s: clip %d channel %d value %d: %g then %g", kind, i, c, k, v, b.anims[i].Channels[c].Values[k])
					}
				}
			}
		}
	}
	if _, _, err := Pair(moveRig(t), moveRig(t), PairOptions{Kind: "tango", FPS: 30}); err == nil {
		t.Error("an unknown kind generated a pair")
	}
	armless := moveRig(t)
	for i := range armless.Nodes {
		if armless.Nodes[i].Name == "RightLowerArm" {
			armless.Nodes[i].Name = "RightElbowless"
		}
	}
	if _, _, err := Pair(moveRig(t), armless, PairOptions{Kind: PairHug, FPS: 30}); err == nil {
		t.Error("a rig without a right forearm generated a hug")
	}
}
