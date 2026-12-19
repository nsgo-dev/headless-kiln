// Package pathexport turns Kiln's gameplay paths (curves, roads, lane graphs, racing lines, patrol routes, camera rails and marker chains) into the splines Godot, Unity, Unreal and NSGo Game edit natively, keeping each point's roll, width and gameplay data.
package pathexport

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// Mode is how a point's handles relate, which picks the engines' tangent modes.
type Mode string

const (
	// ModeSmooth points have opposite, collinear handles of any lengths.
	ModeSmooth Mode = "smooth"
	// ModeBroken points have handles in independent directions.
	ModeBroken Mode = "broken"
	// ModeLinear points have no handles: the path runs straight into and out of them.
	ModeLinear Mode = "linear"
)

// Point is one knot of a path in Kiln's axes (glTF: right-handed, Y up, metres).
type Point struct {
	Pos [3]float64 `json:"position"`
	// In and Out are the cubic Bezier handles before and after Pos, relative to it; both zero make a linear point.
	In  [3]float64 `json:"in"`
	Out [3]float64 `json:"out"`
	// Up is the path's up at the point, its roll about the tangent; zero is world up.
	Up [3]float64 `json:"up"`
	// Scale is the cross-section scale at the point; zero is 1.
	Scale float64 `json:"scale,omitempty"`
	// Width is the path's width at the point in metres; zero is none.
	Width float64 `json:"width,omitempty"`
	// Target is a point the path looks at from here, as a camera rail's look-at; nil is none.
	Target *[3]float64 `json:"target,omitempty"`
	// Data is the point's gameplay data by key (speed, checkpoint, wait, time), unitless or in seconds so that no engine converts it.
	Data map[string]float64 `json:"data,omitempty"`
}

// Path is one spline: its knots in order and the gameplay attributes of the whole path (lane id, turn, region).
type Path struct {
	Name   string            `json:"name"`
	Closed bool              `json:"closed"`
	Points []Point           `json:"points"`
	Attrs  map[string]string `json:"attributes,omitempty"`
}

// Set is the paths exported together, with the name of their source.
type Set struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Paths  []Path `json:"paths"`
}

// Mode reports how point i's handles relate.
func (p *Path) Mode(i int) Mode {
	pt := p.Points[i]
	lin, lout := length(pt.In), length(pt.Out)
	if lin < 1e-9 && lout < 1e-9 {
		return ModeLinear
	}
	if lin < 1e-9 || lout < 1e-9 {
		return ModeBroken
	}
	if dot(scale(pt.In, 1/lin), scale(pt.Out, 1/lout)) < -1+1e-6 {
		return ModeSmooth
	}
	return ModeBroken
}

// Tangent is the unit direction the path leaves point i in: along its out handle, else against its in handle, else along the chord through its neighbours.
func (p *Path) Tangent(i int) [3]float64 {
	pt := p.Points[i]
	if length(pt.Out) > 1e-9 {
		return norm(pt.Out)
	}
	if length(pt.In) > 1e-9 {
		return norm(scale(pt.In, -1))
	}
	return p.chord(i)
}

// ArriveTangent is the unit direction the path arrives at point i in: against its in handle, else along its out handle, else along the chord.
func (p *Path) ArriveTangent(i int) [3]float64 {
	pt := p.Points[i]
	if length(pt.In) > 1e-9 {
		return norm(scale(pt.In, -1))
	}
	if length(pt.Out) > 1e-9 {
		return norm(pt.Out)
	}
	return p.chord(i)
}

func (p *Path) chord(i int) [3]float64 {
	n := len(p.Points)
	prev, next := i-1, i+1
	if p.Closed {
		prev, next = (i+n-1)%n, (i+1)%n
	}
	prev, next = max(prev, 0), min(next, n-1)
	return norm(sub(p.Points[next].Pos, p.Points[prev].Pos))
}

// UpAt is point i's up made perpendicular to tangent t, falling back to world up and then world X or Z when they are parallel to it.
func (p *Path) UpAt(i int, t [3]float64) [3]float64 {
	for _, u := range [][3]float64{p.Points[i].Up, {0, 1, 0}, {0, 0, 1}, {1, 0, 0}} {
		if v := sub(u, scale(t, dot(u, t))); length(v) > 1e-6 {
			return norm(v)
		}
	}
	return [3]float64{0, 1, 0}
}

// PointScale is point i's scale, 1 when unset.
func (p *Path) PointScale(i int) float64 {
	if s := p.Points[i].Scale; s != 0 {
		return s
	}
	return 1
}

// Segment returns the Bezier control points of the segment from point i to the next.
func (p *Path) Segment(i int) (p0, p1, p2, p3 [3]float64) {
	a, b := p.Points[i], p.Points[(i+1)%len(p.Points)]
	return a.Pos, add(a.Pos, a.Out), add(b.Pos, b.In), b.Pos
}

