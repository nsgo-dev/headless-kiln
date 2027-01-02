package animbvh

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// gripHow is how gripFinger curls a finger: turned by base and about axes instead of the finger's own, which close says only brings it beside the others, stopping at the fingers of beside too, and coarsely for a search that compares many grips.
type gripHow struct {
	base   mat3
	axes   []Vec
	beside []gripCapsule
	coarse bool
	close  bool
}

// gripCapsule is a segment of a curled finger, a line and the radius of the flesh round it.
type gripCapsule struct {
	a, b Vec
	r    float64
}

func (c *gripCapsule) dist(p Vec) float64 {
	ab := c.b.Sub(c.a)
	t := 0.0
	if l := ab.Dot(ab); l > 1e-18 {
		t = min(1, max(0, p.Sub(c.a).Dot(ab)/l))
	}
	return p.Sub(c.a.Add(ab.Scale(t))).Len() - c.r
}

// chainFrame is where a finger joint is and how far it has turned from rest.
type chainFrame struct {
	o Vec
	r mat3
}

// chainFrames are the frames of a finger's joints, at pivot at rest, turned by base and then each by theta about its axis.
func chainFrames(pivot, axes []Vec, base mat3, theta []float64) []chainFrame {
	out := make([]chainFrame, len(pivot))
	rot, origin := base, pivot[0]
	for k := range pivot {
		if k > 0 {
			origin = origin.Add(rot.Apply(pivot[k].Sub(pivot[k-1])))
		}
		rot = rot.Mul(axisAngle3(axes[k], theta[k]))
		out[k] = chainFrame{o: origin, r: rot}
	}
	return out
}

// fingerProbes are the points of each segment of fr that meet the prop, at rest in model space; coarse keeps about forty of each.
func (h *handPose) fingerProbes(fr animcore.FingerRig, coarse bool) [][]gripProbe {
	n := len(fr.Joints)
	pivot := func(k int) Vec { return VecOf(h.Rp.RestG[fr.Joints[k]].Pos) }
	probes := make([][]gripProbe, n)
	for k, j := range fr.Joints {
		skin := h.probes[j]
		every := 1
		if coarse {
			every = max(1, (len(skin)+39)/40)
		}
		for i := 0; i < len(skin); i += every {
			probes[k] = append(probes[k], gripProbe{p: skin[i]})
		}
		if len(probes[k]) > 0 {
			continue
		}
		seg := h.segment(fr, k)
		if seg.Len() == 0 {
			continue
		}
		for s := range 5 {
			probes[k] = append(probes[k], gripProbe{p: pivot(k).Add(seg.Scale(float64(s) / 4)), r: 0.2 * seg.Len()})
		}
	}
	return probes
}

// segment is the line from joint k of fr to the next, and for the last three quarters of the one before, to about the finger's tip.
func (h *handPose) segment(fr animcore.FingerRig, k int) Vec {
	at := func(k int) Vec { return VecOf(h.Rp.RestG[fr.Joints[k]].Pos) }
	switch {
	case k+1 < len(fr.Joints):
		return at(k + 1).Sub(at(k))
	case k > 0:
		return at(k).Sub(at(k - 1)).Scale(0.75)
	}
	return Vec{}
}

// gripHand closes the fingers of hr round o.Prop, in the hand's order: the four fingers first, and then the thumb in front of them. A hand that is a plain lump has none to close.
func (h *handPose) gripHand(hr *animcore.HandRig, o GripOptions) []GripFinger {
	out := make([]GripFinger, len(hr.Fingers))
	if h.lump(hr) != nil {
		for i, fr := range hr.Fingers {
			out[i] = GripFinger{Finger: fr.Name, Curl: make([]float64, len(fr.Joints))}
		}
		return out
	}
	// Fingers that part at rest lie side by side round a handle, and stay parted round a ball.
	side := 0.0
	if _, radius, ok := h.gripAxis(hr, o.Prop); ok {
		for _, fr := range hr.Fingers {
			if fr.Name == "Middle" {
				side = min(1, max(0, 2-radius/(.6*h.segment(fr, 0).Len())))
			}
		}
	}
	thumb := -1
	for i, fr := range hr.Fingers {
		if fr.Name == "Thumb" {
			thumb = i
			continue
		}
		out[i], _ = h.gripFinger(fr, o, h.closed(hr, fr, side))
	}
	if thumb >= 0 {
		out[thumb] = h.gripThumb(hr, hr.Fingers[thumb], out, o)
	}
	return out
}

