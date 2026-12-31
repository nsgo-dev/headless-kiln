package authorseamrepair

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// borderMesh is a part whose normals joinBorderNormals joins with those of the parts around it; world places it, nil where it stands as it is.
type borderMesh struct {
	sm    *authormeshchair.SeamMesh
	world *math3d.Mat4
}

// joinBorderNormals makes the shading run on across the borders between parts, whose normals ComputeWeightedNormals has given each part from its own faces alone: along a border two parts share, the vertices on both sides take the area-weighted normal of the faces of both, unless the surface turns there by more than hardAngleDeg.
func joinBorderNormals(meshes []borderMesh, hardAngleDeg float64) {
	if len(meshes) < 2 {
		return
	}
	parts := make([]scenemesh.BorderPart, len(meshes))
	for i, bm := range meshes {
		pos := bm.sm.Positions
		if bm.world != nil {
			pos = make([]math3d.Vec3, len(bm.sm.Positions))
			for v, p := range bm.sm.Positions {
				pos[v] = bm.world.TransformPoint(p)
			}
		}
		idx := make([]uint32, 0, 3*len(bm.sm.Tris))
		for _, t := range bm.sm.Tris {
			idx = append(idx, t[0], t[1], t[2])
		}
		parts[i] = scenemesh.BorderPart{Positions: pos, Indices: idx}
	}
	borders := scenemesh.MeetingParts(parts)
	if !borders.Any() {
		return
	}

	// A side is one smoothing group of one part at one place: its vertices there that carry the same normal.
	type sideKey struct {
		part  int
		place [3]int64
		n     math3d.Vec3
	}
	type side struct {
		parent int
		sum    [3]float64
		joined bool
	}
	var sides []side
	index := map[sideKey]int{}
	members := map[int][]struct {
		part int
		v    uint32
	}{}
	place := func(p math3d.Vec3) [3]int64 {
		return [3]int64{int64(math.Round(float64(p.X) * msmoothPosInvTol)), int64(math.Round(float64(p.Y) * msmoothPosInvTol)), int64(math.Round(float64(p.Z) * msmoothPosInvTol))}
	}
	type edgeUse struct {
		part   int
		n      [3]float64
		sideAt [2]int
	}
	type edgeKey [2][3]int64
	uses := map[edgeKey][]edgeUse{}
	var order []edgeKey
	for pi, bm := range meshes {
		sideOf := make([]int, len(bm.sm.Positions))
		for v, p := range parts[pi].Positions {
			sideOf[v] = -1
			if len(bm.sm.Normals) != len(bm.sm.Positions) || !borders.Shared(p) {
				continue
			}
			k := sideKey{pi, place(p), bm.sm.Normals[v]}
			s, ok := index[k]
			if !ok {
				s = len(sides)
				index[k] = s
				sides = append(sides, side{parent: s})
			}
			sideOf[v] = s
			members[s] = append(members[s], struct {
				part int
				v    uint32
			}{pi, uint32(v)})
		}
		flip := bm.world != nil && bm.world.Det() < 0
		for _, t := range bm.sm.Tris {
			if sideOf[t[0]] < 0 && sideOf[t[1]] < 0 && sideOf[t[2]] < 0 {
				continue
			}
			ps := parts[pi].Positions
			n, area := authormeshchair.TriNormal64(ps[t[0]], ps[t[1]], ps[t[2]])
			if flip {
				n = [3]float64{-n[0], -n[1], -n[2]}
			}
			for k, v := range t {
				if s := sideOf[v]; s >= 0 {
					for a := range 3 {
						sides[s].sum[a] += area * n[a]
					}
				}
				w := t[(k+1)%3]
				if sideOf[v] < 0 || sideOf[w] < 0 {
					continue
				}
				a, b := place(ps[v]), place(ps[w])
				u := edgeUse{part: pi, n: n, sideAt: [2]int{sideOf[v], sideOf[w]}}
				if lessPlace(b, a) {
					a, b = b, a
					u.sideAt[0], u.sideAt[1] = u.sideAt[1], u.sideAt[0]
				}
				key := edgeKey{a, b}
				if len(uses[key]) == 0 {
					order = append(order, key)
				}
				uses[key] = append(uses[key], u)
			}
		}
	}
	root := func(s int) int {
		for sides[s].parent != s {
			s = sides[s].parent
		}
		return s
	}
	smooth := math.Cos(hardAngleDeg*math.Pi/180) - 1e-6
	for _, key := range order {
		u := uses[key]
		if len(u) != 2 || u[0].part == u[1].part || authormeshchair.Dot64(u[0].n, u[1].n) < smooth {
			continue
		}
		for end := range 2 {
			a, b := root(u[0].sideAt[end]), root(u[1].sideAt[end])
			if a == b {
				continue
			}
			a, b = min(a, b), max(a, b)
			sides[b].parent = a
			sides[a].joined = true
			for k := range 3 {
				sides[a].sum[k] += sides[b].sum[k]
			}
		}
	}
	for s, on := range members {
		r := sides[root(s)]
		n := math3d.Vec3{X: float32(r.sum[0]), Y: float32(r.sum[1]), Z: float32(r.sum[2])}
		if !r.joined || n.LenSq() <= 0 {
			continue
		}
		n = n.Norm()
		for _, m := range on {
			local := n
			if w := meshes[m.part].world; w != nil {
				// A normal goes to the world by the inverse transpose, and so back by the transpose.
				x, y, z := w.TransformDir(math3d.Vec3{X: 1}), w.TransformDir(math3d.Vec3{Y: 1}), w.TransformDir(math3d.Vec3{Z: 1})
				local = math3d.Vec3{X: x.Dot(n), Y: y.Dot(n), Z: z.Dot(n)}.Norm()
			}
			meshes[m.part].sm.Normals[m.v] = local
		}
	}
}

func lessPlace(a, b [3]int64) bool {
	for k := range 3 {
		if a[k] != b[k] {
			return a[k] < b[k]
		}
	}
	return false
}
