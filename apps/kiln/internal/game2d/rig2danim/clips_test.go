package rig2danim

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/skeletal"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2danim/rig2danimtest"
)

var (
	heroOnce sync.Once
	heroRig  *rig2d.Rig
	heroErr  error
)

// hero is the fixture humanoid rigged at its unit size, built once.
func hero(t *testing.T) *rig2d.Rig {
	t.Helper()
	heroOnce.Do(func() { heroRig, _, heroErr = rig2danimtest.Rig(1) })
	if heroErr != nil {
		t.Fatal(heroErr)
	}
	return heroRig
}

// heroClips keys every clip on a copy of the hero.
func heroClips(t *testing.T, o Options) (*rig2d.Rig, *Roles, map[string]Report) {
	t.Helper()
	base := hero(t)
	r := *base
	r.Animations = nil
	roles := Infer(r.Bones, nil)
	reps := map[string]Report{}
	for _, kind := range Kinds {
		a, rep, err := Generate(r.Bones, roles, kind, o)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if len(a.Keys) != len(a.Times) || a.Times[0] != 0 || a.Times[len(a.Times)-1] != a.Duration || rep.Frames != len(a.Times) || a.Loop != Loops(kind) {
			t.Fatalf("%s: %d keys at %d times over %v", kind, len(a.Keys), len(a.Times), a.Duration)
		}
		r.Animations = append(r.Animations, *a)
		reps[kind] = rep
	}
	return &r, roles, reps
}

func anim(r *rig2d.Rig, name string) *rig2d.Animation {
	for i := range r.Animations {
		if r.Animations[i].Name == name {
			return &r.Animations[i]
		}
	}
	return nil
}

// TestHeroRoles infers every role of the fixture from its names.
func TestHeroRoles(t *testing.T) {
	r := Infer(hero(t).Bones, nil)
	m := r.Map()
	for bone, want := range map[string]string{"hips": "hips", "spine": "spine", "neck": "neck", "head": "head", "upper_arm.L": "upper_arm_l", "forearm.R": "lower_arm_r", "hand.L": "hand_l", "thigh.L": "upper_leg_l", "shin.R": "lower_leg_r", "foot.L": "foot_l", "hair2": "hair", "cape1": "cape"} {
		if m[bone] != want {
			t.Errorf("%s is %q, want %q", bone, m[bone], want)
		}
	}
	if len(r.Chains) != 2 || len(r.Chains[0].Bones) != 3 || len(r.Chains[1].Bones) != 2 {
		t.Fatalf("chains %+v", r.Chains)
	}
}

// mirrored is the hero's skeleton drawn facing left.
func mirrored(r *rig2d.Rig) *rig2d.Rig {
	m := &rig2d.Rig{Width: r.Width, Height: r.Height, Bones: append([]rig2d.Bone(nil), r.Bones...)}
	for i, b := range m.Bones {
		m.Bones[i].Head[0], m.Bones[i].Tail[0] = float64(r.Width)-b.Head[0], float64(r.Width)-b.Tail[0]
	}
	return m
}

