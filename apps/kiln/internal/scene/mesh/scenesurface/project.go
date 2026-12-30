package scenesurface

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
)

type vec = [3]float64

func dot(a, b vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func sub(a, b vec) vec { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func cross(a, b vec) vec {
	return vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func unit(a vec) vec {
	l := math.Sqrt(dot(a, a))
	if l < 1e-12 {
		return vec{}
	}
	return vec{a[0] / l, a[1] / l, a[2] / l}
}

// shell is one connected piece of a mesh with the axes its surface is laid along: axes[2] is its longest, along which wood grows.
type shell struct {
	axes [3]vec
	size vec
	// offset shifts the shell's place on the tile, so that no two boards of one chair show the same grain.
	offset [2]float64
}

// corners returns the world position of every triangle corner of m and the shell each triangle belongs to.
func corners(m render3d.Mesh, world math3d.Mat4) (pos []vec, tri []int, shells int) {
	index := func(i int) int { return i }
	n := len(m.Positions) / 3
	if len(m.Indices) >= 3 {
		index = func(i int) int { return int(m.Indices[i]) }
		n = len(m.Indices) / 3
	}
	// Vertices split for their normals or UVs still belong together, so shells join by position.
	parent := make([]int, 0, len(m.Positions))
	at := map[math3d.Vec3]int{}
	id := make([]int, len(m.Positions))
	for v, p := range m.Positions {
		k, ok := at[p]
		if !ok {
			k = len(parent)
			at[p] = k
			parent = append(parent, k)
		}
		id[v] = k
	}
	find := func(a int) int {
		for parent[a] != a {
			parent[a] = parent[parent[a]]
			a = parent[a]
		}
		return a
	}
	pos = make([]vec, n*3)
	for t := range n {
		r := find(id[index(t*3)])
		for k := range 3 {
			v := index(t*3 + k)
			q := world.TransformPoint(m.Positions[v])
			pos[t*3+k] = vec{float64(q.X), float64(q.Y), float64(q.Z)}
			if k > 0 {
				if s := find(id[v]); s != r {
					parent[s] = r
				}
			}
		}
	}
	tri = make([]int, n)
	number := map[int]int{}
	for t := range n {
		r := find(id[index(t*3)])
		s, ok := number[r]
		if !ok {
			s = len(number)
			number[r] = s
		}
		tri[t] = s
	}
	return pos, tri, len(number)
}

// layOut finds each shell's axes: the directions its surface faces most, since a board is flat along them however it is turned, else the world's.
func layOut(pos []vec, tri []int, n int, seed uint64) []shell {
	out := make([]shell, n)
	lo, hi := make([]vec, n), make([]vec, n)
	first, second := make([]vec, n), make([]vec, n)
	best := make([]float64, n)
	for t, s := range tri {
		c := cross(sub(pos[t*3+1], pos[t*3]), sub(pos[t*3+2], pos[t*3]))
		if a := dot(c, c); a > best[s]*1.0001 {
			best[s], first[s] = a, unit(c)
		}
	}
	clear(best)
	for t, s := range tri {
		c := cross(sub(pos[t*3+1], pos[t*3]), sub(pos[t*3+2], pos[t*3]))
		if math.Abs(dot(unit(c), first[s])) > 0.1 {
			continue
		}
		if a := dot(c, c); a > best[s]*1.0001 {
			best[s], second[s] = a, unit(c)
		}
	}
	for s := range out {
		a, b := first[s], second[s]
		if b == (vec{}) {
			b = vec{0, 1, 0}
			if math.Abs(a[1]) > 0.7 {
				b = vec{1, 0, 0}
			}
		}
		b = unit(sub(b, vec{a[0] * dot(a, b), a[1] * dot(a, b), a[2] * dot(a, b)}))
		out[s].axes = [3]vec{a, b, cross(a, b)}
		lo[s] = vec{math.Inf(1), math.Inf(1), math.Inf(1)}
		hi[s] = vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	}
	for i, p := range pos {
		s := tri[i/3]
		for k, a := range out[s].axes {
			d := dot(p, a)
			lo[s][k], hi[s][k] = min(lo[s][k], d), max(hi[s][k], d)
		}
	}
	for s := range out {
		o := &out[s]
		o.size = sub(hi[s], lo[s])
		// The longest axis goes last; the others keep their order.
		l := 2
		for k := range 2 {
			if o.size[k] > o.size[l]*1.001 {
				l = k
			}
		}
		o.axes[l], o.axes[2] = o.axes[2], o.axes[l]
		o.size[l], o.size[2] = o.size[2], o.size[l]
		h := (seed + uint64(s) + 1) * 0x9e3779b97f4a7c15
		h ^= h >> 31
		h *= 0xbf58476d1ce4e5b9
		o.offset = [2]float64{float64(h>>40) / (1 << 24), float64(h>>16&0xffffff) / (1 << 24)}
	}
	return out
}

// project lays each shell of m on a tile of repeat metres from the side its triangles face most, V running along the shell's longest axis.
func project(pos []vec, tri []int, shells []shell, repeat float64) lightbake.UnwrapResult {
	uv := make([]math3d.Vec2, len(pos))
	for t, s := range tri {
		o := &shells[s]
		n := cross(sub(pos[t*3+1], pos[t*3]), sub(pos[t*3+2], pos[t*3]))
		side, most := 0, -1.0
		for k, a := range o.axes {
			if d := math.Abs(dot(n, a)); d > most*1.0001 {
				side, most = k, d
			}
		}
		// Across and along the grain; an end shows the cut across both.
		u, v := o.axes[1-side%2], o.axes[2]
		if side == 2 {
			u, v = o.axes[0], o.axes[1]
		}
		if dot(cross(u, v), n) > 0 {
			u = vec{-u[0], -u[1], -u[2]}
		}
		for k := range 3 {
			p := pos[t*3+k]
			uv[t*3+k] = math3d.Vec2{X: float32(dot(p, u)/repeat + o.offset[0]), Y: float32(dot(p, v)/repeat + o.offset[1])}
		}
	}
	return lightbake.UnwrapResult{UV2: uv, PerCorner: true}
}
