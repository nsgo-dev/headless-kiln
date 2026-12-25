package blendconstraint

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// solvers gives each constraint kind kiln evaluates its solver, which returns the owner's new matrix in the owner space and whether it changed it.
var solvers map[string]func(x *solveCtx) (blend.Mat4, bool)

// evaluated names the kinds Solve evaluates.
var evaluated = map[string]bool{}

func init() {
	solvers = map[string]func(x *solveCtx) (blend.Mat4, bool){
		"copy_location":      copyLocation,
		"copy_rotation":      copyRotation,
		"copy_scale":         copyScale,
		"copy_transforms":    copyTransforms,
		"limit_location":     limitLocation,
		"limit_rotation":     limitRotation,
		"limit_scale":        limitScale,
		"limit_distance":     limitDistance,
		"maintain_volume":    maintainVolume,
		"transform":          transformation,
		"damped_track":       dampedTrack,
		"locked_track":       lockedTrack,
		"track_to":           trackTo,
		"stretch_to":         stretchTo,
		"child_of":           childOf,
		"floor":              floor,
		"pivot":              pivot,
		"action":             action,
		"armature":           armature,
		"ik":                 ik,
		"geometry_attribute": geometryAttribute,
		"shrinkwrap":         shrinkwrap,
		"follow_path":        followPath,
		"clamp_to":           clampTo,
		"spline_ik":          splineIK,
		"transform_cache":    transformCache,
		"follow_track":       followTrack,
		"camera_solver":      cameraSolver,
		"object_solver":      objectSolver,
	}
	for k := range solvers {
		evaluated[k] = true
	}
}

// Axis flags of the copy constraints (bLocateLikeConstraint and the others' flag).
const (
	useX    = 1
	useY    = 2
	useZ    = 4
	invertX = 16
	invertY = 32
	invertZ = 64
)

func axisOn(flag int64, a int) bool  { return flag&(useX<<a) != 0 }
func axisInv(flag int64, a int) bool { return flag&(invertX<<a) != 0 }

// trackAxis is the unit vector of a track axis value: 0 to 2 X, Y and Z, 3 to 5 their negatives.
func trackAxis(v int64) vec3 {
	var a vec3
	i := int(v % 3)
	if v < 0 {
		i = 1
	}
	a[i] = 1
	if v >= 3 {
		a[i] = -1
	}
	return a
}

func copyLocation(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	flag := d.Int("flag")
	own, tl := translation(x.own), translation(x.tars[0])
	out := own
	for a := range 3 {
		if !axisOn(flag, a) {
			continue
		}
		v := tl[a]
		if axisInv(flag, a) {
			v = -v
		}
		out[a] = v
		if flag&128 != 0 {
			out[a] += own[a]
		}
	}
	m := x.own
	setTranslation(&m, out)
	return m, true
}

// eulerOrder is a constraint's Euler order setting: 0 takes the owner's rotation mode when it is an Euler order, else XYZ.
func (x *solveCtx) eulerOrder(v int64) int {
	if v >= 1 && v <= 6 {
		return int(v)
	}
	return x.ownerRotMode()
}

func (x *solveCtx) ownerRotMode() int {
	os := x.sv.state(x.owner.o)
	var t blend.Transform
	switch {
	case x.owner.b != nil && os != nil:
		var ok bool
		if t, ok = os.Pose[x.owner.b.Name]; !ok {
			t = x.owner.o.Pose[x.owner.b.Name]
		}
	case os != nil:
		t = os.Transform
	default:
		t = x.owner.o.Transform
	}
	if t.RotMode >= 1 && t.RotMode <= 6 {
		return t.RotMode
	}
	return 1
}

// Copy Rotation's mix modes.
const (
	rotReplace = 0
	rotOffset  = 1
	rotAdd     = 2
	rotBefore  = 3
	rotAfter   = 4
)