// closed turns the finger fr of hr by the share side of the way into line with the hand, to curl about the line across it as a fist's does.
func (h *handPose) closed(hr *animcore.HandRig, fr animcore.FingerRig, side float64) gripHow {
	along, across, palm := VecOf(hr.Along), VecOf(hr.Across), VecOf(hr.Palm)
	bone := h.segment(fr, 0)
	if side <= 0 || len(fr.Joints) < 2 || bone.Len() == 0 {
		return gripHow{}
	}
	lean := math.Atan2(bone.Dot(across), bone.Dot(along))
	if across.Cross(along).Dot(palm) < 0 {
		lean = -lean
	}
	how := gripHow{base: axisAngle3(palm, side*lean), close: true}
	// The axis lies square to the finger, which still leans by what side leaves of it.
	axis := axisAngle3(palm, -lean).Apply(along.Cross(palm)).Norm()
	for range fr.Joints {
		how.axes = append(how.axes, axis)
	}
	return how
}

// thumbSwing turns the first segment of the thumb fr of hr by deg degrees from its rest toward the way it points when it opposes the fingers: away from the palm, by way's second toward the knuckles and by its first along them, positive toward the index finger. It returns the turn, the axis each joint then flexes about to fold over a handle toward the fingers, and how far the whole way is in degrees.
func thumbSwing(rp *animclipedit.RigPose, hr *animcore.HandRig, fr animcore.FingerRig, deg float64, way [2]float64) (axis Vec, axes []Vec, full float64) {
	at := func(k int) Vec { return VecOf(rp.RestG[fr.Joints[k]].Pos) }
	along, across, palm := VecOf(hr.Along), VecOf(hr.Across), VecOf(hr.Palm)
	dir := at(1).Sub(at(0)).Norm()
	to := palm.Scale(0.85).Add(along.Scale(way[1])).Add(across.Scale(way[0])).Norm()
	axis = dir.Cross(to)
	if axis.Len() < 1e-6 {
		return Vec{}, nil, 0
	}
	axis = axis.Norm()
	full = math.Acos(min(1, max(-1, dir.Dot(to)))) * 180 / math.Pi
	flex := axisAngle3(axis, -deg*math.Pi/180).Apply(palm.Cross(along))
	for k := range fr.Joints {
		if k+1 < len(fr.Joints) {
			dir = at(k + 1).Sub(at(k)).Norm()
		}
		a := flex.Sub(dir.Scale(flex.Dot(dir)))
		if a.Len() < 1e-6 {
			return Vec{}, nil, 0
		}
		axes = append(axes, a.Norm())
	}
	return axis, axes, full
}

// thumbSinks is how much of a handle's radius a thumb may press into it, an oval grip being thinner one way than the other.
const thumbSinks = 0.15

// thumbPress is how much of its thickness a thumb presses into the fingers it lies on.
const thumbPress = 0.3

