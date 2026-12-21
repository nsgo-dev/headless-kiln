package meshsc

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo/core"
)

type msculptEdge struct {
	a, b int32
	l    float64
}

// splitStretched splits, longest first, every edge at the vertices in seeds (and then at the vertices the splits add) that is longer than ratio times its endpoints' input detail, until none is or the model reaches maxTris triangles. Splitting an edge at its midpoint in every triangle that holds it keeps the surface's shape and its manifoldness; the new vertex takes the midpoint of every attribute of each part it lies in, so UV seams and hard edges stay split.
func (sm *msculptMesh) splitStretched(seeds []int32, ratio float64, maxTris int) (splits int, capped bool) {
	active := seeds
	for range msculptMaxRemeshPasses {
		var cands []msculptEdge
		seen := map[[2]int32]bool{}
		for _, v := range active {
			for _, ti := range sm.vertTris[v] {
				w := sm.tris[ti].w
				for k := range 3 {
					a, b := w[k], w[(k+1)%3]
					if a == b {
						continue
					}
					if a > b {
						a, b = b, a
					}
					if seen[[2]int32{a, b}] {
						continue
					}
					seen[[2]int32{a, b}] = true
					l := msculptLen(msculptSub(sm.pos[a], sm.pos[b]))
					if l > ratio*0.5*(sm.detail[a]+sm.detail[b]) {
						cands = append(cands, msculptEdge{a: a, b: b, l: l})
					}
				}
			}
		}
		if len(cands) == 0 {
			return splits, false
		}
		slices.SortFunc(cands, func(x, y msculptEdge) int {
			if c := cmp.Compare(y.l, x.l); c != 0 {
				return c
			}
			if c := cmp.Compare(x.a, y.a); c != 0 {
				return c
			}
			return cmp.Compare(x.b, y.b)
		})
		active = nil
		for _, e := range cands {
			tris := sm.edgeTris(e.a, e.b)
			if len(tris) == 0 {
				continue
			}
			if len(sm.tris)+len(tris) > maxTris {
				return splits, true
			}
			active = append(active, sm.split(e.a, e.b, tris))
			splits++
		}
	}
	return splits, false
}

// split inserts a vertex at the midpoint of edge a-b and halves each triangle in tris, which hold that edge, keeping their winding. It returns the new welded vertex.
func (sm *msculptMesh) split(a, b int32, tris []int32) int32 {
	m := int32(len(sm.pos))
	sm.pos = append(sm.pos, msculptLerp(sm.pos[a], sm.pos[b], 0.5))
	sm.detail = append(sm.detail, 0.5*(sm.detail[a]+sm.detail[b]))
	sm.vertTris = append(sm.vertTris, nil)
	sm.moved = append(sm.moved, true)
	sm.dirty = append(sm.dirty, true)
	sm.reached = append(sm.reached, false)
	sm.grow()
	mids := map[[3]uint32]uint32{}
	for _, ti := range tris {
		t := sm.tris[ti]
		k := 0
		for ; k < 3; k++ {
			p, q := t.w[k], t.w[(k+1)%3]
			if (p == a && q == b) || (p == b && q == a) {
				break
			}
		}
		k1, k2 := (k+1)%3, (k+2)%3
		part := sm.parts[t.part]
		part.touched = true
		rp, rq := t.r[k], t.r[k1]
		key := [3]uint32{uint32(t.part), min(rp, rq), max(rp, rq)}
		rm, ok := mids[key]
		if !ok {
			rm = part.addMidpoint(rp, rq, sm.pos[m])
			part.weld = append(part.weld, m)
			mids[key] = rm
		}
		// (p, q, o) becomes (p, m, o) in place and (m, q, o) at the end.
		first := t
		first.w[k1], first.r[k1] = m, rm
		second := msculptTri{part: t.part, w: [3]int32{m, t.w[k1], t.w[k2]}, r: [3]uint32{rm, t.r[k1], t.r[k2]}}
		sm.tris[ti] = first
		ni := int32(len(sm.tris))
		sm.tris = append(sm.tris, second)
		q, o := t.w[k1], t.w[k2]
		sm.vertTris[q] = slices.DeleteFunc(sm.vertTris[q], func(x int32) bool { return x == ti })
		sm.vertTris[q] = append(sm.vertTris[q], ni)
		sm.vertTris[o] = append(sm.vertTris[o], ni)
		sm.vertTris[m] = append(sm.vertTris[m], ti, ni)
		sm.dirty[a], sm.dirty[b], sm.dirty[o] = true, true, true
	}
	return m
}

