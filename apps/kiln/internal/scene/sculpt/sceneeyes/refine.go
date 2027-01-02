package sceneeyes

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// FoldTriangles is about how many triangles of a budget each painted eye that closes takes.
const FoldTriangles = 600

// Refine splits the edges of m that are too long for the painted eyes on it to close, and gives the new vertices the surface tags of tags, which it has none of when empty. folds is how long an edge may be at a point of a surface that wears the drawing of such an eye. A new vertex lies on the edge it splits, with a normal between its ends', so the surface looks as it did. With most above 0 the edges are let longer until the mesh has no more than that many triangles. It reports how many vertices it added.
func Refine(m *render3d.Mesh, tags *[]math3d.Vec4, most int, folds func(tag int32, p [3]float64) (edge float64, ok bool)) int {
	for try, longer := 0, 1.0; ; try, longer = try+1, longer*1.2 {
		mesh, worn := *m, *tags
		added := refine(&mesh, &worn, func(tag int32, p [3]float64) (float64, bool) {
			edge, ok := folds(tag, p)
			return longer * edge, ok
		})
		if most <= 0 || len(mesh.Indices) <= 3*most || try == 12 {
			*m, *tags = mesh, worn
			return added
		}
	}
}

// refine is Refine without a limit. It leaves the slices m and tags came with as they are.
func refine(m *render3d.Mesh, tags *[]math3d.Vec4, folds func(tag int32, p [3]float64) (edge float64, ok bool)) int {
	n := len(m.Positions)
	if len(m.UVs) > 0 || len(m.Normals) != 0 && len(m.Normals) != n || len(*tags) != 0 && len(*tags) != n {
		return 0
	}
	tagOf := func(v uint32) int32 {
		if len(*tags) == 0 {
			return 0
		}
		return int32((*tags)[v].X)
	}
	at := func(p math3d.Vec3) [3]float64 { return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)} }
	long := func(a, b uint32) bool {
		p, q := m.Positions[a], m.Positions[b]
		tag, far := tagOf(a), float64(p.Sub(q).Len())
		for _, x := range [3]math3d.Vec3{p, q, p.Add(q).Scale(.5)} {
			if edge, ok := folds(tag, at(x)); ok && far > edge {
				return true
			}
		}
		return false
	}
	// The mesh may be kept and used again as it was.
	own := false
	for range 6 {
		mid := map[[2]uint32]uint32{}
		split := func(a, b uint32) (uint32, bool) {
			key := [2]uint32{min(a, b), max(a, b)}
			v, seen := mid[key]
			if seen {
				return v, v > 0
			}
			if !long(key[0], key[1]) {
				mid[key] = 0
				return 0, false
			}
			if !own {
				own = true
				m.Positions = append([]math3d.Vec3(nil), m.Positions...)
				m.Normals = append([]math3d.Vec3(nil), m.Normals...)
				*tags = append([]math3d.Vec4(nil), *tags...)
			}
			v = uint32(len(m.Positions))
			m.Positions = append(m.Positions, m.Positions[key[0]].Add(m.Positions[key[1]]).Scale(.5))
			if len(m.Normals) > 0 {
				m.Normals = append(m.Normals, m.Normals[key[0]].Add(m.Normals[key[1]]).Norm())
			}
			if len(*tags) > 0 {
				*tags = append(*tags, (*tags)[key[0]])
			}
			mid[key] = v
			return v, true
		}
		out := make([]uint32, 0, len(m.Indices))
		cut := false
		for t := 0; t+2 < len(m.Indices); t += 3 {
			v := [3]uint32{m.Indices[t], m.Indices[t+1], m.Indices[t+2]}
			var h [3]uint32
			var on [3]bool
			count := 0
			for k := range 3 {
				if h[k], on[k] = split(v[k], v[(k+1)%3]); on[k] {
					count++
				}
			}
			cut = cut || count > 0
			switch count {
			case 0:
				out = append(out, v[0], v[1], v[2])
			case 3:
				out = append(out, v[0], h[0], h[2], h[0], v[1], h[1], h[2], h[1], v[2], h[0], h[1], h[2])
			default:
				// Turned so that edge 0 is split, and with two of them edge 2 is the whole one.
				k := 0
				for !on[k] || count == 2 && on[(k+2)%3] {
					k++
				}
				a, b, c, x, y := v[k], v[(k+1)%3], v[(k+2)%3], h[k], h[(k+1)%3]
				if count == 1 {
					out = append(out, a, x, c, x, b, c)
					continue
				}
				out = append(out, x, b, y)
				if m.Positions[a].Sub(m.Positions[y]).Len() < m.Positions[x].Sub(m.Positions[c]).Len() {
					out = append(out, a, x, y, a, y, c)
				} else {
					out = append(out, a, x, c, x, y, c)
				}
			}
		}
		if !cut {
			break
		}
		m.Indices = out
	}
	return len(m.Positions) - n
}