// gripThumb closes the thumb fr of hr round the prop with the other fingers already closed as closed, laid across the front of the handle and the fingers where it reaches. Otherwise it curls: a thumb rests beside the index finger, where its curl alone lays it along the back of a handle, so it tries first swinging out across the palm by steps and keeps the swing that brings its tip farthest round the front of the handle and against it, the smaller of two as good. Where the handle lies so near its root that none of those ways brings it against the handle and not through it, it swings straight up off the palm, and back from there.
func (h *handPose) gripThumb(hr *animcore.HandRig, fr animcore.FingerRig, closed []GripFinger, o GripOptions) GripFinger {
	rest, _ := h.gripFinger(fr, o, gripHow{})
	centre, radius, ok := h.gripAxis(hr, o.Prop)
	if !ok || len(fr.Joints) < 3 || o.MaxCurl < 1 {
		return rest
	}
	along, across, palm := VecOf(hr.Along), VecOf(hr.Across), VecOf(hr.Palm)
	var index Vec
	var beside, tips []gripCapsule
	phalanx := 0.0
	for i, f := range hr.Fingers {
		if f.Name == "Index" {
			index, phalanx = VecOf(h.Rp.RestG[f.Joints[0]].Pos), h.segment(f, 0).Len()
		}
		if f.Name == "Index" || f.Name == "Middle" || f.Name == "Ring" {
			bones := h.fingerCapsules(f, closed[i])
			beside = append(beside, bones...)
			if f.Name != "Ring" {
				tips = append(tips, bones[len(bones)-1])
			}
		}
	}
	if phalanx == 0 {
		return rest
	}
	tris := gripTris(o.Prop)
	pivot := make([]Vec, len(fr.Joints))
	for k, j := range fr.Joints {
		pivot[k] = VecOf(h.Rp.RestG[j].Pos)
	}
	probes := h.fingerProbes(fr, true)
	// The handle is what of the prop lies about the axis the fist closes round, not a guard or a blade.
	onHandle := func(p Vec) float64 {
		best := math.Inf(1)
		for i := range tris {
			t := &tris[i]
			if boxDist(p, t.min, t.max) >= best {
				continue
			}
			c := closestOnTriangle(p, t.a, t.b, t.c)
			if d := c.Sub(centre); math.Hypot(d.Dot(along), d.Dot(palm)) <= 1.6*radius {
				best = min(best, c.Sub(p).Len())
			}
		}
		return best
	}
	rate := func(gf GripFinger, frames []chainFrame) (good, sunk float64) {
		var tip Vec
		near := math.Inf(1)
		for k, f := range frames {
			tip = Vec{}
			for _, p := range probes[k] {
				at := f.o.Add(f.r.Apply(p.p.Sub(pivot[k])))
				d := at.Sub(centre)
				sunk = max(sunk, 1-math.Hypot(d.Dot(along), d.Dot(palm))/radius)
				if k == 0 {
					continue
				}
				tip = tip.Add(at)
				near = min(near, onHandle(at)-p.r)
			}
			tip = tip.Scale(1 / float64(max(1, len(probes[k]))))
		}
		// round is the way from the axis to the tip: 90 degrees behind the handle at the wrist's side, 0 in front of it and -90 at the fingers' side, where the thumb has come all the way over; past 40 it only lies along the handle's back.
		d := tip.Sub(centre)
		round := math.Atan2(-d.Dot(along), d.Dot(palm)) * 180 / math.Pi
		wrap := 1.0
		switch {
		case round > -40:
			wrap = max(0, 90-round) / 130
		case round < -80:
			wrap = max(0, 1-(-80-round)/60)
		}
		touch := max(0, 1-max(0, near-o.Skin)/0.01)
		if gf.Contact {
			touch += 0.2
		}
		return wrap + touch - gf.Swing/300 - 0.1*max(0, tip.Sub(index).Dot(across))/phalanx - 5*max(0, sunk-thumbSinks), sunk
	}
	if gf, ok := h.layThumb(hr, fr, o, thumbRoom{centre: centre, radius: radius, lane: index.Dot(across), phalanx: phalanx, pivot: pivot, probes: probes, beside: beside, tips: tips, onHandle: onHandle}); ok {
		return gf
	}
	score := func(gf GripFinger, axes []Vec, base mat3) (good, sunk float64) {
		theta := make([]float64, len(gf.Curl))
		for k, c := range gf.Curl {
			theta[k] = c * math.Pi / 180
		}
		return rate(gf, chainFrames(pivot, axes, base, theta))
	}
	restAxes := make([]Vec, len(fr.Axes))
	for k, a := range fr.Axes {
		restAxes[k] = VecOf(a).Norm()
	}
	best := rest
	top, sunk := score(rest, restAxes, identity3())
	var how gripHow
	for _, ahead := range []float64{0.45, 0, -0.4} {
		if ahead < 0.45 && sunk <= thumbSinks && best.Contact {
			break
		}
		for _, side := range []float64{-0.1, -0.4, -0.7} {
			way := [2]float64{side, ahead}
			for deg := 5.0; deg <= 90; deg += 5 {
				axis, axes, full := thumbSwing(h.Rp, hr, fr, deg, way)
				if axes == nil || deg > full+8 {
					break
				}
				try := gripHow{base: axisAngle3(axis, deg*math.Pi/180), axes: axes, beside: beside, coarse: true}
				gf, ok := h.gripFinger(fr, o, try)
				if !ok {
					continue
				}
				gf.Swing, gf.way = deg, way
				if s, in := score(gf, axes, try.base); s > top+1e-6 {
					best, top, sunk, how = gf, s, in, try
				}
			}
		}
	}
	if best.Swing == 0 {
		return rest
	}
	how.coarse = false
	fine, ok := h.gripFinger(fr, o, how)
	if !ok {
		return rest
	}
	fine.Swing, fine.way = best.Swing, best.way
	return fine
}