// addMidpoint appends a vertex at pos whose every attribute is the mean of vertices i and j, and returns it.
func (p *msculptPart) addMidpoint(i, j uint32, pos [3]float64) uint32 {
	m := &p.mesh
	idx := uint32(len(m.Positions))
	m.Positions = append(m.Positions, math3d.Vec3{X: float32(pos[0]), Y: float32(pos[1]), Z: float32(pos[2])})
	if len(m.Normals) > 0 {
		m.Normals = append(m.Normals, msculptMidNormal(m.Normals[i], m.Normals[j]))
	}
	if len(m.UVs) > 0 {
		m.UVs = append(m.UVs, msculptMid2(m.UVs[i], m.UVs[j]))
	}
	if len(m.UV2s) > 0 {
		m.UV2s = append(m.UV2s, msculptMid2(m.UV2s[i], m.UV2s[j]))
	}
	if len(m.Colors) > 0 {
		m.Colors = append(m.Colors, msculptMidColor(m.Colors[i], m.Colors[j]))
	}
	if len(m.LinearColors) > 0 {
		m.LinearColors = append(m.LinearColors, msculptMid4(m.LinearColors[i], m.LinearColors[j]))
	}
	if len(m.Tangents) > 0 {
		ti, tj := m.Tangents[i], m.Tangents[j]
		dir := msculptMidNormal(math3d.Vec3{X: ti.X, Y: ti.Y, Z: ti.Z}, math3d.Vec3{X: tj.X, Y: tj.Y, Z: tj.Z})
		m.Tangents = append(m.Tangents, math3d.Vec4{X: dir.X, Y: dir.Y, Z: dir.Z, W: ti.W})
	}
	for name, a := range m.Custom {
		c := a.Components
		for k := range c {
			a.Data = append(a.Data, float32(0.5*(float64(a.Data[int(i)*c+k])+float64(a.Data[int(j)*c+k]))))
		}
		m.Custom[name] = a
	}
	if len(p.vc) > 0 {
		p.vc = append(p.vc, msculptMid4(p.vc[i], p.vc[j]))
	}
	return idx
}

func msculptMid2(a, b math3d.Vec2) math3d.Vec2 {
	return math3d.Vec2{X: float32(0.5 * (float64(a.X) + float64(b.X))), Y: float32(0.5 * (float64(a.Y) + float64(b.Y)))}
}

func msculptMid4(a, b math3d.Vec4) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(0.5 * (float64(a.X) + float64(b.X))),
		Y: float32(0.5 * (float64(a.Y) + float64(b.Y))),
		Z: float32(0.5 * (float64(a.Z) + float64(b.Z))),
		W: float32(0.5 * (float64(a.W) + float64(b.W))),
	}
}

// msculptMidNormal is the unit mean of two directions, or a when they cancel.
func msculptMidNormal(a, b math3d.Vec3) math3d.Vec3 {
	s := msculptNorm([3]float64{float64(a.X) + float64(b.X), float64(a.Y) + float64(b.Y), float64(a.Z) + float64(b.Z)})
	if s == [3]float64{} {
		return a
	}
	return math3d.Vec3{X: float32(s[0]), Y: float32(s[1]), Z: float32(s[2])}
}

// msculptMidColor averages two packed RGBA8 colours channel by channel, rounding half up.
func msculptMidColor(a, b core.Color) core.Color {
	var out uint32
	for shift := 0; shift < 32; shift += 8 {
		ca, cb := (uint32(a)>>shift)&0xff, (uint32(b)>>shift)&0xff
		out |= uint32(math.Floor(float64(ca+cb)/2+0.5)) << shift
	}
	return core.Color(out)
}
