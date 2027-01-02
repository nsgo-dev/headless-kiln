package animbvh

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// GaitGuard is the fighting stance an attack starts from and returns to, as a breathing loop.
const GaitGuard = "guard"

// StrikeStyles are the ways an attack strikes, in the order the command lists them.
var StrikeStyles = []string{"slash", "horizontal", "backhand", "overhead", "thrust", "combo"}

// isStrike reports whether kind is an attack or the guard, planned by newStrike.
func isStrike(kind string) bool {
	switch kind {
	case animcore.GaitAttack, animcore.GaitAttack1, animcore.GaitAttack2, GaitGuard:
		return true
	}
	return false
}

// strikeKey is one moment of a strike. hand is where the weapon's hand is from its shoulder and off where the other hand is from its own, in arm lengths out to that hand's side, up and ahead; blade is the way the weapon points, in the same axes on the weapon's side. The trunk turns hipsYaw and yaw degrees toward the weapon's side, leans lean ahead and bend toward that side, and the hips stand drop leg lengths low, shift ahead and sway toward the weapon's side; heel is how far the back foot's heel is raised. A key moves through its values at the speed of its neighbours, or with hold comes to rest on them.
type strikeKey struct {
	t                                                 float64
	hand, blade, off                                  [3]float64
	hipsYaw, yaw, lean, bend, drop, shift, sway, heel float64
	hold                                              bool
	name                                              string
	// hit marks the moment the weapon lands, and point that it lands point first, as a thrust does, with no edge to lead.
	hit, point bool
}

// strikeFields is how many numbers a strikeKey keys.
const strikeFields = 17

func (k *strikeKey) fields() [strikeFields]*float64 {
	return [strikeFields]*float64{&k.hand[0], &k.hand[1], &k.hand[2], &k.blade[0], &k.blade[1], &k.blade[2], &k.off[0], &k.off[1], &k.off[2],
		&k.hipsYaw, &k.yaw, &k.lean, &k.bend, &k.drop, &k.shift, &k.sway, &k.heel}
}

// Where the front foot, on the side away from the weapon, and the back foot stand in the guard, in leg lengths ahead.
const (
	guardLead = 0.24
	guardRear = -0.22
)

// strike is an attack planned from the weapon out: the path of its blade from the guard through wind-up, cut and follow-through back to the guard, the arms solved to carry it, the trunk turning behind them and a lunge of the front foot putting the body's weight into the hit.
type strike struct {
	weapon *heldWeapon
	style  string
	side   float64
	keys   []strikeKey
	steps  []actionStep
	arm    animcore.GaitArm
	// off is the other arm, whole when hasOff.
	off    animcore.GaitArm
	hasOff bool
	// loop marks the guard, which breathes in its one key.
	loop bool
	// footYaw is how far each foot is turned out, by leg.
	footYaw [2]float64
	// step is the time between corrections, times apart, and turn and push how the blade is turned and its hand moved at each to stay off the body and the ground.
	step       float64
	turn, push []math3d.Vec3
	// lay is how the weapon's arm and the other are held at each frame, step apart, once steadyArms has gone over them, and seen, when set, takes how solve would have held them.
	lay  [2][layWays][]math3d.Vec3
	seen *[2]armSight
	// turns is how far each hand is turned about its forearm at each frame, followed past half a circle, empty until steadyArms has found it.
	turns [2][]float64
	// rolls is how far the forearm rolls the edge into each cut, in the order of the hits.
	rolls []float64
	body  []bodyCapsule
	floor float64
	// samples are the points of the weapon kept clear, in blade lengths from its grip.
	samples []float64
	rep     *animcore.StrikeReport
	// facing turns the strike's axes about the vertical, for a two-handed weapon carried round a turn; zero leaves them the model's.
	facing math3d.Quat
	// stance scales how far apart the feet stand and step, for legs too short or too wide apart for a fighter's.
	stance float64
}

// at is the strike's key at t.
func (s *strike) at(t float64) strikeKey {
	keys := s.keys
	if len(keys) == 1 {
		return keys[0]
	}
	i := 1
	for i < len(keys)-1 && t > keys[i].t {
		i++
	}
	p, n := keys[i-1], keys[i]
	dt := n.t - p.t
	x := min(1, max(0, (t-p.t)/dt))
	slope := func(i, f int) float64 {
		if i == 0 || i == len(keys)-1 || keys[i].hold {
			return 0
		}
		a, b, c := keys[i-1], keys[i], keys[i+1]
		va, vb, vc := *a.fields()[f], *b.fields()[f], *c.fields()[f]
		// The slope of the parabola through the three keys, which stays true to uneven spacing.
		h0, h1 := b.t-a.t, c.t-b.t
		d0, d1 := (vb-va)/h0, (vc-vb)/h1
		m := (d0*h1 + d1*h0) / (h0 + h1)
		if d0*d1 <= 0 {
			m *= 0.35
		}
		return m
	}
	k := strikeKey{t: t, name: p.name}
	kf, pf, nf := k.fields(), p.fields(), n.fields()
	x2, x3 := x*x, x*x*x
	for f := range kf {
		*kf[f] = (2*x3-3*x2+1)**pf[f] + (x3-2*x2+x)*dt*slope(i-1, f) + (-2*x3+3*x2)**nf[f] + (x3-x2)*dt*slope(i, f)
	}
	return k
}

// strikeGuard is the guard for a weapon: a blade up before the body pointing at the enemy's throat, a spear levelled in both hands, or both fists up.
func strikeGuard(kind string) strikeKey {
	g := strikeKey{hand: [3]float64{-0.06, -0.52, 0.52}, blade: [3]float64{-0.3, 0.72, 0.62}, off: [3]float64{-0.12, -0.42, 0.5},
		hipsYaw: 24, yaw: 20, lean: 5, drop: 0.05, shift: 0.02, heel: 6, hold: true, name: "Guard"}
	switch kind {
	case WeaponOneHand:
		g.off = [3]float64{0.08, -0.44, 0.46}
	case WeaponTwoHand:
		g.hand, g.blade = [3]float64{-0.32, -0.52, 0.5}, [3]float64{-0.12, 0.72, 0.68}
	case WeaponSpear:
		g.hand, g.blade = [3]float64{0.02, -0.66, 0.1}, [3]float64{-0.3, 0.12, 0.95}
		g.hipsYaw, g.yaw = 34, 34
	case WeaponDagger:
		g.hand, g.blade = [3]float64{-0.05, -0.4, 0.55}, [3]float64{-0.25, 0.55, 0.8}
	case WeaponUnarmed:
		g.hand, g.off = [3]float64{-0.18, -0.12, 0.42}, [3]float64{-0.16, -0.08, 0.6}
	}
	return g
}

