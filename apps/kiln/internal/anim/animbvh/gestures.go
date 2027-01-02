package animbvh

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// waveDuration is how long a wave lasts in seconds, and waveUp and waveDown when, in parts of it, the hand starts and stops swinging. A figure of any size waves as fast.
const (
	waveDuration = 2.7
	waveUp       = 0.16
	waveDown     = 0.82
)

// waveSwings is how many times the hand goes over and back.
const waveSwings = 3

// How raised arms move, in degrees: the hand of a wave swings up to waveFlick past its forearm, waveLag of a full swing's 360 behind it, the collar bone lifts the shoulder by raiseCollar, or waveCollar for a wave, and the arm leans raiseAhead forward unless it has to go round the head.
const (
	waveFlick   = 14.0
	waveLag     = 45.0
	raiseCollar = 16.0
	waveCollar  = 26.0
	raiseAhead  = 4.0
)

// waveTilt and wideTilt are how far in degrees the head tips away from a waving hand, a slim head and one as wide as the arm is long or wider.
const (
	waveTilt = 6.0
	wideTilt = 12.0
)

// gesture is a clip whose hands go up beside the head, or to it in a salute, planned for the figure: as clear of the head, and what it wears, as the arms reach.
type gesture struct {
	kind     string
	duration float64
	arms     []*gestureArm
}

// gestureArm is how one arm of a gesture is raised, in the frame of an upright trunk: its upper arm raised out degrees from straight down and its forearm leaning lean degrees out from straight up midway through its swing, which takes them swingOut and swingLean further out and back, and both ahead degrees forward. The hand bends cant degrees from the forearm toward the head. A salute instead holds the upper arm along up and the forearm along fore.
type gestureArm struct {
	arm                            animcore.GaitArm
	out, lean, swingOut, swingLean float64
	flick, ahead, cant, collar     float64
	up, fore                       math3d.Vec3
	// palm is the way the palm faces at rest, and face the way it is turned in the gesture.
	palm, face math3d.Vec3
	weapon     *heldWeapon
}

// planGesture plans the gesture a for the arms of g, keeping off the body but for what skip reports, by node and primitive. held is what the hands hold.
func planGesture(doc *gltf.Document, g *gaitPose, a *action, held [2]*heldWeapon, skip func(node, prim int) bool) *gesture {
	ge := &gesture{kind: a.kind, duration: a.duration}
	body, points := restParts(doc, g.rp, g.arms, true, skip)
	for i, arm := range g.arms {
		if !a.both && arm.Side != a.side {
			continue
		}
		w := &gestureArm{arm: arm, weapon: held[animcore.HandIndex(arm)], face: math3d.Vec3{Z: 1}, ahead: raiseAhead, collar: raiseCollar}
		// An arm brought down to hang from the pose it was modelled in has its palm to the thigh.
		w.palm = arm.Hang.Inverse().RotateVec3(math3d.Vec3{X: float32(-arm.Side)})
		if hr := g.det.Hands[animcore.HandIndex(arm)]; hr.Palm.LenSq() > 0.5 {
			w.palm = hr.Palm
		}
		switch a.kind {
		case GaitWave:
			// The forearm stands beside the head and swings some 50 degrees from side to side, the upper arm a little with it.
			w.out, w.lean, w.swingOut, w.swingLean, w.flick, w.collar = 122, 14, 3, 25, waveFlick, waveCollar
		case GaitCheer:
			w.out, w.lean, w.swingOut, w.swingLean = 128, 24, 16, 6
		case GaitGuardSalute:
			w.face = tvec(0, -0.6, 0.8)
			w.up, w.fore = w.along(90, 0), tvec(-arm.Side*0.6, 0.7, 0.3).Norm()
		}
		ge.arms = append(ge.arms, w)
		if arm.Lower < 0 || arm.Hand < 0 {
			// An arm of one bone swings whole.
			w.out, w.lean, w.swingOut = 140, 40, 24*math.Copysign(1, w.swingOut)
			continue
		}
		if f := newGestureField(g, w, body, points[i], a.kind == GaitWave); f != nil {
			switch a.kind {
			case GaitGuardSalute:
				f.planSalute(g.rp, w)
			default:
				f.planRaise(g.rp, w, a)
			}
			if a.kind == GaitWave {
				for k := range a.keys {
					// The keys tip the head by waveTilt, for a figure with a wide head too little.
					a.keys[k].headRoll *= f.tilt / waveTilt
				}
			}
		}
	}
	return ge
}

