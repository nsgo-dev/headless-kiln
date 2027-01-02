package furcoat

import (
	"cmp"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

const (
	// pokes is how far the skin may stand out of the coarse mesh under the shells, as a share of the fur's length, before the mesh gets another vertex there: on an ear, whose fur is too short to hide it, it would show as a bald patch.
	pokes = 0.04
	// refineRounds is how often refine looks again, and refineShare the most triangles it adds as a share of those there were.
	refineRounds = 6
	refineShare  = 0.25
)

// refine splits the triangles of m, a simplified copy of the furry surface, where the skin stands out of them, and lays the new vertices on the skin. It returns how many triangles it added.
func (s *source) refine(m *render3d.Mesh, length float64) int {
	was := len(m.Indices) / 3
	room := int(refineShare * float64(was))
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
		out := make([]float64, tris)
		look := func(q, n [3]float64) {
			ti, _ := mesh.ClosestWithin(q, func(t int32) bool { return dot(n, outs[t]) > 0 }, length)
			if ti >= 0 {
				out[ti] = max(out[ti], dot(sub(q, flat[ti][0]), outs[ti]))
			}
		}
		for ti, t := range s.tris {
			if s.edge(t) {
				continue
			}
			w := &s.world[ti]
			var mid [3]float64
			for k, v := range t.v {
				look(w[k], s.normals[t.part][v])
				mid = add(mid, scale(w[k], 1.0/3))
			}
			look(mid, unit(cross(sub(w[1], w[0]), sub(w[2], w[0]))))
		}
		var bad []int
		for t, e := range out {
			if e > pokes*length {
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