// cutKeys are the wind-up, coil, cut, hit, cut through and follow-through of one cut, with t the fractions of the cut's own time and the body's weight thrown reach leg lengths ahead.
func cutKeys(style, kind string, reach float64) []strikeKey {
	out := [3]float64{0.42, -0.5, -0.42}
	aim := [3]float64{0.02, -0.12, 0.72}
	var k []strikeKey
	switch style {
	case "overhead":
		k = []strikeKey{
			{t: 0.22, hand: [3]float64{0.0, 0.42, 0.42}, blade: [3]float64{0.05, 0.86, -0.5}, off: aim, hipsYaw: 28, yaw: 24, lean: -6, bend: -3, drop: 0.04, shift: -0.05, heel: 2},
			{t: 0.40, hand: [3]float64{-0.02, 0.8, 0.05}, blade: [3]float64{0.08, 0.18, -0.98}, off: aim, hipsYaw: 30, yaw: 28, lean: -13, bend: -4, drop: 0.035, shift: -0.07, heel: 2, hold: true, name: "Wind-up"},
			{t: 0.53, hand: [3]float64{-0.05, 0.62, 0.62}, blade: [3]float64{0.03, 0.96, -0.2}, off: [3]float64{0.2, -0.35, 0.45}, hipsYaw: 4, yaw: -4, lean: 8, bend: 0, drop: 0.08, shift: 0.62 * reach, heel: 26, name: "Cut"},
			{t: 0.62, hand: [3]float64{-0.12, -0.08, 0.96}, blade: [3]float64{-0.02, 0.5, 0.87}, off: out, hipsYaw: -14, yaw: -24, lean: 22, bend: 3, drop: 0.14, shift: 0.96 * reach, heel: 40, name: "Hit", hit: true},
			{t: 0.70, hand: [3]float64{-0.18, -0.56, 0.76}, blade: [3]float64{-0.05, -0.06, 1}, off: out, hipsYaw: -18, yaw: -30, lean: 30, bend: 4, drop: 0.155, shift: reach, heel: 42, name: "Cut through"},
			{t: 0.80, hand: [3]float64{-0.2, -0.72, 0.5}, blade: [3]float64{-0.12, -0.3, 0.95}, off: out, hipsYaw: -19, yaw: -31, lean: 32, bend: 4, drop: 0.16, shift: reach, heel: 42, hold: true, name: "Follow-through"},
		}
	case "horizontal":
		k = []strikeKey{
			{t: 0.24, hand: [3]float64{0.38, -0.05, 0.12}, blade: [3]float64{0.3, 0.86, -0.4}, off: aim, hipsYaw: 38, yaw: 44, lean: 0, drop: 0.055, shift: -0.05, sway: 0.03, heel: 2},
			{t: 0.40, hand: [3]float64{0.52, 0.0, -0.34}, blade: [3]float64{0.3, 0.42, -0.86}, off: aim, hipsYaw: 42, yaw: 54, lean: -3, drop: 0.06, shift: -0.07, sway: 0.04, heel: 2, hold: true, name: "Wind-up"},
			{t: 0.53, hand: [3]float64{0.7, -0.02, 0.42}, blade: [3]float64{0.95, 0.24, -0.25}, off: [3]float64{0.25, -0.3, 0.4}, hipsYaw: 8, yaw: 10, lean: 9, drop: 0.1, shift: 0.6 * reach, heel: 26, name: "Cut"},
			{t: 0.62, hand: [3]float64{0.02, -0.1, 0.96}, blade: [3]float64{0.52, 0.1, 0.85}, off: out, hipsYaw: -18, yaw: -28, lean: 16, drop: 0.14, shift: 0.94 * reach, heel: 40, name: "Hit", hit: true},
			{t: 0.70, hand: [3]float64{-0.62, -0.14, 0.7}, blade: [3]float64{-0.42, 0.08, 0.9}, off: out, hipsYaw: -26, yaw: -46, lean: 18, drop: 0.15, shift: reach, heel: 42, name: "Cut through"},
			{t: 0.80, hand: [3]float64{-0.78, -0.12, 0.34}, blade: [3]float64{-0.96, 0.16, -0.12}, off: out, hipsYaw: -28, yaw: -52, lean: 18, drop: 0.15, shift: reach, heel: 42, hold: true, name: "Follow-through"},
		}
	case "backhand":
		k = []strikeKey{
			{t: 0.22, hand: [3]float64{-0.55, 0.0, 0.42}, blade: [3]float64{-0.72, 0.6, -0.1}, off: [3]float64{0.1, -0.5, 0.3}, hipsYaw: -20, yaw: -40, lean: 6, drop: 0.09, shift: 0.02, heel: 14},
			{t: 0.40, hand: [3]float64{-0.66, 0.1, 0.22}, blade: [3]float64{-0.55, 0.42, -0.72}, off: [3]float64{0.1, -0.5, 0.3}, hipsYaw: -22, yaw: -48, lean: 4, drop: 0.09, shift: 0, heel: 14, hold: true, name: "Wind-up"},
			{t: 0.53, hand: [3]float64{-0.55, 0.0, 0.66}, blade: [3]float64{-0.93, 0.3, 0.2}, off: [3]float64{0.3, -0.5, 0.1}, hipsYaw: 0, yaw: -14, lean: 10, drop: 0.11, shift: 0.6 * reach, heel: 26, name: "Cut"},
			{t: 0.62, hand: [3]float64{0.08, -0.1, 0.95}, blade: [3]float64{-0.45, 0.2, 0.87}, off: out, hipsYaw: 14, yaw: 14, lean: 13, drop: 0.135, shift: 0.92 * reach, heel: 34, name: "Hit", hit: true},
			{t: 0.70, hand: [3]float64{0.64, -0.02, 0.66}, blade: [3]float64{0.55, 0.26, 0.8}, off: out, hipsYaw: 24, yaw: 34, lean: 11, drop: 0.14, shift: reach, heel: 34, name: "Cut through"},
			{t: 0.80, hand: [3]float64{0.84, 0.06, 0.24}, blade: [3]float64{0.9, 0.44, -0.12}, off: out, hipsYaw: 28, yaw: 42, lean: 9, drop: 0.14, shift: 0.98 * reach, heel: 32, hold: true, name: "Follow-through"},
		}
	case "thrust":
		k = []strikeKey{
			{t: 0.24, hand: [3]float64{0.1, -0.42, 0.14}, blade: [3]float64{-0.16, 0.2, 0.97}, off: aim, hipsYaw: 36, yaw: 40, lean: -1, drop: 0.07, shift: -0.05, heel: 2},
			{t: 0.42, hand: [3]float64{0.16, -0.36, -0.16}, blade: [3]float64{-0.12, 0.1, 0.99}, off: aim, hipsYaw: 40, yaw: 48, lean: -3, drop: 0.08, shift: -0.07, heel: 2, hold: true, name: "Wind-up"},
			{t: 0.55, hand: [3]float64{0.0, -0.3, 0.6}, blade: [3]float64{-0.04, 0.12, 0.99}, off: [3]float64{0.25, -0.4, 0.35}, hipsYaw: 4, yaw: 2, lean: 9, drop: 0.12, shift: 0.66 * reach, heel: 30, name: "Drive"},
			{t: 0.64, hand: [3]float64{-0.1, -0.2, 0.96}, blade: [3]float64{0.0, 0.16, 0.99}, off: [3]float64{0.5, -0.38, -0.55}, hipsYaw: -18, yaw: -32, lean: 18, drop: 0.16, shift: 1.02 * reach, heel: 44, name: "Hit", hit: true, point: true},
			{t: 0.76, hand: [3]float64{-0.12, -0.2, 0.97}, blade: [3]float64{0.0, 0.14, 0.99}, off: [3]float64{0.5, -0.36, -0.6}, hipsYaw: -20, yaw: -36, lean: 20, drop: 0.165, shift: 1.05 * reach, heel: 45, hold: true, name: "Follow-through"},
		}
	default:
		// The slash: over the weapon's shoulder, down across the enemy from collar to opposite hip and out past the front knee.
		k = []strikeKey{
			{t: 0.22, hand: [3]float64{0.24, 0.22, 0.26}, blade: [3]float64{0.24, 0.92, -0.3}, off: aim, hipsYaw: 34, yaw: 36, lean: -3, bend: -2, drop: 0.045, shift: -0.05, sway: 0.03, heel: 2},
			{t: 0.40, hand: [3]float64{0.32, 0.56, -0.16}, blade: [3]float64{0.32, 0.22, -0.92}, off: aim, hipsYaw: 38, yaw: 46, lean: -8, bend: -4, drop: 0.045, shift: -0.07, sway: 0.04, heel: 2, hold: true, name: "Wind-up"},
			{t: 0.53, hand: [3]float64{0.42, 0.4, 0.56}, blade: [3]float64{0.5, 0.84, -0.2}, off: [3]float64{0.25, -0.3, 0.42}, hipsYaw: 6, yaw: 6, lean: 8, drop: 0.09, shift: 0.62 * reach, heel: 26, name: "Cut"},
			{t: 0.62, hand: [3]float64{-0.02, -0.08, 0.97}, blade: [3]float64{0.22, 0.42, 0.88}, off: out, hipsYaw: -16, yaw: -28, lean: 18, bend: 3, drop: 0.14, shift: 0.96 * reach, heel: 40, name: "Hit", hit: true},
			{t: 0.70, hand: [3]float64{-0.5, -0.46, 0.68}, blade: [3]float64{-0.62, -0.06, 0.78}, off: out, hipsYaw: -24, yaw: -42, lean: 24, bend: 5, drop: 0.155, shift: reach, heel: 42, name: "Cut through"},
			{t: 0.80, hand: [3]float64{-0.66, -0.58, 0.32}, blade: [3]float64{-0.92, -0.32, 0.1}, off: out, hipsYaw: -26, yaw: -48, lean: 26, bend: 6, drop: 0.16, shift: reach, heel: 42, hold: true, name: "Follow-through"},
		}
	}
	struck := false
	for i := range k {
		h := &k[i].hand
		struck = struck || k[i].hit
		if kind == WeaponTwoHand || kind == WeaponSpear {
			// Two hands on one grip keep the shoulders squarer.
			k[i].yaw, k[i].hipsYaw = max(k[i].yaw, 0.45*k[i].yaw), max(k[i].hipsYaw, 0.6*k[i].hipsYaw)
		}
		if k[i].hit {
			// The arm is out straight as the blade lands.
			l := math.Sqrt(h[0]*h[0] + h[1]*h[1] + h[2]*h[2])
			h[0], h[1], h[2] = h[0]/l, h[1]/l, h[2]/l
		}
		switch kind {
		case WeaponTwoHand:
			// Both hands reach the grip only nearer the middle of the body.
			ahead := animcore.Smoothstep(-0.2, 0.5, h[2])
			h[0] = 0.72*h[0] - 0.3*ahead - 0.1
			h[1], h[2] = 0.92*h[1], 0.9*h[2]+0.1*(1-ahead)
		case WeaponSpear:
			h[0] = 0.8*h[0] - 0.08
			if style == "thrust" {
				h[1] -= 0.2
				h[2] *= 0.86
			} else if b := &k[i].blade; !struck && b[2] < 0 {
				// The other hand holds the shaft ahead of the first: laid back over the shoulder as a sword is, it would take that hand through the neck. A shaft winds up standing before the shoulder.
				b[0], b[1], b[2] = 0.8*b[0], b[1]+0.55, 0.3*b[2]
				h[1], h[2] = min(h[1], 0.1+0.3*h[1]), max(h[2], 0.15+0.3*max(0, h[1]))
			}
		case WeaponUnarmed:
			if style == "thrust" {
				h[1] += 0.2 * animcore.Smoothstep(-0.2, 0.9, h[2])
				if k[i].hit {
					h[1] = 0
				}
			}
			k[i].off = [3]float64{-0.12, -0.12, 0.42}
		}
	}
	return k
}