func copyRotation(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	flag := d.Int("flag")
	order := x.eulerOrder(d.Int("euler_order"))
	loc, orot, s := translation(x.own), normalized3(x.own), size(x.own)
	oe := matEuler(orot, order)
	te := matEulerNear(normalized3(x.tars[0]), order, oe)
	mix := d.Int("mix_mode")
	for a := range 3 {
		if !axisOn(flag, a) {
			te[a] = 0
			if mix == rotReplace {
				te[a] = oe[a]
			}
		} else if axisInv(flag, a) {
			te[a] = -te[a]
		}
	}
	var r mat3
	switch mix {
	case rotOffset, rotAdd:
		r = eulerMat(oe.add(te), order)
	case rotBefore:
		r = eulerMat(te, order).mul(orot)
	case rotAfter:
		r = orot.mul(eulerMat(te, order))
	default:
		r = eulerMat(te, order)
	}
	return compose(loc, r, s), true
}

// Copy Scale's flag bits beyond the axes.
const (
	scaleOffset   = 8
	scaleMultiply = 16
	scaleUniform  = 32
)

func copyScale(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	flag := d.Int("flag")
	power := d.Float("power")
	own, ts := axisLengths(x.own), axisLengths(x.tars[0])
	if flag&scaleUniform != 0 {
		// The cube root of the volume of the target's scale on the axes in use, given to every axis.
		v := 1.0
		for a := range 3 {
			if axisOn(flag, a) {
				v *= ts[a]
			}
		}
		u := math.Cbrt(v)
		ts = vec3{u, u, u}
	}
	out := own
	for a := range 3 {
		if !axisOn(flag, a) && flag&scaleUniform == 0 {
			continue
		}
		v := math.Pow(ts[a], power)
		switch {
		case flag&scaleOffset != 0 && flag&scaleMultiply == 0:
			v += own[a] - 1
		case flag&scaleOffset != 0:
			v *= own[a]
		}
		out[a] = v
	}
	m := x.own
	for a := range 3 {
		if own[a] != 0 {
			setColumn(&m, a, column(m, a).scale(out[a]/own[a]))
		}
	}
	return m, true
}

// Mix modes of Copy Transforms.
const (
	mixReplace     = 0
	mixBefore      = 1
	mixAfter       = 2
	mixBeforeSplit = 3
	mixAfterSplit  = 4
	mixBeforeFull  = 5
	mixAfterFull   = 6
)

func copyTransforms(x *solveCtx) (blend.Mat4, bool) {
	t := x.tars[0]
	if x.c.Data.Int("flag")&1 != 0 {
		l, r, s := decompose(t)
		t = compose(l, r, s)
	}
	return mixMatrix(x.c.Data.Int("mix_mode"), x.own, t), true
}

// mixMatrix combines owner and target matrices by a Copy Transforms mix mode.
func mixMatrix(mode int64, own, t blend.Mat4) blend.Mat4 {
	switch mode {
	case mixBeforeFull:
		return t.Mul(own)
	case mixAfterFull:
		return own.Mul(t)
	case mixBefore:
		return mulAligned(t, own)
	case mixAfter:
		return mulAligned(own, t)
	case mixBeforeSplit:
		return mulSplit(t, own)
	case mixAfterSplit:
		return mulSplit(own, t)
	}
	return t
}

// mulAligned multiplies a by b as a·b, but keeps a's scale from shearing b's rotation: b's location goes through all of a, while the rotations multiply and the scales multiply per axis.
func mulAligned(a, b blend.Mat4) blend.Mat4 {
	ra, sa := normalized3(a), axisLengths(a)
	lb, rb, sb := translation(b), normalized3(b), axisLengths(b)
	loc := transformPoint(a, lb)
	return compose(loc, ra.mul(rb), vec3{sa[0] * sb[0], sa[1] * sb[1], sa[2] * sb[2]})
}

// mulSplit combines a and b channel by channel: locations add, rotations multiply as a·b and scales multiply.
func mulSplit(a, b blend.Mat4) blend.Mat4 {
	la, ra, sa := translation(a), normalized3(a), axisLengths(a)
	lb, rb, sb := translation(b), normalized3(b), axisLengths(b)
	return compose(la.add(lb), ra.mul(rb), vec3{sa[0] * sb[0], sa[1] * sb[1], sa[2] * sb[2]})
}