// along is the way the upper arm points, raised out degrees to its side and ahead degrees forward.
func (w *gestureArm) along(out, ahead float64) math3d.Vec3 {
	deg := math.Pi / 180
	sin, cos := math.Sincos(out * deg)
	return tvec(w.arm.Side*sin*math.Cos(ahead*deg), -cos, sin*math.Sin(ahead*deg)).Norm()
}

// at is where the upper arm and the forearm point with the hand swing of the way out, from -1 to 1.
func (w *gestureArm) at(swing float64) (up, fore math3d.Vec3) {
	if w.fore != (math3d.Vec3{}) {
		return w.up, w.fore
	}
	deg := math.Pi / 180
	sin, cos := math.Sincos((w.lean + w.swingLean*swing) * deg)
	return w.along(w.out+w.swingOut*swing, w.ahead), tvec(w.arm.Side*sin, cos, math.Sin(w.ahead*deg)).Norm()
}

// turns are the turns from rest, the trunk upright, of the upper arm pointing along up, the elbow bent as an elbow bends, and of the forearm and the hand pointing along fore with the palm turned to face, which the elbow and the wrist share, the hand swung flick degrees out from its cant.
func (w *gestureArm) turns(rp *animclipedit.RigPose, up, fore math3d.Vec3, flick float64) (upper, lower, hand math3d.Quat) {
	deg := math.Pi / 180
	arm := w.arm
	// An arm that hangs bends its elbow to the front.
	upper = animcore.QuatFromTo(math3d.Vec3{Y: -1}, up)
	if hinge := rejection(fore, up); hinge.Len() > 1e-4 {
		upper = math3d.QuatFromAxisAngle(up, float32(turnFrom(rejection(upper.RotateVec3(math3d.Vec3{Z: 1}), up), hinge, up))).Mul(upper)
	}
	upper = upper.Mul(arm.Hang)
	aim := arm.Lower
	if aim < 0 {
		aim = arm.Hand
	}
	if aim < 0 {
		return upper, upper, upper
	}
	upper = animcore.QuatFromTo(upper.RotateVec3(rp.RestG[aim].Pos.Sub(rp.RestG[arm.Upper].Pos)), up).Mul(upper).Norm()
	if arm.Lower < 0 || arm.Hand < 0 {
		return upper, upper, upper
	}
	straight := animcore.QuatFromTo(upper.RotateVec3(rp.RestG[arm.Hand].Pos.Sub(rp.RestG[arm.Lower].Pos)), fore).Mul(upper).Norm()
	twist := 0.0
	if palm := rejection(straight.RotateVec3(w.palm), fore); palm.Len() > 0.2 {
		twist = min(110*deg, max(-110*deg, turnFrom(palm, rejection(w.face, fore), fore)))
	}
	about := func(share float64) math3d.Quat {
		return math3d.QuatFromAxisAngle(fore, float32(share*twist)).Mul(straight)
	}
	return upper, about(0.6).Norm(), animcore.RotZ(-arm.Side * (flick - w.cant) * deg).Mul(about(1)).Norm()
}