// TestCycleContacts holds each planted foot of a walk and a run on the ground, for a character drawn facing right and one drawn facing left: its heel, then its toe as it rolls off, stays at its setup height and moves back at exactly the ground speed while it is down.
func TestCycleContacts(t *testing.T) {
	for _, facing := range []string{"right", "left"} {
		o := DefaultOptions()
		o.Facing = facing
		r := hero(t)
		if facing == "left" {
			r = mirrored(r)
		}
		roles := Infer(r.Bones, nil)
		reps := map[string]Report{}
		r = &rig2d.Rig{Bones: r.Bones}
		for _, kind := range []string{Walk, Run} {
			a, rep, err := Generate(r.Bones, roles, kind, o)
			if err != nil {
				t.Fatal(err)
			}
			r.Animations = append(r.Animations, *a)
			reps[kind] = rep
		}
		g := newGen(r.Bones, roles, o)
		for _, kind := range []string{Walk, Run} {
			c, err := g.cycle(kind)
			if err != nil {
				t.Fatal(err)
			}
			a, rep := anim(r, kind), reps[kind]
			if rep.GroundSpeed <= 0 || rep.Stride <= 0 || rep.PlantError > 0.05 {
				t.Fatalf("%s: report %+v", kind, rep)
			}
			if len(rep.Events) != 2 || rep.Events[0].Name != "footstep" || rep.Events[0].Payload != "left" || rep.Events[1].Payload != "right" {
				t.Fatalf("%s: events %+v", kind, rep.Events)
			}
			v := g.f * rep.GroundSpeed
			for s, l := range g.legs {
				var start rig2d.Vec
				prev := -1
				down, swung := 0, 0
				for k, tm := range a.Times {
					ft := c.at(tm).feet[s]
					w := rig2d.Pose(r.Bones, a.Keys[k])
					got := g.contact(w, l, ft.toe)
					if !ft.down {
						prev = -1
						swung++
						if ground := l.ankle[1]; w[l.Lower].Apply(l.ankleLocal)[1] > ground+0.05 {
							t.Errorf("%s %s leg %d: swinging ankle below the ground at %v", kind, facing, s, tm)
						}
						continue
					}
					down++
					rest := l.ankle
					if ft.toe {
						rest = l.toe
					}
					if math.Abs(got[1]-rest[1]) > 0.05 {
						t.Errorf("%s %s leg %d at %v: contact %v pixels off the ground", kind, facing, s, tm, got[1]-rest[1])
					}
					// Rolling onto the toe changes the contact point; each stays put against the moving ground.
					key := 0
					if ft.toe {
						key = 1
					}
					moved := rig2d.Vec{got[0] + v*tm, got[1]}
					if prev != key {
						start, prev = moved, key
						continue
					}
					if d := math.Abs(moved[0] - start[0]); d > 0.05 {
						t.Errorf("%s %s leg %d at %v: planted contact slides %v pixels", kind, facing, s, tm, d)
					}
				}
				if down == 0 || swung == 0 {
					t.Errorf("%s leg %d: %d frames down, %d swinging", kind, s, down, swung)
				}
			}
		}
	}
}

// TestLoopsClose ends every loop on its first pose, and steps across the seam no further than between any two other frames.
func TestLoopsClose(t *testing.T) {
	r, _, _ := heroClips(t, DefaultOptions())
	for _, kind := range []string{Idle, Walk, Run} {
		a := anim(r, kind)
		first, last := a.Keys[0], a.Keys[len(a.Keys)-1]
		for b := range first {
			if first[b] != last[b] {
				t.Fatalf("%s: bone %s ends at %+v, starts at %+v", kind, r.Bones[b].Name, last[b], first[b])
			}
		}
		step := func(x, y []rig2d.Offset) float64 {
			d := 0.0
			for b := range x {
				d = max(d, math.Abs(wrap(x[b].Rotation-y[b].Rotation)), math.Abs(x[b].X-y[b].X)/10, math.Abs(x[b].Y-y[b].Y)/10)
			}
			return d
		}
		biggest := 0.0
		for k := 1; k+1 < len(a.Keys); k++ {
			biggest = max(biggest, step(a.Keys[k-1], a.Keys[k]))
		}
		if seam := step(a.Keys[len(a.Keys)-2], last); seam > 1.5*biggest+1e-9 {
			t.Errorf("%s: steps %v across the seam, at most %v elsewhere", kind, seam, biggest)
		}
	}
}

