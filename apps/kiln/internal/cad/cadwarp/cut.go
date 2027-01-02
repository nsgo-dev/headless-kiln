package cadwarp

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// most is the most triangles a part is cut into for its curve before the curve gets coarser.
const most = 120_000

// Cut is m as at leaves it, moved, and m itself, straight, both cut alike along every edge that would else stand off its curve by more than tol. What needs no cut keeps its faces. Neither has the exact surfaces of m in moved, which is no longer on them.
func Cut(m *cadcore.PolyMesh, at func(cadcore.Vec3) cadcore.Vec3, tol float64) (straight, moved *cadcore.PolyMesh) {
	for {
		c := &cutter{at: at, tol: tol, off: map[cadcore.EdgeKey]bool{}}
		if straight = c.cut(m); straight != nil {
			break
		}
		tol *= 2
	}
	moved = straight.Clone()
	for i, v := range straight.Verts {
		moved.Verts[i] = at(v)
	}
	for i := range moved.Faces {
		moved.Faces[i].Surface = nil
	}
	return straight, moved
}

type cutter struct {
	at    func(cadcore.Vec3) cadcore.Vec3
	tol   float64
	m     *cadcore.PolyMesh
	moved []cadcore.Vec3
	// off holds the edges that were measured.
	off map[cadcore.EdgeKey]bool
}

// far reports whether the edge from a to b stands off the curve it becomes.
func (c *cutter) far(a, b int) bool {
	k := cadcore.MakeEdgeKey(a, b)
	if far, ok := c.off[k]; ok {
		return far
	}
	far := false
	for _, t := range [3]float64{.5, .25, .75} {
		p := c.at(c.m.Verts[k.A].Lerp(c.m.Verts[k.B], t))
		if far = p.Sub(c.moved[k.A].Lerp(c.moved[k.B], t)).LenSq() > c.tol*c.tol; far {
			break
		}
	}
	c.off[k] = far
	return far
}

// over marks the longest side of a triangle that would look another way than the surface it is on, as a sliver does whose corners move further than it is high.
func (c *cutter) over(t [3]int) bool {
	a, b, d := c.m.Verts[t[0]], c.m.Verts[t[1]], c.m.Verts[t[2]]
	e, f := b.Sub(a), d.Sub(a)
	n := c.moved[t[1]].Sub(c.moved[t[0]]).Cross(c.moved[t[2]].Sub(c.moved[t[0]]))
	side := [3]float64{e.LenSq(), d.Sub(b).LenSq(), f.LenSq()}
	k := 0
	for i, l := range side {
		if l > side[k] {
			k = i
		}
	}
	// What is thinner than that is no face to see.
	if high := e.Cross(f).Len() / math.Sqrt(side[k]); !(high > c.tol/1000) || side[k] < c.tol*c.tol {
		return false
	}
	mid, h := a.Add(b).Add(d).Scale(1./3), 1e-3
	along := func(v cadcore.Vec3) cadcore.Vec3 { return c.at(mid.Add(v.Scale(h))).Sub(c.at(mid.Sub(v.Scale(h)))) }
	if w := along(e).Cross(along(f)); n.Dot(w) > .2*n.Len()*w.Len() {
		return false
	}
	c.off[cadcore.MakeEdgeKey(t[k], t[(k+1)%3])] = true
	return true
}

// longest marks the longest side of a thin triangle of which another side is cut, and reports whether it did. Else the pieces, which lie along one line, would be cut again and again and never get shorter.
func (c *cutter) longest(t [3]int) bool {
	far := [3]bool{c.far(t[0], t[1]), c.far(t[1], t[2]), c.far(t[2], t[0])}
	if !far[0] && !far[1] && !far[2] {
		return false
	}
	a, b, d := c.m.Verts[t[0]], c.m.Verts[t[1]], c.m.Verts[t[2]]
	side := [3]float64{b.Sub(a).LenSq(), d.Sub(b).LenSq(), a.Sub(d).LenSq()}
	k := 0
	for i, l := range side {
		if l > side[k] {
			k = i
		}
	}
	if far[k] || b.Sub(a).Cross(d.Sub(a)).Len() > .1*side[k] {
		return false
	}
	c.off[cadcore.MakeEdgeKey(t[k], t[(k+1)%3])] = true
	return true
}

