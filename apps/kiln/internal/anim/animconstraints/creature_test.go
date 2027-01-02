package animconstraints

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// serpentRig is a metre-long snake lying along -Z from its neck, as kiln rig -template serpent names its bones: Spine1 to Spine8 a tenth of a metre apart, the Tail beyond, and the Head and Jaw at the neck.
func serpentRig(t *testing.T) *gltf.Document {
	t.Helper()
	b := &boneDoc{doc: &gltf.Document{}}
	j := b.Add("Spine1", -1, 0, 0.03, 0.4, 0)
	head := b.Add("Head", j, 0, 0, 0, 0)
	b.Add("Jaw", head, 0, -0.01, 0.01, 0)
	for k := 2; k <= 8; k++ {
		j = b.Add(fmt.Sprintf("Spine%d", k), j, 0, 0, -0.1, 0)
	}
	b.Add("Tail", j, 0, 0, -0.1, 0)
	if err := b.doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return b.doc
}

// leggedRig is a hexapod (legs 6) or spider (legs 8) facing +Z as kiln rig -template hexapod or spider names its bones: a Thorax with a Head ahead and an Abdomen behind, and legs splayed out and up to the knee, then down to the ankle on the ground.
func leggedRig(t *testing.T, legs int) *gltf.Document {
	t.Helper()
	b := &boneDoc{doc: &gltf.Document{}}
	th := b.Add("Thorax", -1, 0, 0.1, 0, 0)
	b.Add("Head", th, 0, 0, 0.06, 0)
	b.Add("Abdomen", th, 0, 0, -0.04, 0)
	m := legs / 2
	for k := 1; k <= m; k++ {
		z := float32(0.03 * (float64(m+1)/2 - float64(k)))
		for _, sd := range []struct {
			n string
			x float32
		}{{"Left", 1}, {"Right", -1}} {
			p := fmt.Sprintf("%s%d", sd.n, k)
			up := b.Add(p+"UpperLeg", th, 0.03*sd.x, 0, z, 0)
			low := b.Add(p+"LowerLeg", up, 0.06*sd.x, 0.04, z, 0)
			b.Add(p+"Foot", low, 0.05*sd.x, -0.13, z, 0)
		}
	}
	if err := b.doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return b.doc
}

// birdRig is a pigeon-sized bird facing +Z with its wings spread, as kiln rig -template bird names its bones.
func birdRig(t *testing.T) *gltf.Document {
	t.Helper()
	b := &boneDoc{doc: &gltf.Document{}}
	hips := b.Add("Hips", -1, 0, 0.3, 0, 0)
	spine := b.Add("Spine", hips, 0, 0.01, 0.05, 0)
	chest := b.Add("Chest", spine, 0, 0.01, 0.05, 0)
	n := b.Add("Neck1", chest, 0, 0.04, 0.03, 0)
	n = b.Add("Neck2", n, 0, 0.03, 0.01, 0)
	n = b.Add("Neck3", n, 0, 0.03, 0.01, 0)
	b.Add("Head", n, 0, 0.02, 0.01, 0)
	tail := b.Add("Tail", hips, 0, 0, -0.06, 0)
	b.Add("TailFeather", tail, 0, 0, -0.04, 0)
	b.Add("TailFeatherLeft", tail, 0.01, 0, -0.04, 0)
	b.Add("TailFeatherRight", tail, -0.01, 0, -0.04, 0)
	for _, sd := range []struct {
		n string
		x float32
	}{{"Left", 1}, {"Right", -1}} {
		w := b.Add(sd.n+"WingUpper", chest, 0.04*sd.x, 0.02, 0, 0)
		w = b.Add(sd.n+"WingLower", w, 0.08*sd.x, 0, 0, 0)
		w = b.Add(sd.n+"WingHand", w, 0.08*sd.x, 0, 0, 0)
		b.Add(sd.n+"WingPrimary1", w, 0.06*sd.x, 0, 0, 0)
		b.Add(sd.n+"WingPrimary2", w, 0.04*sd.x, 0, -0.03, 0)
		l := b.Add(sd.n+"UpperLeg", hips, 0.03*sd.x, -0.03, 0, 0)
		l = b.Add(sd.n+"LowerLeg", l, 0, -0.06, 0.04, 0)
		l = b.Add(sd.n+"Foot", l, 0, -0.1, -0.04, 0)
		b.Add(sd.n+"Toe", l, 0, -0.09, 0.02, 0)
	}
	if err := b.doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return b.doc
}

