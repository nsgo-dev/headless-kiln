package sceneboids

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Each smoothing pass is smoothPairs rounds of Taubin's "A Signal Processing Approach to Fair Surface Design" (1995), which alternates a step of smoothIn towards the neighbours' mean with one of smoothOut away from it: ripples shorter than about ten edges fade and the liquid's shape and volume stay. No vertex moves further than smoothReach cells in all.
const (
	smoothPairs = 20
	smoothIn    = 0.63
	smoothOut   = -0.67
	smoothReach = 0.5
)

// smoothSurface takes the ripples the particles leave out of m in passes passes and gives it its normals. Vertices on a wall of the box lo..hi stay on it, the water's edge there follows the surface rather than the wall, and every separate drop gets its volume back.
func smoothSurface(m *render3d.Mesh, lo, hi [3]float64, cell float64, passes int) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	rest := make([][3]float64, n)
	wall := make([]uint8, n)
	for i, p := range m.Positions {
		rest[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		for c := range 3 {
			if rest[i][c] < lo[c]+1e-3*cell || rest[i][c] > hi[c]-1e-3*cell {
				wall[i] |= 1 << c
			}
		}
	}
	// next lists each vertex's neighbours, one per triangle around it, which names each once on a closed surface.
	start := make([]int32, n+1)
	for _, v := range m.Indices {
		start[v+1]++
	}
	for i := range n {
		start[i+1] += start[i]
	}
	fill := append([]int32(nil), start...)
	next := make([]int32, len(m.Indices))
	for t := 0; t+2 < len(m.Indices); t += 3 {
		for e := range 3 {
			v := m.Indices[t+e]
			next[fill[v]] = int32(m.Indices[t+(e+1)%3])
			fill[v]++
		}
	}
	// edge marks the vertices on a wall where the free surface meets it.
	edge := make([]bool, n)
	for i := range n {
		for _, j := range next[start[i]:start[i+1]] {
			edge[i] = edge[i] || wall[i]&^wall[j] != 0
		}
	}
	pos := append([][3]float64(nil), rest...)
	out := make([][3]float64, n)
	step := func(by float64) {
		parallelSlabs(n, func(a, b int) {
			for i := a; i < b; i++ {
				p := pos[i]
				var sum [3]float64
				cnt := 0.0
				for _, j := range next[start[i]:start[i+1]] {
					if edge[i] && wall[i] != 0 && !edge[j] && wall[j] != 0 {
						continue
					}
					cnt++
					for c := range 3 {
						sum[c] += pos[j][c]
					}
				}
				if cnt == 0 {
					out[i] = p
					continue
				}
				for c := range 3 {
					if wall[i]>>c&1 == 0 {
						p[c] = min(max(p[c]+by*(sum[c]/cnt-p[c]), lo[c]), hi[c])
					}
				}
				var d2 float64
				for c := range 3 {
					d2 += (p[c] - rest[i][c]) * (p[c] - rest[i][c])
				}
				if far := smoothReach * cell; d2 > far*far {
					s := far / math.Sqrt(d2)
					for c := range 3 {
						p[c] = rest[i][c] + s*(p[c]-rest[i][c])
					}
				}
				out[i] = p
			}
		})
		pos, out = out, pos
	}
	for range passes * smoothPairs {
		step(smoothIn)
		step(smoothOut)
	}
	if passes > 0 {
		keepVolumes(m.Indices, rest, pos, wall)
	}
	normals := make([][3]float64, n)
	for t := 0; t+2 < len(m.Indices); t += 3 {
		a, b, c := m.Indices[t], m.Indices[t+1], m.Indices[t+2]
		nrm := triCross(pos[a], pos[b], pos[c])
		for _, v := range [3]uint32{a, b, c} {
			for x := range 3 {
				normals[v][x] += nrm[x]
			}
		}
	}
	for i, p := range pos {
		m.Positions[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
		if l := math.Sqrt(normals[i][0]*normals[i][0] + normals[i][1]*normals[i][1] + normals[i][2]*normals[i][2]); l > 0 && i < len(m.Normals) {
			m.Normals[i] = math3d.Vec3{X: float32(normals[i][0] / l), Y: float32(normals[i][1] / l), Z: float32(normals[i][2] / l)}
		}
	}
}

func triCross(a, b, c [3]float64) [3]float64 {
	u, v := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}, [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	return [3]float64{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
}

// keepVolumes scales each connected piece of the surface in pos that touches no wall about its middle to the volume it has in rest.
func keepVolumes(indices []uint32, rest, pos [][3]float64, wall []uint8) {
	root := make([]int32, len(pos))
	for i := range root {
		root[i] = int32(i)
	}
	find := func(i int32) int32 {
		for root[i] != i {
			root[i] = root[root[i]]
			i = root[i]
		}
		return i
	}
	for t := 0; t+2 < len(indices); t += 3 {
		for e := 1; e < 3; e++ {
			a, b := find(int32(indices[t])), find(int32(indices[t+e]))
			root[max(a, b)] = min(a, b)
		}
	}
	type piece struct {
		mid          [3]float64
		count        float64
		before, left float64
		held         bool
	}
	pieces := make([]piece, len(pos))
	for i := range pos {
		p := &pieces[find(int32(i))]
		for c := range 3 {
			p.mid[c] += pos[i][c]
		}
		p.count++
		p.held = p.held || wall[i] != 0
	}
	for i := range pieces {
		for c := range 3 {
			pieces[i].mid[c] /= max(pieces[i].count, 1)
		}
	}
	for t := 0; t+2 < len(indices); t += 3 {
		p := &pieces[find(int32(indices[t]))]
		vol := func(at [][3]float64) float64 {
			a := at[indices[t]]
			for c := range 3 {
				a[c] -= p.mid[c]
			}
			n := triCross(at[indices[t]], at[indices[t+1]], at[indices[t+2]])
			return a[0]*n[0] + a[1]*n[1] + a[2]*n[2]
		}
		p.before += vol(rest)
		p.left += vol(pos)
	}
	for i := range pos {
		p := &pieces[find(int32(i))]
		if p.held || p.before <= 0 || p.left <= 0.05*p.before {
			if !p.held {
				// A drop smoothed to nothing stays as it was.
				pos[i] = rest[i]
			}
			continue
		}
		s := math.Cbrt(p.before / p.left)
		for c := range 3 {
			pos[i][c] = p.mid[c] + s*(pos[i][c]-p.mid[c])
		}
	}
}