// TestJumpPhases crouches with the feet down, leaves the ground at takeoff, clears it in the air and lands back on it, squashing in the crouch and the landing and stretching at takeoff.
func TestJumpPhases(t *testing.T) {
	r, roles, reps := heroClips(t, DefaultOptions())
	a, rep := anim(r, Jump), reps[Jump]
	want := []string{"anticipation", "takeoff", "airborne", "land"}
	if len(rep.Phases) != len(want) {
		t.Fatalf("phases %+v", rep.Phases)
	}
	for i, p := range rep.Phases {
		if p.Name != want[i] || p.End <= p.Start || (i > 0 && p.Start != rep.Phases[i-1].End) {
			t.Fatalf("phases %+v", rep.Phases)
		}
	}
	air := rep.Phases[2]
	if len(rep.Events) != 2 || rep.Events[0].Name != "takeoff" || rep.Events[0].Time != air.Start || rep.Events[1].Name != "land" || rep.Events[1].Time != air.End {
		t.Fatalf("events %+v, airborne %+v", rep.Events, air)
	}
	hips := r.Bones[roles.Hips].Head
	g := newGen(r.Bones, roles, DefaultOptions())
	lowest, highest, clear := 0.0, 0.0, math.Inf(1)
	squash, stretch := 1.0, 1.0
	for k, tm := range a.Times {
		w := rig2d.Pose(r.Bones, a.Keys[k])
		dy := w[roles.Hips].Y - hips[1]
		sq := a.Keys[k][roles.Spine[0]].ScaleX
		ankle := math.Inf(1)
		for _, l := range g.legs {
			ankle = min(ankle, l.ankle[1]-w[l.Lower].Apply(l.ankleLocal)[1])
		}
		switch {
		case tm <= rep.Phases[0].End+1e-6:
			lowest = max(lowest, dy)
			squash = min(squash, sq)
			if ankle < -0.05 || ankle > 0.05 {
				t.Errorf("anticipation at %v: ankle %v off the ground", tm, ankle)
			}
		case tm <= air.Start+1e-6:
			stretch = max(stretch, sq)
		case tm > air.Start+0.1 && tm < air.End-0.1:
			highest = min(highest, dy)
			clear = min(clear, ankle)
		case tm >= air.End-1e-6:
			if ankle < -0.05 || ankle > 0.05 {
				t.Errorf("landing at %v: ankle %v off the ground", tm, ankle)
			}
		}
	}
	if lowest < 0.1*g.S || highest > -0.3*g.S || clear < 0.1*g.S || squash > 0.95 || stretch < 1.05 {
		t.Fatalf("crouch %v, top %v, feet clear by %v, squash %v, stretch %v (leg %v)", lowest, highest, clear, squash, stretch, g.S)
	}
	last := a.Keys[len(a.Keys)-1]
	for b, o := range last {
		if roles.Of[b] == "" || roles.Of[b] == rig2d.RoleHair || roles.Of[b] == rig2d.RoleCape {
			continue
		}
		if math.Abs(o.Rotation) > 1e-3 || math.Abs(o.X) > 1e-3 || math.Abs(o.Y) > 1e-3 {
			t.Errorf("jump ends with %s at %+v", r.Bones[b].Name, o)
		}
	}
}

// TestOneShotEvents marks the attack's hit mid-swing, the hit reaction's at its start and the death's fall when it lands.
func TestOneShotEvents(t *testing.T) {
	_, _, reps := heroClips(t, DefaultOptions())
	at := reps[Attack]
	strike := at.Phases[1]
	if len(at.Events) != 1 || at.Events[0].Name != "hit" || at.Events[0].Time <= strike.Start || at.Events[0].Time >= strike.End {
		t.Errorf("attack events %+v phases %+v", at.Events, at.Phases)
	}
	if h := reps[Hit]; len(h.Events) != 1 || h.Events[0] != (rig2d.Event{Time: 0, Name: "hit"}) {
		t.Errorf("hit events %+v", h.Events)
	}
	d := reps[Death]
	if len(d.Events) != 2 || d.Events[1].Name != "fall" || d.Events[1].Time != d.Phases[3].Start {
		t.Errorf("death events %+v phases %+v", d.Events, d.Phases)
	}
}