// Segments is the number of segments: one fewer than the points, or as many on a closed path.
func (p *Path) Segments() int {
	if p.Closed {
		return len(p.Points)
	}
	return len(p.Points) - 1
}

// DataKeys lists the data keys any point carries, sorted.
func (p *Path) DataKeys() []string {
	var keys []string
	for _, pt := range p.Points {
		for k := range pt.Data {
			if !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	slices.Sort(keys)
	return keys
}

// AttrKeys lists the path's attribute keys, sorted.
func (p *Path) AttrKeys() []string {
	keys := make([]string, 0, len(p.Attrs))
	for k := range p.Attrs {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// HasWidth reports whether any point carries a width.
func (p *Path) HasWidth() bool {
	return slices.ContainsFunc(p.Points, func(pt Point) bool { return pt.Width != 0 })
}

// HasTarget reports whether any point carries a look-at target.
func (p *Path) HasTarget() bool {
	return slices.ContainsFunc(p.Points, func(pt Point) bool { return pt.Target != nil })
}

// Validate checks that every path has a name, enough points and finite values, and that names are unique.
func (s *Set) Validate() error {
	if len(s.Paths) == 0 {
		return errors.New("pathexport: no paths")
	}
	seen := map[string]bool{}
	for _, p := range s.Paths {
		if p.Name == "" {
			return errors.New("pathexport: a path has no name")
		}
		if seen[p.Name] {
			return fmt.Errorf("pathexport: two paths are named %q", p.Name)
		}
		seen[p.Name] = true
		if len(p.Points) < 2 {
			return fmt.Errorf("pathexport: path %q has %d points, want at least 2", p.Name, len(p.Points))
		}
		if p.Closed && len(p.Points) < 3 {
			return fmt.Errorf("pathexport: closed path %q has %d points, want at least 3", p.Name, len(p.Points))
		}
		for i, pt := range p.Points {
			vals := []float64{pt.Scale, pt.Width}
			for _, v := range [][3]float64{pt.Pos, pt.In, pt.Out, pt.Up} {
				vals = append(vals, v[:]...)
			}
			if pt.Target != nil {
				vals = append(vals, pt.Target[:]...)
			}
			for _, v := range pt.Data {
				vals = append(vals, v)
			}
			for _, v := range vals {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					return fmt.Errorf("pathexport: path %q point %d has a non-finite value", p.Name, i)
				}
			}
		}
		for i := range p.Segments() {
			p0, _, _, p3 := p.Segment(i)
			if length(sub(p3, p0)) < 1e-9 {
				return fmt.Errorf("pathexport: path %q points %d and %d coincide", p.Name, i, (i+1)%len(p.Points))
			}
		}
	}
	return nil
}

// bezier evaluates a cubic Bezier at u.
func bezier(p0, p1, p2, p3 [3]float64, u float64) [3]float64 {
	om := 1 - u
	b0, b1, b2, b3 := om*om*om, 3*om*om*u, 3*om*u*u, u*u*u
	var r [3]float64
	for c := range 3 {
		r[c] = b0*p0[c] + b1*p1[c] + b2*p2[c] + b3*p3[c]
	}
	return r
}

// bezierDeriv is a cubic Bezier's derivative at u.
func bezierDeriv(p0, p1, p2, p3 [3]float64, u float64) [3]float64 {
	om := 1 - u
	var r [3]float64
	for c := range 3 {
		r[c] = 3*om*om*(p1[c]-p0[c]) + 6*om*u*(p2[c]-p1[c]) + 3*u*u*(p3[c]-p2[c])
	}
	return r
}

func add(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}
func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func length(a [3]float64) float64 { return math.Sqrt(dot(a, a)) }
func norm(a [3]float64) [3]float64 {
	if l := length(a); l > 1e-12 {
		return scale(a, 1/l)
	}
	return [3]float64{}
}

// rotate turns v about the unit axis by angle radians, right-handed (Rodrigues).
func rotate(v, axis [3]float64, angle float64) [3]float64 {
	c, s := math.Cos(angle), math.Sin(angle)
	return add(add(scale(v, c), scale(cross(axis, v), s)), scale(axis, dot(axis, v)*(1-c)))
}

// signedAngle is the right-handed angle about the unit axis that turns a into b, both perpendicular to it.
func signedAngle(a, b, axis [3]float64) float64 {
	return math.Atan2(dot(cross(a, b), axis), dot(a, b))
}

// round6 rounds to six decimals, so the files do not carry float noise.
func round6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

// Length is the path's arc length in metres, summed over finely sampled segments.
func Length(p *Path) float64 {
	total := 0.0
	for s := range p.Segments() {
		p0, p1, p2, p3 := p.Segment(s)
		prev := p0
		for k := 1; k <= frameSteps; k++ {
			q := bezier(p0, p1, p2, p3, float64(k)/frameSteps)
			total += length(sub(q, prev))
			prev = q
		}
	}
	return total
}
