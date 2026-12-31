package animbvh

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Weapon kinds an attack holds.
const (
	WeaponOneHand = "one-hand"
	WeaponTwoHand = "two-hand"
	WeaponSpear   = "spear"
	WeaponDagger  = "dagger"
	WeaponUnarmed = "unarmed"
)

// StrikeWeapons are the -weapon values: auto takes what the hand holds.
var StrikeWeapons = []string{"auto", WeaponOneHand, WeaponTwoHand, WeaponSpear, WeaponDagger, WeaponUnarmed}

// strikeRig is what newStrike needs of the rig.
type strikeRig struct {
	rp   *animclipedit.RigPose
	arms []animcore.GaitArm
	legs [2]animcore.GaitLeg
}

// heldWeapon is what a hand strikes with, in the hand joint's own frame but for its scale: a blade from grip along blade for length metres, and back metres of handle or shaft the other way. along is the way the hand itself points from the wrist, and offBlade the way a grip through the other hand runs, at offGrip from its joint. edge is the way a flat blade is wide, zero for a round one.
type heldWeapon struct {
	kind, name             string
	grip, blade, along     math3d.Vec3
	offBlade, offAlong     math3d.Vec3
	offGrip                math3d.Vec3
	edge                   math3d.Vec3
	length, back, halfWide float64
}

// unscaled is joint frame t in metres, whatever the armature above it is scaled by: a weapon is measured and swung at the size it is seen.
func unscaled(t math3d.Transform) math3d.Transform {
	t.Scale = math3d.Vec3{X: 1, Y: 1, Z: 1}
	return t
}

// handAlong is the way arm's hand points from its wrist at rest, in the hand joint's frame: on from the forearm.
func handAlong(rp *animclipedit.RigPose, arm animcore.GaitArm) math3d.Vec3 {
	d := rp.RestG[arm.Hand].Pos.Sub(rp.RestG[arm.Lower].Pos)
	return rp.RestG[arm.Hand].Rot.Inverse().RotateVec3(d).Norm()
}

// findHeldWeapon finds the weapon in arm's hand: the longest thing hanging from the hand joint without a skin, or skinned to that joint alone, that is long and narrow, nil when the hand holds nothing or something broad, such as a shield.
func findHeldWeapon(doc *gltf.Document, rp *animclipedit.RigPose, arm animcore.GaitArm) *heldWeapon {
	if arm.Lower < 0 || arm.Hand < 0 || arm.Length <= 0 {
		return nil
	}
	inv := unscaled(rp.RestG[arm.Hand]).Inverse()
	type thing struct {
		name string
		grip math3d.Vec3
		pts  []math3d.Vec3
		// held says a socket_grip node marks it as something to hold.
		held bool
	}
	var things []thing
	index := map[int]int{}
	// under returns the child of the hand joint that ni hangs from, -1 when it hangs elsewhere.
	under := func(ni int) int {
		for p := ni; p >= 0; p = doc.Nodes[p].Parent {
			if doc.Nodes[p].Parent == arm.Hand {
				return p
			}
		}
		return -1
	}
	for ni := range doc.Nodes {
		n := &doc.Nodes[ni]
		if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) {
			continue
		}
		if n.Skin < 0 {
			root := under(ni)
			if root < 0 {
				continue
			}
			i, ok := index[root]
			if !ok {
				i = len(things)
				index[root] = i
				things = append(things, thing{name: doc.Nodes[root].Name, grip: inv.TransformPoint(n.WorldMatrix.TransformPoint(math3d.Vec3{}))})
			}
			for _, pr := range doc.Meshes[n.Mesh].Primitives {
				for _, p := range pr.Positions {
					things[i].pts = append(things[i].pts, inv.TransformPoint(n.WorldMatrix.TransformPoint(p)))
				}
			}
			continue
		}
		if n.Skin >= len(doc.Skins) {
			continue
		}
		sk := &doc.Skins[n.Skin]
		for _, pr := range doc.Meshes[n.Mesh].Primitives {
			if len(pr.Joints0) != len(pr.Positions) || len(pr.Weights0) != len(pr.Positions) || len(pr.Positions) == 0 {
				continue
			}
			th := thing{name: n.Name}
			for v, p := range pr.Positions {
				js, ws := pr.Joints0[v], pr.Weights0[v]
				w := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
				own := float32(0)
				j := -1
				for k := range 4 {
					if w[k] > 0 && int(js[k]) < len(sk.Joints) {
						if at := sk.Joints[js[k]]; at == arm.Hand || under(at) >= 0 {
							own += w[k]
							j = int(js[k])
						}
					}
				}
				if own < 0.95 || j < 0 || j >= len(sk.InverseBindMatrices) {
					th.pts = nil
					break
				}
				th.pts = append(th.pts, inv.TransformPoint(doc.Nodes[sk.Joints[j]].WorldMatrix.Mul(sk.InverseBindMatrices[j]).TransformPoint(p)))
			}
			if th.pts != nil {
				things = append(things, th)
			}
		}
	}
	for ni := range doc.Nodes {
		if doc.Nodes[ni].Name == GripSocket {
			if i, ok := index[under(ni)]; ok {
				things[i].grip, things[i].held = inv.TransformPoint(doc.Nodes[ni].WorldMatrix.TransformPoint(math3d.Vec3{})), true
			}
		}
	}
	var best *heldWeapon
	along := handAlong(rp, arm)
	for _, th := range things {
		if !th.held && isHand(th.pts, along, arm.Length) {
			continue
		}
		if w := bladeOf(th.pts, th.grip, along, arm.Length); w != nil && (best == nil || w.length > best.length) {
			w.name = th.name
			best = w
		}
	}
	return best
}

