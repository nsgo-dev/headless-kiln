package quakemap

import (
	"errors"
	"fmt"
	"math"
)

// Vec3 is a point or direction in map units, Quake's axes: X east, Y north, Z up.
type Vec3 [3]float64

func (a Vec3) Add(b Vec3) Vec3      { return Vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a Vec3) Sub(b Vec3) Vec3      { return Vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a Vec3) Scale(s float64) Vec3 { return Vec3{a[0] * s, a[1] * s, a[2] * s} }
func (a Vec3) Dot(b Vec3) float64   { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a Vec3) Len() float64         { return math.Sqrt(a.Dot(a)) }
func (a Vec3) Normalize() Vec3      { return a.Scale(1 / a.Len()) }
func (a Vec3) Cross(b Vec3) Vec3 {
	return Vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// Plane is the plane Normal·p = Dist; the brush lies behind it, where Normal·p < Dist.
type Plane struct {
	Normal Vec3
	Dist   float64
}

// Plane returns the plane through f's points, its normal (P2-P0)×(P1-P0) pointing out of the brush as TrenchBroom and the Quake compilers orient it.
func (f *Face) Plane() (Plane, error) {
	n := f.Points[2].Sub(f.Points[0]).Cross(f.Points[1].Sub(f.Points[0]))
	l := n.Len()
	scale := math.Max(f.Points[1].Sub(f.Points[0]).Len()*f.Points[2].Sub(f.Points[0]).Len(), 1e-300)
	if l <= 1e-12*scale || l == 0 {
		return Plane{}, ErrDegenerateFace
	}
	n = n.Scale(1 / l)
	return Plane{Normal: n, Dist: n.Dot(f.Points[0])}, nil
}

// Polygon is one face of a brush clipped by the others: corners counterclockwise seen from outside, around Plane.Normal.
type Polygon struct {
	// Face indexes the brush face the polygon lies on.
	Face   int
	Plane  Plane
	Points []Vec3
}

// ErrOpenBrush reports a brush whose half-spaces do not enclose a bounded volume.
var ErrOpenBrush = errors.New("brush planes do not enclose a volume")

// planeEpsilon is how far, in map units, a point may lie in front of a plane and still count as on it.
const planeEpsilon = 1e-6

// Polygons intersects b's half-spaces and returns the faces that bound the result, in face order; a face whose plane repeats an earlier one, or that the others cut away entirely, has none. It returns ErrOpenBrush for a brush whose faces do not close a volume.
func (b *Brush) Polygons() ([]Polygon, error) {
	planes := make([]Plane, len(b.Faces))
	extent := 1.0
	for i := range b.Faces {
		p, err := b.Faces[i].Plane()
		if err != nil {
			return nil, fmt.Errorf("face on line %d: %w", b.Faces[i].Line, err)
		}
		planes[i] = p
		for _, q := range b.Faces[i].Points {
			for _, c := range q {
				extent = math.Max(extent, math.Abs(c))
			}
		}
	}
	// The base polygon reaches well past every point the map names, so whatever survives clipping beyond it is unbounded.
	reach := extent * 64
	var out []Polygon
	for i, p := range planes {
		dup := false
		for j := range i {
			if planes[j].Normal.Dot(p.Normal) > 1-1e-12 && math.Abs(planes[j].Dist-p.Dist) < planeEpsilon {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		poly := baseWinding(p, reach)
		for j, q := range planes {
			if j == i {
				continue
			}
			if q.Normal.Dot(p.Normal) > 1-1e-12 && math.Abs(q.Dist-p.Dist) < planeEpsilon {
				continue
			}
			poly = clipBehind(poly, q)
			if len(poly) < 3 {
				break
			}
		}
		poly = dedupe(poly)
		if len(poly) < 3 {
			continue
		}
		for _, v := range poly {
			for _, c := range v {
				if math.Abs(c) > reach/2 {
					return nil, ErrOpenBrush
				}
			}
		}
		out = append(out, Polygon{Face: i, Plane: p, Points: poly})
	}
	if len(out) < 4 {
		return nil, ErrOpenBrush
	}
	return out, nil
}

// baseWinding is a square on p, counterclockwise seen from in front, reaching r from the point of p nearest the origin.
func baseWinding(p Plane, r float64) []Vec3 {
	n := p.Normal
	// Quake's BaseWindingForPlane: an up vector along Z, or X when the plane faces mostly up or down.
	up := Vec3{0, 0, 1}
	if math.Abs(n[2]) >= math.Abs(n[0]) && math.Abs(n[2]) >= math.Abs(n[1]) {
		up = Vec3{1, 0, 0}
	}
	up = up.Sub(n.Scale(up.Dot(n))).Normalize()
	right := up.Cross(n)
	org := n.Scale(p.Dist)
	up, right = up.Scale(r), right.Scale(r)
	// right × up = n, so this order runs counterclockwise around n.
	return []Vec3{
		org.Sub(right).Sub(up),
		org.Add(right).Sub(up),
		org.Add(right).Add(up),
		org.Sub(right).Add(up),
	}
}

// clipBehind keeps the part of the convex polygon poly behind q.
func clipBehind(poly []Vec3, q Plane) []Vec3 {
	n := len(poly)
	dist := make([]float64, n)
	front, back := false, false
	for i, v := range poly {
		d := q.Normal.Dot(v) - q.Dist
		if math.Abs(d) <= planeEpsilon {
			d = 0
		}
		dist[i] = d
		front = front || d > 0
		back = back || d < 0
	}
	if !front {
		return poly
	}
	if !back {
		return nil
	}
	out := make([]Vec3, 0, n+1)
	for i := range n {
		a, da := poly[i], dist[i]
		b, db := poly[(i+1)%n], dist[(i+1)%n]
		if da <= 0 {
			out = append(out, a)
		}
		if (da < 0 && db > 0) || (da > 0 && db < 0) {
			t := da / (da - db)
			out = append(out, a.Add(b.Sub(a).Scale(t)))
		}
	}
	return out
}

// dedupe drops corners that repeat their neighbour.
func dedupe(poly []Vec3) []Vec3 {
	out := poly[:0:0]
	for i, v := range poly {
		if i > 0 && v.Sub(out[len(out)-1]).Len() <= planeEpsilon*16 {
			continue
		}
		out = append(out, v)
	}
	for len(out) > 1 && out[0].Sub(out[len(out)-1]).Len() <= planeEpsilon*16 {
		out = out[:len(out)-1]
	}
	return out
}