// thumbRoom is what a thumb closes round: a handle about the line through centre along the palm's width, radius thick, the fingers beside already on it, and the distance of a point from it. lane is how far across the palm the index finger's knuckle lies, and phalanx the length of its first bone. tips are the last bones of the index and the middle finger.
type thumbRoom struct {
	centre        Vec
	radius        float64
	lane, phalanx float64
	pivot         []Vec
	probes        [][]gripProbe
	beside, tips  []gripCapsule
	onHandle      func(p Vec) float64
}

// layThumb lays the thumb fr of hr round the handle of room as a person's lies: its last joint under the handle at the wrist's side, and its last bone over the ends of the index and the middle finger where it reaches them, or else across the front of the handle or of the fingers that reach there, as far round as it comes, against them and no deeper than flesh gives. ok is false where it reaches no such place.
func (h *handPose) layThumb(hr *animcore.HandRig, fr animcore.FingerRig, o GripOptions, room thumbRoom) (GripFinger, bool) {
	gf := GripFinger{Finger: fr.Name}
	along, across, palm := VecOf(hr.Along), VecOf(hr.Across), VecOf(hr.Palm)
	skin := make(map[int][][3]float64, len(fr.Joints))
	for _, j := range fr.Joints {
		for _, p := range h.probes[j] {
			skin[j] = append(skin[j], p)
		}
	}
	thumb := h.Det.NewThumb(hr, &fr, skin)
	r, last := thumb.Radius(), h.segment(fr, 2).Len()
	// about is the point off from the handle's axis, deg round from its front toward the wrist, in the lane at.
	about := func(deg, off, at float64) Vec {
		sin, cos := math.Sincos(deg * math.Pi / 180)
		p := room.centre.Add(palm.Scale(cos * off)).Sub(along.Scale(sin * off))
		return p.Add(across.Scale(at - p.Dot(across)))
	}
	// at is the thumb laid off from the axis, how far it stays off the handle and how far off the fingers.
	type lie struct {
		turns       [3][3][3]float64
		end         Vec
		near, press float64
		// bend is how far in degrees its two outer joints bend past what folds their flesh.
		bend float64
	}
	layTo := func(joint, tip Vec) lie {
		l := lie{turns: thumb.To(joint, tip), near: math.Inf(1), press: math.Inf(1)}
		rot, origin := mat3(l.turns[0]), room.pivot[0]
		was := rot.Apply(h.segment(fr, 0)).Norm()
		for k := range fr.Joints {
			if k > 0 {
				origin = origin.Add(rot.Apply(room.pivot[k].Sub(room.pivot[k-1])))
				rot = rot.Mul(mat3(l.turns[k]))
				seg := rot.Apply(h.segment(fr, k))
				l.bend += max(0, math.Acos(min(1, max(-1, was.Dot(seg.Norm()))))*180/math.Pi-40)
				was = seg.Norm()
				for s := range 5 {
					p := origin.Add(seg.Scale(float64(s) / 4))
					for i := range room.beside {
						l.press = min(l.press, room.beside[i].dist(p)-r)
					}
				}
				l.end = origin.Add(seg)
			}
			if l.press < -thumbPress*r {
				return l
			}
			for _, p := range room.probes[k] {
				q := origin.Add(rot.Apply(p.p.Sub(room.pivot[k])))
				off := room.onHandle(q)
				if d := q.Sub(room.centre); math.Hypot(d.Dot(along), d.Dot(palm)) < room.radius && inside(q, along, o.Prop) {
					off = -off
				}
				l.near = min(l.near, off-p.r)
			}
		}
		return l
	}
	lay := func(under, over, lane, off float64) lie {
		at := room.lane + lane*room.phalanx
		return layTo(about(under, off, at+0.5*last), about(over, off, at))
	}
	clear := func(l lie) bool { return l.near >= o.Skin && l.press >= -thumbPress*r }
	best := 0.0
	take := func(l lie, good float64) {
		if good <= best+1e-6 {
			return
		}
		best = good
		gap := animcore.R6(l.near)
		gf.Contact, gf.Gap, gf.Joint = l.near <= 1.25*o.Skin, &gap, h.Rp.Rig.BoneName(fr.Joints[2])
		if !gf.Contact {
			gf.Gap, gf.Joint = nil, ""
		}
		gf.turns, gf.Curl = nil, nil
		for _, t := range l.turns {
			q, deg := quatOf(mat3(t))
			gf.turns, gf.Curl = append(gf.turns, q), append(gf.Curl, animcore.R6(deg))
		}
		gf.Swing = gf.Curl[0]
	}
	if len(room.tips) == 2 {
		// out is the way from the handle's axis to p and how far it is.
		out := func(p Vec) (Vec, float64) {
			d := p.Sub(room.centre)
			d = d.Sub(across.Scale(d.Dot(across)))
			return d.Norm(), d.Len()
		}
		on := func(c *gripCapsule, t, off float64) Vec {
			p := c.a.Add(c.b.Sub(c.a).Scale(t))
			way, _ := out(p)
			return p.Add(way.Scale(off * (c.r + r)))
		}
		index, middle := &room.tips[0], &room.tips[1]
		// over takes the thumb laid to joint and tip where it lies on the finger of c, outside it and across it.
		over := func(c *gripCapsule, joint, tip Vec, good float64) {
			l := layTo(joint, tip)
			_, skin := out(c.b)
			if _, far := out(l.end); !clear(l) || l.press > 0.15*r || far < skin+0.5*r || l.end.Sub(index.b).Dot(across) > 0 {
				return
			}
			take(l, good-l.bend/60-0.5*math.Abs(l.press+0.1*r)/r)
		}
		for _, end := range []float64{0.5, 0.75, 1} {
			for _, tip := range []float64{0, 0.25, 0.5, 0.75, 1} {
				for off := 0.5; off < 2; off += 0.1 {
					over(middle, on(index, end, off), on(middle, tip, off), 2.4)
					// Where it does not reach so far, it lies on the index finger alone.
					over(index, on(index, end, off).Add(across.Scale(0.6*last)), on(index, tip, off).Sub(across.Scale(0.4*last)), 2)
				}
			}
		}
	}
	for _, under := range []float64{90, 70, 50, 30} {
		for _, over := range []float64{20, 0, -20, -40, -60} {
			for _, lane := range []float64{0.1, -0.2, -0.35, -0.5} {
				lo, step := room.radius+0.5*r, 0.25*r
				hi := lo
				l := lay(under, over, lane, hi)
				for n := 0; n < 10 && !clear(l); n++ {
					lo, hi = hi, hi+step
					l = lay(under, over, lane, hi)
				}
				if !clear(l) {
					continue
				}
				for range 6 {
					if lo == hi {
						break
					}
					mid := (lo + hi) / 2
					if m := lay(under, over, lane, mid); clear(m) {
						hi, l = mid, m
					} else {
						lo = mid
					}
				}
				end := l.end.Sub(room.centre)
				round := math.Atan2(-end.Dot(along), end.Dot(palm)) * 180 / math.Pi
				// It lies on the handle or on a finger, and the farther round the better.
				on := max(0, min(l.near-o.Skin, l.press))
				good := 1 - on/0.006 + max(-0.5, min(1, (60-round)/100)) - 0.1*math.Abs(lane+0.35)
				good -= l.bend / 60
				take(l, good)
			}
		}
	}
	return gf, best > 0.9
}