// TestSpringLag trails a chain behind its parent: with the head nodding back and forth, each hair bone's swing follows the head's, and the further down the chain the later.
func TestSpringLag(t *testing.T) {
	r := hero(t)
	roles := Infer(r.Bones, nil)
	o := DefaultOptions()
	g := newGen(r.Bones, roles, o)
	const n = 45
	times := make([]float64, n+1)
	keys := make([][]rig2d.Offset, n+1)
	for kk := range keys {
		times[kk] = float64(kk) / 30
		keys[kk] = make([]rig2d.Offset, len(r.Bones))
		for b := range keys[kk] {
			keys[kk][b] = rig2d.NoOffset
		}
		keys[kk][roles.Head].Rotation = 0.3 * math.Sin(2*math.Pi*float64(kk%n)/n)
	}
	var hair Chain
	for _, c := range roles.Chains {
		if c.Role == rig2d.RoleHair {
			hair = c
		}
	}
	g.spring(keys, times, true, hair)
	angle := func(b int) []float64 {
		out := make([]float64, n)
		for kk := range n {
			out[kk] = rig2d.Pose(r.Bones, keys[kk])[b].Rotation
		}
		return out
	}
	// lag is how many frames behind the head's turn a bone's turn best matches it, round the cycle.
	head := angle(roles.Head)
	lag := func(b int) int {
		x := angle(b)
		best, bc := 0, math.Inf(-1)
		for d := range n / 2 {
			c := 0.0
			for kk := range n {
				c += (head[kk] - head[0]) * (x[(kk+d)%n] - x[0])
			}
			if c > bc {
				best, bc = d, c
			}
		}
		return best
	}
	prev := 0
	for _, b := range hair.Bones {
		l := lag(b)
		if l <= prev {
			t.Errorf("%s lags the head by %d frames, the bone above it by %d", r.Bones[b].Name, l, prev)
		}
		prev = l
	}
	if keys[0][hair.Bones[0]] != keys[n][hair.Bones[0]] {
		t.Errorf("the loop's hair does not close: %+v, %+v", keys[0][hair.Bones[0]], keys[n][hair.Bones[0]])
	}
	// In the clips the chains swing too.
	cl, _, _ := heroClips(t, o)
	for _, kind := range []string{Walk, Hit} {
		for _, c := range roles.Chains {
			if moved := maxAbs(anim(cl, kind), c.Bones[len(c.Bones)-1]); moved < 0.01 {
				t.Errorf("%s: %s tip turns at most %v from its parent", kind, c.Role, moved)
			}
		}
	}
}

func maxAbs(a *rig2d.Animation, b int) float64 {
	m := 0.0
	for _, k := range a.Keys {
		m = max(m, math.Abs(k[b].Rotation))
	}
	return m
}

// TestNSGoSkelClips plays the clips through NSGo Game's own loader and runtime: every bone's world transform at each key is the one Pose computes.
func TestNSGoSkelClips(t *testing.T) {
	r, _, _ := heroClips(t, DefaultOptions())
	data, err := r.NSGoSkel()
	if err != nil {
		t.Fatal(err)
	}
	sd, err := skeletal.Load(data)
	if err != nil {
		t.Fatalf("skeletal.Load: %v", err)
	}
	if len(sd.Animations) != len(Kinds) || !sd.Animations[Walk].Loop || sd.Animations[Jump].Loop || len(sd.Animations[Jump].Events) != 2 || sd.Animations[Jump].Events[1].Name != "land" {
		t.Fatalf("animations %+v", sd.Animations)
	}
	o := r.Origin()
	for _, kind := range []string{Walk, Jump, Death} {
		a := anim(r, kind)
		sk := skeletal.NewSkeleton(sd, nil)
		if err := sk.Play(kind, a.Loop); err != nil {
			t.Fatal(err)
		}
		elapsed := 0.0
		for k := 0; k+1 < len(a.Times); k += 3 {
			sk.Update(time.Duration(math.Round((a.Times[k] - elapsed) * float64(time.Second))))
			elapsed = a.Times[k]
			sk.UpdateWorldTransforms()
			want := rig2d.Pose(r.Bones, a.Keys[k])
			for b, bone := range r.Bones {
				got, ok := sk.WorldBone(bone.Name)
				if !ok {
					t.Fatalf("no bone %s", bone.Name)
				}
				if math.Hypot(float64(got.X)+o[0]-want[b].X, float64(got.Y)+o[1]-want[b].Y) > 0.02 || math.Abs(wrap(float64(got.Rotation)-want[b].Rotation)) > 1e-3 {
					t.Fatalf("%s at %v: %s at (%v, %v) turned %v, want (%v, %v) turned %v", kind, a.Times[k], bone.Name, float64(got.X)+o[0], float64(got.Y)+o[1], got.Rotation, want[b].X, want[b].Y, want[b].Rotation)
				}
			}
		}
	}
}