// limits reads a limit constraint's bounds: per axis whether its minimum and maximum apply and their values.
func limits(d blend.Value) (useMin, useMax [3]bool, lo, hi vec3) {
	flag := d.Int("flag")
	for a, n := range []string{"x", "y", "z"} {
		useMin[a] = flag&(1<<(2*a)) != 0
		useMax[a] = flag&(2<<(2*a)) != 0
		lo[a], hi[a] = d.Float(n+"min"), d.Float(n+"max")
	}
	return
}

func limitLocation(x *solveCtx) (blend.Mat4, bool) {
	useMin, useMax, lo, hi := limits(x.c.Data)
	l := translation(x.own)
	for a := range 3 {
		if useMin[a] && l[a] < lo[a] {
			l[a] = lo[a]
		}
		if useMax[a] && l[a] > hi[a] {
			l[a] = hi[a]
		}
	}
	m := x.own
	setTranslation(&m, l)
	return m, true
}

func limitScale(x *solveCtx) (blend.Mat4, bool) {
	useMin, useMax, lo, hi := limits(x.c.Data)
	s := axisLengths(x.own)
	m := x.own
	for a := range 3 {
		v := s[a]
		if useMin[a] && v < lo[a] {
			v = lo[a]
		}
		if useMax[a] && v > hi[a] {
			v = hi[a]
		}
		if s[a] != 0 {
			setColumn(&m, a, column(m, a).scale(v/s[a]))
		}
	}
	return m, true
}

func limitRotation(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	flag := d.Int("flag")
	order := x.eulerOrder(d.Int("euler_order"))
	loc, r, s := translation(x.own), normalized3(x.own), size(x.own)
	e := matEuler(r, order)
	names := []string{"x", "y", "z"}
	for a := range 3 {
		if flag&(1<<a) == 0 {
			continue
		}
		lo, hi := d.Float(names[a]+"min"), d.Float(names[a]+"max")
		e[a] = clampAngle(e[a], lo, hi, flag&8 != 0)
	}
	return compose(loc, eulerMat(e, order), s), true
}

// clampAngle limits angle a to [lo, hi]: outside it, a goes to whichever bound is nearer round the circle; the legacy behaviour clamps the angle as it is.
func clampAngle(a, lo, hi float64, legacy bool) float64 {
	if legacy {
		return min(max(a, lo), hi)
	}
	if a >= lo && a <= hi {
		return a
	}
	dl := math.Abs(math.Remainder(a-lo, 2*math.Pi))
	dh := math.Abs(math.Remainder(a-hi, 2*math.Pi))
	if dl < dh {
		return lo
	}
	return hi
}

// Limit Distance's modes.
const (
	distInside  = 0
	distOutside = 1
	distSurface = 2
)

func limitDistance(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	dist := d.Float("dist")
	tl, ol := translation(x.tars[0]), translation(x.own)
	v := ol.sub(tl)
	l := v.length()
	mode := d.Int("mode")
	if l == 0 || dist <= 0 || (mode == distInside && l <= dist) || (mode == distOutside && l >= dist) {
		return x.own, false
	}
	m := x.own
	setTranslation(&m, tl.add(v.scale(dist/l)))
	return m, true
}

func maintainVolume(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	free := int(d.Int("flag"))
	vol := d.Float("volume")
	s := axisLengths(x.own)
	f := s[free]
	var k float64
	switch d.Int("mode") {
	case 1:
		k = math.Sqrt(vol / (f * f * f))
	case 2:
		k = math.Sqrt(vol / f)
	default:
		k = math.Sqrt(vol / (s[0] * s[1] * s[2]))
	}
	if math.IsNaN(k) || math.IsInf(k, 0) {
		return x.own, false
	}
	m := x.own
	for a := range 3 {
		if a != free {
			setColumn(&m, a, column(m, a).scale(k))
		}
	}
	return m, true
}

