package garment

import "math"

// tri is a triangle of a surface a piece is draped on, with its bounds for a quick reject.
type tri struct {
	a, b, c V3
	lo, hi  V3
}

// trisOf are mesh m's triangles.
func trisOf(m Mesh) []tri {
	out := make([]tri, 0, len(m.Tris))
	for _, t := range m.Tris {
		a, b, c := m.Pos[t[0]], m.Pos[t[1]], m.Pos[t[2]]
		var lo, hi V3
		for k := range 3 {
			lo[k] = min(a[k], b[k], c[k])
			hi[k] = max(a[k], b[k], c[k])
		}
		out = append(out, tri{a, b, c, lo, hi})
	}
	return out
}

// farthestHit is the farthest point at which the ray from o in unit direction d crosses the triangles within maxT, with the crossed triangle's unit normal, false when it crosses none: from inside a closed shell, the shell's outside.
func farthestHit(ts []tri, o, d V3, maxT float64) (V3, V3, bool) {
	best := -1.0
	var bn V3
	end := add(o, scale(d, maxT))
	var lo, hi V3
	for k := range 3 {
		lo[k], hi[k] = min(o[k], end[k]), max(o[k], end[k])
	}
	for i := range ts {
		t := &ts[i]
		if t.hi[0] < lo[0] || t.lo[0] > hi[0] || t.hi[1] < lo[1] || t.lo[1] > hi[1] || t.hi[2] < lo[2] || t.lo[2] > hi[2] {
			continue
		}
		if s, ok := rayTri(o, d, t.a, t.b, t.c); ok && s <= maxT && s > best {
			best = s
			bn = norm(cross(sub(t.b, t.a), sub(t.c, t.a)))
		}
	}
	if best < 0 {
		return V3{}, V3{}, false
	}
	if dot(bn, d) < 0 {
		bn = scale(bn, -1)
	}
	return add(o, scale(d, best)), bn, true
}

// rayTri is the distance along the ray from o in direction d to triangle a, b, c, false when it misses or lies behind.
func rayTri(o, d, a, b, c V3) (float64, bool) {
	e1, e2 := sub(b, a), sub(c, a)
	p := cross(d, e2)
	det := dot(e1, p)
	if math.Abs(det) < 1e-12 {
		return 0, false
	}
	inv := 1 / det
	s := sub(o, a)
	u := dot(s, p) * inv
	if u < 0 || u > 1 {
		return 0, false
	}
	q := cross(s, e1)
	v := dot(d, q) * inv
	if v < 0 || u+v > 1 {
		return 0, false
	}
	t := dot(e2, q) * inv
	return t, t >= 0
}