// solve raises the arms of local, the rest of the pose at t already set, as far as the gesture has them then, and swings them.
func (ge *gesture) solve(g *gaitPose, local []math3d.Transform, t float64) {
	x := t / ge.duration
	for _, w := range ge.arms {
		// The elbow bends ahead of the arm's rise and straightens after it has come down.
		raise := func(from, to, back, end float64) float32 {
			return float32(animcore.Smoothstep(from, to, x) * (1 - animcore.Smoothstep(back, end, x)))
		}
		var rise, bend float32
		swing, flick := 0.0, 0.0
		switch ge.kind {
		case GaitWave:
			rise, bend = raise(0, waveUp+0.03, waveDown, 1), raise(0, waveUp-0.02, waveDown+0.02, 1)
			phase := 2 * math.Pi * waveSwings * min(1, max(0, (x-waveUp+0.03)/(waveDown-waveUp+0.03)))
			swing, flick = math.Cos(phase), w.flick*math.Cos(phase-waveLag*math.Pi/180)
		case GaitCheer:
			// Up, a pump and up again.
			rise, bend = raise(0.12, 0.36, 0.64, 0.96), raise(0.12, 0.34, 0.66, 0.98)
			swing = math.Cos(2 * math.Pi * min(1, max(0, (x-0.34)/0.28)))
		case GaitGuardSalute:
			// The elbow goes out to the side first, so that the hand comes to the brow from outside and leaves it so.
			rise, bend = raise(0, 0.18, 0.74, 0.98), raise(0.06, 0.26, 0.66, 0.92)
		}
		if rise > 0 || bend > 0 {
			w.solve(g, local, swing, flick, rise, bend)
		}
	}
}

// solve turns the arm of local, its upper arm rise and its forearm and hand bend of the way from where they are, to swing and flick.
func (w *gestureArm) solve(g *gaitPose, local []math3d.Transform, swing, flick float64, rise, bend float32) {
	rp, arm := g.rp, w.arm
	up, fore := w.at(swing)
	upper, lower, hand := w.turns(rp, up, fore, flick)
	gl := rp.Globals(local)
	trunk := trunkTurn(rp, gl, arm)
	var carried math3d.Vec3
	if w.weapon != nil {
		carried = trunk.Inverse().RotateVec3(gl[max(arm.Hand, 0)].Rot.RotateVec3(w.weapon.blade)).Norm()
	}
	was := trunk.Inverse().Mul(gl[arm.Upper].Rot)
	if arm.Shoulder >= 0 {
		lift := trunk.Mul(animcore.RotZ(arm.Side * w.collar * math.Pi / 180 * float64(rise))).Mul(trunk.Inverse())
		local[arm.Shoulder].Rot = rp.ParentG(gl, arm.Shoulder).Rot.Inverse().Mul(lift).Mul(gl[arm.Shoulder].Rot).Norm()
		gl = rp.Globals(local)
	}
	top := upper.Mul(rp.RestG[arm.Upper].Rot)
	local[arm.Upper].Rot = rp.ParentG(gl, arm.Upper).Rot.Inverse().Mul(trunk).Mul(was.Slerp(top, rise)).Norm()
	if arm.Lower < 0 || arm.Hand < 0 {
		return
	}
	elbow, wrist := lower.Mul(rp.RestG[arm.Lower].Rot), hand.Mul(rp.RestG[arm.Hand].Rot)
	local[arm.Lower].Rot = local[arm.Lower].Rot.Slerp(w.under(rp, arm.Lower, arm.Upper, top, elbow), bend).Norm()
	held := local[arm.Hand].Rot
	local[arm.Hand].Rot = held.Slerp(w.under(rp, arm.Hand, arm.Lower, elbow, wrist), bend).Norm()
	if w.weapon != nil {
		// A weapon is held up, off the head, and its blade goes there from where it was carried in an arc out in front: turned with the hand it would cut across the chest.
		gl = rp.Globals(local)
		out, up := tvec(arm.Side*0.5, 0, 0.87), tvec(arm.Side*0.3, 0.95, 0.1)
		blade := trunk.RotateVec3(carried.Lerp(out, bend).Lerp(out.Lerp(up, bend), bend)).Norm()
		fore := rp.ParentG(gl, arm.Hand).Rot
		turned := fore.Mul(held)
		turned = animcore.QuatFromTo(turned.RotateVec3(w.weapon.blade).Norm(), blade).Mul(turned)
		local[arm.Hand].Rot = fore.Inverse().Mul(turned.Slerp(w.weapon.hold(rp, gl, arm, blade), bend)).Norm()
	}
}