// strikeTimes are the lengths in seconds of a cut of each style on 0.9 m legs with a one-handed blade.
var strikeTimes = map[string]float64{"slash": 1.4, "horizontal": 1.4, "backhand": 1.4, "overhead": 1.5, "thrust": 1.3, "combo": 2.7}

// newStrike plans a's attack or guard from o for legs S metres long.
func newStrike(a *action, o animcore.GaitOptions, doc *gltf.Document, rig strikeRig, S, froude float64) error {
	s := &strike{loop: o.Kind == GaitGuard, stance: 1}
	switch o.Side {
	case "", "left", "right":
	default:
		return fmt.Errorf("clip %s: unknown side %q (want left or right)", o.Kind, o.Side)
	}
	if o.Weapon != "" && !slices.Contains(StrikeWeapons, o.Weapon) {
		return fmt.Errorf("clip %s: unknown weapon %q (want %s)", o.Kind, o.Weapon, strings.Join(StrikeWeapons, ", "))
	}
	if o.Style != "" && !slices.Contains(StrikeStyles, o.Style) {
		return fmt.Errorf("clip %s: unknown style %q (want %s)", o.Kind, o.Style, strings.Join(StrikeStyles, ", "))
	}
	// The hand that holds something strikes; empty-handed, the right does, but for attack2's left.
	side := o.Side
	held := heldWeapons(doc, rig.rp, rig.arms)
	if side == "" {
		switch {
		case held[1] != nil:
			side = "right"
		case held[0] != nil:
			side = "left"
		case o.Kind == animcore.GaitAttack2:
			side = "left"
		default:
			side = "right"
		}
	}
	if err := setActionSide(a, o.Kind, side, side); err != nil {
		return err
	}
	if err := requireActionArm(o.Kind, a.side, a.sideName, rig.arms); err != nil {
		return err
	}
	s.side = a.side
	for _, arm := range rig.arms {
		if arm.Side == a.side {
			s.arm = arm
		} else {
			s.off, s.hasOff = arm, arm.Lower >= 0 && arm.Hand >= 0
		}
	}
	a.strike = s
	if s.arm.Lower >= 0 && s.arm.Hand >= 0 {
		w := held[animcore.HandIndex(s.arm)]
		if o.Weapon == WeaponUnarmed {
			w = nil
		} else if w == nil {
			w = emptyHand(doc, rig.rp, s.arm)
		}
		if w == nil {
			w = &heldWeapon{kind: WeaponUnarmed}
		}
		if o.Weapon != "" && o.Weapon != "auto" {
			w.kind = o.Weapon
		}
		s.weapon = w
	} else {
		// An arm of one bone swings, without a hand to turn a blade with.
		if o.Weapon != "" && o.Weapon != "auto" && o.Weapon != WeaponUnarmed {
			return fmt.Errorf("clip %s: -weapon %s needs a %s arm with a LowerArm and a Hand to hold it", o.Kind, o.Weapon, a.sideName)
		}
		s.weapon = &heldWeapon{kind: WeaponUnarmed}
	}
	if s.hasOff {
		if e := emptyHand(doc, rig.rp, s.off); e != nil {
			s.weapon.offBlade, s.weapon.offAlong, s.weapon.offGrip = e.blade, e.along, e.grip
		}
	}
	kind := s.weapon.kind
	if (kind == WeaponTwoHand || kind == WeaponSpear) && !s.hasOff {
		kind = WeaponOneHand
		s.weapon.kind = kind
	}
	s.style = o.Style
	if s.style == "" {
		switch {
		case o.Kind == animcore.GaitAttack2:
			s.style = "overhead"
		case o.Kind == animcore.GaitAttack1:
			s.style = "horizontal"
		case kind == WeaponSpear || kind == WeaponUnarmed:
			s.style = "thrust"
		default:
			s.style = "slash"
		}
	}
	// The front foot points at the enemy, the back one out to the side.
	for i, l := range rig.legs {
		s.footYaw[i] = 0.06 * s.side
		if l.Side == s.side {
			s.footYaw[i] = 0.62 * s.side
		}
	}
	guard := strikeGuard(kind)
	lead := -s.side
	a.duration = o.Duration
	if s.loop {
		s.keys, s.style = []strikeKey{guard}, ""
		a.loop = true
		if a.duration <= 0 {
			a.duration = 3
		}
		s.rep = &animcore.StrikeReport{Weapon: kind, Held: s.weapon.name}
		return nil
	}
	at := func(t float64, k strikeKey) strikeKey { k.t = t; return k }
	dip := guard
	dip.t, dip.hold = 0.09, false
	dip.name = ""
	dip.drop, dip.shift, dip.yaw, dip.lean = guard.drop+0.02, guard.shift+0.03, guard.yaw-6, guard.lean+3
	dip.hand[1] -= 0.04
	keys := []strikeKey{at(0, guard), dip}
	recover := guard
	recover.hold, recover.name = false, "Recover"
	recover.drop, recover.shift, recover.yaw, recover.lean, recover.hipsYaw = guard.drop+0.03, 0.12, guard.yaw-12, guard.lean+6, guard.hipsYaw-8
	recover.hand[1] -= 0.06
	recover.blade = [3]float64{guard.blade[0] - 0.25, guard.blade[1] - 0.12, guard.blade[2]}
	if s.style == "combo" {
		keys = keys[:1]
		// Three cuts, each winding up out of the last one's follow-through, the front foot stepping in on the first and lunging on the last.
		cuts := []struct {
			style       string
			from, to, r float64
		}{{"slash", 0, 0.38, 0.22}, {"backhand", 0.28, 0.6, 0.26}, {"overhead", 0.5, 0.9, 0.46}}
		if kind == WeaponSpear || kind == WeaponUnarmed {
			cuts[0].style, cuts[1].style, cuts[2].style = "thrust", "horizontal", "thrust"
			if kind == WeaponSpear {
				// The long shaft comes over the head, clear of the body.
				cuts[1].style = "overhead"
			}
		}
		for i, c := range cuts {
			for j, k := range cutKeys(c.style, kind, c.r) {
				if i > 0 && j == 0 {
					continue
				}
				k.t = c.from + k.t*(c.to-c.from)
				if i > 0 && j == 1 {
					k.shift = max(k.shift, 0.1)
				}
				if i > 0 && k.t <= keys[len(keys)-1].t+0.02 {
					continue
				}
				if i < len(cuts)-1 && k.name == "Follow-through" {
					k.hold = false
				}
				keys = append(keys, k)
			}
		}
		s.steps = []actionStep{{side: lead, lift: 0.14, plant: 0.23, to: guardLead + 0.2}, {side: lead, lift: 0.655, plant: 0.74, to: 0.88}, {side: lead, lift: 0.84, plant: 0.955, to: guardLead}}
	} else {
		for _, k := range cutKeys(s.style, kind, 0.48) {
			k.t *= 0.86
			keys = append(keys, k)
		}
		hit := keys[slices.IndexFunc(keys, func(k strikeKey) bool { return k.hit })].t
		s.steps = []actionStep{{side: lead, lift: 0.36, plant: hit - 0.015, to: 0.9}, {side: lead, lift: 0.74, plant: 0.9, to: guardLead}}
	}
	last := keys[len(keys)-1].t
	recover.t = last + 0.6*(1-last)
	s.keys = append(keys, recover, at(1, guard))
	// Intensity scales how far the body leaves the guard, not the weapon's path.
	for i := range s.keys {
		k := &s.keys[i]
		for _, f := range [][2]*float64{{&k.hipsYaw, &guard.hipsYaw}, {&k.yaw, &guard.yaw}, {&k.lean, &guard.lean}, {&k.bend, &guard.bend}, {&k.drop, &guard.drop}, {&k.shift, &guard.shift}, {&k.sway, &guard.sway}, {&k.heel, &guard.heel}} {
			*f[0] = *f[1] + (*f[0]-*f[1])*a.intensity
		}
	}
	// A foot long for its leg, as a gnome's boot, would lift its heel a leg's length and its shaft out of the clothes: the heel comes up no further than a run's.
	for _, l := range rig.legs {
		if l.Side != s.side {
			continue
		}
		most := math.Asin(min(1, 0.24*stepLeg(S, rig.legs)/l.ToeZ())) * 180 / math.Pi
		for i := range s.keys {
			s.keys[i].heel = min(s.keys[i].heel, most)
		}
	}
	for i := range s.steps {
		s.steps[i].to = guardLead + (s.steps[i].to-guardLead)*a.intensity
	}
	if a.duration <= 0 {
		a.duration = strikeTimes[s.style] * froude
		switch kind {
		case WeaponTwoHand:
			a.duration *= 1.2
		case WeaponDagger, WeaponUnarmed:
			a.duration *= 0.8
		}
	}
	s.rep = &animcore.StrikeReport{Weapon: kind, Style: s.style, Held: s.weapon.name}
	return nil
}

