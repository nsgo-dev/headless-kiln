package furcoat

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

const (
	// pokes is how far the skin may stand out of the coarse mesh under the shells, as a share of the fur's length, before the mesh gets another vertex there: on an ear, whose fur is too short to hide it, it would show as a bald patch. Long fur hides more, pokesDeep.
	pokes     = 0.04
	pokesDeep = 0.12
	// refineRounds is how often refine looks again, and refineShare the most triangles it adds at first as a share of those there were.
	refineRounds = 8
	refineShare  = 0.45
	// thinPart is the thickness, as a share of the fur's length, below which a part is a thin one, such as an ear, whose outline a few long edges would break into corners: thinEdge is the longest edge the mesh may have there as a share of that thickness, and thinLeast the shortest it has to have as a share of the fur's length.
	thinPart  = 1.3
	thinEdge  = 1.0
	thinLeast = 0.4
	// bend is the most the surface of a thin part may turn over a triangle, in radians, before the mesh gets another corner there.
	bend = 0.8
	// lineEdge is the longest edge the mesh may have at a painted line, as a share of the fur's length.
	lineEdge = 0.6
)

// refine splits the triangles of m, a simplified copy of the furry surface, where the skin stands out of them, and lays the new vertices on the skin. It adds at most room triangles and returns how many.
func (s *source) refine(m *render3d.Mesh, length float64, room int) int {
	was := len(m.Indices) / 3
	stands, lined := make([]stand, len(s.tris)), make([]int32, len(s.tris))
	for range refineRounds {
		tris := len(m.Indices) / 3
		flat, outs := make([][3][3]float64, tris), make([][3]float64, tris)
		for t := range flat {
			for k, i := range m.Indices[3*t : 3*t+3] {
				flat[t][k] = array(m.Positions[i])
			}
			outs[t] = unit(cross(sub(flat[t][1], flat[t][0]), sub(flat[t][2], flat[t][0])))
		}
		mesh := scenecore8.NewSurfaceBVH(flat)
		// out is the worst fault of each triangle, 1 being as much of it as it may have.
		out := make([]float64, tris)
		thin := s.thinness(m, flat, outs, length)
		s.standing(mesh, outs, length, stands)
		for i := range stands {
			for k, ti := range stands[i].tri {
				if ti >= 0 {
					v, most := m.Indices[3*ti:3*ti+3], pokes
					if max(thin[v[0]], thin[v[1]], thin[v[2]]) >= thinPart*length {
						most = pokesDeep
					}
					out[ti] = max(out[ti], stands[i].by[k]/(most*length))
				}
			}
		}
		scenesculpt.ParallelChunks(len(s.tris), func(lo, hi int) {
			for ti := lo; ti < hi; ti++ {
				t := s.tris[ti]
				cv := s.covers[t.part]
				lined[ti] = -1
				if s.edge(t) || max(cv[t.v[0]].Line, cv[t.v[1]].Line, cv[t.v[2]].Line) < lineNear {
					continue
				}
				w := &s.world[ti]
				n := unit(cross(sub(w[1], w[0]), sub(w[2], w[0])))
				lined[ti], _ = mesh.ClosestWithin(scale(add(add(w[0], w[1]), w[2]), 1.0/3), func(f int32) bool { return dot(n, outs[f]) > 0 }, length)
			}
		})
		// The fur can only leave a painted line clear where the mesh has corners near it.
		for _, f := range lined {
			if f < 0 {
				continue
			}
			for k := range 3 {
				out[f] = max(out[f], norm(sub(flat[f][(k+1)%3], flat[f][k]))/(lineEdge*length))
			}
		}
		s.thinOut(m, flat, thin, length, out)
		var bad []int
		for t, e := range out {
			if e > 1 {
				bad = append(bad, t)
			}
		}
		// The worst come first, for the room may end before they do.
		slices.SortStableFunc(bad, func(a, b int) int { return cmp.Compare(out[b], out[a]) })
		at, _ := edgeTris(m.Indices)
		touched := make([]bool, tris)
		split := false
		for _, t := range bad {
			if touched[t] || room <= 0 {
				continue
			}
			// The longest edge goes, unless the triangle beside it has just been split.
			v := [3]uint32(m.Indices[3*t : 3*t+3])
			long := 0
			for k := range 3 {
				if norm(sub(flat[t][(k+1)%3], flat[t][k])) > norm(sub(flat[t][(long+1)%3], flat[t][long])) {
					long = k
				}
			}
			a, b := v[long], v[(long+1)%3]
			beside := at[[2]uint32{min(a, b), max(a, b)}]
			if len(beside) > 2 || slices.ContainsFunc(beside, func(o int) bool { return touched[o] }) {
				continue
			}
			mid, way := scale(add(flat[t][long], flat[t][(long+1)%3]), 0.5), [3]float64{}
			for _, o := range beside {
				way = add(way, outs[o])
			}
			ti, _ := s.furry.Closest(mid, func(f int32) bool {
				w := &s.world[f]
				return dot(cross(sub(w[1], w[0]), sub(w[2], w[0])), way) > 0
			})
			if ti < 0 {
				continue
			}
			p := s.onto(ti, mid)
			if norm(sub(p, mid)) > norm(sub(flat[t][long], flat[t][(long+1)%3])) {
				continue
			}
			i := uint32(len(m.Positions))
			m.Positions = append(m.Positions, vec3(p))
			for _, o := range beside {
				touched[o] = true
				half := [3]uint32(m.Indices[3*o : 3*o+3])
				for k := range 3 {
					switch m.Indices[3*o+k] {
					case a:
						m.Indices[3*o+k] = i
					case b:
						half[k] = i
					}
				}
				m.Indices = append(m.Indices, half[:]...)
				room--
			}
			split = true
		}
		if !split {
			break
		}
	}
	return len(m.Indices)/3 - was
}