// under is the local rotation of joint j turned to rot below its ancestor above turned to parent, with the joints between them as at rest.
func (w *gestureArm) under(rp *animclipedit.RigPose, j, above int, parent, rot math3d.Quat) math3d.Quat {
	p := rp.Parents[j]
	held := parent
	if p != above && p >= 0 {
		held = parent.Mul(rp.RestG[above].Rot.Inverse()).Mul(rp.RestG[p].Rot)
	}
	return held.Inverse().Mul(rot)
}

// gestureField is what a gesture of one arm is planned against: the body round its raised shoulder as distances, and its outline from the front and from the three-quarter views on either side.
type gestureField struct {
	arm animcore.GaitArm
	S   float64
	// shoulder is where the collar lifts the upper arm's joint, and the rest are the arm at rest: its elbow, its wrist, points of its forearm and its hand and the tip of its fingers.
	shoulder, from, elbow, wrist, tip math3d.Vec3
	fore, hand                        []math3d.Vec3
	// long is the length of the hand, and reach that of the whole arm.
	long, reach float64
	// headFrom and headTo are the lowest and the highest point of the head, headWide how wide it is with what it wears and headMid the middle of it.
	headFrom, headTo, headWide float64
	headMid                    math3d.Vec3
	// tilt is how far in degrees the head tips away from the arm.
	tilt     float64
	outlines [3]*outline
	origin   math3d.Vec3
	cell     float64
	n        int
	dist     []float32
}

// gestureViews are the turns in degrees toward the gesturing arm of the views a gesture is planned for.
var gestureViews = [3]float64{0, 35, -35}

// outline is how far the body reaches out at each height, seen from a view.
type outline struct {
	sin, cos, side float64
	y0, cell       float64
	out            []float64
}

// gap is how far outside the outline p is, seen from its view, at most most.
func (o *outline) gap(p math3d.Vec3, most float64) float64 {
	r := int(math.Floor((float64(p.Y) - o.y0) / o.cell))
	gap := most
	for k := max(0, r-1); k <= min(len(o.out)-1, r+1); k++ {
		gap = min(gap, o.side*float64(p.X)*o.cos-float64(p.Z)*o.sin-o.out[k])
	}
	return gap
}