// quantize puts the strike's keys and steps in seconds, its hits and footfalls on frames, and marks them.
func (s *strike) quantize(a *action, fps float64) {
	snap := func(t float64) float64 { return math.Round(t*fps) / fps }
	for i := range s.steps {
		st := &s.steps[i]
		st.lift, st.plant = snap(st.lift*a.duration), snap(st.plant*a.duration)
		st.plant = max(st.plant, st.lift+2/fps)
	}
	for i := range s.keys {
		k := &s.keys[i]
		k.t *= a.duration
		if k.hit {
			k.t = snap(k.t)
			a.events = append(a.events, animcore.GaitEvent{Time: animcore.R6(k.t), Name: "hit", Payload: a.sideName})
		}
	}
	if !s.loop {
		// The clip's last frame is the guard at rest.
		s.keys[len(s.keys)-1].t = snap(a.duration)
	}
	for i := 1; i < len(s.keys); i++ {
		s.keys[i].t = max(s.keys[i].t, s.keys[i-1].t+0.25/fps)
	}
	if s.loop {
		return
	}
	for _, k := range s.keys {
		if k.name != "" {
			s.rep.Moments = append(s.rep.Moments, animcore.StrikeMoment{Name: k.name, Time: animcore.R6(snap(k.t))})
		}
	}
	// The last key is the guard again.
	s.rep.Moments = s.rep.Moments[:len(s.rep.Moments)-1]
}

// foot is leg i's foot at t: standing turned out where its last step set it, or stepping, its toe up to land on the heel.
func (s *strike) foot(a *action, g *gaitPose, i int, t float64) (z, lift, toe float64, down bool) {
	l := g.legs[i]
	z = guardRear
	if l.Side != s.side {
		z = guardLead
	}
	for _, st := range s.steps {
		if st.side != l.Side || t <= st.lift {
			continue
		}
		if t >= st.plant {
			z = st.to
			continue
		}
		x := (t - st.lift) / (st.plant - st.lift)
		return s.stance * (z + (st.to-z)*animcore.Ease(x)), stepLift * math.Sin(math.Pi*x), 0.3 * math.Sin(math.Pi*x) * math.Sin(math.Pi*x), false
	}
	return s.stance * z, 0, 0, true
}

// fitStance brings the feet and the lunge as close together as the legs need to reach the ground at every one of times.
func (s *strike) fitStance(g *gaitPose, times []float64) {
	reaches := func() bool {
		for _, t := range times {
			b, feet, err := g.Pose(t, 0)
			if err != nil {
				return true
			}
			for i, hip := range g.upperJoints(b) {
				d := feet[i].Ankle.Sub(hip)
				if math.Hypot(float64(d.X), float64(d.Z)) > 0.97*g.legs[i].Length*g.p.Reach {
					return false
				}
			}
		}
		return true
	}
	for s.stance > 0.25 && !reaches() {
		s.stance -= 0.05
	}
}

