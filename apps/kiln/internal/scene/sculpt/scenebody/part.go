package scenebody

import (
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// A node is a place on the centre line of a tube: its radius, how much wider it is than that to either side, and where it lies along the trunk or the limb, which the bones are laid by.
type node struct {
	p          vec
	r, wide, s float64
}

// A part is one solid of a body, in sculpt space: a tube through its nodes, or without them an ellipsoid or a box at pos.
type part struct {
	name     string
	nodes    []node
	up       *vec
	flat     bool // an elliptic section with ends cut straight across, in place of a round one
	closed   bool
	edge     float64
	pos, rot vec
	radii    vec
	box      bool
	cut      bool
	single   bool // across the middle, so it has no reflection
	k        float64
	bone     string
	bones    scenesculpt.SculptKeys
	group    string
	material string
}

// places are the heights, or the lengths along a limb, at which a bone has taken over the surface.
type places []struct {
	s    float64
	bone string
}

// nearest is the bone whose place is the nearest to s.
func (ps places) nearest(s float64) string {
	best := ps[0]
	for _, q := range ps[1:] {
		if math.Abs(q.s-s) < math.Abs(best.s-s) {
			best = q
		}
	}
	return best.bone
}

// follow lays the bones on the tube by where its nodes lie along the trunk or the limb.
func (p *part) follow(ps places) {
	along := make([]float64, len(p.nodes))
	for i := 1; i < len(p.nodes); i++ {
		along[i] = along[i-1] + dist3(p.nodes[i-1].p, p.nodes[i].p)
	}
	long := along[len(along)-1]
	at := func(s float64) float64 {
		n := len(p.nodes)
		sign := 1.0
		if p.nodes[n-1].s < p.nodes[0].s {
			sign = -1
		}
		if sign*(s-p.nodes[0].s) <= 0 {
			return 0
		}
		for i := 1; i < n; i++ {
			if a, b := p.nodes[i-1].s, p.nodes[i].s; sign*(s-b) <= 0 && a != b {
				return (along[i-1] + (along[i]-along[i-1])*(s-a)/(b-a)) / long
			}
		}
		return 1
	}
	if (p.nodes[len(p.nodes)-1].s < p.nodes[0].s) != (ps[len(ps)-1].s < ps[0].s) {
		back := make(places, len(ps))
		for i := range ps {
			back[len(ps)-1-i] = ps[i]
		}
		ps = back
	}
	p.bones = nil
	for _, q := range ps {
		t := math.Round(at(q.s)*1e4) / 1e4
		switch n := len(p.bones); {
		case t == 0 && n > 0:
			p.bones[0].V = q.bone
		case n > 0 && p.bones[n-1].T >= t:
		default:
			p.bones = append(p.bones, scenesculpt.SculptKey{T: t, V: q.bone})
		}
	}
	if len(p.bones) == 1 {
		p.bone, p.bones = p.bones[0].V, nil
	}
}

// primitive is the part as a sculpt writes it, s times as large and in the colours of like.
func (p *part) primitive(s float64, like *scenesculpt.SculptPrimitive) scenesculpt.SculptPrimitive {
	scaled := func(v vec) vec { return vec{s * v[0], s * v[1], s * v[2]} }
	k := s * p.k
	q := scenesculpt.SculptPrimitive{Name: p.name, K: &k, Bone: p.bone, Bones: p.bones, Group: p.group, Material: p.material, Laid: true}
	if p.material == "" {
		q.Material, q.Color = like.Material, like.Color
	}
	if p.cut {
		q.Op = "subtract"
	}
	mirrored := !p.single
	q.Mirror = &mirrored
	switch {
	case len(p.nodes) > 0:
		q.Shape, q.Closed = "tube", p.closed
		if p.up != nil {
			up := *p.up
			q.Up = &up
		}
		if p.flat {
			q.Section = "ellipse"
			if p.edge > 0 {
				edge := p.edge
				q.Edge = &edge
			}
		}
		q.Points = make([]scenesculpt.SculptTubePoint, len(p.nodes))
		for i, n := range p.nodes {
			q.Points[i] = scenesculpt.SculptTubePoint{Pos: scaled(n.p), Radius: s * n.r, Width: s * max(n.wide, 0)}
		}
	case p.box:
		q.Shape, q.Pos, q.Rot, q.Size = "box", scaled(p.pos), p.rot, scaled(vec{2 * p.radii[0], 2 * p.radii[1], 2 * p.radii[2]})
	default:
		q.Shape, q.Pos, q.Rot, q.Radii = "ellipsoid", scaled(p.pos), p.rot, scaled(p.radii)
	}
	return q
}

func sub3(a, b vec) vec      { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func dot3(a, b vec) float64  { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func norm3(a vec) float64    { return math.Sqrt(dot3(a, a)) }
func dist3(a, b vec) float64 { return norm3(sub3(a, b)) }
func mix3(a, b vec, t float64) vec {
	return vec{a[0] + t*(b[0]-a[0]), a[1] + t*(b[1]-a[1]), a[2] + t*(b[2]-a[2])}
}

// A solid is the union of some parts and their reflections, close enough to the one the sculpt compiles to find where its surface is.
type solid []piece

type piece struct {
	*part
	turn  [3][3]float64
	nodes []node
}

// solidOf is the solid of the parts of a group, without what is cut out of them and the folds laid on them.
func solidOf(parts []part, group string) solid {
	var out solid
	for i := range parts {
		p := &parts[i]
		if p.group != group || p.cut || strings.Contains(p.name, "Fold") {
			continue
		}
		q := piece{part: p, turn: scenesculpt.SculptRotation(p.rot)}
		for j := 1; j < len(p.nodes); j++ {
			a, b := p.nodes[max(j-2, 0)], p.nodes[min(j+1, len(p.nodes)-1)]
			for t := 0; t < 4; t++ {
				q.nodes = append(q.nodes, along(a, p.nodes[j-1], p.nodes[j], b, float64(t)/4))
			}
		}
		if n := len(p.nodes); n > 0 {
			q.nodes = append(q.nodes, p.nodes[n-1])
		}
		out = append(out, q)
	}
	return out
}

// curve is the value at t between b and c of the curve through a, b, c and d.
func curve(a, b, c, d, t float64) float64 {
	return .5 * (2*b + (c-a)*t + (2*a-5*b+4*c-d)*t*t + (3*b-a-3*c+d)*t*t*t)
}

// along is the node at t between b and c on the curve through a, b, c and d.
func along(a, b, c, d node, t float64) node {
	f := func(a, b, c, d float64) float64 { return curve(a, b, c, d, t) }
	n := node{r: f(a.r, b.r, c.r, d.r), wide: max(f(a.wide, b.wide, c.wide, d.wide), 0)}
	for k := range 3 {
		n.p[k] = f(a.p[k], b.p[k], c.p[k], d.p[k])
	}
	return n
}

// oval is about how far (x, y) is from an ellipse of half sizes a and b.
func oval(x, y, a, b float64) float64 {
	k0, k1 := math.Hypot(x/a, y/b), math.Hypot(x/a/a, y/b/b)
	return k0 * (k0 - 1) / max(k1, 1e-9)
}

// rim is how much of its radius the rim of a flat end is rounded by, and stands past the last node.
func (p *part) rim() float64 {
	if p.edge > 0 {
		return p.edge
	}
	return .2
}

// at is how far x is from the surface of the piece, less than 0 inside.
func (q *piece) at(x vec) float64 {
	if len(q.nodes) == 0 {
		d, l := sub3(x, q.pos), vec{}
		for k := range 3 {
			l[k] = d[0]*q.turn[0][k] + d[1]*q.turn[1][k] + d[2]*q.turn[2][k]
		}
		k0 := norm3(vec{l[0] / q.radii[0], l[1] / q.radii[1], l[2] / q.radii[2]})
		k1 := norm3(vec{l[0] / q.radii[0] / q.radii[0], l[1] / q.radii[1] / q.radii[1], l[2] / q.radii[2] / q.radii[2]})
		return k0 * (k0 - 1) / max(k1, 1e-9)
	}
	best := math.Inf(1)
	for i := 1; i < len(q.nodes); i++ {
		a, b := &q.nodes[i-1], &q.nodes[i]
		d := sub3(b.p, a.p)
		run := dot3(sub3(x, a.p), d) / max(dot3(d, d), 1e-12)
		t := min(max(run, 0), 1)
		r, wide := a.r+t*(b.r-a.r), a.wide+t*(b.wide-a.wide)
		v := sub3(x, mix3(a.p, b.p, t))
		past := 0.0
		if q.flat && run != t && (run < 0 && i == 1 || run > 1 && i == len(q.nodes)-1) {
			// A flat end stands square to the line, and what is past it counts on its own.
			past = math.Abs(run-t) * norm3(d)
			v = sub3(x, mix3(a.p, b.p, run))
		}
		e := norm3(v) - r
		if q.up != nil && wide > 0 {
			u := *q.up
			side := vec{u[1]*d[2] - u[2]*d[1], u[2]*d[0] - u[0]*d[2], u[0]*d[1] - u[1]*d[0]}
			if n := norm3(side); n > 1e-9 {
				s := dot3(v, side) / n
				h := math.Sqrt(max(dot3(v, v)-s*s, 0))
				if q.flat {
					e = oval(s, h, r+wide, r)
				} else {
					e = math.Hypot(max(math.Abs(s)-wide, 0), h) - r
				}
			}
		}
		if past > 0 {
			// The rounding of its rim is kept outside the end.
			round := q.rim() * r
			e = math.Hypot(max(e+round, 0), past) - round
		}
		best = min(best, e)
	}
	return best
}

// at is how far x is from the surface of the solid, less than 0 inside.
func (s solid) at(x vec) float64 {
	d := math.Inf(1)
	join := func(e, k float64) {
		if h := max(k-math.Abs(d-e), 0); k > 0 && h > 0 {
			d = min(d, e) - h*h/k/4
			return
		}
		d = min(d, e)
	}
	for i := range s {
		join(s[i].at(x), s[i].k)
		if !s[i].single {
			join(s[i].at(vec{-x[0], x[1], x[2]}), s[i].k)
		}
	}
	return d
}

// out is the place where the ray from x along the unit vector d leaves the solid, no further than far.
func (s solid) out(x, d vec, far float64) vec {
	inside, outside := 0.0, far
	for t := .0; t <= far; t += far / 24 {
		if s.at(mix3(x, vec{x[0] + d[0], x[1] + d[1], x[2] + d[2]}, t)) > 0 {
			outside = t
			break
		}
		inside = t
	}
	for range 12 {
		if m := (inside + outside) / 2; s.at(vec{x[0] + m*d[0], x[1] + m*d[1], x[2] + m*d[2]}) > 0 {
			outside = m
		} else {
			inside = m
		}
	}
	return vec{x[0] + inside*d[0], x[1] + inside*d[1], x[2] + inside*d[2]}
}