// isHand reports whether pts, a thing moving with a hand whose joint is at the origin, is the hand itself, a glove or a robot's claw: no longer than a dagger, it carries on from the wrist the way the hand points. A weapon starts in the palm, and crosses it.
func isHand(pts []math3d.Vec3, along math3d.Vec3, reach float64) bool {
	start, far := math.Inf(1), 0.0
	var tip math3d.Vec3
	for _, p := range pts {
		start = min(start, float64(p.Dot(along)))
		if d := float64(p.Len()); d > far {
			far, tip = d, p
		}
	}
	return start < 0.08*reach && far < daggerReach*reach && float64(tip.Dot(along)) > 0.7*far
}

// twoHandGrip is how far, in arm lengths, a grip runs on behind the middle of the hand that holds it when it has room for another.
const twoHandGrip = 0.33

// daggerReach is the length, in arm lengths, under which a blade is a dagger.
const daggerReach = 0.75

// bladeOf measures pts, a thing in a hand whose joint is at the origin, as a blade from its grip, nil when it is too short or too broad for one. reach is the arm's length.
func bladeOf(pts []math3d.Vec3, grip, along math3d.Vec3, reach float64) *heldWeapon {
	if len(pts) < 3 {
		return nil
	}
	if float64(grip.Len()) > 0.5*reach {
		// Placed from an origin of its own, such as a skinned blade: it is held where it passes the middle of the hand.
		mid := along.Scale(float32(0.12 * reach))
		near := math.Inf(1)
		for _, p := range pts {
			if d := float64(p.Sub(mid).Len()); d < near {
				near, grip = d, p
			}
		}
		if near > 0.4*reach {
			return nil
		}
	}
	far := 0.0
	var tip math3d.Vec3
	for _, p := range pts {
		if d := float64(p.Sub(grip).Len()); d > far {
			far, tip = d, p
		}
	}
	if far < 0.3*reach {
		return nil
	}
	dir := tip.Sub(grip).Norm()
	w := &heldWeapon{grip: grip, along: along}
	for range 2 {
		// The tip is the middle of what lies at the far end, so an axe or a wide point does not pull the blade off its line.
		var sum math3d.Vec3
		count := 0
		for _, p := range pts {
			if d := float64(p.Sub(grip).Dot(dir)); d > 0.93*far {
				sum = sum.Add(p.Sub(grip))
				count++
			}
		}
		if count > 0 {
			dir = sum.Norm()
		}
	}
	w.blade = dir
	from := math.Inf(1)
	for _, p := range pts {
		v := p.Sub(grip)
		d := float64(v.Dot(dir))
		from = min(from, d)
		w.length, w.back = max(w.length, d), max(w.back, -d)
		w.halfWide = max(w.halfWide, float64(v.Sub(dir.Scale(float32(d))).Len()))
	}
	// A finger's tip lies far from the wrist, but the finger is no longer for it.
	if w.length-from < 0.3*reach || w.halfWide > 0.42*(w.length+w.back) {
		return nil
	}
	w.edge = edgeOf(pts, grip, dir, w.length)
	switch {
	case w.length+w.back < daggerReach*reach:
		w.kind = WeaponDagger
	case w.back > 0.4*w.length && w.length+w.back > 1.6*reach:
		w.kind = WeaponSpear
	case w.length > 2*reach && (w.back > twoHandGrip*reach || w.back < 0.12*reach || w.length > 2.6*reach):
		// A long sword whose grip ends behind the first hand has no room for a second.
		w.kind = WeaponTwoHand
	default:
		w.kind = WeaponOneHand
	}
	return w
}