// creatureFrames generates o on doc and returns the report, the pose helper, every key's model-space joints and the key times.
func creatureFrames(t *testing.T, doc *gltf.Document, o animclipedit.CreatureOptions) (animclipedit.CreatureReport, *animclipedit.RigPose, [][]math3d.Transform, []float32) {
	t.Helper()
	if o.FPS == 0 {
		o.FPS = 30
	}
	an, rep, err := animclipedit.Creature(doc, o)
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

// jointOf returns doc's joint named name.
func jointOf(t *testing.T, rp *animclipedit.RigPose, name string) int {
	t.Helper()
	j, ok := rp.Rig.BoneIndex(name)
	if !ok {
		t.Fatalf("no joint %s", name)
	}
	return j
}

// checkLoop holds an in-place clip's last key to its first, joint by joint.
func checkLoop(t *testing.T, what string, gl [][]math3d.Transform) {
	t.Helper()
	first, last := gl[0], gl[len(gl)-1]
	for j := range first {
		if d := first[j].Pos.Sub(last[j].Pos).Len(); d > 1e-5 {
			t.Errorf("%s: joint %d ends %.3g m from where it starts", what, j, d)
		}
		if math.Abs(float64(first[j].Rot.Dot(last[j].Rot))) < 1-1e-6 {
			t.Errorf("%s: joint %d ends turned from how it starts", what, j)
		}
	}
}

// TestCreatureSerpent holds an undulating serpent to its wave: every spine joint stays near the path its neck traces, the swing grows from the neck to the tail, the wavelength is the stride, the clip loops in place and travels a stride per cycle otherwise, and the idle sways only the front of the body.
func TestCreatureSerpent(t *testing.T) {
	doc := serpentRig(t)
	rep, rp, gl, times := creatureFrames(t, doc, animclipedit.CreatureOptions{Cycles: 3})
	if rep.Body != animclipedit.CreatureSerpent || rep.Gait != animclipedit.CreatureUndulate || rep.Amplitude <= 0 || math.Abs(rep.Stride-rep.Speed*rep.Cycle) > 1e-5 {
		t.Fatalf("report = %+v, want an undulation whose stride is its speed times its cycle", rep)
	}
	spine := []int{jointOf(t, rp, "Spine1")}
	for k := 2; k <= 8; k++ {
		spine = append(spine, jointOf(t, rp, fmt.Sprintf("Spine%d", k)))
	}
	spine = append(spine, jointOf(t, rp, "Tail"))
	neck := spine[0]
	// The neck's path through every key, in (forward, left) metres.
	var path [][2]float64
	for _, g := range gl {
		p := g[neck].Pos
		path = append(path, [2]float64{float64(p.Z), float64(p.X)})
	}
	distToPath := func(x, y float64) float64 {
		best := math.Inf(1)
		for i := 1; i < len(path); i++ {
			a, b := path[i-1], path[i]
			dx, dy := b[0]-a[0], b[1]-a[1]
			u := max(0, min(1, ((x-a[0])*dx+(y-a[1])*dy)/(dx*dx+dy*dy)))
			best = min(best, math.Hypot(a[0]+u*dx-x, a[1]+u*dy-y))
		}
		return best
	}
	var slip float64
	checked := 0
	for _, g := range gl {
		for _, j := range spine[1:] {
			p := g[j].Pos
			if float64(p.Z) < path[0][0] {
				continue // where the neck has not been within the clip
			}
			slip = max(slip, distToPath(float64(p.Z), float64(p.X)))
			checked++
		}
	}
	if checked < 50 || slip > 0.35*rep.Amplitude || slip > rep.Slip+0.01 {
		t.Errorf("spine strays %.4g m from the neck's path over %d samples, want under %.4g (35%% of the tail's swing) and near the reported %.4g", slip, checked, 0.35*rep.Amplitude, rep.Slip)
	}
	if d := gl[len(gl)-1][neck].Pos.Z - gl[0][neck].Pos.Z; math.Abs(float64(d)-3*rep.Stride) > 1e-4 {
		t.Errorf("neck travels %.4g m in three cycles, want %.4g", d, 3*rep.Stride)
	}
	if last := float64(times[len(times)-1]); math.Abs(last-rep.Duration) > 1e-5 {
		t.Errorf("last key %.4g s, want %.4g", last, rep.Duration)
	}

	rep, _, gl, _ = creatureFrames(t, doc, animclipedit.CreatureOptions{InPlace: true})
	checkLoop(t, "undulate in place", gl)
	swing := func(j int) float64 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, g := range gl {
			lo, hi = min(lo, float64(g[j].Pos.X)), max(hi, float64(g[j].Pos.X))
		}
		return hi - lo
	}
	if s2, tail := swing(spine[1]), swing(spine[len(spine)-1]); tail < 1.15*s2 || s2 <= 0 {
		t.Errorf("the tail swings %.4g m and Spine2 %.4g m, want the tail's at least 15%% wider", tail, s2)
	}
	for _, g := range gl {
		if d := g[neck].Pos.Z - 0.4; math.Abs(float64(d)) > 1e-5 {
			t.Fatalf("in place, the neck moves %.3g m forward", d)
		}
	}

	rep, _, gl, _ = creatureFrames(t, doc, animclipedit.CreatureOptions{Gait: animclipedit.CreatureIdle, Duration: 3})
	checkLoop(t, "serpent idle", gl)
	if rep.Duration != 3 || len(rep.Events) != 0 {
		t.Errorf("idle report = %+v", rep)
	}
	for _, g := range gl {
		if d := g[spine[len(spine)-1]].Pos.X; math.Abs(float64(d)) > 1e-5 {
			t.Fatalf("idling, the tail moves %.3g m sideways", d)
		}
	}
}