// thinness is how thick the part under each corner of m is, at most thinPart lengths but infinite beside no fur, flat being the corners of its triangles and outs their ways out.
func (s *source) thinness(m *render3d.Mesh, flat [][3][3]float64, outs [][3]float64, length float64) []float64 {
	thin := make([]float64, len(m.Positions))
	for i := range thin {
		thin[i] = math.Inf(1)
	}
	thick := make([]float64, len(flat))
	scenesculpt.Parallel(len(flat), func(t int) {
		thick[t] = math.Inf(1)
		mid := scale(add(add(flat[t][0], flat[t][1]), flat[t][2]), 1.0/3)
		ti, _ := s.furry.ClosestWithin(mid, func(f int32) bool {
			w := &s.world[f]
			return dot(cross(sub(w[1], w[0]), sub(w[2], w[0])), outs[t]) > 0
		}, length)
		if ti >= 0 {
			thick[t] = s.thickness(s.onto(ti, mid), outs[t], thinPart*length)
		}
	})
	// Seen along its normal the rim of an ear is as thick as the ear is wide, so a corner is as thin as the thinnest triangle at it.
	for c, i := range m.Indices {
		thin[i] = min(thin[i], thick[c/3])
	}
	return thin
}

// thinOut raises out, as refine keeps it, for the triangles of m, whose corners are in flat, that are too long for the thin part they are on or go round its rim; thin is what thinness says of the corners.
func (s *source) thinOut(m *render3d.Mesh, flat [][3][3]float64, thin []float64, length float64, out []float64) {
	faces := make([][3]float64, len(m.Positions))
	scenesculpt.Parallel(len(m.Positions), func(i int) {
		if thin[i] >= thinPart*length {
			return
		}
		ti, bc, _ := s.nearest(array(m.Positions[i]))
		for k, v := range s.tris[ti].v {
			faces[i] = add(faces[i], scale(s.normals[s.tris[ti].part][v], bc[k]))
		}
		faces[i] = unit(faces[i])
	})
	for t := range flat {
		a, b, c := m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
		long := max(norm(sub(flat[t][1], flat[t][0])), norm(sub(flat[t][2], flat[t][1])), norm(sub(flat[t][0], flat[t][2])))
		if max(thin[a], thin[b], thin[c]) >= thinPart*length || long <= thinLeast*length {
			continue
		}
		turn := math.Acos(min(max(min(dot(faces[a], faces[b]), dot(faces[b], faces[c]), dot(faces[c], faces[a])), -1), 1))
		// Its outline shows more than anything the fur hides, so a thin part comes first.
		if over := max(turn/bend, long/max(thinEdge*min(thin[a], thin[b], thin[c]), thinLeast*length)); over > 1 {
			out[t] = max(out[t], 2*over)
		}
	}
}
