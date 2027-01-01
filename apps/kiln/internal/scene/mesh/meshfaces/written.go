package meshfaces

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Written returns the polygons a mesh builder wrote m from, as render3d.Mesh.Faces holds them, or nil. A builder splits each quad and flat n-gon it adds into triangles it writes one after the other: a run of flat triangles around one corner, or two that share the longest edge of both. A fan all the way round a corner is a cap or a cone made of triangles. It is for meshes made in memory; the triangles of a file, which its program may have put in any order, say nothing. A mesh under half of whose triangles are in such polygons, as one from a field or a decimator, has none.
func Written(m *render3d.Mesh) []uint32 {
	n := Triangles(m)
	if n < 2 || len(m.Faces) > 0 || len(m.Groups) > 0 {
		return nil
	}
	f := &Faces{mesh: m}
	at := Positions(m.Positions)
	type tri struct {
		p    [3][3]float64
		n    [3]float64 // unit, zero for a flat triangle
		long int        // the longest edge, by its first corner
	}
	read := func(t int) (r tri, ok bool) {
		for k := range 3 {
			v := f.vertex(3*t + k)
			if int(v) >= len(m.Positions) {
				return r, false
			}
			r.p[k] = at(v)
		}
		r.n = cross(sub(r.p[1], r.p[0]), sub(r.p[2], r.p[0]))
		l := math.Sqrt(dot(r.n, r.n))
		if l == 0 {
			return r, false
		}
		for k := range r.n {
			r.n[k] /= l
		}
		most := 0.0
		for k := range 3 {
			e := sub(r.p[(k+1)%3], r.p[k])
			if d := dot(e, e); d > most*(1+1e-6) {
				most, r.long = d, k
			}
		}
		return r, true
	}
	counts := make([]uint32, 0, n)
	inside := 0
	var out []uint32
	for t := 0; t < n; {
		a, ok := read(t)
		run := 1
		if ok {
			// How far the fan around the first corner goes, and how far it stays flat.
			prev, flat := a, true
			for t+run < n {
				b, ok := read(t + run)
				if !ok || b.p[0] != a.p[0] || b.p[1] != prev.p[2] {
					break
				}
				flat = flat && dot(a.n, b.n) > 1-1e-6
				prev = b
				run++
			}
			switch closed := prev.p[2] == a.p[1]; {
			case run > 2 && (closed || !flat):
				for range run {
					counts = append(counts, 3)
				}
				t += run
				continue
			case run == 1 && t+1 < n:
				if b, ok := read(t + 1); ok && dot(a.n, b.n) > 0.75 && a.p[a.long] == b.p[(b.long+1)%3] && a.p[(a.long+1)%3] == b.p[b.long] {
					run = 2
				}
			case run == 2 && !flat && (dot(a.n, prev.n) <= 0.75 || a.long != 2 || prev.long != 0):
				run = 1
			}
		}
		if run > 1 {
			if out = f.outline(out[:0], t, t+run); out == nil || !convexCorners(out, at, a.n) {
				run = 1
			}
		}
		counts = append(counts, uint32(run+2))
		if run > 1 {
			inside += run
		}
		t += run
	}
	if 2*inside < n {
		return nil
	}
	return counts
}

// convexCorners reports whether the outline turns the same way at every corner, seen along nrm.
func convexCorners(outline []uint32, at func(v uint32) [3]float64, nrm [3]float64) bool {
	n := len(outline)
	for i := range n {
		a, b, c := at(outline[i]), at(outline[(i+1)%n]), at(outline[(i+2)%n])
		e, f := sub(b, a), sub(c, b)
		if dot(cross(e, f), nrm) < -1e-6*math.Sqrt(dot(e, e)*dot(f, f)) {
			return false
		}
	}
	return true
}
