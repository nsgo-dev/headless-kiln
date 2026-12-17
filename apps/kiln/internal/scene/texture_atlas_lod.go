package scene

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// lodSeamUVTolSq is the squared source-UV distance within which the nearest fine triangle counts as the vertex's own island.
const lodSeamUVTolSq = 1e-6

// rebakeLODPart is a part whose detail levels rebakeMaterialAtlas sets aside while it unwraps and bakes the part's finest level: src is that level as it was, with the UVs the source material was read through, and levels are the part's levels as they were.
type rebakeLODPart struct {
	d      *scenemodel.Drawable
	pi     int
	src    render3d.Mesh
	levels []scenemodel.PartLOD
}

// restore gives the part its levels back: the finest is the part's rebaked mesh, and every coarser one takes its UV0 from that mesh by transferLODUVs, with tangents again when the rebaked mesh has them.
func (lp rebakeLODPart) restore() error {
	p := &lp.d.Parts[lp.pi]
	fine := p.Mesh
	levels := slices.Clone(lp.levels)
	l0 := &levels[0]
	l0.Mesh, l0.MeshID, l0.VertexColors, l0.Skin = fine, p.MeshID, p.VertexColors, p.Skin
	l0.Triangles, l0.Vertices = uint32(triangleCount(fine)), uint32(len(fine.Positions))
	t := newLODUVTransfer(lp.src, fine)
	for li := 1; li < len(levels); li++ {
		lm := levels[li].Mesh
		lm.UVs = t.transfer(lm)
		lm.Tangents = nil
		if len(fine.Tangents) > 0 {
			if err := regeneratePartTangents(&lm); err != nil {
				return fmt.Errorf("%s part %d LOD %d tangents: %w", lp.d.Object, lp.pi, li, err)
			}
		}
		levels[li].Mesh = lm
	}
	p.LODs = levels
	return nil
}

// lodUVTransfer carries the UV0 of a part's finest level onto its coarser levels, which share its space.
type lodUVTransfer struct {
	fine *render3d.Mesh
	tris [][3]int
	bvh  *surfaceBVH
	// srcUVs holds each fine triangle's corner UVs from before the fine level was re-unwrapped, which tell a seam's sides apart; nil when the triangles no longer line up with the old ones.
	srcUVs [][3]math3d.Vec2
	// slack is how much farther than the nearest triangle a vertex may reach to land on the side of a seam its own source UV belongs to.
	slack float64
}

// newLODUVTransfer prepares carrying fine's UV0 onto coarser levels. src is the fine level before its new UVs, whose triangles the unwrap kept in order; when its triangle count differs from fine's, seams are crossed by distance alone.
func newLODUVTransfer(src, fine render3d.Mesh) *lodUVTransfer {
	t := &lodUVTransfer{fine: &fine, tris: meshTriangles(&fine)}
	world := make([][3][3]float64, len(t.tris))
	box := math3d.AABBEmpty()
	for i, tri := range t.tris {
		for k, vi := range tri {
			world[i][k] = v3(fine.Positions[vi])
			box = box.ExpandPoint(fine.Positions[vi])
		}
	}
	t.bvh = newSurfaceBVH(world)
	if len(t.tris) > 0 {
		t.slack = 1e-3 * float64(box.Max.Sub(box.Min).Len())
	}
	if srcTris := meshTriangles(&src); len(srcTris) == len(t.tris) && len(src.UVs) == len(src.Positions) {
		t.srcUVs = make([][3]math3d.Vec2, len(srcTris))
		for i, tri := range srcTris {
			for k, vi := range tri {
				t.srcUVs[i][k] = src.UVs[vi]
			}
		}
	}
	return t
}

// transfer returns a UV0 for each vertex of coarse: the fine level's UV at the closest point of its surface. Where a seam puts triangles of several UV islands about equally close, it takes the one whose source UV there is nearest the vertex's own source UV, so the vertex stays on its island.
func (t *lodUVTransfer) transfer(coarse render3d.Mesh) []math3d.Vec2 {
	uvs := make([]math3d.Vec2, len(coarse.Positions))
	if len(t.tris) == 0 || len(t.fine.UVs) != len(t.fine.Positions) {
		return uvs
	}
	withSrc := t.srcUVs != nil && len(coarse.UVs) == len(coarse.Positions)
	for vi, pos := range coarse.Positions {
		p := v3(pos)
		best, dist := t.bvh.closest(p, nil)
		if best < 0 {
			continue
		}
		bu, bv := t.bary(best, p)
		if withSrc {
			want := coarse.UVs[vi]
			bestMiss := uvDistSq(lerpTriUV(t.srcUVs[best], bu, bv), want)
			bestDist := dist
			if bestMiss > lodSeamUVTolSq {
				limit := dist + t.slack
				// The walk visits every triangle within limit and keeps the best match itself, so it refuses them all to the BVH.
				t.bvh.closestWithin(p, func(ti int32) bool {
					tri := &t.bvh.tris[ti]
					q, u, v := closestPointOnTri(p, tri[0], tri[1], tri[2])
					d := math.Sqrt(dot3(sub3(p, q), sub3(p, q)))
					if d > limit {
						return false
					}
					miss := uvDistSq(lerpTriUV(t.srcUVs[ti], u, v), want)
					if miss < bestMiss || miss == bestMiss && (d < bestDist || d == bestDist && ti < best) {
						best, bestMiss, bestDist, bu, bv = ti, miss, d, u, v
					}
					return false
				}, limit)
			}
		}
		tri := t.tris[best]
		uvs[vi] = lerpTriUV([3]math3d.Vec2{t.fine.UVs[tri[0]], t.fine.UVs[tri[1]], t.fine.UVs[tri[2]]}, bu, bv)
	}
	return uvs
}

// bary returns the barycentric (u, v) of the closest point to p on fine triangle ti.
func (t *lodUVTransfer) bary(ti int32, p [3]float64) (float64, float64) {
	tri := &t.bvh.tris[ti]
	_, u, v := closestPointOnTri(p, tri[0], tri[1], tri[2])
	return u, v
}

// lerpTriUV interpolates corner UVs c at barycentric (u, v), weighting c[0] by 1-u-v, c[1] by u and c[2] by v.
func lerpTriUV(c [3]math3d.Vec2, u, v float64) math3d.Vec2 {
	w := 1 - u - v
	return math3d.Vec2{
		X: float32(w*float64(c[0].X) + u*float64(c[1].X) + v*float64(c[2].X)),
		Y: float32(w*float64(c[0].Y) + u*float64(c[1].Y) + v*float64(c[2].Y)),
	}
}