// TestSpineJSONClips writes each clip as a Spine 4 animation with its events declared, and a Spine runtime's composition of the legs' setup pose and keys puts every foot where Pose does.
func TestSpineJSONClips(t *testing.T) {
	r, roles, _ := heroClips(t, DefaultOptions())
	data, err := r.SpineJSON()
	if err != nil {
		t.Fatal(err)
	}
	type key struct{ Time, Value, X, Y float64 }
	var doc struct {
		Bones []struct {
			Name, Parent   string
			X, Y, Rotation float64
			Length         float64
		}
		Events     map[string]json.RawMessage
		Animations map[string]struct {
			Bones  map[string]struct{ Rotate, Translate, Scale []key }
			Events []struct {
				Time   float64
				Name   string
				String string
			}
		}
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"footstep", "takeoff", "land", "hit", "fall"} {
		if _, ok := doc.Events[e]; !ok {
			t.Errorf("event %s not declared: %v", e, doc.Events)
		}
	}
	walk := doc.Animations[Walk]
	if len(doc.Animations) != len(Kinds) || len(walk.Events) != 2 || walk.Events[1].String != "right" {
		t.Fatalf("animations %d, walk events %+v", len(doc.Animations), walk.Events)
	}
	a := anim(r, Walk)
	o := r.Origin()
	type xf struct{ a, b, c, d, x, y float64 }
	for k := range a.Times {
		world := make([]xf, len(doc.Bones))
		for i, b := range doc.Bones {
			tl := walk.Bones[b.Name]
			x, y, rot := b.X, b.Y, b.Rotation
			if len(tl.Translate) > 0 {
				x += tl.Translate[k].X
				y += tl.Translate[k].Y
			}
			if len(tl.Rotate) > 0 {
				rot += tl.Rotate[k].Value
			}
			s, c := math.Sincos(rot * math.Pi / 180)
			l := xf{c, s, -s, c, x, y}
			if i == 0 {
				world[i] = l
				continue
			}
			p := -1
			for j := range i {
				if doc.Bones[j].Name == b.Parent {
					p = j
				}
			}
			pw := world[p]
			world[i] = xf{pw.a*l.a + pw.c*l.b, pw.b*l.a + pw.d*l.b, pw.a*l.c + pw.c*l.d, pw.b*l.c + pw.d*l.d, pw.a*l.x + pw.c*l.y + pw.x, pw.b*l.x + pw.d*l.y + pw.y}
		}
		want := rig2d.Pose(r.Bones, a.Keys[k])
		for _, l := range roles.Legs {
			for _, b := range []int{l.Upper, l.Lower, l.End} {
				if got := world[b]; math.Hypot(o[0]+got.x-want[b].X, o[1]-got.y-want[b].Y) > 0.02 {
					t.Fatalf("walk at %v: Spine puts %s at (%v, %v), want (%v, %v)", a.Times[k], r.Bones[b].Name, o[0]+got.x, o[1]-got.y, want[b].X, want[b].Y)
				}
			}
		}
	}
}

// TestDeterministic keys the same clips twice and writes the same files.
func TestDeterministic(t *testing.T) {
	a, _, _ := heroClips(t, DefaultOptions())
	b, _, _ := heroClips(t, DefaultOptions())
	for _, f := range []func(*rig2d.Rig) ([]byte, error){(*rig2d.Rig).SpineJSON, (*rig2d.Rig).NSGoSkel} {
		x, err := f(a)
		if err != nil {
			t.Fatal(err)
		}
		y, err := f(b)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(x, y) {
			t.Fatal("two runs wrote different files")
		}
	}
}

// TestCycleShape holds a walk and a run to the 2D gait's own stride, contact, pace, arm swing and lean, whatever the 3D gait's defaults are.
func TestCycleShape(t *testing.T) {
	r := hero(t)
	roles := Infer(r.Bones, nil)
	g := newGen(r.Bones, roles, DefaultOptions())
	for _, want := range []struct {
		kind string
		// stride is in leg lengths, duty the share of the cycle a foot is down, and arm and lean are in degrees.
		stride, duty, cadence, arm, lean float64
	}{{Walk, 1.105, 0.6, 110, 27, 3.9}, {Run, 1.615, 0.38, 165, 48, 13}} {
		_, rep, err := Generate(r.Bones, roles, want.kind, DefaultOptions())
		if err != nil {
			t.Fatal(err)
		}
		c, err := g.cycle(want.kind)
		if err != nil {
			t.Fatal(err)
		}
		const n = 2000
		down, arm, lean := 0, 0.0, 0.0
		for i := range n {
			p := c.at(c.duration * float64(i) / n)
			if p.feet[0].down {
				down++
			}
			arm = max(arm, p.arms[0].swing)
			lean += p.lean / n
		}
		if got := rep.Stride / rep.LegLength; math.Abs(got-want.stride) > 0.002 {
			t.Errorf("%s: a stride of %.4f leg lengths, want %.4f", want.kind, got, want.stride)
		}
		if got := float64(down) / n; math.Abs(got-want.duty) > 0.002 {
			t.Errorf("%s: a foot is down for %.3f of the cycle, want %.3f", want.kind, got, want.duty)
		}
		if math.Abs(rep.Cadence-want.cadence) > 6 {
			t.Errorf("%s: %.1f steps a minute, want about %g", want.kind, rep.Cadence, want.cadence)
		}
		if a, l := arm*180/math.Pi, lean*180/math.Pi; math.Abs(a-want.arm) > 0.1 || math.Abs(l-want.lean) > 0.1 {
			t.Errorf("%s: the arms swing %.2f degrees and the body leans %.2f, want %g and %g", want.kind, a, l, want.arm, want.lean)
		}
	}
}