func dampedTrack(x *solveCtx) (blend.Mat4, bool) {
	axis := trackAxis(x.c.Data.Int("trackflag"))
	loc, r, s := translation(x.own), normalized3(x.own), axisLengths(x.own)
	to := translation(x.tars[0]).sub(loc)
	if to.length() == 0 {
		return x.own, false
	}
	cur := r.apply(axis)
	r = rotationBetween(cur.normalized(), to.normalized()).mul(r)
	return compose(loc, r, s), true
}

func lockedTrack(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	axis := trackAxis(d.Int("trackflag"))
	lock := trackAxis(d.Int("lockflag"))
	loc, r, s := translation(x.own), normalized3(x.own), axisLengths(x.own)
	l := r.apply(lock).normalized()
	to := translation(x.tars[0]).sub(loc)
	to = to.sub(l.scale(to.dot(l)))
	aim := r.apply(axis)
	aim = aim.sub(l.scale(aim.dot(l)))
	if to.length() < 1e-12 || aim.length() < 1e-12 {
		return x.own, false
	}
	ang := math.Atan2(l.dot(aim.cross(to)), aim.dot(to))
	return compose(loc, axisAngle(l, ang).mul(r), s), true
}

// sameAxes reports whether c is a Track To or a Follow Path whose track (forward) axis and up axis are the same, which Blender holds invalid, a Follow Path even without Follow Curve, leaving the owner as it is.
func sameAxes(c *Constraint) bool {
	d := c.Data
	switch c.Kind {
	case "track_to":
		return d.Int("reserved1")%3 == d.Int("reserved2")
	case "follow_path":
		return d.Int("trackflag")%3 == d.Int("upflag")
	}
	return false
}

func trackTo(x *solveCtx) (blend.Mat4, bool) {
	if sameAxes(x.c) {
		return x.own, false
	}
	d := x.c.Data
	track := trackAxis(d.Int("reserved1"))
	upi := int(d.Int("reserved2"))
	loc, s := translation(x.own), axisLengths(x.own)
	to := translation(x.tars[0]).sub(loc).normalized()
	if to.length() == 0 {
		return x.own, false
	}
	up := vec3{0, 0, 1}
	if d.Int("flags")&1 != 0 {
		up = column(x.tars[0], 2).normalized()
	}
	// The up axis points as nearly along up as it can across the track direction.
	u := up.sub(to.scale(up.dot(to)))
	if u.length() < 1e-12 {
		return x.own, false
	}
	u = u.normalized()
	ti := 0
	for a := range 3 {
		if track[a] != 0 {
			ti = a
		}
	}
	sign := track[ti]
	var r mat3
	r.setCol(ti, to.scale(sign))
	r.setCol(upi, u)
	k := 3 - ti - upi
	// The third axis completes a right-handed frame.
	if (ti+1)%3 == upi {
		r.setCol(k, r.col(ti).cross(r.col(upi)))
	} else {
		r.setCol(k, r.col(upi).cross(r.col(ti)))
	}
	return compose(loc, r, s), true
}

func stretchTo(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	loc, r, s := translation(x.own), normalized3(x.own), axisLengths(x.own)
	swing := d.Int("plane") != 0 && d.Int("plane") != 2
	if swing {
		r, s = squared(to3(x.own))
	}
	to := translation(x.tars[0]).sub(loc)
	dist := to.length()
	rest := d.Float("orglength")
	if dist == 0 || rest == 0 {
		return x.own, false
	}
	// The rest length is in the owner's own units, stretched by its Y scale.
	ratio := dist / (rest * s[1])
	bulge := math.Pow(1/ratio, d.Float("bulge"))
	flag := d.Int("flag")
	switch {
	case bulge > 1 && flag&2 != 0:
		bulge = softLimit(bulge, d.Float("bulge_max"), d.Float("bulge_smooth"))
	case bulge < 1 && flag&1 != 0:
		bulge = softLimit(bulge, d.Float("bulge_min"), d.Float("bulge_smooth"))
	}
	ns := vec3{s[0], s[1] * ratio, s[2]}
	switch d.Int("volmode") {
	case 0:
		ns[0] *= math.Sqrt(bulge)
		ns[2] *= math.Sqrt(bulge)
	case 1:
		ns[0] *= bulge
	case 2:
		ns[2] *= bulge
	}
	y := to.normalized()
	var nr mat3
	switch {
	case swing:
		// Swing Y: the shortest rotation that turns the Y axis onto the target.
		nr = rotationBetween(r.col(1), y).mul(r)
	case d.Int("plane") == 0:
		// Keep the X axis as near as it can: Z is X across Y, then X completes the frame.
		z := r.col(0).cross(y).normalized()
		nr.setCol(0, y.cross(z))
		nr.setCol(1, y)
		nr.setCol(2, z)
	default:
		xx := y.cross(r.col(2)).normalized()
		nr.setCol(0, xx)
		nr.setCol(1, y)
		nr.setCol(2, xx.cross(y))
	}
	return compose(loc, nr, ns), true
}

