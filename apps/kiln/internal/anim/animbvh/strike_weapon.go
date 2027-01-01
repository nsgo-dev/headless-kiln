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
	// node is what the weapon is: a node with all below it, or primitive prim of node's own mesh when that is not negative.
	node, prim int
}

// carries reports whether primitive prim of the mesh of node ni is the weapon, or all of ni's for a negative prim.
func (w *heldWeapon) carries(doc *gltf.Document, ni, prim int) bool {
	if w.prim >= 0 {
		return ni == w.node && prim == w.prim
	}
	for p := ni; p >= 0; p = doc.Nodes[p].Parent {
		if p == w.node {
			return true
		}
	}
	return false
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
		held       bool
		node, prim int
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
				things = append(things, thing{name: doc.Nodes[root].Name, node: root, prim: -1, grip: inv.TransformPoint(n.WorldMatrix.TransformPoint(math3d.Vec3{}))})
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
		for pi, pr := range doc.Meshes[n.Mesh].Primitives {
			if len(pr.Joints0) != len(pr.Positions) || len(pr.Weights0) != len(pr.Positions) || len(pr.Positions) == 0 {
				continue
			}
			th := thing{name: n.Name, node: ni, prim: pi}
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
			w.name, w.node, w.prim = th.name, th.node, th.prim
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
	fore := gl[arm.Hand].Pos.Sub(gl[arm.Lower].Pos).Norm()
	return turnHand(w.blade, w.along, tipBlade(fore, blade, besideForearm(fore, blade)), fore)
}

// besideForearm is the side of the forearm, which runs along fore, a blade along blade lies on. Within wristBend of the forearm's line it is taken over the top of it where it crosses, so it swings past the line instead of jumping it.
func besideForearm(fore, blade math3d.Vec3) math3d.Vec3 {
	side := rejection(blade, fore)
	if fore.Dot(blade) <= float32(math.Cos(wristBend)) {
		return side.Norm()
	}
	up := rejection(math3d.Vec3{Y: 1}, fore)
	if up.Len() < 1e-3 {
		up = math3d.Vec3{Z: 1}
	}
	lean := min(1, float64(side.Len())/math.Sin(wristBend))
	return side.Norm().Scale(float32(lean)).Add(up.Norm().Scale(float32(1 - lean))).Norm()
}

// tipBlade is blade tipped off the line of the forearm, fore, toward side as far as the wrist has to bend for it. A blade farther off the line goes over to its own side.
func tipBlade(fore, blade, side math3d.Vec3) math3d.Vec3 {
	off := math.Acos(min(1, max(-1, float64(fore.Dot(blade)))))
	own := animcore.Smoothstep(wristBend, 1.5*wristBend, off)
	if own >= 1 {
		return blade
	}
	side = rejection(side.Scale(float32(1-own)).Add(rejection(blade, fore).Norm().Scale(float32(own))), fore).Norm()
	s, c := math.Sincos(max(wristBend, off))
	return fore.Scale(float32(c)).Add(side.Scale(float32(s)))
}

// turnHand is the turn of a hand that has its grip, along local in it, along blade and, turned about that, points the way along in it does as nearly along ahead as the grip lets it.
func turnHand(local, along, blade, ahead math3d.Vec3) math3d.Quat {
	q := animcore.QuatFromTo(local, blade)
	a, b := rejection(q.RotateVec3(along), blade), rejection(ahead, blade)
	if a.Len() < 1e-4 || b.Len() < 1e-4 {
		return q
	}
	return math3d.QuatFromAxisAngle(blade, float32(turnFrom(a, b, blade))).Mul(q).Norm()
}

// armTurn is how far, in radians, the hand of arm is turned about its forearm from where it hangs, and how plainly it is: a hand bent back along the forearm is turned no way more than another.
func armTurn(rp *animclipedit.RigPose, local []math3d.Transform, arm animcore.GaitArm) (turn, sure float64) {
	axis := local[arm.Hand].Pos.Norm()
	rest := rp.RestG[arm.Lower].Rot.Inverse().Mul(rp.RestG[arm.Hand].Rot)
	d := local[arm.Hand].Rot.Mul(rest.Inverse())
	about, w := float64(d.X*axis.X+d.Y*axis.Y+d.Z*axis.Z), float64(d.W)
	return math.Remainder(2*math.Atan2(about, w), 2*math.Pi), about*about + w*w
}

// rollArm spreads turn, the hand's turn about its forearm, up the arm, most of it to the elbow and a quarter to the shoulder, as an arm rolls along its whole length, so the skin of the wrist is not wrung.
func rollArm(rp *animclipedit.RigPose, local []math3d.Transform, arm animcore.GaitArm, turn float64) {
	if rp.Parents[arm.Hand] != arm.Lower || rp.Parents[arm.Lower] != arm.Upper || local[arm.Hand].Pos.Len() < 1e-6 || local[arm.Lower].Pos.Len() < 1e-6 {
		return
	}
	// Turning a bone about its own length and its child back leaves the child where it was.
	roll := func(bone, child int, about math3d.Vec3, angle float64) {
		q := math3d.QuatFromAxisAngle(about, float32(angle))
		local[bone].Rot = local[bone].Rot.Mul(q).Norm()
		local[child].Rot = q.Inverse().Mul(local[child].Rot).Norm()
	}
	roll(arm.Lower, arm.Hand, local[arm.Hand].Pos.Norm(), 0.6*turn)
	roll(arm.Upper, arm.Lower, local[arm.Lower].Pos.Norm(), 0.25*turn)
}

// roll spreads the turn of hand i of a strike up its arm at t, as steadyArms has it once it has been over the frames.
func (s *strike) roll(rp *animclipedit.RigPose, local []math3d.Transform, arm animcore.GaitArm, i int, t float64) {
	turn, sure := armTurn(rp, local, arm)
	if s.seen != nil {
		s.seen[i].turn, s.seen[i].turned = turn, sure*sure
	}
	if n := len(s.turns[i]); n > 0 {
		turn = s.turns[i][min(n-1, max(0, int(math.Round(t/s.step))))]
	} else {
		// Near half a circle, where it would jump to the other way round, the arm gives its share back.
		turn *= 1 - animcore.Smoothstep(5*math.Pi/6, math.Pi, math.Abs(turn))
	}
	rollArm(rp, local, arm, turn)
}

// rejection is what is left of v across axis.
func rejection(v, axis math3d.Vec3) math3d.Vec3 {
	if axis.LenSq() < 1e-12 {
		return v
	}
	a := axis.Norm()
	return v.Sub(a.Scale(v.Dot(a)))
}

// turnFrom is the angle from a to b about axis, both across it.
func turnFrom(a, b, axis math3d.Vec3) float64 {
	return math.Atan2(float64(a.Cross(b).Dot(axis)), float64(a.Dot(b)))
}

// trunkTurn is how far the trunk an arm hangs from has turned from rest in the pose gl.
func trunkTurn(rp *animclipedit.RigPose, gl []math3d.Transform, arm animcore.GaitArm) math3d.Quat {
	p := rp.Parents[arm.Upper]
	if p >= 0 && p == arm.Shoulder {
		p = rp.Parents[p]
	}
	if p < 0 {
		return math3d.QuatIdentity()
	}
	return gl[p].Rot.Mul(rp.RestG[p].Rot.Inverse()).Norm()
}

// elbowOff is how far, in radians, the forearm fore of an upper arm along upper is bent from the way an elbow bends it on a trunk turned trunk: forward on an arm that hangs, up on one held out ahead. A shoulder turns the upper arm a quarter circle either way; past that the elbow is bent backwards.
func elbowOff(trunk math3d.Quat, upper, fore math3d.Vec3) float64 {
	inv := trunk.Inverse()
	d, f := inv.RotateVec3(upper).Norm(), inv.RotateVec3(fore).Norm()
	p := rejection(f, d)
	if p.Len() < 1e-4 {
		return 0
	}
	n := animcore.QuatFromTo(math3d.Vec3{Y: -1}, d).RotateVec3(math3d.Vec3{Z: 1})
	return math.Acos(min(1, max(-1, float64(p.Norm().Dot(n)))))
}

// elbowAt is the elbow, from the shoulder, of an arm with bones a and b long whose hand is at reach and whose elbow leaves the line between them along out.
func elbowAt(a, b float64, reach, out math3d.Vec3) math3d.Vec3 {
	d := min((a+b)*0.9999, max(math.Abs(a-b)*1.0001, float64(reach.Len())))
	x := (a*a - b*b + d*d) / (2 * d)
	return reach.Norm().Scale(float32(x)).Add(out.Scale(float32(math.Sqrt(max(0, a*a-x*x)))))
}

// elbowPast tells how far past limit from its own side the elbow of arm bends, its hand at goal, when it leaves the line from the shoulder along a way across that line. An arm all but straight has no side to keep, and one of no length has none at all.
func elbowPast(rp *animclipedit.RigPose, gl []math3d.Transform, arm animcore.GaitArm, goal math3d.Vec3, limit float64) func(out math3d.Vec3) float64 {
	u := gl[arm.Upper].Pos
	a, b := float64(gl[arm.Lower].Pos.Sub(u).Len()), float64(gl[arm.Hand].Pos.Sub(gl[arm.Lower].Pos).Len())
	reach := goal.Sub(u)
	if a < 1e-6 || b < 1e-6 || reach.Len() < 1e-6 {
		return nil
	}
	trunk := trunkTurn(rp, gl, arm)
	return func(out math3d.Vec3) float64 {
		el := elbowAt(a, b, reach, out)
		fore := reach.Sub(el)
		flex := math.Acos(min(1, max(-1, float64(el.Norm().Dot(fore.Norm())))))
		return elbowOff(trunk, el, fore) - limit - (math.Pi-limit)*(1-animcore.Smoothstep(10*math.Pi/180, 25*math.Pi/180, flex))
	}
}

// elbowSide swings out, the way the elbow of arm leaves the line from its shoulder to goal, about that line until the elbow bends no farther than limit from its own side, and tells whether it had to.
func elbowSide(rp *animclipedit.RigPose, gl []math3d.Transform, arm animcore.GaitArm, goal, out math3d.Vec3, limit float64) (math3d.Vec3, bool) {
	past := elbowPast(rp, gl, arm, goal, limit)
	if past == nil {
		return out, false
	}
	axis := goal.Sub(gl[arm.Upper].Pos).Norm()
	at := func(turn float64) math3d.Vec3 {
		return math3d.QuatFromAxisAngle(axis, float32(turn)).RotateVec3(out)
	}
	over := func(turn float64) float64 { return past(at(turn)) }
	if over(0) <= 0 {
		return out, false
	}
	const step = 5 * math.Pi / 180
	least, best := math.Inf(1), 0.0
	for i := 1; i <= 36; i++ {
		for _, sign := range []float64{1, -1} {
			turn := sign * float64(i) * step
			v := over(turn)
			if v <= 0 {
				in, back := turn, sign*float64(i-1)*step
				for range 12 {
					if mid := (in + back) / 2; over(mid) <= 0 {
						in = mid
					} else {
						back = mid
					}
				}
				return at(in), true
			}
			if v < least {
				least, best = v, turn
			}
		}
	}
	return at(best), true
}

// bendArm turns arm's upper and lower joints in local so its hand reaches goal with the elbow off the line to it along out, the upper arm rolled so the elbow bends as the hinge it is.
func bendArm(rp *animclipedit.RigPose, local []math3d.Transform, arm animcore.GaitArm, goal, out math3d.Vec3) {
	gl := rp.Globals(local)
	u := gl[arm.Upper].Pos
	a, b := float64(gl[arm.Lower].Pos.Sub(u).Len()), float64(gl[arm.Hand].Pos.Sub(gl[arm.Lower].Pos).Len())
	reach := goal.Sub(u)
	if a < 1e-6 || b < 1e-6 || reach.Len() < 1e-6 {
		return
	}
	el := elbowAt(a, b, reach, out)
	upper, fore := el.Norm(), reach.Sub(el)
	trunk := trunkTurn(rp, gl, arm)
	hang := trunk.Mul(arm.Hang)
	rest := rp.RestG
	turn := animcore.QuatFromTo(hang.RotateVec3(rest[arm.Lower].Pos.Sub(rest[arm.Upper].Pos)), upper)
	front, bend := rejection(turn.RotateVec3(trunk.RotateVec3(math3d.Vec3{Z: 1})), upper), rejection(out.Scale(-1), upper)
	if front.Len() > 1e-4 && bend.Len() > 1e-4 {
		turn = math3d.QuatFromAxisAngle(upper, float32(turnFrom(front, bend, upper))).Mul(turn)
	}
	whole := turn.Mul(hang)
	hinge := animcore.QuatFromTo(whole.RotateVec3(rest[arm.Hand].Pos.Sub(rest[arm.Lower].Pos)), fore)
	upperRot, lowerRot := whole.Mul(rest[arm.Upper].Rot).Norm(), hinge.Mul(whole).Mul(rest[arm.Lower].Rot).Norm()
	local[arm.Upper].Rot = rp.ParentG(gl, arm.Upper).Rot.Inverse().Mul(upperRot).Norm()
	gl = rp.Globals(local)
	local[arm.Lower].Rot = rp.ParentG(gl, arm.Lower).Rot.Inverse().Mul(lowerRot).Norm()
}

// The ways an arm is held that steadyArms keeps steady, each about an axis: where its elbow points off the line from the shoulder to the hand, on which side of the forearm the blade lies, and where the hand points about the grip.
const (
	layElbow = iota
	laySide
	layPalm
	layWays
)

// armSight is how solve would hold one arm at a moment: each way, zero where the arm has none, the axis it is about, and how plainly the pose says which it is.
type armSight struct {
	way, axis [layWays]math3d.Vec3
	sure      [layWays]float64
	// thumb is the side of the forearm the thumb of a hand that hangs is on, toward which the elbow bends, turn how far the hand is turned about the forearm from there and turned how plainly.
	thumb        math3d.Vec3
	turn, turned float64
	// past tells how far past what an elbow does one that points a way bends.
	past func(out math3d.Vec3) float64
}

// saw notes one way of holding arm i.
func (s *strike) saw(i, k int, way, axis math3d.Vec3, sure float64) {
	if s.seen != nil {
		s.seen[i].way[k], s.seen[i].axis[k], s.seen[i].sure[k] = way, axis, sure
	}
}

// laid is way k of holding the weapon's arm, 0, or the other, 1, at t as steadyArms has it, across axis, and way itself where it has none.
func (s *strike) laid(i, k int, t float64, way, axis math3d.Vec3) (math3d.Vec3, bool) {
	lay := s.lay[i][k]
	n := len(lay)
	if n == 0 {
		return way, false
	}
	x := min(float64(n-1), max(0, t/s.step))
	a := min(int(x), n-1)
	b := min(a+1, n-1)
	out := rejection(lay[a].Lerp(lay[b], float32(x-float64(a))), axis)
	if out.Len() < 1e-3 {
		return way, false
	}
	return out.Norm(), true
}

// steadyArms carries the elbows and the hands of a strike steadily through its frames. Where a hand passes its shoulder nothing says which way the elbow points, where a blade crosses the line of the forearm on which side of it it lies, nor where a grip runs along the forearm which way the hand is turned round it, and each would flip there from one frame to the next: they go round as evenly as the frames on either side let them.
func (s *strike) steadyArms(g *gaitPose, times []float64) {
	if s.arm.Lower < 0 || s.arm.Hand < 0 || len(times) < 3 {
		return
	}
	look := func() [][2]armSight {
		seen := make([][2]armSight, len(times))
		for n, t := range times {
			s.seen = &seen[n]
			s.frame(g, t)
		}
		s.seen = nil
		return seen
	}
	two := s.weapon.kind == WeaponTwoHand || s.weapon.kind == WeaponSpear
	// A hand alone on its weapon rolls over between palm up and palm down, as a wrist does, never under, and so does one on a shaft that would otherwise have gone once round its forearm by the end.
	over := [2]bool{!two, false}
	// beat is a frame in thirtieths of a second.
	beat := 30 * s.step
again:
	// How a hand lies round the grip moves the wrist, and with it the elbow, which turns the forearm the hand goes by: the hands are gone over again after the elbows.
	for _, k := range []int{laySide, layPalm, layElbow, laySide, layPalm} {
		seen := look()
		for i := range s.lay {
			stiff, fast := 0.3, 0.5
			if k == layPalm {
				stiff = 0.05
			}
			if i == 1 {
				// The other hand follows the weapon's, and has no edge to bring into the cut: it may go round all the more evenly.
				stiff, fast = 3*stiff, 0.2
			}
			if seen[0][i].axis[k] == (math3d.Vec3{}) {
				continue
			}
			want, sure := make([]float64, len(times)), make([]float64, len(times))
			refs := make([]math3d.Vec3, len(times))
			for n := range seen {
				v := &seen[n][i]
				axis := v.axis[k]
				refs[n] = v.way[k]
				if k == laySide && over[i] {
					refs[n] = rejection(v.thumb, axis).Norm()
				} else if n > 0 {
					refs[n] = rejection(animcore.QuatFromTo(seen[n-1][i].axis[k], axis).RotateVec3(refs[n-1]), axis).Norm()
				}
				want[n], sure[n] = turnFrom(refs[n], v.way[k], axis), v.sure[k]
			}
			lay := make([]math3d.Vec3, len(times))
			past := func(n int, turn float64) float64 {
				v := &seen[n][i]
				if k != layElbow || v.past == nil {
					return 0
				}
				return max(0, v.past(math3d.QuatFromAxisAngle(v.axis[k], float32(turn)).RotateVec3(refs[n])))
			}
			for n, turn := range steadyTurns(want, sure, stiff/(beat*beat), fast*beat, k == laySide && over[i], past) {
				lay[n] = math3d.QuatFromAxisAngle(seen[n][i].axis[k], float32(turn)).RotateVec3(refs[n])
			}
			s.lay[i][k] = lay
		}
	}
	seen := look()
	for i := range s.turns {
		want, sure := make([]float64, len(times)), make([]float64, len(times))
		for n := range seen {
			want[n], sure[n] = seen[n][i].turn, seen[n][i].turned
		}
		spread := func(whole bool) []float64 {
			return steadyTurns(want, sure, 0.3/(beat*beat), 0.5*beat, whole, func(int, float64) float64 { return 0 })
		}
		turns := spread(false)
		if math.Abs(turns[len(turns)-1]-turns[0]) < math.Pi {
			s.turns[i] = turns
		} else if over[i] {
			// The arm does not go round with a hand that does.
			s.turns[i] = spread(true)
		} else {
			over[i] = true
			s.lay, s.turns = [2][layWays][]math3d.Vec3{}, [2][]float64{}
			goto again
		}
	}
}

// steadyTurns are the angles, one for each frame, nearest to want, each as much as sure says and the first and the last wholly, that change most evenly, stiff weighing one against the other and a step of more than fast counting as a jump, and stay where past is 0. Angles a whole turn apart are the same unless whole, which keeps them within half a turn of 0.
func steadyTurns(want, sure []float64, stiff, fast float64, whole bool, past func(n int, turn float64) float64) []float64 {
	n := len(want)
	// The best way through all the frames is found among turns a few degrees apart, each frame's from what it wants.
	const states = 120
	turn := func(i, k int) float64 {
		return math.Remainder(want[i]+float64(k)*2*math.Pi/states, 2*math.Pi)
	}
	cost, from := make([]float64, states), make([][states]int, n)
	for k := 1; k < states; k++ {
		cost[k] = math.Inf(1)
	}
	for i := 1; i < n; i++ {
		next := make([]float64, states)
		for k := range next {
			next[k] = math.Inf(1)
			if i == n-1 && k > 0 {
				break
			}
			at := turn(i, k)
			off, out := math.Remainder(at-want[i], 2*math.Pi), past(i, at)
			if whole {
				off = at - math.Remainder(want[i], 2*math.Pi)
			}
			own := (sure[i]+1e-4)*off*off + 1000*out*out
			for j, c := range cost {
				d := at - turn(i-1, j)
				if !whole {
					d = math.Remainder(d, 2*math.Pi)
				}
				if c += own + stiff*d*d*(1+math.Pow(d/fast, 4)); c < next[k] {
					next[k], from[i][k] = c, j
				}
			}
		}
		cost = next
	}
	way := make([]float64, n)
	for i, k := n-1, 0; i >= 0; i-- {
		way[i] = turn(i, k)
		k = from[i][k]
	}
	if !whole {
		for i := 1; i < n; i++ {
			way[i] = way[i-1] + math.Remainder(way[i]-way[i-1], 2*math.Pi)
		}
	}
	// What is left of the steps between them is smoothed out.
	out, diag := make([]float64, n), make([]float64, n)
	for i := range out {
		w := max(0.3, sure[i])
		if i == 0 || i == n-1 {
			w = 100
		}
		diag[i], out[i] = w, w*way[i]
		if i > 0 {
			diag[i] += stiff
		}
		if i < n-1 {
			diag[i] += stiff
		}
	}
	for i := 1; i < n; i++ {
		m := -stiff / diag[i-1]
		diag[i] += m * stiff
		out[i] -= m * out[i-1]
	}
	out[n-1] /= diag[n-1]
	for i := n - 2; i >= 0; i-- {
		out[i] = (out[i] + stiff*out[i+1]) / diag[i]
	}
	return out
}

// bodyCapsule is a part of the body a blade keeps off: a segment in joint's frame, how far its skin stands off it and, wide, how far all but the last of its skin does. head marks the head and the neck.
type bodyCapsule struct {
	joint int
	a, b  math3d.Vec3
	r     float64
	wide  float64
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
		c.r, c.wide = percentile(d, 0.8), percentile(d, 0.92)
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
	for _, chain := range RigChains(rp.Rig) {
		if chain.kind != "Skirt" {
			continue
		}
		for i := 0; i+1 < len(chain.Joints); i++ {
			j := chain.Joints[i]
			if len(probes[j]) < 4 {
				continue
			}
			a, b := rp.RestG[j].Pos, rp.RestG[chain.Joints[i+1]].Pos
			var d []float64
			for _, p := range probes[j] {
				d = append(d, segDist(tvec(p[0], p[1], p[2]), a, b))
			}
			inv := rp.RestG[j].Inverse()
			// The panel's skin spreads to the sides of its chain: its near points say how thick it is.
			out = append(out, bodyCapsule{joint: j, a: inv.TransformPoint(a), b: inv.TransformPoint(b), r: percentile(d, 0.4)})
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

// bladePen is how much farther from what it is nearest a blade must be to clear it, how far along the blade that is, and which way is out.
type bladePen struct {
	pen, where float64
	way        math3d.Vec3
}

// clearance finds where the blade base to tip lacks the most of margin to the body and to the ground in the pose gl. A side beside, unless it is 0, is the way out of the head. With past, the way out from between two parts, such as the thighs, is past both, not from the one into the other.
func (s *strike) clearance(gl []math3d.Transform, base, tip math3d.Vec3, margin, beside float64, past bool) (body, ground bladePen) {
	for _, f := range s.samples {
		p := base.Lerp(tip, float32(f))
		if d := margin - (float64(p.Y) - s.floor); d > ground.pen {
			ground = bladePen{pen: d, where: f, way: math3d.Vec3{Y: 1}}
		}
		var deep bladePen
		var ways []math3d.Vec3
		for _, c := range s.body {
			at, d := segNear(p, gl[c.joint].TransformPoint(c.a), gl[c.joint].TransformPoint(c.b))
			if d = c.r + margin - d; d > 0 {
				out := p.Sub(at)
				// Out of the body is ahead of it, not up through it.
				out.Y *= 0.3
				if out.Len() < 1e-4 {
					out = math3d.Vec3{Z: 1}
				}
				if c.head && beside != 0 {
					out = math3d.Vec3{X: float32(beside), Z: max(0, out.Norm().Z)}
				}
				way := out.Norm().Scale(float32(d))
				ways = append(ways, way)
				if d > deep.pen {
					deep = bladePen{pen: d, where: f, way: way}
				}
			}
		}
		if deep.pen > body.pen {
			out := deep.way
			for _, way := range ways {
				if past && way.Dot(deep.way) < 0 {
					out = out.Add(way)
				}
			}
			if out.Len() < 1e-4 {
				out = math3d.Vec3{Z: 1}
			}
			deep.way = out.Norm()
			body = deep
		}
	}
	return body, ground
}