// legGroups returns the legs landing together on each footfall frame in the events, each group's legs sorted and joined by +.
func legGroups(evs []animcore.GaitEvent) ([]string, []float64) {
	var groups []string
	var at []float64
	for _, e := range evs {
		if e.Name != "footstep" {
			continue
		}
		if len(at) > 0 && at[len(at)-1] == e.Time {
			groups[len(groups)-1] += "+" + e.Payload
			continue
		}
		groups = append(groups, e.Payload)
		at = append(at, e.Time)
	}
	for k, g := range groups {
		parts := strings.Split(g, "+")
		slices.Sort(parts)
		groups[k] = strings.Join(parts, "+")
	}
	return groups, at
}

// checkPlanted holds every leg's foot joint still, within 1e-4 m, over each run of keys its footfalls and duty factor put it down.
func checkPlanted(t *testing.T, what string, rep animclipedit.CreatureReport, rp *animclipedit.RigPose, gl [][]math3d.Transform, times []float32, feet []string) {
	t.Helper()
	if rep.PlantError > 1e-4 {
		t.Errorf("%s: plant error %.3g m", what, rep.PlantError)
	}
	for i, f := range feet {
		j := jointOf(t, rp, f)
		var anchor *math3d.Vec3
		for k, g := range gl {
			ph := animcore.Frac(float64(times[k])/rep.Cycle - rep.Footfalls[i].Phase + 1e-6)
			if ph >= rep.Duty-1e-6 {
				anchor = nil
				continue
			}
			p := g[j].Pos
			if anchor == nil {
				anchor = &p
				continue
			}
			if d := p.Sub(*anchor).Len(); d > 1e-4 {
				t.Errorf("%s: planted %s slides %.3g m at %.4g s", what, f, d, times[k])
				break
			}
		}
	}
}

// TestCreatureLegged holds a hexapod's tripod, a spider's tetrapod and both's wave gaits to their leg groups and phases, planted feet within 1e-4 m, footsteps on the frame each foot lands and loops, and keeps a creature's idle feet down.
func TestCreatureLegged(t *testing.T) {
	hex := leggedRig(t, 6)
	rep, rp, gl, times := creatureFrames(t, hex, animclipedit.CreatureOptions{Cycles: 2})
	if rep.Body != animclipedit.CreatureHexapod || rep.Gait != animclipedit.CreatureTripod || rep.Clearance <= 0 || rep.Bounce <= 0 {
		t.Fatalf("report = %+v, want a clearing, bobbing tripod", rep)
	}
	want := map[string]float64{"left_1": 0, "right_2": 0, "left_3": 0, "right_1": 0.5, "left_2": 0.5, "right_3": 0.5}
	for _, f := range rep.Footfalls {
		if p, ok := want[f.Foot]; !ok || math.Abs(f.Phase-p) > 1e-9 {
			t.Errorf("footfall %+v, want %s at %g", f, f.Foot, p)
		}
	}
	groups, at := legGroups(rep.Events)
	tri := []string{"left_1+left_3+right_2", "left_2+right_1+right_3"}
	if !slices.Equal(groups, []string{tri[0], tri[1], tri[0], tri[1]}) {
		t.Errorf("footfalls = %v, want the tripods %v alternating twice", groups, tri)
	}
	for k, a := range at {
		if want := float64(k) * rep.Cycle / 2; math.Abs(a-want) > 1.0/30+1e-6 {
			t.Errorf("footfall %d at %.4g s, want within a frame of %.4g", k, a, want)
		}
	}
	hexFeet := []string{"Left1Foot", "Right1Foot", "Left2Foot", "Right2Foot", "Left3Foot", "Right3Foot"}
	checkPlanted(t, "tripod", rep, rp, gl, times, hexFeet)
	if d := gl[len(gl)-1][jointOf(t, rp, "Thorax")].Pos.Z - gl[0][jointOf(t, rp, "Thorax")].Pos.Z; math.Abs(float64(d)-2*rep.Stride) > 1e-4 {
		t.Errorf("thorax travels %.4g m in two cycles, want %.4g", d, 2*rep.Stride)
	}
	_, _, gl, _ = creatureFrames(t, hex, animclipedit.CreatureOptions{InPlace: true})
	checkLoop(t, "tripod in place", gl)

	spider := leggedRig(t, 8)
	rep, rp, gl, times = creatureFrames(t, spider, animclipedit.CreatureOptions{Gait: animclipedit.CreatureTetrapod})
	groups, _ = legGroups(rep.Events)
	if rep.Body != animclipedit.CreatureSpider || !slices.Equal(groups, []string{"left_1+left_3+right_2+right_4", "left_2+left_4+right_1+right_3"}) {
		t.Errorf("spider %s footfalls = %v, want alternating tetrapods", rep.Gait, groups)
	}
	spiderFeet := append(slices.Clone(hexFeet), "Left4Foot", "Right4Foot")
	checkPlanted(t, "tetrapod", rep, rp, gl, times, spiderFeet)

	for _, c := range []struct {
		doc  *gltf.Document
		feet []string
	}{{hex, hexFeet}, {spider, spiderFeet}} {
		rep, rp, gl, times = creatureFrames(t, c.doc, animclipedit.CreatureOptions{Gait: animclipedit.CreatureWave})
		checkPlanted(t, rep.Body+" wave", rep, rp, gl, times, c.feet)
		_, _, inPlace, _ := creatureFrames(t, c.doc, animclipedit.CreatureOptions{Gait: animclipedit.CreatureWave, InPlace: true})
		checkLoop(t, rep.Body+" wave", inPlace)
		// One foot lands at a time, the hind foot of each side first and the front last.
		groups, _ = legGroups(rep.Events)
		if len(groups) != len(c.feet) || strings.Contains(strings.Join(groups, " "), "+") {
			t.Errorf("%s wave footfalls = %v, want one foot at a time", rep.Body, groups)
		}
		n := len(c.feet) / 2
		if groups[0] != fmt.Sprintf("left_%d", n) || slices.Index(groups, "left_1") < slices.Index(groups, "left_2") {
			t.Errorf("%s wave footfalls = %v, want the left side's from the hind leg forward", rep.Body, groups)
		}
		if rep.Duty < 0.8 {
			t.Errorf("%s wave duty %g, want most of the cycle down", rep.Body, rep.Duty)
		}
	}

	rep, rp, gl, times = creatureFrames(t, spider, animclipedit.CreatureOptions{Gait: animclipedit.CreatureIdle, Duration: 2})
	checkLoop(t, "spider idle", gl)
	if rep.PlantError > 1e-4 || len(rep.Events) != 0 {
		t.Errorf("idle report = %+v", rep)
	}
	_ = times
	foot := jointOf(t, rp, "Left2Foot")
	for _, g := range gl {
		if d := g[foot].Pos.Sub(gl[0][foot].Pos).Len(); d > 1e-4 {
			t.Fatalf("idling, a foot moves %.3g m", d)
		}
	}
}