// edgeOf is the way the outer part of a blade along dir from grip is wide, zero when it is about as thick.
func edgeOf(pts []math3d.Vec3, grip, dir math3d.Vec3, length float64) math3d.Vec3 {
	x := dir.Cross(math3d.Vec3{X: 1})
	if x.Len() < 0.1 {
		x = dir.Cross(math3d.Vec3{Y: 1})
	}
	x = x.Norm()
	y := dir.Cross(x)
	var xx, yy, xy float64
	for _, p := range pts {
		v := p.Sub(grip)
		if float64(v.Dot(dir)) < 0.35*length {
			continue
		}
		a, b := float64(v.Dot(x)), float64(v.Dot(y))
		xx, yy, xy = xx+a*a, yy+b*b, xy+a*b
	}
	mean, diff := (xx+yy)/2, math.Hypot((xx-yy)/2, xy)
	if mean-diff > 0.4*(mean+diff) {
		return math3d.Vec3{}
	}
	s, c := math.Sincos(0.5 * math.Atan2(2*xy, xx-yy))
	return x.Scale(float32(c)).Add(y.Scale(float32(s)))
}

// edgeOff is the turn about blade, within a quarter turn either way, that brings the edge of a weapon whose hand is turned q onto the way cut runs, 0 for a round weapon or a thrust along it.
func (w *heldWeapon) edgeOff(q math3d.Quat, blade, cut math3d.Vec3) float64 {
	if w.edge.Len() < 0.5 {
		return 0
	}
	e := q.RotateVec3(w.edge)
	e = e.Sub(blade.Scale(e.Dot(blade)))
	c := cut.Sub(blade.Scale(cut.Dot(blade)))
	if e.Len() < 1e-4 || c.Len() < 0.35*cut.Len() || c.Len() < 1e-4 {
		// The point goes in first, whichever way the edge faces.
		return 0
	}
	a := math.Atan2(float64(e.Cross(c).Dot(blade)), float64(e.Dot(c)))
	return a - math.Round(a/math.Pi)*math.Pi
}

