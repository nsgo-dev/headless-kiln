package cadlay

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// bendStep is the widest turn, in radians, one flat face of a piece bridges.
const bendStep = .12

// prism raises the convex outline pts from low to high, its upper edges bevelled. It is cut into strips where the surface turns by across over its width or along over its height, so that it bends with it; at places a point.
func prism(pts []vec2, low, high func(vec2) float64, bevel, across, along float64, at func(p vec2, h float64) vec) *cadcore.PolyMesh {
	type pair struct{ i, j int }
	var cuts []pair
	side := func(p vec2) float64 { return p.X }
	turn := across
	if along > across {
		side, turn = func(p vec2) float64 { return p.Y }, along
	}
	if n := int(math.Ceil(turn / bendStep)); n > 1 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, p := range pts {
			lo, hi = min(lo, side(p)), max(hi, side(p))
		}
		eps := 1e-6 * (hi - lo)
		marks := make([]float64, n-1)
		for k := range marks {
			marks[k] = lo + (hi-lo)*float64(k+1)/float64(n)
		}
		var ring []vec2
		hit := make([][]int, len(marks))
		for i, p := range pts {
			q := pts[(i+1)%len(pts)]
			ring = append(ring, p)
			for m := range marks {
				k := m
				if side(q) < side(p) {
					k = len(marks) - 1 - m
				}
				switch a, b := side(p)-marks[k], side(q)-marks[k]; {
				case math.Abs(a) <= eps:
					hit[k] = append(hit[k], len(ring)-1)
				case math.Abs(b) > eps && a > 0 != (b > 0):
					ring = append(ring, p.Add(q.Sub(p).Scale(a/(a-b))))
					hit[k] = append(hit[k], len(ring)-1)
				}
			}
		}
		pts = ring
		for _, h := range hit {
			if len(h) == 2 {
				cuts = append(cuts, pair{h[0], h[1]})
			}
		}
	}
	n := len(pts)
	t := math.Inf(1)
	for _, p := range pts {
		t = min(t, high(p)-low(p), high(p))
	}
	inner, b := inset(pts, min(bevel, .45*max(t, 0)))
	m := cadcore.NewPolyMesh()
	ring := func(ps []vec2, h func(vec2) float64) []int {
		out := make([]int, n)
		for i, p := range ps {
			out[i] = m.AddVert(at(p, h(p)))
		}
		return out
	}
	foot := ring(pts, low)
	shoulder := ring(pts, func(p vec2) float64 { return high(p) - b })
	top := shoulder
	if b > 0 {
		top = ring(inner, high)
		m.Finished = true
	}
	for i := range n {
		k := (i + 1) % n
		m.AddFace([]int{foot[i], foot[k], shoulder[k], shoulder[i]}, "sides", false)
		if b > 0 {
			m.AddFace([]int{shoulder[i], shoulder[k], top[k], top[i]}, cadcore.FinishTag, false)
		}
	}
	rest := make([]int, n)
	for i := range rest {
		rest[i] = i
	}
	strips := make([][]int, 0, len(cuts)+1)
	for _, c := range cuts {
		// The cut runs from one place of the ring to another; what lies before it is a strip and the rest is cut on.
		i, j := indexOf(rest, c.i), indexOf(rest, c.j)
		i, j = min(i, j), max(i, j)
		a := append([]int(nil), rest[i:j+1]...)
		o := append(append([]int(nil), rest[j:]...), rest[:i+1]...)
		mean := func(ids []int) (sum float64) {
			for _, k := range ids {
				sum += side(pts[k]) / float64(len(ids))
			}
			return sum
		}
		if mean(a) > mean(o) {
			a, o = o, a
		}
		strips, rest = append(strips, a), o
	}
	bends := len(cuts) > 0
	for _, s := range append(strips, rest) {
		up, down := make([]int, len(s)), make([]int, len(s))
		for i, k := range s {
			up[i], down[len(s)-1-i] = top[k], foot[k]
		}
		m.AddFace(up, "top", bends)
		m.AddFace(down, "bottom", bends)
	}
	m.EnsureOutwardWinding()
	return m
}

func indexOf(s []int, v int) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return 0
}