// TestCreatureBird holds a bird's flap to its stroke, each wingtip going down from its shoulder over the downstroke and up over the upstroke, folding in on the way up, with a wingbeat event per cycle and a loop; its glide loops with the wings held out; its hop lands both feet together and keeps them planted.
func TestCreatureBird(t *testing.T) {
	doc := birdRig(t)
	rep, rp, gl, times := creatureFrames(t, doc, animclipedit.CreatureOptions{Cycles: 2, InPlace: true, FPS: 60})
	if rep.Body != animclipedit.CreatureBird || rep.Gait != animclipedit.CreatureFlap || rep.Frequency < 4 || rep.Frequency > 12 {
		t.Fatalf("report = %+v, want a pigeon's few wingbeats a second", rep)
	}
	checkLoop(t, "flap", gl)
	var beats []float64
	for _, e := range rep.Events {
		if e.Name == "wingbeat" {
			beats = append(beats, e.Time)
		}
	}
	if len(beats) != 2 || beats[0] != 0 || math.Abs(beats[1]-rep.Cycle) > 1e-6 {
		t.Errorf("wingbeats at %v, want at 0 and %.4g", beats, rep.Cycle)
	}
	for _, side := range []string{"Left", "Right"} {
		tip, shoulder := jointOf(t, rp, side+"WingPrimary1"), jointOf(t, rp, side+"WingUpper")
		rest := rp.RestG[tip].Pos.Sub(rp.RestG[shoulder].Pos).Len()
		prev, prevStroke := 0.0, -1.0
		var lowAt float64
		low := math.Inf(1)
		for k, g := range gl {
			u := float64(times[k])/rep.Cycle + 1e-6
			ph := animcore.Frac(u)
			// stroke numbers each downstroke and upstroke, so only keys within one are compared.
			stroke := 2 * math.Floor(u)
			if ph >= 0.55 {
				stroke++
			}
			h := float64(g[tip].Pos.Y - g[shoulder].Pos.Y)
			if h < low && float64(times[k]) < rep.Cycle {
				low, lowAt = h, ph
			}
			span := g[tip].Pos.Sub(g[shoulder].Pos).Len()
			if ph < 0.55 && span < 0.999*rest {
				t.Errorf("%s wing folds to %.3g m in the downstroke, want spread", side, span)
			}
			if stroke == prevStroke && int(stroke)%2 == 0 && h > prev+1e-6 {
				t.Errorf("%s wingtip rises at %.4g s in the downstroke", side, times[k])
			}
			if stroke == prevStroke && int(stroke)%2 == 1 && h < prev-1e-6 {
				t.Errorf("%s wingtip falls at %.4g s in the upstroke", side, times[k])
			}
			prev, prevStroke = h, stroke
			if math.Abs(ph-0.775) < 0.02 && span > 0.9*rest {
				t.Errorf("%s wing reaches %.3g m of its %.3g m mid-upstroke, want folded in", side, span, rest)
			}
			prev = h
		}
		if math.Abs(lowAt-0.55) > 1.0/60/rep.Cycle+1e-6 {
			t.Errorf("%s wingtip lowest at phase %.3g, want the downstroke's end at 0.55", side, lowAt)
		}
		if top := float64(gl[0][tip].Pos.Y - gl[0][shoulder].Pos.Y); top-low < 0.5*float64(rest) {
			t.Errorf("%s wingtip sweeps %.3g m, want most of the wing's length", side, top-low)
		}
	}

	rep, _, gl, _ = creatureFrames(t, doc, animclipedit.CreatureOptions{Gait: animclipedit.CreatureGlide, Duration: 2, InPlace: true})
	checkLoop(t, "glide", gl)
	if rep.Speed <= 0 || len(rep.Events) != 0 {
		t.Errorf("glide report = %+v", rep)
	}

	rep, rp, gl, times = creatureFrames(t, doc, animclipedit.CreatureOptions{Gait: animclipedit.CreatureHop, Cycles: 2})
	groups, at := legGroups(rep.Events)
	if !slices.Equal(groups, []string{"left+right", "left+right"}) || at[0] != 0 {
		t.Errorf("hop footfalls = %v at %v, want both feet together each cycle", groups, at)
	}
	checkPlanted(t, "hop", rep, rp, gl, times, []string{"LeftFoot", "RightFoot"})
	hips := jointOf(t, rp, "Hips")
	var high float64
	for _, g := range gl {
		high = max(high, float64(g[hips].Pos.Y-rp.RestG[hips].Pos.Y))
	}
	if high < 0.5*rep.StepHeight {
		t.Errorf("hop rises %.3g m, want near its %.3g m", high, rep.StepHeight)
	}

	rep, _, gl, _ = creatureFrames(t, doc, animclipedit.CreatureOptions{Gait: animclipedit.CreatureIdle})
	checkLoop(t, "bird idle", gl)
	if rep.PlantError > 1e-4 {
		t.Errorf("bird idle plant error %.3g", rep.PlantError)
	}
}