// emptyHand is a sword an empty hand would hold, where kiln socket -attach puts one: the clip suits a weapon the game attaches later.
func emptyHand(doc *gltf.Document, rp *animclipedit.RigPose, arm animcore.GaitArm) *heldWeapon {
	const r = 0.012
	var tris [][3][3]float64
	for _, x := range []float64{-r, r} {
		tris = append(tris, [3][3]float64{{x, -0.1, -r}, {x, 0.1, -r}, {x, 0, r}})
	}
	side := animcore.HandIndex(arm)
	place, _, ok, err := PlaceHeldProp(doc, arm.Hand, side, tris, math3d.Mat4Identity())
	if err != nil || !ok {
		return nil
	}
	inv := unscaled(rp.RestG[arm.Hand]).Inverse()
	q := math3d.Quat{X: float32(place.Rotation[0]), Y: float32(place.Rotation[1]), Z: float32(place.Rotation[2]), W: float32(place.Rotation[3])}
	at := inv.TransformPoint(tvec(place.Translation[0], place.Translation[1], place.Translation[2]))
	return &heldWeapon{kind: WeaponOneHand, grip: at, blade: inv.Rot.Mul(q).RotateVec3(math3d.Vec3{Y: 1}).Norm(), along: handAlong(rp, arm), length: 1.5 * arm.Length, back: 0.2 * arm.Length}
}

// ends are the blade's ends in the pose gl.
func (w *heldWeapon) ends(gl []math3d.Transform, arm animcore.GaitArm) (base, tip math3d.Vec3) {
	h := unscaled(gl[arm.Hand])
	return h.TransformPoint(w.grip), h.TransformPoint(w.grip.Add(w.blade.Scale(float32(w.length))))
}

// wristBend is how close, in radians, a blade may come to the line of the forearm: a grip crosses the palm, so it takes a bent wrist to point one along the arm.
const wristBend = 26 * math.Pi / 180

// hold is the turn of arm's hand with its blade along blade, the hand carrying on from the forearm as nearly as the grip lets it, so the wrist bends least and the edge on the knuckles' side leads the cut.
func (w *heldWeapon) hold(rp *animclipedit.RigPose, gl []math3d.Transform, arm animcore.GaitArm, blade math3d.Vec3) math3d.Quat {
	return turnHand(gl, arm, w.blade, w.along, blade)
}

// across is the turn of the other hand, o, on the same grip.
func (w *heldWeapon) across(rp *animclipedit.RigPose, gl []math3d.Transform, o animcore.GaitArm, blade math3d.Vec3) math3d.Quat {
	return turnHand(gl, o, w.offBlade, w.offAlong, blade)
}

func turnHand(gl []math3d.Transform, arm animcore.GaitArm, local, along, blade math3d.Vec3) math3d.Quat {
	fore := gl[arm.Hand].Pos.Sub(gl[arm.Lower].Pos).Norm()
	if c := float64(fore.Dot(blade)); c > math.Cos(wristBend) {
		// Tip the blade the way it leans off the forearm's line, and over the top of it where it crosses, so it swings past the line instead of jumping it.
		side := blade.Sub(fore.Scale(float32(c)))
		up := math3d.Vec3{Y: 1}.Sub(fore.Scale(fore.Y))
		if up.Len() < 1e-3 {
			up = math3d.Vec3{Z: 1}
		}
		lean := float64(side.Len()) / math.Sin(wristBend)
		side = side.Norm().Scale(float32(lean)).Add(up.Norm().Scale(float32(1 - lean)))
		blade = fore.Scale(float32(math.Cos(wristBend))).Add(side.Norm().Scale(float32(math.Sin(wristBend))))
	}
	q := animcore.QuatFromTo(local, blade)
	a := q.RotateVec3(along)
	a = a.Sub(blade.Scale(a.Dot(blade)))
	b := fore.Sub(blade.Scale(fore.Dot(blade)))
	if a.Len() < 1e-4 || b.Len() < 1e-4 {
		return q
	}
	a, b = a.Norm(), b.Norm()
	roll := math.Atan2(float64(a.Cross(b).Dot(blade)), float64(a.Dot(b)))
	return math3d.QuatFromAxisAngle(blade, float32(roll)).Mul(q).Norm()
}

