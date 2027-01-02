package animbvh

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// carryKinds are the clips whose hands carry what they hold rather than use it: a sword points ahead and down beside the leg, a spear stands upright and a two-handed sword is held low in both hands, instead of swinging about with the bare hand.
var carryKinds = []string{animcore.GaitWalk, animcore.GaitRun, animcore.GaitIdle, animcore.GaitIdleAlt, GaitStand, animcore.GaitHit, animcore.GaitJump, GaitStrafeL, GaitStrafeR, GaitStagger, GaitPatrolLook, GaitTalk}

// carryStyle is how a kind of weapon is carried, in degrees: the blade first at pitch above level and out to the hand's side, tried in steps toward last where that would touch the body or the ground, the elbow bent elbow, the arm lifted lift ahead, and swinging swing of a bare arm's way.
type carryStyle struct {
	pitch, step, last float64
	out               float64
	elbow, lift       float64
	swing             float64
}

var carryStyles = map[string]carryStyle{
	WeaponOneHand: {pitch: -36, step: 4, last: 36, out: 8, elbow: 20, lift: -4, swing: 0.4},
	WeaponDagger:  {pitch: -30, step: 4, last: 36, out: 6, elbow: 24, swing: 0.6},
	WeaponSpear:   {pitch: 82, step: -4, last: 10, out: 2, elbow: 74, lift: 4, swing: 0.2},
	WeaponTwoHand: {pitch: -30, step: 4, last: 50, out: 6},
}

// carryMaxOut is how far in degrees a carried blade may point out to the side.
const carryMaxOut = 52.0

// carry is one hand carrying a weapon through a clip.
type carry struct {
	arm    animcore.GaitArm
	weapon *heldWeapon
	style  carryStyle
	// blade is the pitch and the turn out, in radians, planned for the whole clip.
	blade [2]float64
	// two poses both arms on the grip of a two-handed weapon, nil in one hand.
	two *strike
	rep animcore.CarryReport
}

// heldWeapons are the weapons in the hands of arms, by hand index, nil for an empty hand.
func heldWeapons(doc *gltf.Document, rp *animclipedit.RigPose, arms []animcore.GaitArm) (held [2]*heldWeapon) {
	for _, arm := range arms {
		if arm.Hand >= 0 && arm.Lower >= 0 {
			held[animcore.HandIndex(arm)] = findHeldWeapon(doc, rp, arm)
		}
	}
	return held
}

// newCarries sets up what the hands of a clip of kind carry.
func newCarries(doc *gltf.Document, rp *animclipedit.RigPose, arms []animcore.GaitArm, held [2]*heldWeapon, kind string) []*carry {
	if !slices.Contains(carryKinds, kind) {
		return nil
	}
	var out []*carry
	for _, arm := range arms {
		i := animcore.HandIndex(arm)
		w := held[i]
		if w == nil || arm.Lower < 0 || arm.Hand < 0 {
			continue
		}
		c := &carry{arm: arm, weapon: w}
		if w.kind == WeaponTwoHand && held[1-i] == nil {
			for _, o := range arms {
				if o.Side == arm.Side || o.Lower < 0 || o.Hand < 0 {
					continue
				}
				if e := emptyHand(doc, rp, o); e != nil {
					w.offBlade, w.offAlong, w.offGrip = e.blade, e.along, e.grip
				}
				c.two = &strike{weapon: w, side: arm.Side, arm: arm, off: o, hasOff: true, loop: true,
					keys: []strikeKey{{hand: [3]float64{-0.3, -0.76, 0.34}, off: [3]float64{-0.3, -0.76, 0.34}}}}
			}
		}
		style := w.kind
		if style == WeaponTwoHand && c.two == nil {
			style = WeaponOneHand
		}
		c.style = carryStyles[style]
		c.rep = animcore.CarryReport{Hand: HandSides[i], Weapon: w.kind, Held: w.name}
		out = append(out, c)
	}
	return out
}

// adjust quiets the carrying arm in b and closes its hand.
func (c *carry) adjust(b *animcore.BodyPose) {
	deg := math.Pi / 180
	rot, bend, detail := b.ArmRot, b.ElbowOf, b.Detail
	if c.two == nil {
		base := animcore.RotZ(c.arm.Side * 3 * deg).Mul(animcore.RotX(-c.style.lift * deg))
		b.ArmRot = func(a animcore.GaitArm) math3d.Quat {
			if a.Side != c.arm.Side {
				return rot(a)
			}
			return base.Slerp(rot(a), float32(c.style.swing))
		}
		b.ElbowOf = func(a animcore.GaitArm) float64 {
			if a.Side != c.arm.Side {
				return bend(a)
			}
			return c.style.elbow*deg + 0.5*c.style.swing*(bend(a)-c.style.elbow*deg)
		}
	}
	b.Detail = func(d *animcore.DetailState) {
		if detail != nil {
			detail(d)
		}
		i := animcore.HandIndex(c.arm)
		d.Hand[i], d.Wrist[i] = animcore.RelaxedCurl+0.5, 0
		if c.two != nil {
			d.Hand[1-i], d.Wrist[1-i] = animcore.RelaxedCurl+0.5, 0
		}
	}
}