// inside reports whether p lies in the closed surface tris, by how often the line from it along dir crosses it.
func inside(p, dir Vec, tris [][3][3]float64) bool {
	n := 0
	for i := range tris {
		if d, ok := lineTriangle(p, dir, tris[i]); ok && d > 0 {
			n++
		}
	}
	return n%2 == 1
}

// quatOf is the rotation m and its angle in degrees.
func quatOf(m mat3) (math3d.Quat, float64) {
	axis := Vec{m[2][1] - m[1][2], m[0][2] - m[2][0], m[1][0] - m[0][1]}
	n := axis.Len()
	angle := math.Atan2(n, m[0][0]+m[1][1]+m[2][2]-1)
	if n < 1e-9 {
		return math3d.QuatIdentity(), 0
	}
	axis = axis.Scale(1 / n)
	return math3d.QuatFromAxisAngle(tvec(axis[0], axis[1], axis[2]), float32(angle)), angle * 180 / math.Pi
}

// fingerCapsules are the segments of fr curled as gf says, each as thick as half its skin lies off its line, or a fifth of its length without skin.
func (h *handPose) fingerCapsules(fr animcore.FingerRig, gf GripFinger) []gripCapsule {
	pivot, axes := make([]Vec, len(fr.Joints)), make([]Vec, len(fr.Joints))
	theta := make([]float64, len(fr.Joints))
	for k, j := range fr.Joints {
		pivot[k], axes[k], theta[k] = VecOf(h.Rp.RestG[j].Pos), VecOf(fr.Axes[k]).Norm(), gf.Curl[k]*math.Pi/180
	}
	var out []gripCapsule
	base := identity3()
	if gf.axes != nil {
		base, axes = gf.base, gf.axes
	}
	for k, f := range chainFrames(pivot, axes, base, theta) {
		seg := h.segment(fr, k)
		line := gripCapsule{b: seg}
		var off []float64
		for _, p := range h.probes[fr.Joints[k]] {
			off = append(off, line.dist(p.Sub(pivot[k])))
		}
		r := 0.2 * seg.Len()
		if len(off) > 0 {
			r = percentile(off, 0.5)
		}
		// A millimetre of flesh gives.
		out = append(out, gripCapsule{a: f.o, b: f.o.Add(f.r.Apply(seg)), r: r - 1e-3})
	}
	return out
}