// pose is the strike's body and feet at t, the arms left for solve.
func (s *strike) pose(a *action, g *gaitPose, t, drop float64) (animcore.BodyPose, [2]animcore.FootPose) {
	k := s.at(t)
	S, deg, w := g.S, math.Pi/180, s.side
	// The guard breathes twice while the weight goes from the back foot to the front one and home.
	var breath, sway float64
	if s.loop {
		tau := t / a.duration
		breath = (1 - math.Cos(4*math.Pi*tau)) / 2
		sway = math.Sin(2 * math.Pi * tau)
	}
	// A turn toward the weapon's side takes the shoulder back: the left's to the left, about +Y.
	yaw, hy := w*k.yaw*deg, w*(k.hipsYaw+3*sway)*deg
	lean, bend := (k.lean-2.5*breath)*deg, -w*(k.bend-1.5*sway)*deg
	var b animcore.BodyPose
	b.HipsPos = g.rp.RestG[g.hips].Pos.Add(tvec(w*(k.sway-0.02*sway)*S, -(k.drop-0.018*breath)*S-drop, s.stance*(k.shift+0.03*sway)*S))
	b.HipsRot = animcore.RotY(hy).Mul(animcore.RotX(0.35 * lean))
	b.Spine = tilt(animcore.RotY(hy+0.35*(yaw-hy)).Mul(animcore.RotX(0.65*lean)), 0.5*bend)
	b.Chest = tilt(animcore.RotY(hy+0.8*(yaw-hy)).Mul(animcore.RotX(0.9*lean)), 0.85*bend)
	b.UpperChest = tilt(animcore.RotY(yaw).Mul(animcore.RotX(lean)), bend)
	if g.upperChest < 0 {
		b.Chest = b.UpperChest
	}
	// The eyes stay on the enemy: the head turns back out of the trunk's turn and up out of its lean.
	b.Neck = animcore.RotY(0.5 * yaw).Mul(animcore.RotX(0.5 * lean))
	b.Head = animcore.RotY(0.12 * yaw).Mul(animcore.RotX(0.22*lean + 0.03))
	b.ArmRot = func(arm animcore.GaitArm) math3d.Quat { return math3d.QuatIdentity() }
	b.ElbowOf = func(arm animcore.GaitArm) float64 { return restElbow * deg }
	b.ShoulderRot = func(arm animcore.GaitArm) math3d.Quat {
		v := k.off
		if arm.Side == w {
			v = k.hand
		}
		// The collarbone follows the arm up and round to the front.
		up, ahead := max(0, v[1]), max(0, v[2])
		return animcore.RotY(-arm.Side * 0.22 * ahead).Mul(animcore.RotZ(arm.Side * 0.4 * up))
	}
	b.Detail = func(d *animcore.DetailState) {
		grip := animcore.RelaxedCurl + 0.5
		// A free hand hangs loosely open: closed on nothing it looks as if it had missed the weapon.
		d.Hand = [2]float64{animcore.RelaxedCurl, animcore.RelaxedCurl}
		if s.weapon.kind == WeaponUnarmed || s.weapon.kind == WeaponTwoHand || s.weapon.kind == WeaponSpear {
			d.Hand = [2]float64{grip, grip}
		}
		d.Hand[animcore.HandIndex(s.arm)] = grip
		if !s.loop {
			for _, x := range s.keys {
				if x.hit {
					d.Jaw = max(d.Jaw, 6*deg*max(0, 1-math.Abs(t-x.t)/0.2))
					d.Blink = max(d.Blink, 0.35*max(0, 1-math.Abs(t-x.t)/0.08))
				}
			}
		} else {
			d.Blink = animcore.BlinkAt(t, []float64{0.4 * a.duration})
		}
		d.Yaw, d.Pitch = -0.06*yaw, 0.1*lean
	}
	var feet [2]animcore.FootPose
	hips := g.upperJoints(b)
	for i, l := range g.legs {
		z, lift, toe, down := s.foot(a, g, i, t)
		out := 0.0
		pitch := toe
		if l.Side == w {
			out = 0.05
			pitch = -k.heel * deg
		}
		base := tvec(w*out*S, lift*S, z*S)
		f := turnedFoot(l, base, s.footYaw[i], pitch)
		if down {
			// A heel comes up as far as the leg needs to reach the ball of the foot.
			reach := 0.99 * l.Length
			for n := 0; n < 24 && float64(f.Ankle.Sub(hips[i]).Len()) > reach && pitch > -1.05; n++ {
				pitch -= 0.04
				f = turnedFoot(l, base, s.footYaw[i], pitch)
			}
			f.Down = true
		}
		f.Knee = animcore.RotY(0.8*s.footYaw[i] + 0.2*hy).RotateVec3(tvec(0, 0, 1))
		feet[i] = f
	}
	return b, feet
}

// turnedFoot is leg l's foot moved by off from where it stands, turned yaw about the vertical and pitched toe up, standing on the point of its sole lowest at that pitch.
func turnedFoot(l animcore.GaitLeg, off math3d.Vec3, yaw, pitch float64) animcore.FootPose {
	ankle, contact, pivot := l.Rolled(pitch, math3d.Vec3{})
	turn := animcore.RotY(yaw)
	at := math3d.Vec3{X: l.Ankle.X, Y: l.SoleY, Z: l.Ankle.Z}
	place := func(p math3d.Vec3) math3d.Vec3 { return at.Add(off).Add(turn.RotateVec3(p.Sub(at))) }
	return animcore.FootPose{Ankle: place(ankle), Contact: place(contact), Pivot: pivot, Pitch: pitch, Yaw: yaw}
}

// mapSide turns v, out to side, up and ahead, into model space.
func mapSide(v [3]float64, side float64) math3d.Vec3 { return tvec(side*v[0], v[1], v[2]) }

// correction is how far the blade is turned, a rotation vector, and its hand moved at t to stay clear of the body.
func (s *strike) correction(t float64) (turn, push math3d.Vec3) {
	n := len(s.turn)
	if n == 0 {
		return turn, push
	}
	x := min(float64(n-1), max(0, t/s.step))
	i := min(int(x), n-1)
	j := min(i+1, n-1)
	f := float32(x - float64(i))
	return s.turn[i].Lerp(s.turn[j], f), s.push[i].Lerp(s.push[j], f)
}

