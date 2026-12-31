package animbvh

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// moveRig is the VRM humanoid skeleton the animconstraints pose tests use, fingers, eyes and jaw included, standing on Y = 0 and facing +Z with its arms hanging, its legs 0.8 m long.
func moveRig(t *testing.T) *gltf.Document {
	t.Helper()
	doc := &gltf.Document{}
	add := func(name string, parent int, x, y, z float32) int {
		doc.Nodes = append(doc.Nodes, gltf.Node{Name: name, Parent: parent, Translation: math3d.Vec3{X: x, Y: y, Z: z}, Rotation: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Mesh: -1, Skin: -1, Camera: -1, Light: -1})
		i := len(doc.Nodes) - 1
		if parent >= 0 {
			doc.Nodes[parent].Children = append(doc.Nodes[parent].Children, i)
		}
		return i
	}
	hips := add("Hips", -1, 0, 0.9, 0)
	spine := add("Spine", hips, 0, 0.1, 0)
	chest := add("Chest", spine, 0, 0.1, 0)
	upper := add("UpperChest", chest, 0, 0.1, 0)
	neck := add("Neck", upper, 0, 0.12, 0)
	head := add("Head", neck, 0, 0.08, 0)
	add("Jaw", head, 0, -0.03, 0.05)
	add("LeftEye", head, 0.03, 0.05, 0.07)
	add("RightEye", head, -0.03, 0.05, 0.07)
	for _, sd := range []struct {
		name string
		x    float32
	}{{"Left", 1}, {"Right", -1}} {
		s := sd.x
		sh := add(sd.name+"Shoulder", upper, 0.05*s, 0.08, 0)
		ua := add(sd.name+"UpperArm", sh, 0.1*s, 0, 0)
		la := add(sd.name+"LowerArm", ua, 0.05*s, -0.25, 0)
		hand := add(sd.name+"Hand", la, 0.02*s, -0.22, 0)
		for _, f := range []struct {
			name string
			z    float32
		}{{"Index", 0.02}, {"Middle", 0}, {"Ring", -0.015}, {"Little", -0.03}} {
			p := add(sd.name+f.name+"Proximal", hand, 0, -0.08, f.z)
			m := add(sd.name+f.name+"Intermediate", p, 0, -0.03, 0)
			add(sd.name+f.name+"Distal", m, 0, -0.025, 0)
		}
		mc := add(sd.name+"ThumbMetacarpal", hand, -0.015*s, -0.02, 0.02)
		pr := add(sd.name+"ThumbProximal", mc, -0.01*s, -0.03, 0.01)
		add(sd.name+"ThumbDistal", pr, -0.005*s, -0.02, 0.005)
		ul := add(sd.name+"UpperLeg", hips, 0.08*s, -0.05, 0)
		ll := add(sd.name+"LowerLeg", ul, 0, -0.42, 0)
		foot := add(sd.name+"Foot", ll, 0, -0.38, 0)
		add(sd.name+"Toes", foot, 0, -0.04, 0.1)
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return doc
}

// moveClip is a generated clip on moveRig with every key's global transforms.
type moveClip struct {
	rep    animcore.GaitReport
	rp     *animclipedit.RigPose
	frames [][]math3d.Transform
	times  []float32
}

func genMove(t *testing.T, o animcore.GaitOptions) moveClip {
	t.Helper()
	doc := moveRig(t)
	if o.FPS == 0 {
		o.FPS = 30
	}
	an, rep, err := Gait(doc, o)
	if err != nil {
		t.Fatalf("%+v: %v", o, err)
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	rp := animclipedit.NewRigPose(rig)
	frames, err := ClipFrames(rp, an)
	if err != nil {
		t.Fatal(err)
	}
	c := moveClip{rep: rep, rp: rp, times: an.Times}
	for _, fr := range frames {
		c.frames = append(c.frames, rp.Globals(fr))
	}
	return c
}

func (c moveClip) joint(t *testing.T, name string) int {
	t.Helper()
	j, ok := c.rp.Rig.BoneIndex(name)
	if !ok {
		t.Fatalf("no bone %s", name)
	}
	return j
}

func (c moveClip) at(t *testing.T, name string, f int) math3d.Vec3 {
	t.Helper()
	return c.frames[f][c.joint(t, name)].Pos
}

// moveCases are the new clips with their options, travelling and in place.
func moveCases() []struct {
	name string
	o    animcore.GaitOptions
} {
	var out []struct {
		name string
		o    animcore.GaitOptions
	}
	for _, o := range []animcore.GaitOptions{
		{Kind: GaitSwim}, {Kind: GaitSwim, Stroke: StrokeBreaststroke}, {Kind: GaitTread}, {Kind: GaitCrawl}, {Kind: GaitProne},
		{Kind: GaitCarry, Load: 0.5}, {Kind: GaitPush, Load: 0.5}, {Kind: GaitPull, Load: 0.5},
	} {
		for _, inPlace := range []bool{false, true} {
			if inPlace && o.Kind == GaitTread {
				continue
			}
			o.InPlace = inPlace
			name := o.Kind
			if o.Stroke != "" {
				name += " " + o.Stroke
			}
			if inPlace {
				name += " in place"
			}
			out = append(out, struct {
				name string
				o    animcore.GaitOptions
			}{name, o})
		}
	}
	return out
}

// TestMoveSeams loops every new clip: its last frame is its first, one stride on per cycle along +Z (back for a pull), or at the same place in place, within 1e-4 on every joint, and the hips travel that far.
func TestMoveSeams(t *testing.T) {
	for _, tc := range moveCases() {
		for _, cycles := range []int{1, 2} {
			o := tc.o
			o.Cycles = cycles
			c := genMove(t, o)
			travel := c.rep.Stride * float64(cycles)
			if o.Kind == GaitPull {
				travel = -travel
			}
			if o.InPlace || o.Kind == GaitTread {
				travel = 0
			} else if c.rep.Stride <= 0 || c.rep.Speed <= 0 {
				t.Errorf("%s: report %+v lacks a stride and speed", tc.name, c.rep)
			}
			first, last := c.frames[0], c.frames[len(c.frames)-1]
			for j := range first {
				want := first[j].Pos.Add(math3d.Vec3{Z: float32(travel)})
				if d := last[j].Pos.Sub(want).Len(); d > 1e-4 {
					t.Errorf("%s x%d: %s ends %.2g m from its start moved %.4g m", tc.name, cycles, c.rp.Rig.BoneName(j), d, travel)
				}
				qa, qb := first[j].Rot, last[j].Rot
				if qa.X*qb.X+qa.Y*qb.Y+qa.Z*qb.Z+qa.W*qb.W < 0 {
					qb = math3d.Quat{X: -qb.X, Y: -qb.Y, Z: -qb.Z, W: -qb.W}
				}
				if r := max(math.Abs(float64(qa.X-qb.X)), math.Abs(float64(qa.Y-qb.Y)), math.Abs(float64(qa.Z-qb.Z)), math.Abs(float64(qa.W-qb.W))); r > 1e-4 {
					t.Errorf("%s x%d: %s ends turned %.2g from its start", tc.name, cycles, c.rp.Rig.BoneName(j), r)
				}
			}
		}
	}
}

// TestMoveTravelSpeed matches -travel-speed by the cycle's length and moves the hips that fast.
func TestMoveTravelSpeed(t *testing.T) {
	for _, o := range []animcore.GaitOptions{{Kind: GaitSwim, TravelSpeed: 1.1}, {Kind: GaitCrawl, TravelSpeed: 0.3}, {Kind: GaitProne, TravelSpeed: 0.12}, {Kind: GaitCarry, TravelSpeed: 1}, {Kind: GaitPull, TravelSpeed: 0.4}} {
		c := genMove(t, o)
		if math.Abs(c.rep.Speed-o.TravelSpeed) > 1e-6 {
			t.Errorf("%s: speed %g, want %g", o.Kind, c.rep.Speed, o.TravelSpeed)
		}
		hips := c.joint(t, "Hips")
		d := math.Abs(float64(c.frames[len(c.frames)-1][hips].Pos.Z - c.frames[0][hips].Pos.Z))
		if want := o.TravelSpeed * c.rep.Duration; math.Abs(d-want) > 1e-4 {
			t.Errorf("%s: hips travel %.5f m in %.4g s, want %.5f", o.Kind, d, c.rep.Duration, want)
		}
	}
}

// assertHeld fails unless joint name of c holds still over each run of frames it spends at its lowest, which is its contact, and makes contact at least once a cycle; at each event named event with the joint's side as payload it is in contact.
func assertHeld(t *testing.T, label string, c moveClip, name, event string) {
	t.Helper()
	j := c.joint(t, name)
	low := float32(math.Inf(1))
	for _, fr := range c.frames {
		low = min(low, fr[j].Pos.Y)
	}
	runs := 0
	var prev *math3d.Vec3
	for f, fr := range c.frames {
		p := fr[j].Pos
		if p.Y-low > 1e-4 {
			prev = nil
			continue
		}
		if prev == nil {
			runs++
		} else if d := math.Hypot(float64(p.X-prev.X), float64(p.Z-prev.Z)); d > 1e-4 {
			t.Errorf("%s: %s slides %.2g m at frame %d while in contact", label, name, d, f)
		}
		prev = &p
	}
	if runs < 1 {
		t.Errorf("%s: %s never makes contact", label, name)
	}
	side := "right"
	if strings.HasPrefix(name, "Left") {
		side = "left"
	}
	seen := 0
	for _, ev := range c.rep.Events {
		if ev.Name != event || ev.Payload != side {
			continue
		}
		seen++
		f := min(len(c.frames)-1, int(math.Round(ev.Time*30)))
		if y := c.frames[f][j].Pos.Y; y-low > 1e-4 {
			t.Errorf("%s: %s is %.4f m off its contact at its %s event at %.4g s", label, name, y-low, event, ev.Time)
		}
	}
	if seen == 0 {
		t.Errorf("%s: no %s %s events in %+v", label, event, side, c.rep.Events)
	}
}

// TestCrawlContacts holds each knee and hand of the crawl still on the ground for its contact, marked by knee_plant and hand_plant events, and a prone crawl's knees and forearms, elbow and wrist, likewise.
func TestCrawlContacts(t *testing.T) {
	for _, kind := range []string{GaitCrawl, GaitProne} {
		c := genMove(t, animcore.GaitOptions{Kind: kind, Cycles: 2})
		if c.rep.PlantError > 1e-4 || c.rep.HandError > 1e-4 {
			t.Errorf("%s: plant error %g, hand error %g, want both within 1e-4", kind, c.rep.PlantError, c.rep.HandError)
		}
		for _, side := range []string{"Left", "Right"} {
			assertHeld(t, kind, c, side+"LowerLeg", "knee_plant")
			if kind == GaitCrawl {
				assertHeld(t, kind, c, side+"Hand", "hand_plant")
			} else {
				assertHeld(t, kind, c, side+"LowerArm", "forearm_plant")
				assertHeld(t, kind, c, side+"Hand", "forearm_plant")
			}
		}
		// The knees rest on the ground, not hovering over it, and the feet never plant.
		for _, side := range []string{"Left", "Right"} {
			if y := c.at(t, side+"LowerLeg", 0).Y; kind == GaitCrawl && y > 0.08 {
				t.Errorf("%s: %s knee %.3f m up at the start, want resting on the ground", kind, side, y)
			}
		}
		for _, ev := range c.rep.Events {
			if ev.Name == "footstep" {
				t.Errorf("%s: footstep event %+v", kind, ev)
			}
		}
	}
}

// TestMoveAboveGround keeps every joint of the ground clips, travelling and in place, above the ground less 2 cm on every frame, and every joint of a swim and tread well clear of the bottom.
func TestMoveAboveGround(t *testing.T) {
	for _, tc := range moveCases() {
		c := genMove(t, tc.o)
		floor := float32(-0.02)
		if tc.o.Kind == GaitSwim || tc.o.Kind == GaitTread {
			floor = 0.05
		}
		assertAboveGround(t, tc.name, c.rp, c.frames, floor)
	}
}

// assertAboveGround fails for each joint of the global frames of rp's rig that falls below floor on some frame, naming the first such frame.
func assertAboveGround(t *testing.T, label string, rp *animclipedit.RigPose, frames [][]math3d.Transform, floor float32) {
	t.Helper()
	for j := range frames[0] {
		for f, fr := range frames {
			if y := fr[j].Pos.Y; y < floor {
				t.Errorf("%s: %s at %.3f m on frame %d, below %.2f", label, rp.Rig.BoneName(j), y, f, floor)
				break
			}
		}
	}
}

// TestSwim floats the body horizontal with the hips at the water's surface, keeps each hand under it through its pull, lifts it over in a freestyle recovery, keeps the feet kicking rather than planted, and treads with the head out of the water and the body upright.
func TestSwim(t *testing.T) {
	for _, stroke := range SwimStrokes {
		c := genMove(t, animcore.GaitOptions{Kind: GaitSwim, Stroke: stroke, WaterHeight: 1.0})
		if c.rep.WaterHeight != 1 || c.rep.Stroke != stroke {
			t.Errorf("%s: report water %g stroke %q", stroke, c.rep.WaterHeight, c.rep.Stroke)
		}
		water := float32(1.0)
		n := len(c.frames)
		var above [2]bool
		for f := range c.frames {
			hips, neck := c.at(t, "Hips", f), c.at(t, "Neck", f)
			if math.Abs(float64(hips.Y-water)) > 0.08 {
				t.Errorf("%s frame %d: hips at %.3f m, want within 8 cm of the surface at %.2f", stroke, f, hips.Y, water)
			}
			if d := neck.Sub(hips); math.Abs(float64(d.Y)) > math.Sin(20*math.Pi/180)*float64(d.Len()) || d.Z < 0 {
				t.Errorf("%s frame %d: hips to neck %v, want horizontal and ahead", stroke, f, d)
			}
			phi := float64(f) / float64(n-1)
			for i, side := range []string{"Left", "Right"} {
				ph := phi
				if stroke == StrokeFreestyle && i == 1 {
					ph = animcore.Frac(phi + 0.5)
				}
				lo, hi := 0.15, 0.42
				if stroke == StrokeBreaststroke {
					lo, hi = 0.28, 0.5
				}
				h := c.at(t, side+"Hand", f)
				if ph >= lo && ph <= hi && h.Y > water-0.05 {
					t.Errorf("%s frame %d: %s hand at %.3f m in its pull, want under the surface at %.2f", stroke, f, side, h.Y, water)
				}
				above[i] = above[i] || h.Y > water
			}
		}
		if stroke == StrokeFreestyle && (!above[0] || !above[1]) {
			t.Errorf("freestyle: hands over the water %v, want each recovering over it", above)
		}
		for _, side := range []string{"Left", "Right"} {
			lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
			for f := range c.frames {
				y := c.at(t, side+"Foot", f).Y - c.at(t, "Hips", f).Y
				lo, hi = min(lo, y), max(hi, y)
			}
			if hi-lo < 0.05 {
				t.Errorf("%s: %s foot moves %.3f m against the hips, want kicking", stroke, side, hi-lo)
			}
		}
		if len(c.rep.Events) == 0 || c.rep.Events[0].Name != "stroke" {
			t.Errorf("%s: events %+v, want strokes", stroke, c.rep.Events)
		}
	}
	c := genMove(t, animcore.GaitOptions{Kind: GaitTread, WaterHeight: 1.6})
	for f := range c.frames {
		head, hips := c.at(t, "Head", f), c.at(t, "Hips", f)
		if head.Y < 1.6-0.02 || hips.Y > 1.6-0.3 {
			t.Errorf("tread frame %d: head at %.3f, hips at %.3f m, want the head out of water at 1.6 and the hips below", f, head.Y, hips.Y)
		}
		if d := head.Sub(hips); float64(d.Y) < math.Cos(25*math.Pi/180)*float64(d.Len()) {
			t.Errorf("tread frame %d: hips to head %v, want upright", f, d)
		}
	}
	if _, _, err := Gait(moveRig(t), animcore.GaitOptions{Kind: GaitSwim, FPS: 30, Stroke: "butterfly"}); err == nil || !strings.Contains(err.Error(), "unknown stroke") {
		t.Errorf("swim -stroke butterfly: %v", err)
	}
	if _, _, err := Gait(moveRig(t), animcore.GaitOptions{Kind: GaitSwim, FPS: 30, WaterHeight: 0.3}); err == nil || !strings.Contains(err.Error(), "too shallow") {
		t.Errorf("swim in 0.3 m of water: %v", err)
	}
}

// TestHeldWalks keeps a carry's hands on the box, a fixed distance apart and fixed to the chest, and a push's or pull's hands on a face at chest height that travels with the walk; every foot is planted without sliding, each step writes a footstep, and a heavier load shortens the stride and leans the chest further.
func TestHeldWalks(t *testing.T) {
	for _, kind := range HeldKinds {
		for _, inPlace := range []bool{false, true} {
			label := fmt.Sprintf("%s in place %v", kind, inPlace)
			c := genMove(t, animcore.GaitOptions{Kind: kind, Load: 0.5, InPlace: inPlace})
			if c.rep.HandError > 1e-4 || c.rep.PlantError > 1e-5 || c.rep.Load != 0.5 {
				t.Errorf("%s: hand error %g, plant error %g, load %g", label, c.rep.HandError, c.rep.PlantError, c.rep.Load)
			}
			steps := 0
			for _, ev := range c.rep.Events {
				if ev.Name == "footstep" {
					steps++
				}
			}
			if steps != 2 {
				t.Errorf("%s: %d footsteps, want 2", label, steps)
			}
			chest := c.joint(t, "UpperChest")
			var spacing, y0, rel0 float32
			var local0 [2]math3d.Vec3
			for f := range c.frames {
				l, r := c.at(t, "LeftHand", f), c.at(t, "RightHand", f)
				if kind == GaitCarry {
					inv := c.frames[f][chest].Inverse()
					ll, rl := inv.TransformPoint(l), inv.TransformPoint(r)
					if f == 0 {
						spacing, local0 = l.Sub(r).Len(), [2]math3d.Vec3{ll, rl}
					}
					if d := math.Abs(float64(l.Sub(r).Len() - spacing)); d > 1e-4 {
						t.Errorf("%s frame %d: hands %.4f m apart, want %.4f", label, f, l.Sub(r).Len(), spacing)
					}
					if d := max(ll.Sub(local0[0]).Len(), rl.Sub(local0[1]).Len()); d > 1e-4 {
						t.Errorf("%s frame %d: hands move %.2g m on the box", label, f, d)
					}
					continue
				}
				travel := float32(0)
				if !inPlace {
					travel = float32(c.rep.Speed * float64(c.times[f]))
					if kind == GaitPull {
						travel = -travel
					}
				}
				if f == 0 {
					y0, rel0 = l.Y, l.Z
				}
				for _, h := range []math3d.Vec3{l, r} {
					if math.Abs(float64(h.Y-y0)) > 1e-4 || math.Abs(float64(h.Z-travel-rel0)) > 1e-4 {
						t.Errorf("%s frame %d: hand at %v, want on the face at Z %.4f, Y %.4f", label, f, h, rel0+travel, y0)
					}
				}
			}
			if kind != GaitCarry {
				hips, sh := c.at(t, "Hips", 0), c.at(t, "LeftUpperArm", 0)
				if y0 < hips.Y || y0 > sh.Y || rel0 < sh.Z+0.15 {
					t.Errorf("%s: hands on the face at Y %.3f, Z %.3f, want at chest height, between the hips at %.3f and shoulders at %.3f, ahead of the shoulders at Z %.3f", label, y0, rel0, hips.Y, sh.Y, sh.Z)
				}
			}
		}
		light := genMove(t, animcore.GaitOptions{Kind: kind, Load: 0})
		heavy := genMove(t, animcore.GaitOptions{Kind: kind, Load: 1})
		if kind == GaitCarry {
			// A heavy box is carried on lower feet, the swinging knee folding less.
			fold := func(c moveClip) float64 {
				most := 0.0
				for f := range c.frames {
					hip, knee, foot := c.at(t, "LeftUpperLeg", f), c.at(t, "LeftLowerLeg", f), c.at(t, "LeftFoot", f)
					most = max(most, math.Acos(min(1, max(-1, float64(knee.Sub(hip).Norm().Dot(foot.Sub(knee).Norm())))))*180/math.Pi)
				}
				return most
			}
			if l, h := light.rep.StepHeight, heavy.rep.StepHeight; h > 0.85*l || fold(heavy) > fold(light) {
				t.Errorf("a heavy box: the foot lifts %.4f m and the knee folds %.1f degrees, against %.4f m and %.1f with an empty one, want both less", h, fold(heavy), l, fold(light))
			}
		}
		if heavy.rep.Stride >= light.rep.Stride {
			t.Errorf("%s: stride %g under a heavy load, %g light, want shorter", kind, heavy.rep.Stride, light.rep.Stride)
		}
		lean := func(c moveClip) float32 {
			return c.at(t, "Neck", 0).Z - c.at(t, "Hips", 0).Z
		}
		switch d := lean(heavy) - lean(light); {
		case kind == GaitPush && d < 0.02, kind != GaitPush && d > -0.01:
			t.Errorf("%s: a heavy load moves the neck %.3f m along Z against the hips, want leaning %s", kind, d, map[bool]string{true: "into it", false: "back"}[kind == GaitPush])
		}
	}
}

// TestMoveCyclesLeaveWalkAlone checks the new kinds' changes to the shared gait path leave a walk's report as it was.
func TestMoveCyclesLeaveWalkAlone(t *testing.T) {
	c := genMove(t, animcore.GaitOptions{Kind: animcore.GaitWalk})
	if c.rep.Load != 0 || c.rep.WaterHeight != 0 || c.rep.HandError != 0 || c.rep.FootRoll == 0 {
		t.Errorf("walk report %+v", c.rep)
	}
}
