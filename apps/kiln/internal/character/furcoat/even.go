package furcoat

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// even evens the triangles of m, a simplified copy of the furry surface: it turns the edges of slivers and slides the vertices along the surface. Shells bend away from each other, and a sliver among them would turn over.
func (s *source) even(m *render3d.Mesh) {
	pos := make([][3]float64, len(m.Positions))
	for i, p := range m.Positions {
		pos[i] = array(p)
	}
	for range 5 {
		for range 3 {
			if !flipSlivers(pos, m.Indices) {
				break
			}
		}
		s.slide(pos, m.Indices)
	}
	flipSlivers(pos, m.Indices)
	for i, p := range pos {
		m.Positions[i] = vec3(p)
	}
}

// edgeTris are the triangles at each edge, lower vertex first, and the edges in the order they come.
func edgeTris(idx []uint32) (map[[2]uint32][]int, [][2]uint32) {
	at := make(map[[2]uint32][]int, len(idx)/2)
	var order [][2]uint32
	for t := 0; t < len(idx); t += 3 {
		for k := range 3 {
			a, b := idx[t+k], idx[t+(k+1)%3]
			e := [2]uint32{min(a, b), max(a, b)}
			if at[e] == nil {
				order = append(order, e)
			}
			at[e] = append(at[e], t/3)
		}
	}
	return at, order
}

// flipSlivers turns every edge whose two triangles are rounder with it turned, and reports whether any was.
func flipSlivers(pos [][3]float64, idx []uint32) bool {
	at, order := edgeTris(idx)
	touched := make([]bool, len(idx)/3)
	turned := false
	normal := func(a, b, c uint32) [3]float64 {
		return cross(sub(pos[b], pos[a]), sub(pos[c], pos[a]))
	}
	// across is the corner of triangle t opposite the edge a-b, and whether t runs along it from a to b.
	across := func(t int, a, b uint32) (uint32, bool) {
		for k := range 3 {
			if v := idx[3*t+k]; v != a && v != b {
				return v, idx[3*t+(k+1)%3] == a
			}
		}
		return a, false
	}
	for _, e := range order {
		ts := at[e]
		if len(ts) != 2 || touched[ts[0]] || touched[ts[1]] {
			continue
		}
		a, b := e[0], e[1]
		c, along := across(ts[0], a, b)
		d, other := across(ts[1], a, b)
		if along == other || c == d || c == a || d == a || at[[2]uint32{min(c, d), max(c, d)}] != nil {
			continue
		}
		if !along {
			c, d = d, c
		}
		// The two are a-b-c and b-a-d; turned they are c-d-b and d-c-a.
		n1, n2 := normal(a, b, c), normal(b, a, d)
		m1, m2 := normal(c, d, b), normal(d, c, a)
		whole := unit(add(n1, n2))
		if dot(unit(m1), whole) < 0.85 || dot(unit(m2), whole) < 0.85 {
			continue
		}
		if min(roundness(pos[c], pos[d], pos[b]), roundness(pos[d], pos[c], pos[a])) <= 1.05*min(roundness(pos[a], pos[b], pos[c]), roundness(pos[b], pos[a], pos[d])) {
			continue
		}
		copy(idx[3*ts[0]:], []uint32{c, d, b})
		copy(idx[3*ts[1]:], []uint32{d, c, a})
		at[[2]uint32{min(c, d), max(c, d)}] = ts
		touched[ts[0]], touched[ts[1]], turned = true, true, true
	}
	return turned
}

// roundness is 1 for a triangle of equal sides and 0 for a line.
func roundness(a, b, c [3]float64) float64 {
	x, y, z := sub(b, a), sub(c, b), sub(a, c)
	l := dot(x, x) + dot(y, y) + dot(z, z)
	if l <= 0 {
		return 0
	}
	return 2 * math.Sqrt(3) * norm(cross(x, y)) / l
}

// slide moves every vertex along the surface halfway to the middle of its neighbours, except on an open edge, on a tip, which it would blunt, and where it would turn a triangle over.
func (s *source) slide(pos [][3]float64, idx []uint32) {
	at, order := edgeTris(idx)
	near := make([][]uint32, len(pos))
	fixed := make([]bool, len(pos))
	for _, e := range order {
		near[e[0]], near[e[1]] = append(near[e[0]], e[1]), append(near[e[1]], e[0])
		if len(at[e]) != 2 {
			fixed[e[0]], fixed[e[1]] = true, true
		}
	}
	fans := make([][]int, len(pos))
	for i, v := range idx {
		fans[v] = append(fans[v], i/3)
	}
	for v := range pos {
		if fixed[v] || len(near[v]) < 3 {
			continue
		}
		var mid [3]float64
		for _, w := range near[v] {
			mid = add(mid, scale(pos[w], 1/float64(len(near[v]))))
		}
		was := pos[v]
		face := func(t int) [3]float64 {
			return cross(sub(pos[idx[3*t+1]], pos[idx[3*t]]), sub(pos[idx[3*t+2]], pos[idx[3*t]]))
		}
		before := make([][3]float64, len(fans[v]))
		var out [3]float64
		for i, t := range fans[v] {
			before[i] = face(t)
			out = add(out, before[i])
		}
		out = unit(out)
		if slices.ContainsFunc(before, func(f [3]float64) bool { return dot(unit(f), out) < 0.75 }) {
			continue
		}
		way := sub(mid, was)
		_, _, q := s.nearest(add(was, scale(sub(way, scale(out, dot(way, out))), 0.5)))
		pos[v] = q
		i := 0
		if slices.ContainsFunc(fans[v], func(t int) bool {
			i++
			return dot(unit(face(t)), unit(before[i-1])) < 0.5
		}) {
			pos[v] = was
		}
	}
}

// stand is how far from its root the fur at vertex i is at height h, lie being how it lies.
func (c *coarse) stand(i int, lie [3]float64, h float64) [3]float64 {
	l := c.len[i]
	return add(scale(c.nrm[i], c.lift[i]+l*h*(1-0.3*min(norm(lie), 1)*h)), scale(lie, l*h*h))
}

// untangle shortens the fur, to a quarter at most, wherever the outer shell would fold over although the skin under it does not.
func (c *coarse) untangle(o Options) {
	lie := make([][3]float64, len(c.pos))
	for i := range lie {
		lie[i] = c.lie(i, o)
	}
	for range 6 {
		folded := make([]bool, len(c.pos))
		any := false
		for t := 0; t < len(c.idx); t += 3 {
			v := c.idx[t : t+3]
			out := unit(add(add(c.nrm[v[0]], c.nrm[v[1]]), c.nrm[v[2]]))
			facing := func(h float64) float64 {
				var p [3][3]float64
				for k, i := range v {
					p[k] = add(c.pos[i], c.stand(int(i), lie[i], h))
				}
				return dot(unit(cross(sub(p[1], p[0]), sub(p[2], p[0]))), out)
			}
			if least := min(0.3, facing(0)-0.1); facing(1) < least || facing(0.5) < least {
				folded[v[0]], folded[v[1]], folded[v[2]], any = true, true, true, true
			}
		}
		if !any {
			return
		}
		for i, f := range folded {
			if f {
				c.len[i] *= 0.8
			}
		}
	}
}
