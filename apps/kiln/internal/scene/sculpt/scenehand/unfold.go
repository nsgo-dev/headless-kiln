package scenehand

import (
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

const (
	// folded is how little of a triangle's own normal may run along the normals at its corners before Unfold mends it: below it the triangle stands across the surface, and shows as a dark speck.
	folded = .5
	// unfoldBy is how much a change has to gain.
	unfoldBy = .05
	// unfoldPasses are enough: a hand of 4000 triangles needs three or four.
	unfoldPasses = 16
	// settleSteps turn a normal as far as it will go.
	settleSteps = 100
)

// Unfold is m, a hand's surface after it was decimated, without the triangles that decimating leaves folded over in the creases between fingers and palm: it turns the edge of each to the other two corners, or draws one of its corners onto the next where that does not help, and turns the normals at the corners of those that are left.
func Unfold(m render3d.Mesh) render3d.Mesh {
	if len(m.Normals) != len(m.Positions) || len(m.Indices) == 0 {
		return m
	}
	m.Normals = slices.Clone(m.Normals)
	u := unfolding{m: m, tris: make([][3]uint32, 0, len(m.Indices)/3)}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		u.tris = append(u.tris, [3]uint32(m.Indices[i:i+3]))
	}
	changed := false
	for range unfoldPasses {
		if !u.pass() {
			break
		}
		changed = true
	}
	u.settle()
	if !changed {
		return m
	}
	// The corners drawn onto others are left out.
	at := make([]int32, len(m.Positions))
	out := render3d.Mesh{}
	for _, t := range u.tris {
		if t[0] == t[1] {
			continue
		}
		for _, v := range t {
			if at[v] == 0 {
				out.Positions, out.Normals = append(out.Positions, m.Positions[v]), append(out.Normals, m.Normals[v])
				at[v] = int32(len(out.Positions))
			}
			out.Indices = append(out.Indices, uint32(at[v]-1))
		}
	}
	return out
}

// unfolding is a mesh being mended: a triangle taken out has one corner three times.
type unfolding struct {
	m    render3d.Mesh
	tris [][3]uint32
}

// lies is how far t lies along the surface, the least cosine between its normal and those at its corners.
func (u *unfolding) lies(t [3]uint32) float32 {
	p := u.m.Positions
	n := p[t[1]].Sub(p[t[0]]).Cross(p[t[2]].Sub(p[t[0]]))
	l := n.Len()
	if l < 1e-14 {
		return -1
	}
	least := float32(1)
	for _, v := range t {
		least = min(least, n.Dot(u.m.Normals[v])/l)
	}
	return least
}