// newGestureField measures body, its triangles at rest, for the gestures of the arm of w, whose skin has points, with the head tipped away from the arm when tip is set. It is nil when there is nothing to measure.
func newGestureField(g *gaitPose, w *gestureArm, body [][3]math3d.Vec3, points []armPoint, tip bool) *gestureField {
	rp, arm := g.rp, w.arm
	f := &gestureField{arm: arm, S: g.S, from: rp.RestG[arm.Upper].Pos, elbow: rp.RestG[arm.Lower].Pos, wrist: rp.RestG[arm.Hand].Pos}
	f.shoulder = f.from
	if arm.Shoulder >= 0 {
		collar := rp.RestG[arm.Shoulder].Pos
		f.shoulder = collar.Add(animcore.RotZ(arm.Side * w.collar * math.Pi / 180).RotateVec3(f.from.Sub(collar)))
	}
	for _, p := range points {
		if p.hand {
			f.hand = append(f.hand, p.at)
		} else if p.fore {
			f.fore = append(f.fore, p.at)
		}
	}
	if len(body) == 0 || len(f.hand) == 0 {
		return nil
	}
	for _, p := range f.hand {
		if d := float64(p.Sub(f.wrist).Len()); d > f.long {
			f.long, f.tip = d, p
		}
	}
	f.hand, f.fore = thin(f.hand, 160), thin(f.fore, 60)
	f.reach = arm.Length + f.long
	// The head is all the body above the joint it turns on.
	head := float64(f.shoulder.Y) + 0.1*f.reach
	if j, ok := g.idx["Head"]; ok {
		head = float64(rp.RestG[j].Pos.Y)
	}
	lo, hi := math3d.Vec3{X: 1e9, Y: 1e9, Z: 1e9}, math3d.Vec3{X: -1e9, Y: -1e9, Z: -1e9}
	for _, t := range body {
		if min(t[0].Y, t[1].Y, t[2].Y) < float32(head) {
			continue
		}
		for _, p := range t {
			lo = math3d.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
			hi = math3d.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
		}
	}
	if hi.Y <= lo.Y || hi.X <= lo.X || f.long < 1e-6 {
		return nil
	}
	f.headFrom, f.headTo, f.headWide, f.headMid = head, float64(hi.Y), float64(hi.X-lo.X), lo.Add(hi).Scale(0.5)
	if tip {
		body = f.tipHead(body, math3d.Vec3{X: f.headMid.X, Y: float32(head), Z: f.headMid.Z})
	}
	cell := 0.015 * g.S
	for i, view := range gestureViews {
		o := &outline{side: arm.Side, cell: cell}
		o.sin, o.cos = math.Sincos(view * math.Pi / 180)
		turned := make([][3]math3d.Vec3, len(body))
		for k, t := range body {
			for c, p := range t {
				x, z := arm.Side*float64(p.X), float64(p.Z)
				turned[k][c] = tvec(x*o.cos-z*o.sin, float64(p.Y), x*o.sin+z*o.cos)
			}
		}
		seen := newSideField(turned, 1, cell)
		o.y0 = seen.y0
		for r := range seen.rows {
			o.out = append(o.out, float64(slices.Max(seen.out[r*seen.cols:(r+1)*seen.cols])))
		}
		f.outlines[i] = o
	}
	f.measure(body)
	return f
}

// tipHead is body with what is above at, where the head turns, tipped away from the arm: the further the wider the head is for the arm.
func (f *gestureField) tipHead(body [][3]math3d.Vec3, at math3d.Vec3) [][3]math3d.Vec3 {
	f.tilt = waveTilt + (wideTilt-waveTilt)*animcore.Smoothstep(0.4, 1, f.headWide/f.reach)
	turn := animcore.RotZ(f.arm.Side * f.tilt * math.Pi / 180)
	f.headTo = f.headFrom
	out := make([][3]math3d.Vec3, len(body))
	for i, t := range body {
		for k, p := range t {
			if p.Y > at.Y {
				p = turn.RotateVec3(p.Sub(at)).Add(at)
				f.headTo = max(f.headTo, float64(p.Y))
			}
			out[i][k] = p
		}
	}
	return out
}

// thin keeps at most n of points, spread evenly over them.
func thin(points []math3d.Vec3, n int) []math3d.Vec3 {
	if len(points) <= n {
		return points
	}
	out := make([]math3d.Vec3, n)
	for i := range out {
		out[i] = points[i*len(points)/n]
	}
	return out
}

// gestureCells is how many cells the distances round a shoulder have each way.
const gestureCells = 72