// solve turns the arms of local, the rest of the pose at t already set, so the weapon's hand is where the strike's path has it with the blade along it, and the other hand is on the grip or keeping balance.
func (s *strike) solve(g *gaitPose, local []math3d.Transform, t float64) {
	k := s.at(t)
	rp := g.rp
	arm := s.arm
	if s.loop && g.Act != nil && g.Act.duration > 0 {
		// The hands rise and fall with the chest and give with the weight, and the blade nods after them.
		tau := t / g.Act.duration
		breath, late := (1-math.Cos(4*math.Pi*tau))/2, math.Sin(2*math.Pi*tau-0.9)+math.Sin(0.9)
		k.hand[1], k.hand[2] = k.hand[1]+0.03*breath, k.hand[2]-0.02*late
		k.off[1], k.off[2] = k.off[1]+0.03*breath, k.off[2]-0.02*late
		k.blade[0], k.blade[2] = k.blade[0]+0.045*late, k.blade[2]-0.05*breath
	}
	if arm.Lower < 0 || arm.Hand < 0 {
		// One bone: it points at the hand's place.
		gl := rp.Globals(local)
		aim := arm.Lower
		if aim < 0 {
			aim = arm.Hand
		}
		dir := math3d.Vec3{Y: -1}
		if aim >= 0 {
			dir = rp.RestG[aim].Pos.Sub(rp.RestG[arm.Upper].Pos)
		} else if arm.Hang == math3d.QuatIdentity() {
			dir = rp.RestG[arm.Upper].Rot.RotateVec3(math3d.Vec3{Y: 1})
			if dir.Y > 0.5 {
				dir = math3d.Vec3{Y: -1}
			}
		}
		// An arm that bends holds its hand overhead with the upper arm only part of the way up, and ahead.
		h := k.hand
		if up := h[1]; up > 0 {
			h[1], h[2] = 0.6*up, h[2]+0.4*up
		}
		q := animcore.QuatFromTo(dir, mapSide(h, s.side)).Mul(rp.RestG[arm.Upper].Rot)
		local[arm.Upper].Rot = rp.ParentG(gl, arm.Upper).Rot.Inverse().Mul(q).Norm()
		return
	}
	face := s.facing
	if face == (math3d.Quat{}) {
		face = math3d.QuatIdentity()
	}
	mapSide := func(v [3]float64, side float64) math3d.Vec3 { return face.RotateVec3(mapSide(v, side)) }
	A := arm.Length
	turn, push := s.correction(t)
	gl := rp.Globals(local)
	shoulder := gl[arm.Upper].Pos
	goal := shoulder.Add(mapSide(k.hand, s.side).Scale(float32(A))).Add(push)
	two := s.weapon.kind == WeaponTwoHand || s.weapon.kind == WeaponSpear
	blade := mapSide(k.blade, s.side).Norm()
	if a := float64(turn.Len()); a > 1e-9 {
		blade = math3d.QuatFromAxisAngle(turn.Scale(float32(1/a)), float32(a)).RotateVec3(blade)
	}
	var spacing float64
	if two && s.hasOff {
		// The other hand holds the grip behind the first, or a spear ahead of it, as far along as it reaches, the first giving way until both do.
		o := s.off
		os := gl[o.Upper].Pos
		spacing = -min(0.3*A, max(0.1*A, 0.8*s.weapon.back))
		if s.weapon.back < 0.12*A {
			// Held by the end of its handle, the grip runs on past the first hand.
			spacing = 0.12 * A
		}
		if s.weapon.kind == WeaponSpear {
			spacing = 0.75 * A
		}
		for range 12 {
			if s.weapon.kind == WeaponSpear {
				spacing = 0.75 * A
				for spacing > 0.16*A && float64(goal.Add(blade.Scale(float32(spacing))).Sub(os).Len()) > 0.96*o.Length {
					spacing -= 0.03 * A
				}
			}
			second := goal.Add(blade.Scale(float32(spacing)))
			if lack := s.before(rp, gl, second); lack.LenSq() > 0 {
				goal, second = goal.Add(lack), second.Add(lack)
			}
			if d := second.Sub(os); float64(d.Len()) > 0.97*o.Length {
				goal = goal.Add(d.Scale(float32(0.97*o.Length/float64(d.Len()) - 1)))
			}
			if d := goal.Sub(shoulder); float64(d.Len()) > 0.993*A {
				goal = shoulder.Add(d.Scale(float32(0.993 * A / float64(d.Len()))))
			}
		}
	}
	// A hand on the shoulder itself has no elbow to bend, and one past the arm's length none to reach with.
	reach := func(goal, shoulder math3d.Vec3, A float64) math3d.Vec3 {
		d := goal.Sub(shoulder)
		n := float64(d.Len())
		if n < 1e-6 {
			return shoulder.Add(tvec(0, -0.4*A, 0))
		}
		return shoulder.Add(d.Scale(float32(min(0.993*A, max(0.36*A, n)) / n)))
	}
	// place puts the hand of arm, i in lay, at to. The elbow hangs out and down, behind a hand drawn close to its shoulder, as the free hand's is all along, and goes out to the side of a hand raised.
	var bends [2]math3d.Vec3
	place := func(i int, arm animcore.GaitArm, to math3d.Vec3) {
		gl := rp.Globals(local)
		d := to.Sub(gl[arm.Upper].Pos)
		back := 1.0
		if i == 0 || two {
			back = 1 - animcore.Smoothstep(0.45, 0.75, float64(d.Len())/arm.Length)
		}
		high := animcore.Smoothstep(0.1, 0.6, float64(d.Y)/arm.Length)
		mix := func(low, close, raised float64) float64 {
			v := low + (close-low)*back
			return v + (raised-v)*high
		}
		pole := face.RotateVec3(tvec(arm.Side*mix(0.55, 0.5, 0.85), mix(-0.8, -0.35, -0.1), mix(-0.35, -0.8, 0.25)))
		out := rejection(pole, d)
		sure := float64(out.LenSq() / pole.LenSq())
		if out.Len() < 1e-4 {
			out = rejection(math3d.Vec3{Y: -1}, d)
		}
		out, _ = elbowSide(rp, gl, arm, to, out.Norm(), elbowLimit)
		s.saw(i, layElbow, out, d.Norm(), sure)
		if s.seen != nil {
			s.seen[i].past = elbowPast(rp, gl, arm, to, elbowLimit+5*math.Pi/180)
		}
		if way, ok := s.laid(i, layElbow, t, out, d); ok {
			out, _ = elbowSide(rp, gl, arm, to, way, elbowLimit+10*math.Pi/180)
		}
		// The elbow folds the forearm away from where it points.
		bends[i] = out.Scale(-1)
		bendArm(rp, local, arm, to, out)
	}
	// grasp is the turn of hand i on a grip along grip in it, a hand that points along in its own frame, that has the blade along blade, rolled about it by roll, the more surely the nearer cut is to 1.
	grasp := func(i int, arm animcore.GaitArm, grip, along, blade math3d.Vec3, roll, cut float64) math3d.Quat {
		gl := rp.Globals(local)
		fore := gl[arm.Hand].Pos.Sub(gl[arm.Lower].Pos).Norm()
		side := besideForearm(fore, blade)
		if s.seen != nil {
			s.seen[i].thumb = bends[i]
		}
		s.saw(i, laySide, side, fore, min(1, float64(rejection(blade, fore).LenSq())/math.Pow(math.Sin(wristBend), 2)))
		side, _ = s.laid(i, laySide, t, side, fore)
		blade = tipBlade(fore, blade, side)
		q := math3d.QuatFromAxisAngle(blade, float32(roll)).Mul(turnHand(grip, along, blade, fore))
		palm := rejection(q.RotateVec3(along), blade).Norm()
		s.saw(i, layPalm, palm, blade, max(4*cut, math.Pow(max(0, float64(rejection(fore, blade).LenSq())-0.1), 2)))
		if way, ok := s.laid(i, layPalm, t, palm, blade); ok {
			q = math3d.QuatFromAxisAngle(blade, float32(turnFrom(palm, way, blade))).Mul(q)
		}
		return q.Norm()
	}
	goal = reach(goal, shoulder, A)
	place(0, arm, goal)
	gl = rp.Globals(local)
	if s.weapon.kind != WeaponUnarmed && s.weapon.length > 0 {
		// The forearm rolls the edge into the cut as far as it comfortably goes.
		roll, w := s.cutting(t)
		q := grasp(0, arm, s.weapon.blade, s.weapon.along, blade, w*roll, w)
		local[arm.Hand].Rot = rp.ParentG(gl, arm.Hand).Rot.Inverse().Mul(q).Norm()
		s.roll(rp, local, arm, 0, t)
	}
	if !s.hasOff {
		return
	}
	o := s.off
	gl = rp.Globals(local)
	os := gl[o.Upper].Pos
	free := mapSide(k.off, o.Side)
	if n := float64(free.Len()); s.weapon.kind != WeaponUnarmed && n > 1e-6 {
		// The free arm trails behind the body all but straight, as an arm swung back does.
		free = free.Scale(float32(1 + animcore.Smoothstep(0, 0.6, 0.6-k.off[2])*(max(n, 0.9)/n-1)))
	}
	to := os.Add(free.Scale(float32(o.Length)))
	if !two && s.weapon.kind != WeaponUnarmed {
		to = s.offBlade(to, goal, blade, mapSide([3]float64{1, 0, 0}, o.Side), o.Length)
	}
	if two {
		to = goal.Add(blade.Scale(float32(spacing)))
	}
	hold := func(to math3d.Vec3) {
		if two {
			to = to.Add(s.before(rp, gl, to))
		}
		place(1, o, reach(to, os, o.Length))
	}
	hold(to)
	if !two {
		return
	}
	if s.weapon.length > 0 && s.weapon.offGrip.Len() > 0 {
		// Both palms lie on the handle, not both wrists: where the other hand's wrist goes depends on how its forearm comes to it.
		first := unscaled(rp.Globals(local)[arm.Hand])
		at := first.TransformPoint(s.weapon.grip.Add(s.weapon.blade.Scale(float32(spacing))))
		shaft := first.Rot.RotateVec3(s.weapon.blade)
		for range 4 {
			hold(at.Sub(grasp(1, o, s.weapon.offBlade, s.weapon.offAlong, shaft, 0, 0).RotateVec3(s.weapon.offGrip)))
		}
		blade = shaft
	}
	gl = rp.Globals(local)
	q := grasp(1, o, s.weapon.offBlade, s.weapon.offAlong, blade, 0, 0)
	local[o.Hand].Rot = rp.ParentG(gl, o.Hand).Rot.Inverse().Mul(q).Norm()
	s.roll(rp, local, o, 1, t)
}

