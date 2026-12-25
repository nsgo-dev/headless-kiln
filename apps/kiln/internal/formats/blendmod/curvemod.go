package blendmod

import (
	"math"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
)

// The Curve modifier's flag and the curve data flags it reads.
const (
	curveModInvert     = 1
	curveRadius        = 4096
	curveStretch       = 128
	curveNoDeformBound = 64
)

// CurveDeform is the Curve modifier, as Blender's evaluated meshes show it. In the curve object's space, each vertex's coordinate along the deform axis is a distance along the curve's first spline, its control points where the curve object's own modifiers move them (targetCurve), from its start: the points of Blender's bevel list (the path a cyclic Bezier spline starts at its last control point) joined by straight lines. Bounds Clamp measures it from the mesh's lowest coordinate along the axis instead of from the origin; Stretch makes it a fraction of the path, the whole mesh along the axis with Bounds Clamp, one unit without. The other two coordinates are offsets in the frame of the bevel points, turned by spherical interpolation between them and scaled by their radius, linearly interpolated, when the curve's Radius option is on. A vertex past an open spline's end goes on along its last segment in its end frame; a cyclic spline wraps round. The vertex group weight blends each vertex between where it was and where the curve takes it.
func CurveDeform(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	cob := md.Objects["object"]
	if cob == nil {
		return m, nil
	}
	cu, err := targetCurve(cob, md)
	if err != nil {
		return nil, err
	}
	if cu == nil {
		return m, nil
	}
	// Blender frames the path of a 2D curve as it does a 3D one's whose twist is Z-Up, its ends along the spline's own tangents, but without its points' tilts, and follows a closed one the way round it turns it.
	reversed := false
	if !cu.ThreeD {
		if ps := cu.Paths(); len(ps) > 0 {
			reversed = ps[0].Reversed()
		}
		for i := range cu.Splines {
			for j := range cu.Splines[i].Points {
				cu.Splines[i].Points[j].Tilt = 0
			}
		}
		cu.ThreeD, cu.Twist = true, blendcurve.ZUp
	}
	paths := cu.Paths()
	if len(paths) == 0 || len(paths[0].Points) < 2 {
		return m, nil
	}
	path := newCurvePath(paths[0].Cyclic, len(paths[0].Points), func(i int) curvePathPoint {
		pt := paths[0].Points[i]
		if reversed {
			pt = paths[0].Points[len(paths[0].Points)-1-i]
			for k := range 3 {
				pt.Dir[k], pt.Side[k] = -pt.Dir[k], -pt.Side[k]
			}
		}
		return curvePathPoint{pos: pt.Pos, radius: pt.Radius, frame: quatFromAxes(unit(pt.Dir), unit(pt.Side), unit(pt.Normal))}
	})
	cuFlag := cob.Value.Get("data").Int("flag")
	radius, stretch, bounds := cuFlag&curveRadius != 0, cuFlag&curveStretch != 0, cuFlag&curveNoDeformBound == 0
	axis := v.Int("defaxis")
	weights := groupWeights(o, m, v.String("name"), v.Int("flag")&curveModInvert != 0)
	to, from := localTo(o, cob)
	// split returns a point's coordinate along the deform axis and its offsets along the frame's side and normal.
	split := func(q [3]float64) (float64, float64, float64) {
		switch axis {
		case 2:
			return q[1], q[2], q[0]
		case 3:
			return q[2], q[0], q[1]
		case 4:
			return -q[0], -q[2], -q[1]
		case 5:
			return -q[1], -q[0], -q[2]
		case 6:
			return -q[2], -q[1], -q[0]
		}
		return q[0], q[1], q[2]
	}
	return movedBy(m, func(ps [][3]float32) func(int, [3]float64) [3]float64 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, p := range ps {
			d, _, _ := split(to.Point(f64(p)))
			lo, hi = min(lo, d), max(hi, d)
		}
		return func(i int, p [3]float64) [3]float64 {
			w := weightAt(weights, i)
			if w == 0 {
				return p
			}
			d, a, b := split(to.Point(p))
			switch {
			case bounds && stretch:
				if hi > lo {
					d = (d - lo) / (hi - lo) * path.length
				} else {
					d = 0
				}
			case bounds:
				d -= lo
			case stretch:
				d *= path.length
			}
			pos, rot, r := path.at(d)
			if !radius {
				r = 1
			}
			side, normal := rot.rotate([3]float64{0, 1, 0}), rot.rotate([3]float64{0, 0, 1})
			var q [3]float64
			for k := range 3 {
				q[k] = pos[k] + r*(a*side[k]+b*normal[k])
			}
			return lerp3(p, from.Point(q), w)
		}
	}), nil
}