// inset draws the convex ring pts in by b, or by as much as its shortest sides have room for, and returns by how much.
func inset(pts []vec2, b float64) ([]vec2, float64) {
	n := len(pts)
	if b <= 0 {
		return pts, 0
	}
	dir := make([]vec2, n)
	for i := range pts {
		d := pts[(i+1)%n].Sub(pts[i])
		dir[i] = d.Scale(1 / max(d.Len(), 1e-300))
	}
	shift := make([]vec2, n)
	for i := range pts {
		p, q := dir[(i+n-1)%n], dir[i]
		in := vec2{X: -p.Y - q.Y, Y: p.X + q.X}
		shift[i] = in.Scale(1 / max(1+p.Dot(q), .2))
	}
	for i := range pts {
		// Each side shortens by what its two corners move along it.
		if s := shift[i].Sub(shift[(i+1)%n]).Dot(dir[i]); s > 0 {
			b = min(b, .7*pts[(i+1)%n].Sub(pts[i]).Len()/s)
		}
	}
	out := make([]vec2, n)
	for i, p := range pts {
		out[i] = p.Add(shift[i].Scale(b))
	}
	return out, b
}

// place is where a ring lies to a region.
type place int

const (
	inside place = iota
	outside
	cut
)

// crosses places the convex ring to a region, an outline with openings.
func crosses(ring []vec2, region [][]vec2) place {
	in := func(p vec2, r []vec2) bool {
		odd := false
		for i, a := range r {
			b := r[(i+1)%len(r)]
			if a.Y > p.Y != (b.Y > p.Y) && p.X < a.X+(b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y) {
				odd = !odd
			}
		}
		return odd
	}
	for _, r := range region {
		for i, a := range r {
			b := r[(i+1)%len(r)]
			if in(a, ring) {
				return cut
			}
			for k, p := range ring {
				q := ring[(k+1)%len(ring)]
				if (b.Sub(a).Cross(p.Sub(a)) > 0) != (b.Sub(a).Cross(q.Sub(a)) > 0) && (q.Sub(p).Cross(a.Sub(p)) > 0) != (q.Sub(p).Cross(b.Sub(p)) > 0) {
					return cut
				}
			}
		}
	}
	if !in(ring[0], region[0]) {
		return outside
	}
	for _, r := range region[1:] {
		if in(ring[0], r) {
			return outside
		}
	}
	return inside
}

// grown is a flat chart's region with its ends moved out by what the rows run over the corners and its lower edge by what they hang over.
func (c *Chart) grown(out [2]float64, hang float64) [][]vec2 {
	x0, x1 := span(c.p.verts, c.a)
	eps := 1e-5 * (x1 - x0 + c.hi - c.lo)
	var region [][]vec2
	for _, r := range c.Region {
		g := make([]vec2, len(r))
		for i, p := range r {
			switch {
			case p.X < x0+eps:
				p.X -= out[0]
			case p.X > x1-eps:
				p.X += out[1]
			}
			if p.Y < c.lo+eps {
				p.Y -= 2 * hang
			}
			g[i] = p
		}
		region = append(region, g)
	}
	return region
}

// rivets sets a row of domes along every outline of the patches, one in each corner.
func (l *layer) rivets(ps []Patch, ids []int) ([]Piece, error) {
	d, area := l.sp.Long, 0.0
	for _, i := range ids {
		area = max(area, ps[i].Area)
	}
	if d == 0 {
		d = l.f.long * math.Sqrt(area)
	}
	gap, tall := l.sp.Gap, l.sp.Thick
	if gap < 0 {
		gap = l.f.gap * d
	}
	if tall == 0 {
		tall = .36 * d
	}
	r := d / 2
	dome, err := cadcore.Revolve([]vec2{{X: 0, Y: -.5 * tall}, {X: r, Y: -.5 * tall}, {X: .95 * r, Y: .45 * tall}, {X: .6 * r, Y: .88 * tall}, {X: 0, Y: tall}}, 10, 0)
	if err != nil {
		return nil, err
	}
	for _, i := range ids {
		for _, ring := range ps[i].Loops {
			for _, s := range seats(ring, 1.1*d, d+gap) {
				x := across(vec{X: 1, Y: .01}, s.B)
				if math.Abs(s.B.X) > .9 {
					x = across(vec{Y: 1}, s.B)
				}
				z := x.Cross(s.B)
				m := dome.Clone()
				m.Transform(cadcore.Mat4{{x.X, s.B.X, z.X, s.A.X}, {x.Y, s.B.Y, z.Y, s.A.Y}, {x.Z, s.B.Z, z.Z, s.A.Z}, {0, 0, 0, 1}})
				if l.out = append(l.out, Piece{Mesh: m}); len(l.out) > MaxPieces {
					return nil, fmt.Errorf("more than %d rivets: give a larger size or gap", MaxPieces)
				}
			}
		}
	}
	if len(l.out) == 0 {
		return nil, fmt.Errorf("no outline of %q has room for rivets of %.3g", l.sp.OnName, d)
	}
	return l.out, nil
}

// Outline is a face of a solid with the lines round it and its holes, and how wide it is across where it is a strip.
type Outline struct {
	Area, Wide float64
	loops      [][]Rim
	strip      bool
}

