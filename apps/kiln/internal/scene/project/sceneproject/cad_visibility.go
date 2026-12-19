package sceneproject

import (
	"cmp"
	"context"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// A face has three edge probes in winding order and a fourth at its centroid.
type visibilityProbe struct {
	pos, normal     math3d.Vec3
	value, priority float32
}

type visibilitySplit struct {
	probes   []int
	priority float32
	cost     int
}

// refineCADVisibility only inserts points in the original planes, so every pass can trace the original BVH. Work is bounded even if the requested cap is much higher than the source count.
func refineCADVisibility(ctx context.Context, m *render3d.Mesh, bvh *sceneassembly.BakeBVH, values []float32, reach, eps float64, limit int) ([]float32, error) {
	// Separate indexed UV/normal corners can represent a single geometric edge. Schedule the split once across all its incident faces.
	const passes = 6
	for pass := 0; pass < passes && len(m.Indices)/3 < limit; pass++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		count := len(m.Indices) / 3
		probes := make([]visibilityProbe, 4*count)
		err := scenesculpt.ParallelChunksCtx(ctx, count, func(lo, hi int) {
			for f := lo; f < hi; f++ {
				tri := m.Indices[3*f : 3*f+3]
				a, b, c := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
				area := b.Sub(a).Cross(c.Sub(a)).Len()
				if area == 0 {
					continue
				}
				for k := range 4 {
					i, j := tri[k%3], tri[(k+1)%3]
					p := &probes[4*f+k]
					p.pos = m.Positions[i].Add(m.Positions[j])
					p.normal = m.Normals[i].Add(m.Normals[j])
					linear := values[i] + values[j]
					weight := float32(.5)
					if k == 3 {
						p.pos = p.pos.Add(c)
						p.normal = p.normal.Add(m.Normals[tri[2]])
						linear += values[tri[2]]
						weight = 1.0 / 3
					}
					p.pos = p.pos.Scale(weight)
					p.normal = p.normal.Norm()
					n := scenecore3.V64(p.normal)
					p.value = float32(sceneassembly.TraceHitAO(bvh, scenecore3.V64(p.pos), n, n, reach, eps, delightAORays, 4*f+k, pass, 0))
					// Favor large visible differences, ignoring variation of only a few rays between neighbouring samples.
					residual := float32(math.Abs(float64(p.value - linear*weight)))
					if residual > .09 {
						p.priority = area * residual
					}
				}
			}
		})
		if err != nil {
			return nil, err
		}

		ids := make(map[math3d.Vec3]int, len(m.Positions))
		vertex := make([]int, len(m.Positions))
		for i, pos := range m.Positions {
			if _, ok := ids[pos]; !ok {
				ids[pos] = len(ids)
			}
			vertex[i] = ids[pos]
		}
		edges := make(map[scenecore3.TopoEdge]int)
		splits := make([]visibilitySplit, 0, count*2)
		for f := range count {
			tri := m.Indices[3*f : 3*f+3]
			for k, i := range tri {
				j := tri[(k+1)%3]
				key := scenecore5.MakeTopoEdge(vertex[i], vertex[j])
				idx, ok := edges[key]
				if !ok {
					idx = len(splits)
					edges[key] = idx
					splits = append(splits, visibilitySplit{})
				}
				s := &splits[idx]
				q := 4*f + k
				s.probes = append(s.probes, q)
				s.cost++
				s.priority = max(s.priority, probes[q].priority)
			}
			if q := 4*f + 3; probes[q].priority > 0 {
				splits = append(splits, visibilitySplit{[]int{q}, probes[q].priority, 2})
			}
		}
		// Stable input order breaks ties. A face takes at most one split per pass, so an edge never leaves a T junction across a chart seam.
		slices.SortStableFunc(splits, func(a, b visibilitySplit) int { return cmp.Compare(b.priority, a.priority) })
		chosen := make([]int, count)
		added := 0
		for _, s := range splits {
			if s.priority == 0 {
				break
			}
			if count+added+s.cost > limit {
				continue
			}
			free := true
			for _, q := range s.probes {
				p := probes[q]
				tri := m.Indices[3*(q/4) : 3*(q/4)+3]
				if chosen[q/4] != 0 || p.normal.LenSq() < .5 || p.pos == m.Positions[tri[0]] || p.pos == m.Positions[tri[1]] || p.pos == m.Positions[tri[2]] {
					free = false
					break
				}
			}
			if !free {
				continue
			}
			for _, q := range s.probes {
				chosen[q/4] = q%4 + 1
			}
			added += s.cost
		}
		if added == 0 {
			break
		}
		indices := make([]uint32, 0, 3*(count+added))
		midpoints := make(map[scenecore3.TopoEdge]uint32)
		for f, selection := range chosen {
			t := m.Indices[3*f : 3*f+3]
			if selection == 0 {
				indices = append(indices, t...)
				continue
			}
			k := selection - 1
			a, b, c := t[k%3], t[(k+1)%3], t[(k+2)%3]
			key := scenecore5.MakeTopoEdge(int(a), int(b))
			v, shared := midpoints[key]
			if !shared || k == 3 {
				p := probes[4*f+k]
				v = uint32(len(m.Positions))
				m.Positions = append(m.Positions, p.pos)
				m.Normals = append(m.Normals, p.normal)
				blendUV := func(uvs []math3d.Vec2) math3d.Vec2 {
					sum := uvs[a].Add(uvs[b])
					if k == 3 {
						return sum.Add(uvs[c]).Scale(1.0 / 3)
					}
					return sum.Scale(.5)
				}
				m.UVs = append(m.UVs, blendUV(m.UVs))
				if len(m.UV2s) > 0 {
					m.UV2s = append(m.UV2s, blendUV(m.UV2s))
				}
				values = append(values, p.value)
				if k != 3 {
					midpoints[key] = v
				}
			}
			indices = append(indices, a, v, c, v, b, c)
			if k == 3 {
				indices = append(indices, a, b, v)
			}
		}
		m.Indices = indices
	}
	return values, nil
}
