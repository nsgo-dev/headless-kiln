package blendconstraint

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendcurve"
)

// Follow Path flags (bFollowPathConstraint.followflag).
const (
	followCurve  = 1
	followFixed  = 2
	followRadius = 4
)

// curvePath is the path of a curve object's first spline, which Follow Path, Clamp To and Spline IK follow: its evaluated points, in the curve object's space, and the distance along it to each.
type curvePath struct {
	pts    []blendcurve.PathPoint
	dist   []float64
	cyclic bool
	// length is the whole path's, through the closing segment of a cyclic one.
	length float64
}

// pathOf is the path of curve object o, nil for an object that is not a curve or has no points.
func (s *Stacks) pathOf(o *blend.Object) *curvePath {
	if p, ok := s.paths[o]; ok {
		return p
	}
	var p *curvePath
	if cu := o.Curve(); cu != nil {
		if ps := cu.Paths(); len(ps) > 0 && len(ps[0].Points) > 0 {
			pts := ps[0].Points
			if start, end := ps[0].Ends(); !cu.ThreeD && !ps[0].Cyclic && len(pts) > 1 {
				// A 2D path's end points turn along the spline's end tangents, as a 3D one's do.
				if vec3(start).length() > 0 {
					pts[0].Dir = blendcurve.Vec3(vec3(start).normalized())
				}
				if vec3(end).length() > 0 {
					pts[len(pts)-1].Dir = blendcurve.Vec3(vec3(end).normalized())
				}
			}
			p = newPath(pts, ps[0].Cyclic)
		}
	}
	s.paths[o] = p
	return p
}

func newPath(pts []blendcurve.PathPoint, cyclic bool) *curvePath {
	p := &curvePath{pts: pts, cyclic: cyclic, dist: make([]float64, len(pts))}
	for i := 1; i < len(pts); i++ {
		p.dist[i] = p.dist[i-1] + vec3(pts[i].Pos).sub(vec3(pts[i-1].Pos)).length()
	}
	p.length = p.dist[len(pts)-1]
	if cyclic && len(pts) > 1 {
		p.length += vec3(pts[0].Pos).sub(vec3(pts[len(pts)-1].Pos)).length()
	}
	return p
}

// pathSample is a point along a path: its position, its frame (X across, Y along the path, Z its normal, which tilt turns) and its radius.
type pathSample struct {
	pos    vec3
	frame  mat3
	radius float64
}

// frameOf is a path point's frame: Y along dir, Z along the normal n made square to it.
func frameOf(dir, n vec3) mat3 {
	var r mat3
	n = n.sub(dir.scale(n.dot(dir))).normalized()
	r.setCol(1, dir)
	r.setCol(2, n)
	r.setCol(0, dir.cross(n))
	return r
}

// at is the point a fraction t of the way along the path by distance: its position interpolated linearly between the evaluated points either side, its frame turned evenly (by quaternion) from one's to the other's, its radius interpolated linearly. A cyclic path wraps t; an open one carries on straight past its ends along its first and last segments, keeping the end point's frame and radius.
func (p *curvePath) at(t float64) pathSample {
	n := len(p.pts)
	if n == 1 || p.length == 0 {
		q := p.pts[0]
		return pathSample{pos: vec3(q.Pos), frame: frameOf(vec3(q.Dir), vec3(q.Normal)), radius: q.Radius}
	}
	if p.cyclic {
		t -= math.Floor(t)
	}
	s := t * p.length
	seg := func(i, j int, d0, d1 float64) pathSample {
		a, b := p.pts[i], p.pts[j]
		f := 0.0
		if d1 > d0 {
			f = (s - d0) / (d1 - d0)
		}
		g := min(max(f, 0), 1)
		fa, fb := frameOf(vec3(a.Dir), vec3(a.Normal)), frameOf(vec3(b.Dir), vec3(b.Normal))
		return pathSample{
			pos:    vec3(a.Pos).lerp(vec3(b.Pos), f),
			frame:  quatMat(slerp(matQuat(fa), matQuat(fb), g)),
			radius: a.Radius + (b.Radius-a.Radius)*g,
		}
	}
	if p.cyclic && s >= p.dist[n-1] {
		return seg(n-1, 0, p.dist[n-1], p.length)
	}
	if s <= 0 {
		return seg(0, 1, 0, p.dist[1])
	}
	for i := 1; i < n; i++ {
		if s <= p.dist[i] || i == n-1 {
			return seg(i-1, i, p.dist[i-1], p.dist[i])
		}
	}
	return seg(n-2, n-1, p.dist[n-2], p.dist[n-1])
}