// rollArm spreads the hand's turn about its forearm up the arm, a third of it to the elbow and a quarter to the shoulder, as an arm rolls along its whole length, so the skin of the wrist is not wrung. mid is the middle of the turns the hand makes, half a circle from which it would jump from one way round to the other: near there the arm above gives its share back.
func rollArm(rp *animclipedit.RigPose, local []math3d.Transform, arm animcore.GaitArm, mid float64) {
	if rp.Parents[arm.Hand] != arm.Lower || rp.Parents[arm.Lower] != arm.Upper || local[arm.Hand].Pos.Len() < 1e-6 || local[arm.Lower].Pos.Len() < 1e-6 {
		return
	}
	axis := local[arm.Hand].Pos.Norm()
	rest := rp.RestG[arm.Lower].Rot.Inverse().Mul(rp.RestG[arm.Hand].Rot)
	d := local[arm.Hand].Rot.Mul(rest.Inverse())
	turn := mid + math.Remainder(2*math.Atan2(float64(d.X*axis.X+d.Y*axis.Y+d.Z*axis.Z), float64(d.W))-mid, 2*math.Pi)
	turn *= 1 - animcore.Smoothstep(5*math.Pi/6, math.Pi, math.Abs(turn-mid))
	// Turning a bone about its own length and its child back leaves the child where it was.
	roll := func(bone, child int, about math3d.Vec3, angle float64) {
		q := math3d.QuatFromAxisAngle(about, float32(angle))
		local[bone].Rot = local[bone].Rot.Mul(q).Norm()
		local[child].Rot = q.Inverse().Mul(local[child].Rot).Norm()
	}
	roll(arm.Lower, arm.Hand, axis, 0.6*turn)
	roll(arm.Upper, arm.Lower, local[arm.Lower].Pos.Norm(), 0.25*turn)
}

// bodyCapsule is a part of the body a blade keeps off: a segment in joint's frame and how far its skin stands off it. head marks the head and the neck.
type bodyCapsule struct {
	joint int
	a, b  math3d.Vec3
	r     float64
	head  bool
}

// bodyCapsules fits a capsule to the rest skin of each part of the body but the striking arm.
func bodyCapsules(doc *gltf.Document, g *gaitPose, arm animcore.GaitArm) []bodyCapsule {
	rp := g.rp
	probes := skinProbes(doc)
	var out []bodyCapsule
	add := func(role, next string) {
		j, ok := g.idx[role]
		if !ok || len(probes[j]) < 4 {
			return
		}
		a := rp.RestG[j].Pos
		var b math3d.Vec3
		if n, ok := g.idx[next]; ok {
			b = rp.RestG[n].Pos
		} else {
			var sum Vec
			for _, p := range probes[j] {
				sum = sum.Add(p)
			}
			sum = sum.Scale(1 / float64(len(probes[j])))
			b = tvec(sum[0], sum[1], sum[2])
			if role == "Head" {
				// The head is a ball about its middle, chin to crown: the mean of its vertices lies up among the eyes and the hair, where most are.
				a = middleOf(probes[j])
				b = a
			}
		}
		inv := rp.RestG[j].Inverse()
		c := bodyCapsule{joint: j, a: inv.TransformPoint(a), b: inv.TransformPoint(b), head: role == "Head" || role == "Neck"}
		var d []float64
		for _, p := range probes[j] {
			d = append(d, segDist(tvec(p[0], p[1], p[2]), a, b))
		}
		c.r = percentile(d, 0.8)
		out = append(out, c)
	}
	add("Hips", "Spine")
	add("Spine", "Chest")
	if g.upperChest >= 0 {
		g.idx["UpperChest"] = g.upperChest
		add("Chest", "UpperChest")
		add("UpperChest", "Neck")
	} else {
		add("Chest", "Neck")
	}
	add("Neck", "Head")
	add("Head", "")
	for _, side := range []string{"Left", "Right"} {
		add(side+"UpperLeg", side+"LowerLeg")
		add(side+"LowerLeg", side+"Foot")
		if (side == "Left") != (arm.Side > 0) {
			add(side+"UpperArm", side+"LowerArm")
		}
	}
	return out
}

