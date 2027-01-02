package scenesurface

import (
	"math"
	"slices"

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
	// mid is its middle along the axes.
	mid vec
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
	pos = make([]vec, n*3)
	for c := range pos {
		q := world.TransformPoint(m.Positions[index(c)])
		pos[c] = vec{float64(q.X), float64(q.Y), float64(q.Z)}
	}
	tri, shells = pieces(pos)
	return pos, tri, shells
}

// pieces tells the triangles whose corners are pos apart by which connected piece they belong to. Vertices split for their normals or UVs still belong together, so triangles join by position.
func pieces(pos []vec) (tri []int, n int) {
	var parent []int
	at := map[vec]int{}
	id := make([]int, len(pos))
	for c, p := range pos {
		k, ok := at[p]
		if !ok {
			k = len(parent)
			at[p] = k
			parent = append(parent, k)
		}
		id[c] = k
	}
	find := func(a int) int {
		for parent[a] != a {
			parent[a] = parent[parent[a]]
			a = parent[a]
		}
		return a
	}
	for t := 0; t < len(pos); t += 3 {
		r := find(id[t])
		for k := 1; k < 3; k++ {
			if s := find(id[t+k]); s != r {
				parent[s] = r
			}
		}
	}
	tri = make([]int, len(pos)/3)
	number := map[int]int{}
	for t := range tri {
		r := find(id[t*3])
		s, ok := number[r]
		if !ok {
			s = len(number)
			number[r] = s
		}
		tri[t] = s
	}
	return tri, len(number)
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
		for k := range 3 {
			o.mid[k] = (lo[s][k] + hi[s][k]) / 2
		}
		// The longest axis goes last; the others keep their order.
		l := 2
		for k := range 2 {
			if o.size[k] > o.size[l]*1.001 {
				l = k
			}
		}
		o.axes[l], o.axes[2] = o.axes[2], o.axes[l]
		o.size[l], o.size[2] = o.size[2], o.size[l]
		o.mid[l], o.mid[2] = o.mid[2], o.mid[l]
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
	for t, n := range facings(pos) {
		o := &shells[tri[t]]
		u, v := o.side(n)
		for k := range 3 {
			p := pos[t*3+k]
			uv[t*3+k] = math3d.Vec2{X: float32(dot(p, u)/repeat + o.offset[0]), Y: float32(dot(p, v)/repeat + o.offset[1])}
		}
	}
	return lightbake.UnwrapResult{UV2: uv, PerCorner: true}
}

// side returns the world directions along which a tile's U and V run over a face of the normal n, which need not be of length 1: V along the shell's longest axis, and across both of the others on its ends. A face about halfway between two sides goes to the first, so that the uneven triangles of a round post do not switch back and forth along its corner.
func (o *shell) side(n vec) (u, v vec) {
	side, most := 0, -1.0
	for k, a := range o.axes {
		if d := math.Abs(dot(n, a)); d > most*1.15 {
			side, most = k, d
		}
	}
	u, v = o.axes[1-side%2], o.axes[2]
	if side == 2 {
		u, v = o.axes[0], o.axes[1]
	}
	if dot(cross(u, v), n) > 0 {
		u = vec{-u[0], -u[1], -u[2]}
	}
	return u, v
}

// broad reports whether the shell is too wide to be one board.
func (o *shell) broad() bool { return max(o.size[0], o.size[1]) > broadWood }

// facings returns the normal each triangle of pos is laid on a tile by: its own together with that of the neighbour across its longest edge where the two are nearly one face, so that both halves of a slightly bent quad, as a tapered barrel has, lie on the same side of the tile.
func facings(pos []vec) []vec {
	n := len(pos) / 3
	own := make([]vec, n)
	longest := make([][2]vec, n)
	across := map[[2]vec][2]int{} // the triangles whose longest edge it is, counted from 1
	for t := range n {
		c := pos[3*t : 3*t+3]
		own[t] = cross(sub(c[1], c[0]), sub(c[2], c[0]))
		most := -1.0
		for k := range 3 {
			a, b := c[k], c[(k+1)%3]
			if slices.Compare(a[:], b[:]) > 0 {
				a, b = b, a
			}
			if d := length(sub(b, a)); d > most {
				most, longest[t] = d, [2]vec{a, b}
			}
		}
		if e := across[longest[t]]; e[0] == 0 {
			across[longest[t]] = [2]int{t + 1}
		} else if e[1] == 0 {
			across[longest[t]] = [2]int{e[0], t + 1}
		}
	}
	out := slices.Clone(own)
	for _, e := range across {
		if e[1] == 0 {
			continue
		}
		a, b := own[e[0]-1], own[e[1]-1]
		if dot(unit(a), unit(b)) > 0.94 {
			sum := vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
			out[e[0]-1], out[e[1]-1] = sum, sum
		}
	}
	return out
}