// pathTime is where along curve object o's path Follow Path places its owner at the state, as a fraction: the curve's path time (eval_time) less the offset in frames, over its path duration.
func (sv *solver) pathTime(o *blend.Object, offset float64) float64 {
	cu := o.Value.Get("data")
	ctime := cu.Float("ctime")
	if os := sv.state(o); os != nil {
		if v, ok := os.Data["eval_time"]; ok {
			ctime = v
		}
	}
	dur := float64(cu.Int("pathlen"))
	if dur == 0 {
		return 0
	}
	return (ctime - offset) / dur
}

// pathFrame is the frame Follow Path turns its owner to at a path point: the forward axis along the path, the up axis along the curve's normal there (which its tilt has turned) made square to it.
func pathFrame(ps pathSample, forward, up int64) mat3 {
	fwd, normal := ps.frame.col(1), ps.frame.col(2)
	fi := int(forward % 3)
	if forward >= 3 {
		fwd = fwd.scale(-1)
	}
	ui := int(up)
	if ui == fi {
		return ident3()
	}
	u := normal.sub(fwd.scale(normal.dot(fwd)))
	if u.length() < 1e-12 {
		return ident3()
	}
	u = u.normalized()
	var r mat3
	r.setCol(fi, fwd)
	r.setCol(ui, u)
	k := 3 - fi - ui
	if (fi+1)%3 == ui {
		r.setCol(k, fwd.cross(u))
	} else {
		r.setCol(k, u.cross(fwd))
	}
	return r
}
func followPath(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	co := x.c.Targets[0].Object
	p := x.sv.s.pathOf(co)
	if p == nil {
		return x.own, false
	}
	flag := d.Int("followflag")
	t := d.Float("offset_fac")
	if flag&followFixed == 0 {
		t = x.sv.pathTime(co, d.Float("offset"))
	} else {
		t = min(max(t, 0), 1)
	}
	ps := p.at(t)
	m := translate(ps.pos)
	if flag&followCurve != 0 {
		m = m.Mul(fromMat3(pathFrame(ps, d.Int("trackflag"), d.Int("upflag")), vec3{}))
	}
	if flag&followRadius != 0 {
		// Curve Radius scales the owner by the path's radius there, and lets the curve object's scale through.
		return x.tarWorld[0].Mul(m).Mul(compose(vec3{}, ident3(), vec3{ps.radius, ps.radius, ps.radius})).Mul(x.own), true
	}
	out := x.tarWorld[0].Mul(m).Mul(x.own)
	// Otherwise the owner keeps its own scale: the curve object's scale only moves it.
	s := axisLengths(x.own)
	for c := range 3 {
		setColumn(&out, c, column(out, c).normalized().scale(s[c]))
	}
	return out, true
}

// curveBounds is the box around curve object o's control points, each grown by its radius, as Blender bounds a curve object.
func curveBounds(o *blend.Object) (lo, hi vec3, ok bool) {
	cu := o.Curve()
	if cu == nil {
		return lo, hi, false
	}
	for _, s := range cu.Splines {
		for _, p := range s.Points {
			for a := range 3 {
				l, h := p.Pos[a]-p.Radius, p.Pos[a]+p.Radius
				if !ok || l < lo[a] {
					lo[a] = l
				}
				if !ok || h > hi[a] {
					hi[a] = h
				}
			}
			ok = true
		}
	}
	return lo, hi, ok
}

// Clamp To flags (bClampToConstraint.flag2).
const clampCyclic = 1

// clampTo moves the owner to the point of the curve's path as far along it as the owner is along the main axis across the curve's bounds: the axis the constraint names, or under Auto the one the bounds are longest along. Blender 5.2 measures the owner's world location against the bounds in the curve object's own space, without the curve object's transform. An owner past either end stays at it, or with Cyclic wraps round to the other.
func clampTo(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	co := x.c.Targets[0].Object
	p := x.sv.s.pathOf(co)
	lo, hi, ok := curveBounds(co)
	if p == nil || !ok {
		return x.own, false
	}
	size := hi.sub(lo)
	a := int(d.Int("flag")) - 1
	if a < 0 || a > 2 {
		a = 0
		for i := 1; i < 3; i++ {
			if size[i] > size[a] {
				a = i
			}
		}
	}
	if size[a] == 0 {
		return x.own, false
	}
	cw := x.tarWorld[0]
	loc := translation(x.own)
	t := (loc[a] - lo[a]) / size[a]
	if d.Int("flag2")&clampCyclic != 0 {
		t -= math.Floor(t)
	} else {
		t = min(max(t, 0), 1)
	}
	out := x.own
	setTranslation(&out, transformPoint(cw, p.at(t).pos))
	return out, true
}