// TestCreatureDeterministicAndErrors generates every body's gaits twice to the same clip, and rejects a gait the body has not, a bone map of another profile and a rig that is none of the bodies.
func TestCreatureDeterministicAndErrors(t *testing.T) {
	docs := map[string]*gltf.Document{animclipedit.CreatureSerpent: serpentRig(t), animclipedit.CreatureHexapod: leggedRig(t, 6), animclipedit.CreatureSpider: leggedRig(t, 8), animclipedit.CreatureBird: featheredBirdRig(t)}
	for body, doc := range docs {
		for _, g := range animclipedit.CreatureBodyGaits[body] {
			o := animclipedit.CreatureOptions{Gait: g, FPS: 24}
			a, ra, err := animclipedit.Creature(doc, o)
			if err != nil {
				t.Fatalf("%s %s: %v", body, g, err)
			}
			b, rb, _ := animclipedit.Creature(doc, o)
			if !reflect.DeepEqual(a, b) || !reflect.DeepEqual(ra, rb) {
				t.Errorf("%s %s differs between runs", body, g)
			}
		}
	}
	for _, c := range []struct {
		doc  *gltf.Document
		o    animclipedit.CreatureOptions
		want string
	}{
		{docs[animclipedit.CreatureSerpent], animclipedit.CreatureOptions{Gait: animclipedit.CreatureTripod}, "gaits are undulate, idle"},
		{docs[animclipedit.CreatureHexapod], animclipedit.CreatureOptions{Gait: animclipedit.CreatureTetrapod}, "gaits are tripod, wave, idle"},
		{docs[animclipedit.CreatureBird], animclipedit.CreatureOptions{Gait: "swim"}, "unknown gait"},
		{docs[animclipedit.CreatureBird], animclipedit.CreatureOptions{Map: &anim3d.BoneMap{Profile: anim3d.ProfileQuadruped}}, "profile"},
		{quadRig(t), animclipedit.CreatureOptions{}, "body plan is unknown"},
		{docs[animclipedit.CreatureHexapod], animclipedit.CreatureOptions{Stride: 2}, "beyond the leg's"},
	} {
		c.o.FPS = 30
		if _, _, err := animclipedit.Creature(c.doc, c.o); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: error %v, want %q", c.o, err, c.want)
		}
	}
	// A custom bone map names the roles for bones named otherwise.
	doc := leggedRig(t, 6)
	m := &anim3d.BoneMap{Profile: animclipedit.CreatureHexapod, Bones: map[string]string{}}
	for i := range doc.Nodes {
		m.Bones[doc.Nodes[i].Name] = "b_" + doc.Nodes[i].Name
		doc.Nodes[i].Name = "b_" + doc.Nodes[i].Name
	}
	if _, rep, err := animclipedit.Creature(doc, animclipedit.CreatureOptions{Map: m, FPS: 30}); err != nil || rep.Gait != animclipedit.CreatureTripod || rep.Bones[0].Bone != "b_Thorax" {
		t.Errorf("mapped hexapod: %+v, %v", rep, err)
	}
}

// radialRig is a body with arms chains of four joints all round it, named as no template names bones, lying low and curling up at the tips.
func radialRig(t *testing.T, arms int) *gltf.Document {
	t.Helper()
	b := &boneDoc{doc: &gltf.Document{}}
	body := b.Add("Mantle", -1, 0, 0.2, 0, 0)
	for i := range arms {
		s, c := math.Sincos(2 * math.Pi * (float64(i) + 0.5) / float64(arms))
		at := func(r, y float64) (x, h, z float32) { return float32(r * s), float32(y), float32(r * c) }
		j := body
		for k, p := range [][2]float64{{0.1, 0}, {0.16, -0.1}, {0.16, -0.05}, {0.18, 0.05}} {
			x, y, z := at(p[0], p[1])
			j = b.Add(fmt.Sprintf("arm%d_%d", i, k), j, x, y, z, 0)
		}
	}
	if err := b.doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return b.doc
}