type curvePathPoint struct {
	pos    [3]float64
	radius float64
	frame  quat
}

// curvePath is a spline's points joined by straight lines, measured along their length.
type curvePath struct {
	pts    []curvePathPoint
	cum    []float64
	cyclic bool
	length float64
}

func newCurvePath(cyclic bool, n int, at func(int) curvePathPoint) *curvePath {
	c := &curvePath{cyclic: cyclic}
	for i := range n {
		c.pts = append(c.pts, at(i))
	}
	segs := n - 1
	if cyclic {
		segs = n
	}
	c.cum = make([]float64, segs+1)
	for i := range segs {
		c.cum[i+1] = c.cum[i] + dist(c.pts[i].pos, c.pts[(i+1)%n].pos)
	}
	c.length = c.cum[segs]
	return c
}

// at returns the position, frame and radius at distance d along the path: wrapped round a cyclic path, carried on along the end segments of an open one.
func (c *curvePath) at(d float64) ([3]float64, quat, float64) {
	n, segs := len(c.pts), len(c.cum)-1
	if c.cyclic && c.length > 0 {
		d = math.Mod(d, c.length)
		if d < 0 {
			d += c.length
		}
	}
	k := sort.SearchFloat64s(c.cum, d) - 1
	for k+1 < segs && c.cum[k+1] <= d {
		k++
	}
	k = max(0, min(segs-1, k))
	a, b := c.pts[k], c.pts[(k+1)%n]
	t := 0.0
	if l := c.cum[k+1] - c.cum[k]; l > 0 {
		t = (d - c.cum[k]) / l
	}
	tc := max(0, min(1, t))
	return lerp3(a.pos, b.pos, t), slerp(a.frame, b.frame, tc), a.radius + tc*(b.radius-a.radius)
}

// quat is a rotation as a unit quaternion w, x, y, z.
type quat [4]float64

// quatFromAxes returns the rotation taking X, Y and Z to the orthonormal axes x, y and z.
func quatFromAxes(x, y, z [3]float64) quat {
	tr := x[0] + y[1] + z[2]
	var q quat
	switch {
	case tr > 0:
		s := 2 * math.Sqrt(tr+1)
		q = quat{s / 4, (y[2] - z[1]) / s, (z[0] - x[2]) / s, (x[1] - y[0]) / s}
	case x[0] > y[1] && x[0] > z[2]:
		s := 2 * math.Sqrt(1+x[0]-y[1]-z[2])
		q = quat{(y[2] - z[1]) / s, s / 4, (y[0] + x[1]) / s, (z[0] + x[2]) / s}
	case y[1] > z[2]:
		s := 2 * math.Sqrt(1+y[1]-x[0]-z[2])
		q = quat{(z[0] - x[2]) / s, (y[0] + x[1]) / s, s / 4, (z[1] + y[2]) / s}
	default:
		s := 2 * math.Sqrt(1+z[2]-x[0]-y[1])
		q = quat{(x[1] - y[0]) / s, (z[0] + x[2]) / s, (z[1] + y[2]) / s, s / 4}
	}
	return q
}

// slerp interpolates spherically from a to b by t, along the shorter arc.
func slerp(a, b quat, t float64) quat {
	c := a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3]
	if c < 0 {
		c, b = -c, quat{-b[0], -b[1], -b[2], -b[3]}
	}
	wa, wb := 1-t, t
	if c < 0.9999 {
		th := math.Acos(c)
		s := math.Sin(th)
		wa, wb = math.Sin((1-t)*th)/s, math.Sin(t*th)/s
	}
	var q quat
	l := 0.0
	for i := range 4 {
		q[i] = wa*a[i] + wb*b[i]
		l += q[i] * q[i]
	}
	l = math.Sqrt(l)
	for i := range 4 {
		q[i] /= l
	}
	return q
}

// rotate turns p by the rotation q.
func (q quat) rotate(p [3]float64) [3]float64 {
	u := [3]float64{q[1], q[2], q[3]}
	t := cross(u, p)
	t = [3]float64{2 * t[0], 2 * t[1], 2 * t[2]}
	c := cross(u, t)
	return [3]float64{p[0] + q[0]*t[0] + c[0], p[1] + q[0]*t[1] + c[1], p[2] + q[0]*t[2] + c[2]}
}