// gripAxis finds the handle of prop in hr's palm: the middle of its thickest part between the knuckles and the palm's crease, and its radius there. ok is false when nothing lies over the palm.
func (h *handPose) gripAxis(hr *animcore.HandRig, prop [][3][3]float64) (centre Vec, radius float64, ok bool) {
	along, across, palm := VecOf(hr.Along), VecOf(hr.Across), VecOf(hr.Palm)
	var knuckles Vec
	phalanx, count := 0.0, 0.0
	for _, fr := range hr.Fingers {
		if fr.Name != "Thumb" {
			knuckles = knuckles.Add(VecOf(h.Rp.RestG[fr.Joints[0]].Pos))
			phalanx += h.segment(fr, 0).Len()
			count++
		}
	}
	if count == 0 {
		return centre, 0, false
	}
	knuckles, phalanx = knuckles.Scale(1/count), phalanx/count
	type chord struct {
		short, mid, width float64
	}
	var chords []chord
	for s := -4; s <= 16; s++ {
		c := chord{short: float64(s) / 16 * phalanx}
		var mids, widths []float64
		for _, a := range []float64{-0.5, -0.25, 0, 0.25, 0.5} {
			from := knuckles.Sub(along.Scale(c.short)).Add(across.Scale(a * phalanx))
			var hits []float64
			for i := range prop {
				if d, ok := lineTriangle(from, palm, prop[i]); ok && d > 0 && d < 2.5*phalanx {
					hits = append(hits, d)
				}
			}
			if len(hits) == 0 {
				continue
			}
			lo := slices.Min(hits)
			hi := lo
			for _, d := range hits {
				if d <= lo+1.2*phalanx {
					hi = max(hi, d)
				}
			}
			mids, widths = append(mids, (lo+hi)/2), append(widths, hi-lo)
		}
		if len(widths) >= 3 {
			c.mid, c.width = percentile(mids, 0.5), percentile(widths, 0.5)
			chords = append(chords, c)
		}
	}
	widest := 0.0
	for _, c := range chords {
		widest = max(widest, c.width)
	}
	if widest < 1e-4 {
		return centre, 0, false
	}
	// The middle of the lines about as wide as the widest, which for a flat-sided handle are several.
	var short, mid, n float64
	for _, c := range chords {
		if c.width >= 0.95*widest {
			short, mid, n = short+c.short, mid+c.mid, n+1
		}
	}
	return knuckles.Sub(along.Scale(short / n)).Add(palm.Scale(mid / n)), widest / 2, true
}