// TestLimbsClip sways and idles bodies of any number of limbs: every limb moves, no two neighbours alike, none sinks below where it rests, the clip closes, and a gait such a body does not have says which it has.
func TestLimbsClip(t *testing.T) {
	for _, arms := range []int{3, 5, 8} {
		doc := radialRig(t, arms)
		for gait, least := range map[string]float64{animclipedit.CreatureSway: 0.1, animclipedit.CreatureIdle: 0.02} {
			rep, rp, gl, _ := creatureFrames(t, doc, animclipedit.CreatureOptions{Gait: gait})
			if rep.Body != animclipedit.CreatureLimbs || rep.Gait != gait || rep.Limbs != arms {
				t.Fatalf("%d arms: the report says body %s, gait %s, %d limbs", arms, rep.Body, rep.Gait, rep.Limbs)
			}
			checkLoop(t, fmt.Sprintf("%d arms, %s", arms, gait), gl)
			tips := make([][]math3d.Vec3, arms)
			for i := range tips {
				j := jointOf(t, rp, fmt.Sprintf("arm%d_3", i))
				for _, f := range gl {
					tips[i] = append(tips[i], f[j].Pos)
				}
			}
			for i, path := range tips {
				moves, apart, low := 0.0, 0.0, math.Inf(1)
				for f, p := range path {
					moves = max(moves, float64(p.Sub(path[0]).Len()))
					// The next arm's tip in this arm's place.
					q := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(-2*math.Pi/float64(arms))).RotateVec3(tips[(i+1)%arms][f])
					apart = max(apart, float64(p.Sub(q).Len()))
					low = min(low, float64(p.Y))
				}
				if moves < least || apart < least/4 {
					t.Errorf("%d arms, %s: arm %d's tip moves %.3f m and at most %.3f m apart from its neighbour's", arms, gait, i, moves, apart)
				}
				if low < 0.04 {
					t.Errorf("%d arms, %s: arm %d's tip sinks to %.3f m, below the lowest joint's rest", arms, gait, i, low)
				}
			}
		}
	}
	if _, _, err := animclipedit.Creature(radialRig(t, 8), animclipedit.CreatureOptions{Gait: animclipedit.CreatureTripod, FPS: 30}); err == nil || !strings.Contains(err.Error(), "sway or idle") {
		t.Errorf("a tripod gait on a body of free limbs: %v", err)
	}
}

// TestCreatureDefaultStrides runs every gait of the legged bodies on legs their first guess at a stride is too long for: the default gets shorter, and a stride asked for does not.
func TestCreatureDefaultStrides(t *testing.T) {
	for legs, gaits := range map[int][]string{6: {animclipedit.CreatureTripod, animclipedit.CreatureWave}, 8: {animclipedit.CreatureTetrapod, animclipedit.CreatureWave}} {
		rig := steepRig(t, legs)
		for _, gait := range gaits {
			_, rep, err := animclipedit.Creature(rig, animclipedit.CreatureOptions{Gait: gait, FPS: 30})
			if err != nil {
				t.Errorf("%d legs, %s: %v", legs, gait, err)
				continue
			}
			if rep.Stride < 0.01 {
				t.Errorf("%d legs, %s: the stride is %.3f m", legs, gait, rep.Stride)
			}
			if _, _, err := animclipedit.Creature(rig, animclipedit.CreatureOptions{Gait: gait, FPS: 30, Stride: 0.4}); err == nil || !strings.Contains(err.Error(), "lower -stride") {
				t.Errorf("%d legs, %s with a stride of 0.4 m: %v", legs, gait, err)
			}
		}
	}
}

// steepRig is leggedRig with legs that stand almost straight down, so a foot has little room to step.
func steepRig(t *testing.T, legs int) *gltf.Document {
	t.Helper()
	b := &boneDoc{doc: &gltf.Document{}}
	th := b.Add("Thorax", -1, 0, 0.09, 0, 0)
	b.Add("Head", th, 0, 0, 0.06, 0)
	b.Add("Abdomen", th, 0, 0, -0.04, 0)
	m := legs / 2
	for k := 1; k <= m; k++ {
		z := float32(0.03 * (float64(m+1)/2 - float64(k)))
		for _, sd := range []struct {
			n string
			x float32
		}{{"Left", 1}, {"Right", -1}} {
			p := fmt.Sprintf("%s%d", sd.n, k)
			up := b.Add(p+"UpperLeg", th, 0.03*sd.x, 0, z, 0)
			low := b.Add(p+"LowerLeg", up, 0.025*sd.x, -0.03, 0, 0)
			b.Add(p+"Foot", low, 0.01*sd.x, -0.06, 0, 0)
		}
	}
	if err := b.doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return b.doc
}

const birdQuills, birdCoverts = 12, 6