// Outlines are the faces of m that face names, as a cover's does.
func Outlines(m *cadcore.PolyMesh, face string) []Outline {
	ps := Patches([]Solid{{Mesh: m}})
	var out []Outline
	for _, i := range Pick(ps, face, "rivet") {
		o := Outline{Area: ps[i].Area, loops: ps[i].Loops}
		round := 0.0
		for _, l := range o.loops {
			for _, r := range l {
				round += r.B.Sub(r.A).Len()
			}
		}
		if round == 0 || o.Area == 0 {
			continue
		}
		switch d := round*round - 16*o.Area; {
		case len(o.loops) == 1 && d > 0:
			// The short side of a rectangle of that area and outline.
			o.Wide = (round - math.Sqrt(d)) / 4
			o.strip = round > 8*o.Wide
		case len(o.loops) == 2:
			o.Wide = 2 * o.Area / round
			o.strip = true
		default:
			o.Wide = math.Sqrt(o.Area)
		}
		out = append(out, o)
	}
	return out
}

// Seats are the places for heads d wide and gap apart along the lines of o, each with its point as A and the normal there as B. A strip too narrow for two rows has one along its middle.
func (o *Outline) Seats(d, gap float64) []Rim {
	var out []Rim
	if !o.strip || o.Wide > 5*d {
		for _, l := range o.loops {
			out = append(out, seats(l, 1.1*d, d+gap)...)
		}
		return out
	}
	// Both long sides lead to the same row.
	for _, s := range seats(o.loops[0], o.Wide/2, d+gap) {
		if !slices.ContainsFunc(out, func(r Rim) bool { return r.A.Sub(s.A).Len() < .6*(d+gap) }) {
			out = append(out, s)
		}
	}
	return out
}

// Touches reports whether any of m may reach into the convex solid t: whether none of its faces has all of m in front of it.
func Touches(m, t *cadcore.PolyMesh) bool {
	a, b := m.Bounds(), t.Bounds()
	for k := range 3 {
		if a.Min.Axis(k) >= b.Max.Axis(k) || a.Max.Axis(k) <= b.Min.Axis(k) {
			return false
		}
	}
	for _, f := range t.Faces {
		n, o := t.FaceNormalArea(f.Verts).Norm(), t.Verts[f.Verts[0]]
		if n.Len() > 0 && !slices.ContainsFunc(m.Verts, func(v vec) bool { return v.Sub(o).Dot(n) < 0 }) {
			return false
		}
	}
	return true
}

// seats are places every step or so along ring, in from it by d, each a Rim with its point as A and the normal there as B. A corner has one of its own.
func seats(ring []Rim, d, step float64) []Rim {
	n, round := len(ring), 0.0
	for _, r := range ring {
		round += r.B.Sub(r.A).Len()
	}
	if round < 8*d {
		return nil
	}
	in, along := make([]vec, n), make([]vec, n)
	for i, r := range ring {
		along[i] = r.B.Sub(r.A).Norm()
		in[i] = r.N.Cross(along[i])
	}
	type stop struct {
		p, n   vec
		corner bool
	}
	stops := make([]stop, n)
	first := 0
	for i, r := range ring {
		k := (i + n - 1) % n
		nn := r.N.Add(ring[k].N).Norm()
		turn := math.Atan2(along[k].Cross(along[i]).Dot(nn), along[k].Dot(along[i]))
		move := in[k].Add(in[i]).Scale(1 / max(1+in[k].Dot(in[i]), .2))
		stops[i] = stop{r.A.Add(move.Scale(d)), nn, math.Abs(turn) > .5}
		if stops[i].corner && !stops[first].corner {
			first = i
		}
	}
	var out []Rim
	for i := 0; i < n; {
		// A run from one corner to the next, or all the way round.
		run := []stop{stops[(first+i)%n]}
		length := 0.0
		for i++; ; i++ {
			s := stops[(first+i)%n]
			length += s.p.Sub(run[len(run)-1].p).Len()
			run = append(run, s)
			if s.corner || i >= n {
				break
			}
		}
		if length < .6*step {
			continue
		}
		count := max(int(math.Round(length/step)), 1)
		at, k := 0.0, 0
		for c := range count {
			want := length * float64(c) / float64(count)
			for k+2 < len(run) && at+run[k+1].p.Sub(run[k].p).Len() < want {
				at += run[k+1].p.Sub(run[k].p).Len()
				k++
			}
			l := run[k+1].p.Sub(run[k].p).Len()
			t := 0.0
			if l > 0 {
				t = min((want-at)/l, 1)
			}
			out = append(out, Rim{A: run[k].p.Lerp(run[k+1].p, t), B: run[k].n.Lerp(run[k+1].n, t).Norm()})
		}
	}
	return out
}