// middleOf is the middle of the box round pts but for the few that stick out, such as a horn or a lock of hair.
func middleOf(pts []Vec) math3d.Vec3 {
	var mid [3]float64
	for k := range mid {
		var along []float64
		for _, p := range pts {
			along = append(along, p[k])
		}
		mid[k] = (percentile(along, 0.02) + percentile(along, 0.98)) / 2
	}
	return tvec(mid[0], mid[1], mid[2])
}

func percentile(v []float64, q float64) float64 {
	s := slices.Sorted(slices.Values(v))
	return s[int(q*float64(len(s)-1))]
}

// segDist is the distance from p to the segment a to b.
func segDist(p, a, b math3d.Vec3) float64 {
	_, d := segNear(p, a, b)
	return d
}

func segNear(p, a, b math3d.Vec3) (math3d.Vec3, float64) {
	ab := b.Sub(a)
	t := float32(0)
	if l := ab.LenSq(); l > 1e-12 {
		t = min(1, max(0, p.Sub(a).Dot(ab)/l))
	}
	at := a.Add(ab.Scale(t))
	return at, float64(p.Sub(at).Len())
}

// bladeSamples is how many points of a blade its clearance is measured at, from the guard out.
const bladeSamples = 14

// samplesOf are the points along w its clearance is measured at, in blade lengths from the grip: the blade from the guard out, and on an arm reach metres long the shaft behind the hands, which a spear's body must stay off as much as its point. A handle in two hands, raised beside the head to strike, keeps off it all along.
func (w *heldWeapon) samplesOf(reach float64) []float64 {
	var out []float64
	for n := range bladeSamples {
		out = append(out, 0.15+0.85*float64(n)/(bladeSamples-1))
	}
	behind := 0.25 * reach
	if w.kind == WeaponTwoHand {
		behind = 0
	}
	for d := behind; d < w.back; d += 0.12 * reach {
		out = append(out, -d/w.length)
	}
	if w.back > behind {
		out = append(out, -w.back/w.length)
	}
	return out
}

// bodyGap is the least distance in metres between the blade base to tip and the body's skin in the pose gl, negative inside it.
func (s *strike) bodyGap(gl []math3d.Transform, base, tip math3d.Vec3) float64 {
	gap := math.Inf(1)
	for _, f := range s.samples {
		p := base.Lerp(tip, float32(f))
		for _, c := range s.body {
			gap = min(gap, segDist(p, gl[c.joint].TransformPoint(c.a), gl[c.joint].TransformPoint(c.b))-c.r)
		}
	}
	return gap
}

// clearance finds where the blade base to tip comes nearest the body or the ground in the pose gl: how much farther than it is it must be to clear margin, how far along the blade, and which way is out. A side beside, unless it is 0, is the way out of the head.
func (s *strike) clearance(gl []math3d.Transform, base, tip math3d.Vec3, margin, beside float64) (pen, where float64, way math3d.Vec3, ground bool) {
	for _, f := range s.samples {
		p := base.Lerp(tip, float32(f))
		if d := margin - (float64(p.Y) - s.floor); d > pen {
			pen, where, way, ground = d, f, math3d.Vec3{Y: 1}, true
		}
		for _, c := range s.body {
			at, d := segNear(p, gl[c.joint].TransformPoint(c.a), gl[c.joint].TransformPoint(c.b))
			if d = c.r + margin - d; d > pen {
				out := p.Sub(at)
				// Out of the body is ahead of it, not up through it.
				out.Y *= 0.3
				if out.Len() < 1e-4 {
					out = math3d.Vec3{Z: 1}
				}
				if c.head && beside != 0 {
					out = math3d.Vec3{X: float32(beside), Z: max(0, out.Norm().Z)}
				}
				pen, where, way, ground = d, f, out.Norm(), false
			}
		}
	}
	return pen, where, way, ground
}