// lineTriangle is how far along the unit direction dir from the point from the line through it crosses t.
func lineTriangle(from, dir Vec, t [3][3]float64) (float64, bool) {
	a := Vec(t[0])
	ab, ac := Vec(t[1]).Sub(a), Vec(t[2]).Sub(a)
	p := dir.Cross(ac)
	det := ab.Dot(p)
	if math.Abs(det) < 1e-18 {
		return 0, false
	}
	s := from.Sub(a)
	u := s.Dot(p) / det
	q := s.Cross(ab)
	v := dir.Dot(q) / det
	if u < 0 || v < 0 || u+v > 1 {
		return 0, false
	}
	return ac.Dot(q) / det, true
}

// gripTris are the triangles of prop with their bounds.
func gripTris(prop [][3][3]float64) []gripTri {
	out := make([]gripTri, len(prop))
	for i, t := range prop {
		g := gripTri{a: t[0], b: t[1], c: t[2]}
		for d := range 3 {
			g.min[d] = min(t[0][d], t[1][d], t[2][d])
			g.max[d] = max(t[0][d], t[1][d], t[2][d])
		}
		out[i] = g
	}
	return out
}

// fingerTurns are the turns of fr's joints from rest, each in rest model space relative to its parent's turn, that curl it as gf says.
func fingerTurns(rp *animclipedit.RigPose, hr *animcore.HandRig, fr animcore.FingerRig, gf GripFinger) []math3d.Quat {
	if gf.turns != nil {
		return gf.turns
	}
	out := make([]math3d.Quat, len(fr.Joints))
	axes := slices.Clone(fr.Axes)
	if gf.shut {
		axes = slices.Clone(fr.ShutAx)
	}
	base := math3d.QuatIdentity()
	if gf.Swing != 0 {
		_, _, full := thumbSwing(rp, hr, fr, 0, gf.way)
		deg := min(gf.Swing, full+8)
		if axis, turned, _ := thumbSwing(rp, hr, fr, deg, gf.way); turned != nil {
			base = math3d.QuatFromAxisAngle(tvec(axis[0], axis[1], axis[2]), float32(deg*math.Pi/180))
			for k, a := range turned {
				axes[k] = tvec(a[0], a[1], a[2])
			}
		}
	}
	for k := range fr.Joints {
		if k < len(gf.Curl) {
			out[k] = math3d.QuatFromAxisAngle(axes[k], float32(gf.Curl[k]*math.Pi/180))
		} else {
			out[k] = math3d.QuatIdentity()
		}
	}
	out[0] = base.Mul(out[0])
	return out
}