// featheredBirdRig is birdRig with a skinned body and a joint for each of twelve flight feathers and six patches of coverts a wing, as kiln rig -template bird names them: four primaries fanned out from the hand, eight secondaries straight back from the arm, and the coverts over the roots of those.
func featheredBirdRig(t *testing.T) *gltf.Document {
	t.Helper()
	b := &boneDoc{doc: birdRig(t)}
	bone := map[string]int{}
	for i := range b.doc.Nodes {
		bone[b.doc.Nodes[i].Name] = i
	}
	var at []math3d.Vec3
	var on []int
	for i := range 13 {
		for k := range 24 {
			s, c := math.Sincos(math.Pi * float64(i) / 12)
			y, x := math.Sincos(2 * math.Pi * float64(k) / 24)
			p := math3d.Vec3{X: float32(0.045 * s * x), Y: float32(0.3 + 0.05*s*y), Z: float32(0.03 + 0.11*c)}
			j := bone["Hips"]
			if p.Z > 0.06 {
				j = bone["Chest"]
			}
			at, on = append(at, p), append(on, j)
		}
	}
	for _, sd := range []struct {
		n string
		s float64
	}{{"Left", 1}, {"Right", -1}} {
		for k := range birdQuills {
			x, arm := 0.27-0.02*float64(k), "WingUpper"
			if x >= 0.12 {
				arm = "WingLower"
			}
			if x >= 0.2 {
				arm = "WingHand"
			}
			sin, cos := math.Sincos(math.Pi / 180 * max(0, 66-12*float64(k)))
			if k > 3 {
				sin, cos = 0, 1
			}
			parent := b.doc.Nodes[bone[sd.n+arm]].WorldMatrix.TransformPoint(math3d.Vec3{})
			root := math3d.Vec3{X: float32(sd.s * x), Y: 0.34, Z: 0.095}
			d := root.Sub(parent)
			j := b.Add(fmt.Sprintf("%sQuill%02d", sd.n, k+1), bone[sd.n+arm], d.X, d.Y, d.Z, 0)
			at, on = append(at, root, root.Add(math3d.Vec3{X: float32(sd.s * 0.13 * sin), Z: float32(-0.13 * cos)})), append(on, j, j)
		}
		for k := range birdCoverts {
			x, arm := 0.19-0.025*float64(k), "WingUpper"
			if x >= 0.12 {
				arm = "WingLower"
			}
			parent := b.doc.Nodes[bone[sd.n+arm]].WorldMatrix.TransformPoint(math3d.Vec3{})
			root := math3d.Vec3{X: float32(sd.s * x), Y: 0.344, Z: 0.105}
			d := root.Sub(parent)
			j := b.Add(fmt.Sprintf("%sCovert%02d", sd.n, k+1), bone[sd.n+arm], d.X, d.Y, d.Z, 0)
			at, on = append(at, root, root.Add(math3d.Vec3{Z: -0.05})), append(on, j, j)
		}
	}
	if err := b.doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	skin := gltf.Skin{Skeleton: -1}
	for i := range b.doc.Nodes {
		skin.Joints = append(skin.Joints, i)
		inverse, ok := b.doc.Nodes[i].WorldMatrix.Inverse()
		if !ok {
			t.Fatalf("joint %d has no inverse", i)
		}
		skin.InverseBindMatrices = append(skin.InverseBindMatrices, inverse)
	}
	prim := gltf.Primitive{Positions: at}
	for _, j := range on {
		prim.Joints0 = append(prim.Joints0, [4]uint16{uint16(j)})
		prim.Weights0 = append(prim.Weights0, math3d.Vec4{X: 1})
	}
	b.doc.Skins = []gltf.Skin{skin}
	b.doc.Meshes = []gltf.Mesh{{Name: "bird", Primitives: []gltf.Primitive{prim}}}
	n := b.Add("bird", -1, 0, 0, 0, 0)
	b.doc.Nodes[n].Mesh, b.doc.Nodes[n].Skin = 0, 0
	if err := b.doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return b.doc
}

// samePose holds two poses of a bird to one another, wherever it is. The last node is its mesh's.
func samePose(t *testing.T, what string, hips int, a, b []math3d.Transform) {
	t.Helper()
	for j := range a[:len(a)-1] {
		if d := a[j].Pos.Sub(a[hips].Pos).Sub(b[j].Pos.Sub(b[hips].Pos)).Len(); d > 1e-4 {
			t.Errorf("%s: joint %d is %.3g m off", what, j, d)
		}
		if math.Abs(float64(a[j].Rot.Dot(b[j].Rot))) < 1-1e-5 {
			t.Errorf("%s: joint %d is turned", what, j)
		}
	}
}