// measure fills the distances from the surface of body in a cube round the raised shoulder that the arm does not reach out of, negative inside the body.
func (f *gestureField) measure(body [][3]math3d.Vec3) {
	n := gestureCells
	half := 1.1 * f.reach
	f.n, f.cell = n, 2*half/float64(n-1)
	f.origin = f.shoulder.Sub(tvec(half, half, half))
	f.dist = make([]float32, n*n*n)
	for i := range f.dist {
		f.dist[i] = float32(4 * half)
	}
	cell := float32(f.cell)
	mark := func(p math3d.Vec3) {
		q := p.Sub(f.origin).Scale(1 / cell)
		x, y, z := int(math.Floor(float64(q.X))), int(math.Floor(float64(q.Y))), int(math.Floor(float64(q.Z)))
		if x < 0 || y < 0 || z < 0 || x >= n-1 || y >= n-1 || z >= n-1 {
			return
		}
		for c := range 8 {
			i, j, k := x+c&1, y+c>>1&1, z+c>>2
			d := q.Sub(tvec(float64(i), float64(j), float64(k))).Len() * cell
			at := (k*n+j)*n + i
			f.dist[at] = min(f.dist[at], d)
		}
	}
	far := f.origin.Add(tvec(2*half, 2*half, 2*half))
	for _, t := range body {
		a, b, c := t[0], t[1], t[2]
		if max(a.X, b.X, c.X) < f.origin.X || max(a.Y, b.Y, c.Y) < f.origin.Y || max(a.Z, b.Z, c.Z) < f.origin.Z || min(a.X, b.X, c.X) > far.X || min(a.Y, b.Y, c.Y) > far.Y || min(a.Z, b.Z, c.Z) > far.Z {
			continue
		}
		steps := min(200, int(math.Ceil(float64(max(b.Sub(a).Len(), c.Sub(a).Len(), c.Sub(b).Len())/(0.7*cell)))))
		steps = max(1, steps)
		for i := 0; i <= steps; i++ {
			for j := 0; i+j <= steps; j++ {
				mark(a.Add(b.Sub(a).Scale(float32(i) / float32(steps))).Add(c.Sub(a).Scale(float32(j) / float32(steps))))
			}
		}
	}
	// Two passes over the neighbours already passed carry the distances outward.
	var near [13][3]int
	var step [13]float32
	k := 0
	for dz := -1; dz <= 0; dz++ {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if dz*9+dy*3+dx < 0 {
					near[k], step[k] = [3]int{dx, dy, dz}, cell*float32(math.Sqrt(float64(dx*dx+dy*dy+dz*dz)))
					k++
				}
			}
		}
	}
	pass := func(at, x, y, z, way int) {
		for i, d := range near {
			u, v, w := x+way*d[0], y+way*d[1], z+way*d[2]
			if u >= 0 && v >= 0 && w >= 0 && u < n && v < n && w < n {
				f.dist[at] = min(f.dist[at], f.dist[(w*n+v)*n+u]+step[i])
			}
		}
	}
	for at := range f.dist {
		pass(at, at%n, at/n%n, at/n/n, 1)
	}
	for at := len(f.dist) - 1; at >= 0; at-- {
		pass(at, at%n, at/n%n, at/n/n, -1)
	}
	// A cell is inside the body when at most one of the six ways out of the cube is free of it, so that the holes the arms leave in the trunk do not open it.
	free := make([]uint8, len(f.dist))
	for axis, step := range [3]int{1, n, n * n} {
		across := [2]int{[3]int{n, 1, 1}[axis], [3]int{n * n, n * n, n}[axis]}
		for u := range n {
			for v := range n {
				first := u*across[0] + v*across[1]
				for k := 0; k < n && f.dist[first+k*step] > 0.87*cell; k++ {
					free[first+k*step]++
				}
				for k := n - 1; k >= 0 && f.dist[first+k*step] > 0.87*cell; k-- {
					free[first+k*step]++
				}
			}
		}
	}
	for at, d := range f.dist {
		if free[at] < 2 && d > 0.87*cell {
			f.dist[at] = -d
		}
	}
}

// gap is how far p is from the body.
func (f *gestureField) gap(p math3d.Vec3) float64 {
	q := p.Sub(f.origin).Scale(1 / float32(f.cell))
	most := float32(f.n-1) - 0.001
	q = math3d.Vec3{X: min(most, max(0, q.X)), Y: min(most, max(0, q.Y)), Z: min(most, max(0, q.Z))}
	x, y, z := int(q.X), int(q.Y), int(q.Z)
	u, v, w := q.X-float32(x), q.Y-float32(y), q.Z-float32(z)
	sum := float32(0)
	for c := range 8 {
		share := [2]float32{1 - u, u}[c&1] * [2]float32{1 - v, v}[c>>1&1] * [2]float32{1 - w, w}[c>>2]
		sum += share * f.dist[((z+c>>2)*f.n+y+c>>1&1)*f.n+x+c&1]
	}
	return float64(sum)
}