// facingOf is the way the chest faces in the pose gl, about the vertical.
func (g *gaitPose) facingOf(gl []math3d.Transform) math3d.Quat {
	j, ok := g.idx["Chest"]
	if !ok {
		j = g.hips
	}
	ahead := gl[j].Rot.Mul(g.rp.RestG[j].Rot.Inverse()).RotateVec3(math3d.Vec3{Z: 1})
	if ahead.X*ahead.X+ahead.Z*ahead.Z < 1e-4 {
		return math3d.QuatIdentity()
	}
	return animcore.RotY(math.Atan2(float64(ahead.X), float64(ahead.Z)))
}

// aim is the way the blade points, at pitch and out, in a pose whose chest faces facing and whose forearm runs fore: it dips and rises a little with the arm's swing.
func (c *carry) aim(facing math3d.Quat, fore math3d.Vec3, blade [2]float64) [3]float64 {
	ahead := float64(facing.RotateVec3(math3d.Vec3{Z: 1}).Dot(fore))
	bent := (c.style.elbow + c.style.lift) * math.Pi / 180
	pitch := blade[0]
	if c.two == nil {
		pitch += min(0.2, max(-0.2, 0.35*(math.Asin(min(1, max(-1, ahead)))-min(bent, math.Pi/2))))
	}
	s, co := math.Sincos(pitch)
	so, cc := math.Sincos(blade[1])
	return [3]float64{so * co, s, cc * co}
}

// solve turns the carrying hand of local so its blade points at pitch and out, or puts both hands on a two-handed grip.
func (c *carry) solve(g *gaitPose, local []math3d.Transform, blade [2]float64) {
	rp, arm := g.rp, c.arm
	gl := rp.Globals(local)
	facing := g.facingOf(gl)
	way := c.aim(facing, gl[arm.Hand].Pos.Sub(gl[arm.Lower].Pos).Norm(), blade)
	if c.two != nil {
		c.two.keys[0].blade, c.two.facing = way, facing
		c.two.solve(g, local, 0)
		return
	}
	q := c.weapon.hold(rp, gl, arm, facing.RotateVec3(mapSide(way, arm.Side)).Norm())
	local[arm.Hand].Rot = rp.ParentG(gl, arm.Hand).Rot.Inverse().Mul(q).Norm()
	turn, _ := armTurn(rp, local, arm)
	rollArm(rp, local, arm, turn)
}

// plan finds the pitch and the turn out nearest the weapon's own way of being carried that keep it off the body and the ground through the whole clip, so a loop stays one.
func (c *carry) plan(doc *gltf.Document, g *gaitPose, times []float64) {
	rp, deg := g.rp, math.Pi/180
	w := c.weapon
	probe := &strike{weapon: w, arm: c.arm, body: bodyCapsules(doc, g, c.arm), samples: w.samplesOf(c.arm.Length), floor: float64(min(g.legs[0].SoleY, g.legs[1].SoleY))}
	most := 48
	if c.two != nil {
		most = 12
	}
	every := (len(times) + most - 1) / most
	var poses, globals [][]math3d.Transform
	for i := 0; i < len(times); i += every {
		local, feet, err := g.Body(times[i], g.drop)
		if err != nil {
			return
		}
		g.SolveLegs(local, feet)
		g.det.Apply(local, g.state)
		poses, globals = append(poses, local), append(globals, rp.Globals(local))
	}
	// gaps are the least distances of the blade from the body and the ground at blade.
	gaps := func(blade [2]float64) (body, ground float64) {
		body, ground = math.Inf(1), math.Inf(1)
		for i, gl := range globals {
			var base, tip math3d.Vec3
			if c.two != nil {
				local := slices.Clone(poses[i])
				c.solve(g, local, blade)
				gl = rp.Globals(local)
				base, tip = w.ends(gl, c.arm)
			} else {
				facing := g.facingOf(gl)
				h := unscaled(gl[c.arm.Hand])
				h.Rot = w.hold(rp, gl, c.arm, facing.RotateVec3(mapSide(c.aim(facing, h.Pos.Sub(gl[c.arm.Lower].Pos).Norm(), blade), c.arm.Side)).Norm())
				base, tip = h.TransformPoint(w.grip), h.TransformPoint(w.grip.Add(w.blade.Scale(float32(w.length))))
			}
			body = min(body, probe.bodyGap(gl, base, tip))
			for _, f := range probe.samples {
				ground = min(ground, float64(base.Lerp(tip, float32(f)).Y)-probe.floor)
			}
		}
		return body, ground
	}
	keep, best := 0.03*g.S, math.Inf(-1)
	for k := 0; ; k++ {
		pitch := c.style.pitch + float64(k)*c.style.step
		if (c.style.last-pitch)*c.style.step < 0 {
			break
		}
		for out := c.style.out; out <= carryMaxOut; out += 4 {
			try := [2]float64{pitch * deg, out * deg}
			body, ground := gaps(try)
			// Clear is clear; past that the blade stays as near as it can to the way it is carried.
			score := min(0, body-keep, ground-keep) - 1e-4*(math.Abs(pitch-c.style.pitch)+0.8*(out-c.style.out))
			if score > best {
				best, c.blade = score, try
				c.rep.BodyGap, c.rep.GroundGap = animcore.R6(body), animcore.R6(ground)
			}
		}
	}
	c.rep.Pitch, c.rep.Out = animcore.R6(c.blade[0]/deg), animcore.R6(c.blade[1]/deg)
}