// TestCreatureFeatheredBird folds the wings of a bird whose flight feathers have joints along its body when it stands.
func TestCreatureFeatheredBird(t *testing.T) {
	doc := featheredBirdRig(t)
	_, rp, idle, _ := creatureFrames(t, doc, animclipedit.CreatureOptions{Gait: animclipedit.CreatureIdle})
	checkLoop(t, "idle", idle)
	prim := doc.Meshes[0].Primitives[0]
	tail := rp.RestG[jointOf(t, rp, "Tail")].Pos
	for side, s := range map[string]float32{"Left": 1, "Right": -1} {
		shoulder := rp.RestG[jointOf(t, rp, side+"WingUpper")].Pos
		for k := range birdCoverts {
			j := jointOf(t, rp, fmt.Sprintf("%sCovert%02d", side, k+1))
			inv := rp.RestG[j].Inverse()
			at := rp.RestG[j].Pos
			for _, f := range idle {
				front, tip := f[j].TransformPoint(inv.TransformPoint(at)), f[j].TransformPoint(inv.TransformPoint(at.Add(math3d.Vec3{Z: -0.05})))
				x, y, z := float64(front.X)/0.045, float64(front.Y-0.3)/0.05, float64(front.Z-0.03)/0.11
				if off := x*x + y*y + z*z; off > 1.35 || tip.Z > front.Z-0.04 || tip.X*s > 0.07 {
					t.Fatalf("%s coverts %d lie from %.3g to %.3g, want their front down on the breast", side, k+1, front, tip)
				}
			}
		}
		for k := range birdQuills {
			j := jointOf(t, rp, fmt.Sprintf("%sQuill%02d", side, k+1))
			var rest []math3d.Vec3
			for v, p := range prim.Positions {
				if int(prim.Joints0[v][0]) == j {
					rest = append(rest, rp.RestG[j].Inverse().TransformPoint(p))
				}
			}
			for _, f := range idle {
				root, tip := f[j].TransformPoint(rest[0]), f[j].TransformPoint(rest[1])
				if tip.Z > root.Z-0.11 || root.Z > shoulder.Z+0.05 || tip.Z < tail.Z-0.12 {
					t.Fatalf("%s feather %d lies from %.3g to %.3g, want along the body", side, k+1, root, tip)
				}
				if root.X*s > 0.075 || tip.X*s > 0.075 {
					t.Fatalf("%s feather %d stands off the body, from %.3g to %.3g", side, k+1, root, tip)
				}
				for _, u := range []float32{0.3, 0.5, 0.7, 0.9} {
					p := root.Lerp(tip, u)
					x, y, z := float64(p.X)/0.045, float64(p.Y-0.3)/0.05, float64(p.Z-0.03)/0.11
					if p.X*s < 0 || x*x+y*y+z*z < 0.8 {
						t.Fatalf("%s feather %d runs through the body at %.3g", side, k+1, p)
					}
				}
			}
		}
	}
}

// TestCreatureTakeOffLand has a feathered bird's take-off lead from its idle into the flap and its landing back, its feet still as long as they are down, and refuses both to a bird whose wings are one surface.
func TestCreatureTakeOffLand(t *testing.T) {
	doc := featheredBirdRig(t)
	_, rp, idle, _ := creatureFrames(t, doc, animclipedit.CreatureOptions{Gait: animclipedit.CreatureIdle})
	_, _, flap, _ := creatureFrames(t, doc, animclipedit.CreatureOptions{})
	hips := jointOf(t, rp, "Hips")
	feet := []int{jointOf(t, rp, "LeftFoot"), jointOf(t, rp, "RightFoot")}
	for _, gait := range []string{animclipedit.CreatureTakeOff, animclipedit.CreatureLand} {
		for _, inPlace := range []bool{false, true} {
			rep, _, gl, times := creatureFrames(t, doc, animclipedit.CreatureOptions{Gait: gait, InPlace: inPlace})
			ground, air, up := gl[0], gl[len(gl)-1], float32(1)
			if gait == animclipedit.CreatureLand {
				ground, air, up = air, ground, -1
			}
			samePose(t, gait+" on the ground", hips, ground, idle[0])
			samePose(t, gait+" in the air", hips, air, flap[0])
			if rep.Travel <= 0 || rep.Climb <= 0 || rep.PlantError > 1e-4 {
				t.Errorf("%s report = %+v", gait, rep)
			}
			if d := gl[len(gl)-1][hips].Pos.Sub(gl[0][hips].Pos); !inPlace && (math.Abs(float64(d.Z)-rep.Travel) > 0.01 || math.Abs(float64(d.Y*up)-rep.Climb) > 0.05) {
				t.Errorf("%s carries the bird %.3g, want %.3g ahead and %.3g up", gait, d, rep.Travel, rep.Climb)
			}
			// The first wingbeat of a take-off starts as the feet leave, and the footsteps of a landing are where they touch down.
			var beats, steps []float64
			for _, e := range rep.Events {
				if e.Name == "wingbeat" {
					beats = append(beats, e.Time)
				} else {
					steps = append(steps, e.Time)
				}
			}
			if len(beats) != 4 {
				t.Fatalf("%s beats its wings at %v, want 4 times", gait, beats)
			}
			from, to := 0.0, beats[0]
			if gait == animclipedit.CreatureLand {
				if len(steps) != 2 || steps[0] <= beats[3] {
					t.Fatalf("landing, the feet touch down at %v, after the wingbeats at %v", steps, beats)
				}
				from, to = steps[0], math.Inf(1)
			}
			still := 0
			for k, g := range gl {
				for _, j := range feet {
					d := g[j].Pos.Sub(ground[j].Pos)
					if at := float64(times[k]); at > from-1e-6 && at < to-1e-3 {
						still++
						if d.Len() > 1e-4 {
							t.Errorf("%s: a foot slides %.3g m at %.3g s", gait, d.Len(), at)
						}
					} else if !inPlace && d.Y < -1e-3 {
						t.Errorf("%s: a foot is %.3g m in the ground at %.3g s", gait, -d.Y, at)
					}
				}
			}
			if still < 8 {
				t.Errorf("%s: the feet are down for %d frames", gait, still/2)
			}
		}
		if _, _, err := animclipedit.Creature(birdRig(t), animclipedit.CreatureOptions{Gait: gait, FPS: 30}); err == nil || !strings.Contains(err.Error(), "wings cannot fold") {
			t.Errorf("%s of a bird whose wings are one surface: %v", gait, err)
		}
	}
}