// offBlade is to, where the free hand goes, moved away from the blade that runs from the weapon's hand at grip along blade, the more the nearer it is, so that the hand of an arm reach long does not lie on it; side is the way it goes off one it is right on.
func (s *strike) offBlade(to, grip, blade, side math3d.Vec3, reach float64) math3d.Vec3 {
	// The hand reaches past its wrist, so it starts to give way from as far off as it is long and a half, and stays half that away.
	near := 0.52 * reach
	along := min(max(float64(to.Sub(grip).Dot(blade)), 0), s.weapon.length)
	off := to.Sub(grip.Add(blade.Scale(float32(along))))
	d := float64(off.Len())
	if d >= near {
		return to
	}
	way := off.Add(rejection(side, blade).Scale(float32(0.1 * (near - d))))
	return to.Add(way.Norm().Scale(float32((near - d) * (near - d) / (2 * near))))
}

// before is how far the other hand of a grip in both must go ahead from at to pass before its own shoulder in the pose gl instead of through it, where the arm folded shut would spring from below it to above.
func (s *strike) before(rp *animclipedit.RigPose, gl []math3d.Transform, at math3d.Vec3) math3d.Vec3 {
	o := s.off
	trunk := trunkTurn(rp, gl, o)
	d := trunk.Inverse().RotateVec3(at.Sub(gl[o.Upper].Pos)).Scale(float32(1 / o.Length))
	const clear = 0.44
	across := float64(d.X*d.X+d.Y*d.Y) / (clear * clear)
	if across >= 1 {
		return math3d.Vec3{}
	}
	return trunk.RotateVec3(tvec(0, 0, max(0, clear*(1-across)-float64(d.Z))*o.Length))
}

// elbowLimit is how far, in radians, a strike's elbow bends from its own side.
const elbowLimit = 75 * math.Pi / 180

// relaxRounds is how many times a strike's frames are moved off the body, the head and the ground, each time by part of what they lack.
const relaxRounds = 120

// even is how much of its distance to its neighbours' mean a correction gives up in the first of those rounds, ever less up to half of them.
const even = 0.2

// edgeRoll is how far, in radians, the forearm turns a blade off its natural grip to bring the edge into the cut.
const edgeRoll = 50 * math.Pi / 180

// cutting is the roll of the cut nearest t and how much of a cut the blade's middle makes at t on its planned path, from 0 in the guard to 1 at the speed of a hit.
func (s *strike) cutting(t float64) (roll, w float64) {
	if len(s.rolls) == 0 {
		return 0, 0
	}
	near := math.Inf(1)
	n := 0
	for _, k := range s.keys {
		if k.hit {
			if d := math.Abs(t - k.t); d < near && n < len(s.rolls) {
				near, roll = d, s.rolls[n]
			}
			n++
		}
	}
	const h = 1.0 / 240
	mid := func(t float64) math3d.Vec3 {
		k := s.at(t)
		return mapSide(k.hand, s.side).Add(tvec(0, 0, k.shift)).Add(mapSide(k.blade, s.side).Norm())
	}
	v := mid(t + h).Sub(mid(t - h)).Scale(1 / (2 * h))
	return roll, animcore.Smoothstep(3, 9, float64(v.Len()))
}

// beside is the side of the head, 1 to the left and -1 to the right, a grip in both hands is raised on at t, up to the hit of the cut it winds up for: the hands carry it from the guard before the body to there round the front of the face, never through the head. It is 0 in one hand and when no cut follows.
func (s *strike) beside(rp *animclipedit.RigPose, t float64) float64 {
	if s.weapon.kind != WeaponTwoHand {
		return 0
	}
	hit := slices.IndexFunc(s.keys, func(k strikeKey) bool { return k.hit && k.t >= t })
	for i := hit; i >= 0; i-- {
		if k := s.keys[i]; k.name == "Wind-up" {
			mid := rp.RestG[s.arm.Upper].Pos.X
			if s.hasOff {
				mid -= (mid + rp.RestG[s.off.Upper].Pos.X) / 2
			}
			return math.Copysign(1, float64(mid)+s.side*k.hand[0]*s.arm.Length)
		}
	}
	return 0
}

// frame returns the whole pose of g's strike at t.
func (s *strike) frame(g *gaitPose, t float64) []math3d.Transform {
	local, feet, _ := g.Body(t, g.drop)
	g.SolveLegs(local, feet)
	s.solve(g, local, t)
	return local
}

