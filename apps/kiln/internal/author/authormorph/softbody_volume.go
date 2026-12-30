package authormorph

import (
	"math"
	"slices"
)

// softBodyVolumeStep is the largest share of its rest volume a body regains in one solver step, so that one crushed flat swells back rather than bursting.
const softBodyVolumeStep = 0.1

// softBodyVolume keeps one closed piece of a mesh at its volume: jelly is nearly incompressible, while springs along its skin alone fold up under its own weight.
type softBodyVolume struct {
	tris  [][3]int
	rest  float64 // signed, negative when the triangles wind inward
	parts []int
	grads [][3]float64 // by particle, zero between solves
	// size is the piece's largest extent at rest, and thickness its volume over half its surface: that of a slab.
	size, thickness float64
}

// softBodyVolumes returns the closed pieces of the mesh, joined by shared particles, that enclose a volume at rest.
func softBodyVolumes(rest [][3]float64, tris [][3]int) []*softBodyVolume {
	root := make([]int, len(rest))
	for i := range root {
		root[i] = i
	}
	find := func(i int) int {
		for root[i] != i {
			root[i] = root[root[i]]
			i = root[i]
		}
		return i
	}
	// The two triangles at each edge, by index plus one, negative where the triangle runs from the edge's higher particle to its lower one.
	edges := make(map[[2]int][2]int, len(tris)*3/2)
	open := map[int]bool{}
	for ti, t := range tris {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			root[find(a)] = find(b)
			run := ti + 1
			if a > b {
				a, b, run = b, a, -run
			}
			e := edges[[2]int{a, b}]
			switch {
			case e[0] == 0:
				e[0] = run
			case e[1] == 0:
				e[1] = run
			default:
				open[a] = true
			}
			edges[[2]int{a, b}] = e
		}
	}
	for e, at := range edges {
		if at[1] == 0 {
			open[e[0]] = true
		}
	}
	for i := range len(rest) {
		if open[i] {
			open[find(i)] = true
		}
	}
	tris = windAlike(tris, edges)
	at := map[int]*softBodyVolume{}
	var out []*softBodyVolume
	grads := make([][3]float64, len(rest))
	for _, t := range tris {
		r := find(t[0])
		if open[r] {
			continue
		}
		v := at[r]
		if v == nil {
			v = &softBodyVolume{grads: grads}
			at[r] = v
			out = append(out, v)
		}
		v.tris = append(v.tris, t)
	}
	kept := out[:0]
	for _, v := range out {
		lo, hi := rest[v.tris[0][0]], rest[v.tris[0][0]]
		seen := map[int]bool{}
		for _, t := range v.tris {
			for _, i := range t {
				if seen[i] {
					continue
				}
				seen[i] = true
				v.parts = append(v.parts, i)
				for c := range 3 {
					lo[c], hi[c] = min(lo[c], rest[i][c]), max(hi[c], rest[i][c])
				}
			}
		}
		v.rest = v.volume(rest)
		v.size = max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
		area := 0.0
		for _, t := range v.tris {
			a, b, c := rest[t[0]], rest[t[1]], rest[t[2]]
			n := cross3([3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}, [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]})
			area += math.Sqrt(dot3(n, n)) / 2
		}
		v.thickness = 2 * math.Abs(v.rest) / area
		if size := dist3(lo, hi); math.Abs(v.rest) > 1e-6*size*size*size {
			kept = append(kept, v)
		}
	}
	return kept
}

// windAlike returns tris with each connected piece's wound the way its first is, since some files mix the two and a volume summed over them would mean nothing. edges is as softBodyVolumes has it.
func windAlike(tris [][3]int, edges map[[2]int][2]int) [][3]int {
	out := slices.Clone(tris)
	turned := make([]int8, len(tris)) // 1 as it is, -1 turned over
	var queue []int
	for first := range tris {
		if turned[first] != 0 {
			continue
		}
		turned[first] = 1
		queue = append(queue[:0], first)
		for len(queue) > 0 {
			ti := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			t := tris[ti]
			if turned[ti] < 0 {
				out[ti] = [3]int{t[0], t[2], t[1]}
			}
			for k := range 3 {
				a, b := t[k], t[(k+1)%3]
				at := edges[[2]int{min(a, b), max(a, b)}]
				if at[0] == 0 || at[1] == 0 {
					continue
				}
				other, same := at[0], (at[0] > 0) == (at[1] > 0)
				if max(other, -other) == ti+1 {
					other = at[1]
				}
				if o := max(other, -other) - 1; turned[o] == 0 {
					turned[o] = turned[ti]
					if same {
						turned[o] = -turned[ti]
					}
					queue = append(queue, o)
				}
			}
		}
	}
	return out
}

// volume sums the signed tetrahedra from one of the piece's particles to its triangles.
func (v *softBodyVolume) volume(pos [][3]float64) float64 {
	o := pos[v.parts[0]]
	six := 0.0
	for _, t := range v.tris {
		a, b, c := pos[t[0]], pos[t[1]], pos[t[2]]
		for k := range 3 {
			a[k] -= o[k]
			b[k] -= o[k]
			c[k] -= o[k]
		}
		six += a[0]*(b[1]*c[2]-b[2]*c[1]) + a[1]*(b[2]*c[0]-b[0]*c[2]) + a[2]*(b[0]*c[1]-b[1]*c[0])
	}
	return six / 6
}

// project moves the piece's free particles along the gradient of its volume back to its volume at rest (Müller et al., "Position Based Dynamics", 2007).
func (v *softBodyVolume) project(pos [][3]float64, invMass []float64) {
	limit := softBodyVolumeStep * math.Abs(v.rest)
	diff := min(max(v.rest-v.volume(pos), -limit), limit)
	for _, t := range v.tris {
		a, b, c := pos[t[0]], pos[t[1]], pos[t[2]]
		u := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
		w := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
		n := [3]float64{(u[1]*w[2] - u[2]*w[1]) / 6, (u[2]*w[0] - u[0]*w[2]) / 6, (u[0]*w[1] - u[1]*w[0]) / 6}
		for _, i := range t {
			for k := range 3 {
				v.grads[i][k] += n[k]
			}
		}
	}
	sum := 0.0
	for _, i := range v.parts {
		g := &v.grads[i]
		sum += invMass[i] * (g[0]*g[0] + g[1]*g[1] + g[2]*g[2])
	}
	for _, i := range v.parts {
		if sum > 1e-24 {
			for k := range 3 {
				pos[i][k] += v.grads[i][k] * invMass[i] * diff / sum
			}
		}
		v.grads[i] = [3]float64{}
	}
}
