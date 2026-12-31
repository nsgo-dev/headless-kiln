// Package scenelodshell takes a mesh apart into its separate shells and rebuilds those that are stacks of rings, such as lathed bodies, bolts, pipes, bevelled drums and extruded outlines, with fewer sides and fewer rings. A collapsing decimator removes single edges and leaves such a shell ragged; here every side and every ring goes whole, so a coarse level looks drawn that way.
package scenelodshell

import (
	"math"
	"slices"
)

// Vec is a point or direction.
type Vec = [3]float64

// Source is a triangle mesh whose vertices are split along the seams of their attributes.
type Source struct {
	Pos []Vec
	// Normals is empty when the mesh has none.
	Normals []Vec
	// UVs is empty when no part samples a texture; it only decides where faces may not be merged across a seam.
	UVs [][2]float64
	// Tris index Pos, and Parts holds the part each triangle belongs to, whose border a ring has to stay on.
	Tris  [][3]int32
	Parts []int32

	weld []int32
}

// weldTolerance is how far apart, as a share of the mesh's extent, two vertices may lie and still count as one position.
const weldTolerance = 2e-6

// Weld returns the position each vertex of s lies on: vertices at one place, split along an attribute seam, share it.
func (s *Source) Weld() []int32 {
	if s.weld != nil {
		return s.weld
	}
	extent := 0.0
	for _, p := range s.Pos {
		extent = max(extent, math.Abs(p[0]), math.Abs(p[1]), math.Abs(p[2]))
	}
	tol := extent * weldTolerance
	cell := 8 * tol
	if tol == 0 {
		tol, cell = 1e-30, 1
	}
	s.weld = make([]int32, len(s.Pos))
	first := map[[3]int64]int32{}
	next := make([]int32, 0, len(s.Pos))
	at := make([]Vec, 0, len(s.Pos))
	for v, p := range s.Pos {
		id := int32(-1)
		var lo, hi [3]int64
		for a := range 3 {
			lo[a], hi[a] = int64(math.Floor((p[a]-tol)/cell)), int64(math.Floor((p[a]+tol)/cell))
		}
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				for z := lo[2]; z <= hi[2]; z++ {
					q, ok := first[[3]int64{x, y, z}]
					for ; ok && q >= 0; q = next[q] {
						if (id < 0 || q < id) && dist(at[q], p) <= tol {
							id = q
						}
					}
				}
			}
		}
		if id < 0 {
			id = int32(len(at))
			key := [3]int64{int64(math.Floor(p[0] / cell)), int64(math.Floor(p[1] / cell)), int64(math.Floor(p[2] / cell))}
			before, ok := first[key]
			if !ok {
				before = -1
			}
			first[key] = id
			next = append(next, before)
			at = append(at, p)
		}
		s.weld[v] = id
	}
	return s.weld
}