// cut cuts a copy of m, or returns nil when that takes more triangles than most.
func (c *cutter) cut(m *cadcore.PolyMesh) *cadcore.PolyMesh {
	c.m = m.Clone()
	c.moved = make([]cadcore.Vec3, len(m.Verts))
	for i, v := range m.Verts {
		c.moved[i] = c.at(v)
	}
	// A cut goes through every face at its edge, so all of them are triangles from the first one on.
	tris, from := make([][3]int, 0, 2*len(m.Faces)), make([]int, 0, 2*len(m.Faces))
	whole := true
	for fi, f := range m.Faces {
		for _, t := range m.TriangulateFace(f.Verts) {
			tris, from = append(tris, t), append(from, fi)
			whole = whole && !c.far(t[0], t[1]) && !c.far(t[1], t[2]) && !c.far(t[2], t[0]) && !c.over(t)
		}
	}
	if whole {
		return c.m
	}
	room := most + len(tris)
	for again := true; again; {
		again = false
		for _, t := range tris {
			if !c.far(t[0], t[1]) && !c.far(t[1], t[2]) && !c.far(t[2], t[0]) {
				c.over(t)
			}
		}
		for more := true; more; {
			more = false
			for _, t := range tris {
				more = c.longest(t) || more
			}
		}
		mid := map[cadcore.EdgeKey]int{}
		// half is the middle of an edge that is cut, or -1.
		half := func(a, b int) int {
			if !c.far(a, b) {
				return -1
			}
			k := cadcore.MakeEdgeKey(a, b)
			v, ok := mid[k]
			if !ok {
				p := c.m.Verts[a].Lerp(c.m.Verts[b], .5)
				v = c.m.AddVert(p)
				c.moved = append(c.moved, c.at(p))
				mid[k] = v
				if w := c.m.SharpEdges[k]; w > 0 {
					delete(c.m.SharpEdges, k)
					c.m.SetEdgeSharp(k.A, v, w)
					c.m.SetEdgeSharp(v, k.B, w)
				}
			}
			return v
		}
		var next [][3]int
		var of []int
		add := func(f int, ts ...[3]int) {
			for _, t := range ts {
				next, of = append(next, t), append(of, f)
			}
		}
		for i, t := range tris {
			f := from[i]
			h := [3]int{half(t[0], t[1]), half(t[1], t[2]), half(t[2], t[0])}
			n := 0
			for _, v := range h {
				if v >= 0 {
					n++
				}
			}
			// Turned so that the first side is cut, and with two of them the second as well.
			for n > 0 && n < 3 && (h[0] < 0 || n == 2 && h[1] < 0) {
				t, h = [3]int{t[1], t[2], t[0]}, [3]int{h[1], h[2], h[0]}
			}
			a, b, d := t[0], t[1], t[2]
			switch n {
			case 0:
				add(f, t)
				continue
			case 1:
				add(f, [3]int{a, h[0], d}, [3]int{h[0], b, d})
			case 2:
				add(f, [3]int{h[0], b, h[1]})
				// The four-sided rest is split along its shorter diagonal.
				if v := c.m.Verts; v[a].Sub(v[h[1]]).LenSq() <= (1+1e-9)*v[h[0]].Sub(v[d]).LenSq() {
					add(f, [3]int{a, h[0], h[1]}, [3]int{a, h[1], d})
				} else {
					add(f, [3]int{a, h[0], d}, [3]int{h[0], h[1], d})
				}
			case 3:
				add(f, [3]int{a, h[0], h[2]}, [3]int{h[0], b, h[1]}, [3]int{h[2], h[1], d}, [3]int{h[0], h[1], h[2]})
			}
			again = true
		}
		if tris, from = next, of; len(tris) > room {
			return nil
		}
	}
	faces := c.m.Faces
	c.m.Faces = make([]cadcore.Face, len(tris))
	for i, t := range tris {
		f := faces[from[i]]
		f.Verts = []int{t[0], t[1], t[2]}
		c.m.Faces[i] = f
	}
	return c.m
}