// squared takes a sheared m apart into an orthonormal frame and a scale the way Blender does before swinging it, as measured against Blender: the frame keeps m's Y axis and splits the X and Z axes' departure from square evenly between them, and the scale keeps m's Y length and volume with X and Z in the proportion m has along the frame's axes.
func squared(m mat3) (mat3, vec3) {
	y := m.col(1).normalized()
	px := m.col(0).sub(y.scale(m.col(0).dot(y))).normalized()
	pz := m.col(2).sub(y.scale(m.col(2).dot(y))).normalized()
	z := px.cross(y).add(pz).normalized()
	var r mat3
	r.setCol(0, y.cross(z))
	r.setCol(1, y)
	r.setCol(2, z)
	sx, sy, sz := r.col(0).dot(m.col(0)), m.col(1).length(), z.dot(m.col(2))
	c := math.Sqrt(math.Abs(m.det() / (sx * sy * sz)))
	return r, vec3{sx * c, sy, sz * c}
}

// softLimit holds v, on the same side of 1 as lim, to lim, smooth mixing a hard limit with an arctangent approach.
func softLimit(v, lim, smooth float64) float64 {
	span := lim - 1
	if span == 0 {
		return lim
	}
	t := (v - 1) / span
	return 1 + span*((1-smooth)*min(t, 1)+smooth*2/math.Pi*math.Atan(t))
}

func childOf(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	flag := d.Int("flag")
	// Child Of reads its target's world matrix in the owner space whatever its target space says, as Blender 5.2 does for a bone owner in Pose Space.
	t := x.tarWorld[0]
	inv := matFrom(d.Floats("invmat"))
	if flag&511 == 511 {
		return x.toOwn(t).Mul(inv).Mul(x.own), true
	}
	// The channels are taken out of the target's world matrix, before it is read in the owner space.
	m := childOfChannels(t, flag).Mul(childOfChannels(inv, flag)).Mul(x.own)
	// The owner keeps its own location on the axes switched off, whatever the other channels do to it; Blender 5.2 puts it back before it reads the result in the owner space, so for an owner in Pose or Local Space it lands on the owner space's axes only when those are the world's.
	for a := range 3 {
		if flag&(1<<a) == 0 {
			m[12+a] = x.own[12+a]
		}
	}
	return x.toOwn(m), true
}

// childOfChannels is m with the location, rotation (as XYZ Euler angles) and scale channels Child Of's flag switches off taken out, as Blender takes them out of both the target's matrix and the stored inverse.
func childOfChannels(m blend.Mat4, flag int64) blend.Mat4 {
	l, r, s := translation(m), normalized3(m), size(m)
	e := matEuler(r, 1)
	for a := range 3 {
		if flag&(1<<a) == 0 {
			l[a] = 0
		}
		if flag&(8<<a) == 0 {
			e[a] = 0
		}
		if flag&(64<<a) == 0 {
			s[a] = 1
		}
	}
	return compose(l, eulerMat(e, 1), s)
}

func matFrom(v []float64) blend.Mat4 {
	var m blend.Mat4
	if len(v) < 16 {
		return identity()
	}
	copy(m[:], v)
	return m
}