// Shells returns the triangles of each separate shell of s, in the order of their first triangle. Two triangles belong to one shell when they share an edge that no third one uses. Where more do, as where boxes stand edge to edge, each goes with the one that closes the solid behind it.
func (s *Source) Shells() [][]int32 {
	weld := s.Weld()
	parent := make([]int32, len(s.Tris))
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(x int32) int32 {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	join := func(a, b int32) {
		ra, rb := find(a), find(b)
		parent[max(ra, rb)] = min(ra, rb)
	}
	type use struct {
		a, b, n int32
		up      bool
	}
	edges := make(map[[2]int32]use, len(s.Tris)*3/2)
	// crowded holds the triangles along the edges more than two use, those that run from the lower position to the higher one and the others.
	crowded := map[[2]int32]*[2][]int32{}
	var order [][2]int32
	for t, tri := range s.Tris {
		for k := range 3 {
			a, b := weld[tri[k]], weld[tri[(k+1)%3]]
			up := a < b
			if !up {
				a, b = b, a
			}
			e := [2]int32{a, b}
			u := edges[e]
			switch u.n {
			case 0:
				u.a, u.up = int32(t), up
			case 1:
				u.b = int32(t)
			default:
				c := crowded[e]
				if c == nil {
					c = &[2][]int32{}
					crowded[e] = c
					order = append(order, e)
				}
				c[b2i(up)] = append(c[b2i(up)], int32(t))
			}
			u.n++
			edges[e] = u
		}
	}
	for _, tri := range s.Tris {
		for k := range 3 {
			a, b := weld[tri[k]], weld[tri[(k+1)%3]]
			if u := edges[[2]int32{min(a, b), max(a, b)}]; u.n == 2 {
				join(u.a, u.b)
			}
		}
	}
	for _, e := range order {
		c, u := crowded[e], edges[e]
		c[b2i(u.up)] = append(c[b2i(u.up)], u.a)
		// The second of the first two ran either way; look which.
		c[b2i(s.runs(u.b, e))] = append(c[b2i(s.runs(u.b, e))], u.b)
		if len(c[0]) != len(c[1]) {
			continue
		}
		taken := map[int32]bool{}
		for _, x := range c[0] {
			best, least := int32(-1), math.Inf(1)
			for _, y := range c[1] {
				if turn := s.wedge(x, y, e); turn < least {
					best, least = y, turn
				}
			}
			if best >= 0 && !taken[best] {
				taken[best] = true
				join(x, best)
			}
		}
	}
	var out [][]int32
	at := map[int32]int{}
	for t := range s.Tris {
		r := find(int32(t))
		i, ok := at[r]
		if !ok {
			i = len(out)
			at[r] = i
			out = append(out, nil)
		}
		out[i] = append(out[i], int32(t))
	}
	return out
}

// runs reports whether triangle t runs along edge e from its first position to its second.
func (s *Source) runs(t int32, e [2]int32) bool {
	for k := range 3 {
		if s.weld[s.Tris[t][k]] == e[0] && s.weld[s.Tris[t][(k+1)%3]] == e[1] {
			return true
		}
	}
	return false
}

// wedge returns the angle about edge e from triangle x round to triangle y, through the solid behind x.
func (s *Source) wedge(x, y int32, e [2]int32) float64 {
	var a, b Vec
	arm := func(t int32) (d, n Vec) {
		var apex Vec
		tri := s.Tris[t]
		for k := range 3 {
			switch p := s.Pos[tri[k]]; s.weld[tri[k]] {
			case e[0]:
				a = p
			case e[1]:
				b = p
			default:
				apex = p
			}
		}
		along := unit(sub(b, a))
		d = sub(apex, a)
		d = unit(sub(d, scale(along, dot(d, along))))
		return d, unit(cross(sub(s.Pos[tri[1]], s.Pos[tri[0]]), sub(s.Pos[tri[2]], s.Pos[tri[0]])))
	}
	d, n := arm(x)
	o, _ := arm(y)
	turn := math.Atan2(-dot(o, n), dot(o, d))
	if turn < 1e-3 {
		turn += 2 * math.Pi
	}
	return turn
}

// Closed reports whether the shell made of tris has no open edge.
func (s *Source) Closed(tris []int32) bool {
	weld := s.Weld()
	edges := make(map[[2]int32]int, len(tris)*3/2)
	for _, t := range tris {
		for k := range 3 {
			a, b := weld[s.Tris[t][k]], weld[s.Tris[t][(k+1)%3]]
			edges[[2]int32{min(a, b), max(a, b)}]++
		}
	}
	for _, n := range edges {
		if n != 2 {
			return false
		}
	}
	return true
}

func add(a, b Vec) Vec             { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b Vec) Vec             { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a Vec, s float64) Vec   { return Vec{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b Vec) float64         { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func length(a Vec) float64         { return math.Sqrt(dot(a, a)) }
func dist(a, b Vec) float64        { return length(sub(a, b)) }
func lerp(a, b Vec, t float64) Vec { return add(a, scale(sub(b, a), t)) }
func cross(a, b Vec) Vec {
	return Vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func unit(a Vec) Vec {
	if l := length(a); l > 0 {
		return scale(a, 1/l)
	}
	return Vec{}
}

// angle returns the angle between two unit vectors in degrees.
func angle(a, b Vec) float64 {
	return math.Acos(min(max(dot(a, b), -1), 1)) * 180 / math.Pi
}

// segDist returns how far p lies from the segment from a to b.
func segDist(p, a, b Vec) float64 {
	d := sub(b, a)
	l := dot(d, d)
	if l == 0 {
		return dist(p, a)
	}
	return dist(p, add(a, scale(d, min(max(dot(sub(p, a), d)/l, 0), 1))))
}

func mean(ps []Vec) Vec {
	var c Vec
	for _, p := range ps {
		c = add(c, p)
	}
	return scale(c, 1/float64(len(ps)))
}

func reversed[T any](s []T) []T {
	out := slices.Clone(s)
	slices.Reverse(out)
	return out
}