// pass mends each folded triangle once, no two that touch, and reports whether it mended any.
func (u *unfolding) pass() bool {
	type side struct {
		tri, over uint32
	}
	var bad []int
	edges := make(map[[2]uint32]side, 3*len(u.tris))
	around := make(map[uint32][]int, len(u.m.Positions))
	for k, t := range u.tris {
		if t[0] == t[1] {
			continue
		}
		for c := range 3 {
			edges[[2]uint32{t[c], t[(c+1)%3]}] = side{uint32(k), t[(c+2)%3]}
			around[t[c]] = append(around[t[c]], k)
		}
		if u.lies(t) < folded {
			bad = append(bad, k)
		}
	}
	slices.SortStableFunc(bad, func(a, b int) int {
		switch x, y := u.lies(u.tris[a]), u.lies(u.tris[b]); {
		case x < y:
			return -1
		case x > y:
			return 1
		}
		return 0
	})
	// A corner on the edge of an open surface stays where it is.
	rim := map[uint32]bool{}
	for e := range edges {
		if _, ok := edges[[2]uint32{e[1], e[0]}]; !ok {
			rim[e[0]], rim[e[1]] = true, true
		}
	}
	touched := map[uint32]bool{}
	free := func(tris ...int) bool {
		for _, k := range tris {
			for _, v := range u.tris[k] {
				if touched[v] {
					return false
				}
			}
		}
		return true
	}
	any := false
	for _, k := range bad {
		if !free(k) {
			continue
		}
		t := u.tris[k]
		best, with := float32(-2), map[int][3]uint32(nil)
		// Turn one of its edges.
		for c := range 3 {
			a, b, over := t[c], t[(c+1)%3], t[(c+2)%3]
			o, ok := edges[[2]uint32{b, a}]
			if !ok || o.over == over || !free(int(o.tri)) {
				continue
			}
			if _, ok := edges[[2]uint32{over, o.over}]; ok {
				continue
			}
			if _, ok := edges[[2]uint32{o.over, over}]; ok {
				continue
			}
			one, two := [3]uint32{a, o.over, over}, [3]uint32{o.over, b, over}
			now := min(u.lies(one), u.lies(two))
			if now > best && now > min(u.lies(t), u.lies(u.tris[o.tri]))+unfoldBy {
				best, with = now, map[int][3]uint32{k: one, int(o.tri): two}
			}
		}
		if best < folded {
			// Or draw a corner along an edge onto the next.
			for c := range 3 {
				for _, e := range [2][2]uint32{{t[c], t[(c+1)%3]}, {t[(c+1)%3], t[c]}} {
					from, to := e[0], e[1]
					ring := around[from]
					if rim[from] || !free(ring...) || !u.closes(around, from, to) {
						continue
					}
					was, now, next := float32(1), float32(1), map[int][3]uint32{}
					for _, r := range ring {
						q := u.tris[r]
						was = min(was, u.lies(q))
						if slices.Contains(q[:], to) {
							next[r] = [3]uint32{to, to, to}
							continue
						}
						q[slices.Index(q[:], from)] = to
						next[r], now = q, min(now, u.lies(q))
					}
					if now > best && now > was+unfoldBy {
						best, with = now, next
					}
				}
			}
		}
		if with == nil {
			continue
		}
		any = true
		for k := range with {
			for _, v := range u.tris[k] {
				touched[v] = true
			}
		}
		for k, t := range with {
			u.tris[k] = t
		}
	}
	return any
}

// settle turns the normal at each corner of a triangle that is still folded towards the triangles round that corner it agrees with least, until it lies as well as it can along all of them: at the bottom of a crease between two fingers the surface's own normal is that of one finger, and would leave the other dark.
func (u *unfolding) settle() {
	around := make(map[uint32][]math3d.Vec3)
	for _, t := range u.tris {
		if t[0] == t[1] || u.lies(t) >= folded {
			continue
		}
		for _, v := range t {
			around[v] = nil
		}
	}
	if len(around) == 0 {
		return
	}
	p := u.m.Positions
	for _, t := range u.tris {
		n := p[t[1]].Sub(p[t[0]]).Cross(p[t[2]].Sub(p[t[0]]))
		l := n.Len()
		if t[0] == t[1] || l < 1e-14 {
			continue
		}
		for _, v := range t {
			if faces, ok := around[v]; ok {
				around[v] = append(faces, n.Scale(1/l))
			}
		}
	}
	for v, faces := range around {
		worst := func(n math3d.Vec3) (least float32, at int) {
			least = 1
			for i, f := range faces {
				if c := f.Dot(n); c < least {
					least, at = c, i
				}
			}
			return least, at
		}
		best := u.m.Normals[v]
		n, least := best, float32(-2)
		for i := range settleSteps {
			c, at := worst(n)
			if c > least {
				best, least = n, c
			}
			if c >= folded {
				break
			}
			n = n.Add(faces[at].Scale(1.5 / float32(i+2)))
			l := n.Len()
			if l < 1e-6 {
				break
			}
			n = n.Scale(1 / l)
		}
		u.m.Normals[v] = best
	}
}

// closes reports whether the surface stays one sheet when from is drawn onto to: the two share no neighbour but the corners opposite their edge.
func (u *unfolding) closes(around map[uint32][]int, from, to uint32) bool {
	near := map[uint32]bool{}
	for _, k := range around[from] {
		for _, v := range u.tris[k] {
			near[v] = true
		}
	}
	shared := map[uint32]bool{}
	for _, k := range around[to] {
		for _, v := range u.tris[k] {
			if v != from && v != to && near[v] {
				shared[v] = true
			}
		}
	}
	return len(shared) == 2
}