// floor keeps the owner on one side of the target along an axis: above it, or below it for the negative directions, the offset moving the limit along the positive axis either way.
func floor(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	ax := int(d.Int("minmaxflag"))
	off := d.Float("offset")
	a := ax % 3
	neg := ax >= 3
	own := translation(x.own)
	t := x.tars[0]
	if d.Int("flag")&4 != 0 {
		// Use the target's rotation: work in its frame.
		inv := invert(t)
		p := transformPoint(inv, own)
		v := p[a]
		if (!neg && v < off) || (neg && v > off) {
			p[a] = off
			m := x.own
			setTranslation(&m, transformPoint(t, p))
			return m, true
		}
		return x.own, false
	}
	lim := translation(t)[a] + off
	if (!neg && own[a] < lim) || (neg && own[a] > lim) {
		own[a] = lim
		m := x.own
		setTranslation(&m, own)
		return m, true
	}
	return x.own, false
}

func pivot(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	off := vec3(d.Floats("offset")[:3])
	loc, r := translation(x.own), normalized3(x.own)
	p := off
	if len(x.valid) > 0 && x.valid[0] {
		p = translation(x.tars[0])
		if d.Int("flag")&1 == 0 {
			p = p.add(off)
		}
	} else if d.Int("flag")&1 == 0 {
		p = loc.add(transformDir(x.own, off))
	}
	if ra := d.Int("rotAxis"); ra >= 0 {
		e := matEuler(r, x.ownerRotMode())
		v := e[ra%3]
		if ra < 3 {
			v = -v
		}
		if v <= 0 {
			return x.own, false
		}
	}
	m := x.own
	setTranslation(&m, p.add(r.apply(loc.sub(p))))
	return m, true
}

// transformation is the Transformation constraint: one of the target's channels (location, rotation or scale) mapped from its range onto a range of one of the owner's channels.
func transformation(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	from, to := d.Int("from"), d.Int("to")
	expo := d.Int("expo") != 0
	t := x.tars[0]
	var src vec3
	var fmin, fmax vec3
	switch from {
	case 1:
		src = matEuler(normalized3(t), x.eulerOrder(d.Int("from_rotation_mode")))
		fmin, fmax = vec3(d.Floats("from_min_rot")), vec3(d.Floats("from_max_rot"))
	case 2:
		src = axisLengths(t)
		fmin, fmax = vec3(d.Floats("from_min_scale")), vec3(d.Floats("from_max_scale"))
	default:
		src = translation(t)
		fmin, fmax = vec3(d.Floats("from_min")), vec3(d.Floats("from_max"))
	}
	var tmin, tmax vec3
	switch to {
	case 1:
		tmin, tmax = vec3(d.Floats("to_min_rot")), vec3(d.Floats("to_max_rot"))
	case 2:
		tmin, tmax = vec3(d.Floats("to_min_scale")), vec3(d.Floats("to_max_scale"))
	default:
		tmin, tmax = vec3(d.Floats("to_min")), vec3(d.Floats("to_max"))
	}
	mp := d.Floats("map")
	var out vec3
	for a := range 3 {
		sa := a
		if a < len(mp) {
			sa = int(mp[a])
		}
		v := src[sa]
		span := fmax[sa] - fmin[sa]
		f := 0.0
		if span != 0 {
			f = (v - fmin[sa]) / span
		}
		if !expo {
			f = min(max(f, 0), 1)
		}
		out[a] = tmin[a] + f*(tmax[a]-tmin[a])
	}
	loc, r, s := translation(x.own), normalized3(x.own), axisLengths(x.own)
	switch to {
	case 1:
		order := x.eulerOrder(d.Int("to_euler_order"))
		tr := eulerMat(out, order)
		switch d.Int("mix_mode_rot") {
		case 1:
			r = tr
		case 2:
			r = tr.mul(r)
		case 3:
			r = r.mul(tr)
		default:
			r = eulerMat(matEuler(r, order).add(out), order)
		}
	case 2:
		if d.Int("mix_mode_scale") == 1 {
			s = vec3{s[0] * out[0], s[1] * out[1], s[2] * out[2]}
		} else {
			s = out
		}
	default:
		if d.Int("mix_mode_loc") == 1 {
			loc = out
		} else {
			loc = loc.add(out)
		}
	}
	return compose(loc, r, s), true
}