// plan finds how the blade must be turned and its hand moved at every frame to keep clear of the body and the ground, and measures the strike.
func (s *strike) plan(doc *gltf.Document, a *action, g *gaitPose, times []float64) {
	rp := g.rp
	s.floor = float64(min(g.legs[0].SoleY, g.legs[1].SoleY))
	n := len(times)
	s.step = times[1] - times[0]
	w := s.weapon
	relax := func(lo, hi, rounds int, spread bool) {}
	margin, give := 0.03*g.S, float32(even)
	if w.length > 0 && w.kind != WeaponUnarmed {
		s.body, s.samples = bodyCapsules(doc, g, s.arm), w.samplesOf(s.arm.Length)
		s.turn, s.push = make([]math3d.Vec3, n), make([]math3d.Vec3, n)
		// relax moves the corrections of frames lo to hi until the blade clears, spread over their neighbours so it swings round what it would have cut through.
		relax = func(lo, hi, rounds int, spread bool) {
			least, turn, push := math.Inf(1), s.turn, s.push
			for round := range rounds {
				dt, dp := make([]math3d.Vec3, n), make([]math3d.Vec3, n)
				worst := 0.0
				for i := lo; i <= hi; i++ {
					gl := rp.Globals(s.frame(g, times[i]))
					base, tip := w.ends(gl, s.arm)
					body, ground := s.clearance(gl, base, tip, margin, s.beside(rp, times[i]), give == 0)
					if fist, out := s.fistGap(gl, base, margin); fist > 0 {
						worst = max(worst, fist)
						dp[i] = out.Scale(float32(0.8 * fist))
					}
					worst = max(worst, body.pen, ground.pen)
					// The body and the ground are cleared together, or a long blade before a short figure goes from the one into the other.
					swing := func(p bladePen, share float64) {
						if p.pen <= 0 {
							return
						}
						arm := tip.Sub(base).Scale(float32(p.where))
						axis := arm.Cross(p.way)
						if l := axis.Len(); l > 1e-9 {
							dt[i] = dt[i].Add(axis.Scale(float32(share * p.pen / float64(l) / max(0.15*w.length, float64(arm.Len())))))
						}
					}
					swing(ground, 1)
					swing(body, 0.7)
					if body.pen > 0 {
						dp[i] = dp[i].Add(body.way.Scale(float32(0.5 * body.pen)))
					}
				}
				if worst < least {
					least, turn, push = worst, slices.Clone(s.turn), slices.Clone(s.push)
				}
				if worst < 0.002*g.S && (!spread || give == 0 || round == 0 || round >= rounds/2) {
					return
				}
				if spread {
					for range 2 {
						dt, dp = blur(dt), blur(dp)
					}
					// The clip still starts and ends in the guard.
					dt[0], dt[n-1], dp[0], dp[n-1] = math3d.Vec3{}, math3d.Vec3{}, math3d.Vec3{}, math3d.Vec3{}
					if give := give * (1 - float32(round)/float32(rounds/2)); give > 0 {
						// A correction far from those of the frames about it would jerk the weapon aside and back: each gives toward its neighbours, and what clears the body again gives way with them.
						for i := 1; i < n-1; i++ {
							dt[i] = dt[i].Add(s.turn[i-1].Add(s.turn[i+1]).Scale(0.5).Sub(s.turn[i]).Scale(give))
							dp[i] = dp[i].Add(s.push[i-1].Add(s.push[i+1]).Scale(0.5).Sub(s.push[i]).Scale(give))
						}
					}
				}
				for i := range dt {
					s.turn[i] = s.turn[i].Add(dt[i])
					s.push[i] = s.push[i].Add(dp[i])
				}
			}
			if give == 0 {
				// Where the blade finds no way clear of all it is near, the best it came to stays.
				s.turn, s.push = turn, push
			}
		}
		relax(0, 0, 20, false)
		for i := range s.turn {
			s.turn[i], s.push[i] = s.turn[0], s.push[0]
		}
		for range 4 {
			if !s.loop {
				break
			}
			// The guard sways under one correction, for the moment the weapon comes nearest the body.
			near, least := 0, math.Inf(1)
			for i, t := range times {
				gl := rp.Globals(s.frame(g, t))
				base, tip := w.ends(gl, s.arm)
				if gap := s.bodyGap(gl, base, tip); gap < least {
					near, least = i, gap
				}
			}
			relax(near, near, 20, false)
			turn, push := s.turn[near], s.push[near]
			for i := range s.turn {
				s.turn[i], s.push[i] = turn, push
			}
		}
		if !s.loop {
			relax(1, n-2, relaxRounds, true)
		}
	}
	// edges rolls each cut's edge into it, from what it is rolled now.
	edges := func() {
		if w.edge == (math3d.Vec3{}) || w.kind == WeaponUnarmed {
			return
		}
		limit := edgeRoll
		if w.kind == WeaponTwoHand || w.kind == WeaponSpear || w.kind == WeaponDagger {
			// Bent arms carry a grip in two hands, and roll it farther, as a hand does a short blade.
			limit *= 1.5
		}
		var rolls []float64
		for _, k := range s.keys {
			if !k.hit {
				continue
			}
			roll := 0.0
			if !k.point {
				if len(rolls) < len(s.rolls) {
					roll = s.rolls[len(rolls)]
				}
				gl, before := rp.Globals(s.frame(g, k.t)), rp.Globals(s.frame(g, k.t-s.step))
				_, tip := w.ends(gl, s.arm)
				_, from := w.ends(before, s.arm)
				q := gl[s.arm.Hand].Rot
				roll += w.edgeOff(q, q.RotateVec3(w.blade), tip.Sub(from))
			}
			rolls = append(rolls, min(limit, max(-limit, roll)))
		}
		s.rolls = rolls
	}
	edges()
	if !s.loop {
		s.steadyArms(g, times)
		// Steady arms bring the blade to the hit another way round than the ones its edge was rolled for.
		edges()
		s.lay, s.turns = [2][layWays][]math3d.Vec3{}, [2][]float64{}
		s.steadyArms(g, times)
		// The roll of the forearm and the steadied hands carry the blade a little, back into what it cleared.
		relax(1, n-2, relaxRounds, true)
		// What is left in the body comes out of it by the least that does, without giving way again.
		margin, give = margin/4, 0
		relax(1, n-2, relaxRounds/2, true)
	}
	s.measure(g, times)
}

// fistGap finds how much farther from the head, hair and helmet included, the fist at grip and the forearm behind it must be to clear margin in the pose gl, and which way is out.
func (s *strike) fistGap(gl []math3d.Transform, grip math3d.Vec3, margin float64) (pen float64, way math3d.Vec3) {
	if s.arm.Lower < 0 || s.arm.Hand < 0 {
		return 0, way
	}
	elbow, wrist := gl[s.arm.Lower].Pos, gl[s.arm.Hand].Pos
	for _, c := range s.body {
		if !c.head {
			continue
		}
		a, b := gl[c.joint].TransformPoint(c.a), gl[c.joint].TransformPoint(c.b)
		for i, p := range []math3d.Vec3{grip, wrist, wrist.Lerp(elbow, 0.4)} {
			thick := 0.11
			if i > 0 {
				thick = 0.08
			}
			at, d := segNear(p, a, b)
			if d = c.wide + thick*s.arm.Length + margin/2 - d; d > pen {
				out := p.Sub(at)
				out.Y *= 0.3
				if out.Len() < 1e-4 {
					out = tvec(s.side, 0, 0.5)
				}
				pen, way = d, out.Norm()
			}
		}
	}
	return pen, way
}

// blur averages each of v with its neighbours, kept as large as the frames that asked.
func blur(v []math3d.Vec3) []math3d.Vec3 {
	out := make([]math3d.Vec3, len(v))
	for i := range v {
		sum := v[i].Scale(0.6)
		if i > 0 {
			sum = sum.Add(v[i-1].Scale(0.3))
		}
		if i+1 < len(v) {
			sum = sum.Add(v[i+1].Scale(0.3))
		}
		out[i] = sum
	}
	return out
}

// measure fills the strike's report from its frames.
func (s *strike) measure(g *gaitPose, times []float64) {
	r, rp, w := s.rep, g.rp, s.weapon
	var before math3d.Vec3
	for _, st := range s.steps {
		r.Lunge = max(r.Lunge, animcore.R6(s.stance*(st.to-guardLead)*g.S))
	}
	clear, ground := math.Inf(1), math.Inf(1)
	hit, point := math.Inf(1), false
	for _, k := range s.keys {
		if k.hit && k.t < hit {
			hit, point = k.t, k.point
		}
	}
	for i, t := range times {
		gl := rp.Globals(s.frame(g, t))
		hand := s.arm.Hand
		if hand < 0 {
			return
		}
		base, tip := gl[hand].Pos, gl[hand].Pos
		if w.length > 0 && w.kind != WeaponUnarmed {
			base, tip = w.ends(gl, s.arm)
			clear = min(clear, s.bodyGap(gl, base, tip))
			for _, f := range s.samples {
				ground = min(ground, float64(base.Lerp(tip, float32(f)).Y)-s.floor)
			}
		}
		if i > 0 {
			r.TipSpeed = max(r.TipSpeed, float64(tip.Sub(before).Len())/(t-times[i-1]))
		}
		if math.Abs(t-hit) < 1e-4 {
			r.Reach = animcore.R6(float64(tip.Z))
			if i > 0 && !point && w.length > 0 {
				q := gl[hand].Rot
				r.EdgeOff = animcore.R6(math.Abs(w.edgeOff(q, q.RotateVec3(w.blade), tip.Sub(before))) * 180 / math.Pi)
			}
			if s.arm.Lower >= 0 {
				a, b := gl[s.arm.Lower].Pos.Sub(gl[s.arm.Upper].Pos).Norm(), gl[hand].Pos.Sub(gl[s.arm.Lower].Pos).Norm()
				r.Elbow = animcore.R6(180 - math.Acos(min(1, max(-1, float64(a.Dot(b)))))*180/math.Pi)
			}
		}
		before = tip
	}
	r.TipSpeed = animcore.R6(r.TipSpeed)
	if !math.IsInf(clear, 1) {
		r.BodyGap, r.GroundGap = animcore.R6(clear), animcore.R6(ground)
	}
}