// gestureGaps are how near the hand and the forearm of a pose come to the body, and how far outside its outline in each view the hand is, all at most a hand's length, and where the tip of the fingers and the middle of the hand are.
type gestureGaps struct {
	hand, fore float64
	outline    [3]float64
	tip, mid   math3d.Vec3
}

// try measures the pose of w pointing along up and fore with the hand swung flick degrees out.
func (f *gestureField) try(rp *animclipedit.RigPose, w *gestureArm, up, fore math3d.Vec3, flick float64) gestureGaps {
	upper, lower, hand := w.turns(rp, up, fore, flick)
	elbow := f.shoulder.Add(upper.RotateVec3(f.elbow.Sub(f.from)))
	wrist := elbow.Add(lower.RotateVec3(f.wrist.Sub(f.elbow)))
	s := gestureGaps{hand: f.long, fore: f.long, outline: [3]float64{f.long, f.long, f.long}, tip: wrist.Add(hand.RotateVec3(f.tip.Sub(f.wrist)))}
	for _, p := range f.hand {
		q := wrist.Add(hand.RotateVec3(p.Sub(f.wrist)))
		s.mid = s.mid.Add(q.Scale(1 / float32(len(f.hand))))
		s.hand = min(s.hand, f.gap(q))
		for i, o := range f.outlines {
			s.outline[i] = min(s.outline[i], o.gap(q, f.long))
		}
	}
	for _, p := range f.fore {
		s.fore = min(s.fore, f.gap(elbow.Add(lower.RotateVec3(p.Sub(f.elbow)))))
	}
	return s
}

// planRaise finds how far out w is raised: the hand clear of the head and outside its outline, near the way w has it. A wave goes as high beside the head as the arm reaches.
func (f *gestureField) planRaise(rp *animclipedit.RigPose, w *gestureArm, a *action) {
	deg := math.Pi / 180
	square := func(x float64) float64 { return x * x }
	short := func(gap, want float64) float64 { return max(0, 1-gap/want) }
	like := *w
	wave := a.kind == GaitWave
	aheads, cants := []float64{like.ahead}, []float64{0}
	// A hand that waves goes above the head, or as near to that as the arm gets when it is not quite straight.
	high := float64(f.shoulder.Y) + 0.3*f.reach
	if wave {
		like.swingLean *= min(1.4, max(0.4, a.intensity))
		aheads, cants = []float64{like.ahead, like.ahead + 14, like.ahead + 28}, []float64{0, 12, 24}
		high = min(f.headTo, float64(f.shoulder.Y)+0.8*f.reach)
	}
	best := math.Inf(1)
	found := like
	// A glove as long as the forearm needs no more room than a hand does, which is some third of its arm: kept as clear as it is long, it would be held out below the head.
	room := min(f.long, 0.3*f.arm.Length)
	apart, outside, weight := 0.55*room, 0.55*room, 2.5
	highest, straight, step := 155.0, 172.0, 8.0
	if wave {
		// A short arm gets its hand up beside a big head only close to it, or a little in front.
		apart, outside, weight = 0.4*room, 0.2*room, 0.8
		highest, straight, step = 165, 176, 6
	}
	for turned := range len(aheads) * len(cants) {
		ahead, cant := aheads[turned/len(cants)], cants[turned%len(cants)]
		for out := 75.0; out <= highest; out += step {
			for lean := -10.0; lean <= 80; lean += 6 {
				try := like
				try.out, try.lean, try.ahead, try.cant = out, lean, ahead, cant
				// The elbow stays a little bent.
				if max(out+try.swingOut+lean+try.swingLean, out-try.swingOut+lean-try.swingLean) > straight {
					continue
				}
				cost := 0.3*square((out-like.out)/30) + 0.4*square((lean-like.lean)/30) + 0.4*square((ahead-like.ahead)/20) + 0.3*square(cant/20)
				if cost >= best {
					continue
				}
				worst := gestureGaps{hand: f.long, fore: f.long, outline: [3]float64{f.long, f.long, f.long}}
				low := math.Inf(1)
				for _, s := range [4]float64{-1, 1, -0.5, 0.3} {
					up, fore := try.at(s)
					got := f.try(rp, &try, up, fore, s*try.flick*math.Cos(waveLag*deg))
					worst.hand, worst.fore = min(worst.hand, got.hand), min(worst.fore, got.fore)
					for i := range worst.outline {
						worst.outline[i] = min(worst.outline[i], got.outline[i])
					}
					if wave {
						low = min(low, float64(got.mid.Y))
					} else {
						low = min(low, float64(got.tip.Y))
					}
				}
				// What counts most is the gap, then the height of the hand, which seen from the front says wave rather than stop.
				cost += 6*short(worst.hand, apart) + 3*short(worst.fore, 0.04*f.S)
				cost += weight * min(3, short(worst.outline[0], outside))
				cost += 0.5*min(3, short(worst.outline[1], 0.3*room)) + 0.2*min(3, short(worst.outline[2], 0.3*room))
				cost += 10 * max(0, (high-low)/f.reach)
				if cost < best {
					best, found = cost, try
				}
			}
		}
	}
	*w = found
}