// TestOptions scales a walk's stride and speed and refuses bad options and rigs without legs.
func TestOptions(t *testing.T) {
	r := hero(t)
	roles := Infer(r.Bones, nil)
	o := DefaultOptions()
	_, base, err := Generate(r.Bones, roles, Walk, o)
	if err != nil {
		t.Fatal(err)
	}
	o.Speed, o.Stride = 2, base.Stride*0.8
	_, fast, err := Generate(r.Bones, roles, Walk, o)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(fast.Stride-0.8*base.Stride) > 1e-3 || fast.Duration > 0.6*base.Duration || fast.GroundSpeed <= base.GroundSpeed {
		t.Fatalf("base %+v fast %+v", base, fast)
	}
	o = DefaultOptions()
	o.Stride = 10 * base.Stride
	if _, _, err := Generate(r.Bones, roles, Walk, o); err == nil {
		t.Fatal("a stride past the legs' reach was accepted")
	}
	for _, bad := range []Options{{FPS: 0, Facing: "right", Speed: 1}, {FPS: 30, Facing: "up", Speed: 1}, {FPS: 30, Facing: "left", Speed: 0}, {FPS: 30, Facing: "left", Speed: 1, Exaggeration: 4}} {
		if bad.Validate() == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	arms := Infer(r.Bones[:4], nil)
	if _, _, err := Generate(r.Bones[:4], arms, Walk, DefaultOptions()); err == nil {
		t.Fatal("a walk without legs was keyed")
	}
	if _, _, err := Generate(r.Bones[:4], arms, Idle, DefaultOptions()); err != nil {
		t.Fatalf("idle without legs: %v", err)
	}
}

// TestSheetGolden renders the walk's contact, passing and opposite contact frames, shrunk three times, against a tolerant golden.
func TestSheetGolden(t *testing.T) {
	r, _, _ := heroClips(t, DefaultOptions())
	a := anim(r, Walk)
	world := r.World(a)
	box := r.Bounds(world)
	n := len(a.Keys) - 1
	frames := []int{0, n / 4, n / 2}
	const shrink = 3
	cw, ch := (box.Dx()+shrink-1)/shrink, (box.Dy()+shrink-1)/shrink
	out := image.NewNRGBA(image.Rect(0, 0, cw*len(frames), ch))
	for i, k := range frames {
		img := r.Render(world[k], box, 1)
		for y := range ch {
			for x := range cw {
				var s [4]float64
				for dy := range shrink {
					for dx := range shrink {
						c := img.NRGBAAt(x*shrink+dx, y*shrink+dy)
						al := float64(c.A)
						s[0] += float64(c.R) * al
						s[1] += float64(c.G) * al
						s[2] += float64(c.B) * al
						s[3] += al
					}
				}
				if s[3] > 0 {
					out.SetNRGBA(i*cw+x, y, color.NRGBA{uint8(math.Round(s[0] / s[3])), uint8(math.Round(s[1] / s[3])), uint8(math.Round(s[2] / s[3])), uint8(math.Round(s[3] / shrink / shrink))})
				}
			}
		}
	}
	if out.Rect.Dx() > 64 || out.Rect.Dy() > 36 {
		t.Fatalf("golden is %v, over 64x36", out.Rect.Size())
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "walk.png"), out, gametest.GoldenTolerance{Channel: 8, MaxRatio: 0.02})
}
