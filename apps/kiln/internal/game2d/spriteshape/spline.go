package spriteshape

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spriteshape/shapespec"
)

// Vec is a 2D point or direction in world units, y up.
type Vec [2]float64

func (a Vec) add(b Vec) Vec        { return Vec{a[0] + b[0], a[1] + b[1]} }
func (a Vec) sub(b Vec) Vec        { return Vec{a[0] - b[0], a[1] - b[1]} }
func (a Vec) scale(k float64) Vec  { return Vec{a[0] * k, a[1] * k} }
func (a Vec) dot(b Vec) float64    { return a[0]*b[0] + a[1]*b[1] }
func (a Vec) cross(b Vec) float64  { return a[0]*b[1] - a[1]*b[0] }
func (a Vec) len() float64         { return math.Hypot(a[0], a[1]) }
func (a Vec) left() Vec            { return Vec{-a[1], a[0]} }
func lerp(a, b Vec, t float64) Vec { return Vec{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t} }

func (a Vec) unit() Vec {
	l := a.len()
	if l == 0 {
		return Vec{}
	}
	return Vec{a[0] / l, a[1] / l}
}

// handles returns the in and out handles of every point of sp, relative to the point, by its corner mode.
func handles(sp *shapespec.Spline) (in, out []Vec) {
	n := len(sp.Points)
	in, out = make([]Vec, n), make([]Vec, n)
	for i, p := range sp.Points {
		var hin, hout Vec
		if p.In != nil {
			hin = Vec(*p.In)
		}
		if p.Out != nil {
			hout = Vec(*p.Out)
		}
		switch p.Mode {
		case shapespec.Linear:
			hin, hout = Vec{}, Vec{}
		case shapespec.Continuous:
			switch {
			case p.In != nil && p.Out != nil:
				hin = hout.unit().scale(-hin.len())
			case p.Out != nil:
				hin = hout.scale(-1)
			case p.In != nil:
				hout = hin.scale(-1)
			default:
				prev, next := i-1, i+1
				if sp.Closed {
					prev, next = (i+n-1)%n, (i+1)%n
				}
				if prev >= 0 && next < n {
					// A Catmull-Rom spline's tangent, as Bezier handles.
					t := Vec(sp.Points[next].Pos).sub(Vec(sp.Points[prev].Pos)).scale(1.0 / 6)
					hin, hout = t.scale(-1), t
				}
			}
		}
		in[i], out[i] = hin, hout
	}
	return in, out
}

// flatten samples the spline sp into a polyline within tol of it, without repeating a closed spline's first point at its end, and returns the index of each control point in it.
func flatten(sp *shapespec.Spline, tol float64) (pts []Vec, knots []int) {
	in, out := handles(sp)
	n := len(sp.Points)
	spans := n - 1
	if sp.Closed {
		spans = n
	}
	pts = append(pts, Vec(sp.Points[0].Pos))
	knots = append(knots, 0)
	for i := range spans {
		j := (i + 1) % n
		p0, p3 := Vec(sp.Points[i].Pos), Vec(sp.Points[j].Pos)
		pts = flattenCubic(pts, p0, p0.add(out[i]), p3.add(in[j]), p3, tol, 0)
		if j != 0 {
			knots = append(knots, len(pts)-1)
		}
	}
	if sp.Closed {
		pts = pts[:len(pts)-1]
	}
	return pts, knots
}

// maxDepth bounds the subdivision of one span to 2^maxDepth pieces.
const maxDepth = 16

// flattenCubic appends the points after p0 of the cubic Bezier p0..p3, subdividing at its middle until the control points lie within tol of the chord, which keeps the curve within tol of the polyline.
func flattenCubic(dst []Vec, p0, p1, p2, p3 Vec, tol float64, depth int) []Vec {
	if depth >= maxDepth || 0.75*max(segDist(p1, p0, p3), segDist(p2, p0, p3)) <= tol {
		return append(dst, p3)
	}
	p01, p12, p23 := lerp(p0, p1, 0.5), lerp(p1, p2, 0.5), lerp(p2, p3, 0.5)
	p012, p123 := lerp(p01, p12, 0.5), lerp(p12, p23, 0.5)
	mid := lerp(p012, p123, 0.5)
	dst = flattenCubic(dst, p0, p01, p012, mid, tol, depth+1)
	return flattenCubic(dst, mid, p123, p23, p3, tol, depth+1)
}

// segDist is the distance from p to the segment a-b.
func segDist(p, a, b Vec) float64 {
	ab := b.sub(a)
	l2 := ab.dot(ab)
	if l2 == 0 {
		return p.sub(a).len()
	}
	t := min(max(p.sub(a).dot(ab)/l2, 0), 1)
	return p.sub(a.add(ab.scale(t))).len()
}

// signedArea is the polygon's area, positive when it winds counter-clockwise.
func signedArea(pts []Vec) float64 {
	a := 0.0
	for i, p := range pts {
		a += p.cross(pts[(i+1)%len(pts)])
	}
	return a / 2
}

// simplify keeps the points of the polyline pts[lo..hi] that Douglas-Peucker needs to stay within tol of it, ends included, appending them after dst without pts[lo].
func simplify(dst []Vec, pts []Vec, lo, hi int, tol float64) []Vec {
	far, at := -1.0, -1
	for i := lo + 1; i < hi; i++ {
		if d := segDist(pts[i], pts[lo], pts[hi]); d > far {
			far, at = d, i
		}
	}
	if at < 0 || far <= tol {
		return append(dst, pts[hi])
	}
	dst = simplify(dst, pts, lo, at, tol)
	return simplify(dst, pts, at, hi, tol)
}