// planSalute finds how w brings the tips of its fingers to the side of the brow, the elbow out to the side: just off the head or what it wears, or as near as a short arm gets.
func (f *gestureField) planSalute(rp *animclipedit.RigPose, w *gestureArm) {
	deg := math.Pi / 180
	square := func(x float64) float64 { return x * x }
	side := f.arm.Side
	upper := float64(f.elbow.Sub(f.from).Len())
	fore := float64(f.tip.Sub(f.elbow).Len())
	// The body leans and the head nods by a centimetre or two in the clip, which the fingers stay off by.
	off := 0.02 * f.S
	best := math.Inf(1)
	up, along := w.up, w.fore
	for frac := 0.15; frac < 0.8; frac += 0.1 {
		for az := 25.0; az <= 85; az += 10 {
			out := tvec(side*math.Sin(az*deg), 0, math.Cos(az*deg))
			mid := math3d.Vec3{X: f.headMid.X, Y: float32(f.headFrom + frac*(f.headTo-f.headFrom)), Z: f.headMid.Z}
			brow := mid
			for r := f.reach + f.headWide; r > 0; r -= 0.5 * f.cell {
				if p := mid.Add(out.Scale(float32(r))); f.gap(p) < off {
					brow = p
					break
				}
			}
			to := brow.Sub(f.shoulder)
			d := float64(to.Len())
			// An elbow bends to some 40 degrees between its bones.
			d = min(0.98*(upper+fore), max(d, math.Sqrt(upper*upper+fore*fore-2*upper*fore*math.Cos(42*deg))))
			axis := to.Norm()
			mark := (upper*upper - fore*fore + d*d) / (2 * d)
			wide := math.Sqrt(max(0, upper*upper-mark*mark))
			pole := rejection(tvec(side, -0.1, 0.25), axis).Norm()
			for turn := -75.0; turn <= 75; turn += 15 {
				at := axis.Scale(float32(mark)).Add(math3d.QuatFromAxisAngle(axis, float32(side*turn*deg)).RotateVec3(pole).Scale(float32(wide)))
				u := at.Norm()
				v := axis.Scale(float32(d)).Sub(at).Norm()
				got := f.try(rp, w, u, v, 0)
				cost := 1*float64(got.tip.Sub(brow).Len())/f.long + 1*square((az-65)/30) + 8*square(frac-0.6) + 0.3*square(turn/60)
				cost += 2*max(0, 1-got.hand/off) + 15*max(0, off-got.fore)/f.long
				// An elbow in front of the body would put the forearm across the face.
				cost += 0.4*square(float64(at.Y)/upper) + 3*square(max(0, 0.7-side*float64(at.X)/upper))
				if cost < best {
					best, up, along = cost, u, v
				}
			}
		}
	}
	w.up, w.fore = up, along
}
