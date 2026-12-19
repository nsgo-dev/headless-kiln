package sceneclothproxy

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

const clothConstraintInternal = clothConstraintBending + 1

// buildClothInternalSprings is Blender's cloth_build_internal_springs: a ray from each particle along its inward normal, jittered by a per-vertex hash within maxDiversion, ties it to the nearest corner of the first triangle it hits whose outward normal faces along the ray.
func buildClothInternalSprings(m *scenecore1.ClothMeshData, existing []clothConstraint, cfg *scenevertex.ClothInternalNorm) []clothConstraint {
	pts := m.Particles
	tris := make([][3][3]float64, len(m.ParticleTris))
	normals := make([][3]float64, len(pts))
	vol6 := 0.0
	for i, t := range m.ParticleTris {
		tris[i] = [3][3]float64{pts[t[0]], pts[t[1]], pts[t[2]]}
		cr := scenecore3.Cross3(scenecore3.Sub3(pts[t[1]], pts[t[0]]), scenecore3.Sub3(pts[t[2]], pts[t[0]]))
		for _, v := range t {
			normals[v] = [3]float64{normals[v][0] + cr[0], normals[v][1] + cr[1], normals[v][2] + cr[2]}
		}
		vol6 += scenecore3.Dot3(pts[t[0]], scenecore3.Cross3(pts[t[1]], pts[t[2]]))
	}
	orient := 1.0
	if vol6 < 0 {
		orient = -1
	}
	lo, hi := pts[0], pts[0]
	for _, p := range pts {
		for a := range 3 {
			lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
		}
	}
	d := scenecore3.Sub3(hi, lo)
	tmin := 1e-6 * math.Max(math.Sqrt(scenecore3.Dot3(d, d)), 1e-9)
	tmax := math.Inf(1)
	if cfg.MaxLength > 0 {
		tmax = cfg.MaxLength
	}
	bvh := scenecore8.NewSurfaceBVH(tris)
	type edgeKey struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	seen := make(map[edgeKey]bool, len(existing))
	for _, c := range existing {
		seen[edgeKey{c.a, c.b}] = true
	}
	jitter := math.Sin(cfg.MaxDiversion * math.Pi / 180)
	var out []clothConstraint
	for i, p := range pts {
		nl := math.Sqrt(scenecore3.Dot3(normals[i], normals[i]))
		if nl <= 1e-12 {
			continue
		}
		dir := [3]float64{-orient * normals[i][0] / nl, -orient * normals[i][1] / nl, -orient * normals[i][2] / nl}
		if jitter > 0 {
			off := [3]float64{0.5 - scenevertex.ClothHash01(uint64(i), 0), 0.5 - scenevertex.ClothHash01(uint64(i), 1), 0.5 - scenevertex.ClothHash01(uint64(i), 2)}
			if ol := math.Sqrt(scenecore3.Dot3(off, off)); ol > 1e-12 {
				s := jitter / ol
				dir = [3]float64{dir[0] + off[0]*s, dir[1] + off[1]*s, dir[2] + off[2]*s}
				dl := math.Sqrt(scenecore3.Dot3(dir, dir))
				dir = [3]float64{dir[0] / dl, dir[1] / dl, dir[2] / dl}
			}
		}
		ti, t, ok := bvh.ClosestHit(p, dir, tmin, tmax, -1)
		if !ok {
			continue
		}
		tri := m.ParticleTris[ti]
		cr := scenecore3.Cross3(scenecore3.Sub3(pts[tri[1]], pts[tri[0]]), scenecore3.Sub3(pts[tri[2]], pts[tri[0]]))
		if orient*scenecore3.Dot3(cr, dir) <= 0 {
			continue
		}
		hit := [3]float64{p[0] + dir[0]*t, p[1] + dir[1]*t, p[2] + dir[2]*t}
		target, best := -1, math.Inf(1)
		for _, v := range tri {
			dv := scenecore3.Sub3(pts[v], hit)
			if l := scenecore3.Dot3(dv, dv); l < best {
				best, target = l, v
			}
		}
		if target == i {
			continue
		}
		a, b := min(i, target), max(i, target)
		if seen[edgeKey{a, b}] {
			continue
		}
		dv := scenecore3.Sub3(pts[b], pts[a])
		l := math.Sqrt(scenecore3.Dot3(dv, dv))
		if l <= 1e-12 {
			continue
		}
		seen[edgeKey{a, b}] = true
		out = append(out, clothConstraint{a: a, b: b, restLength: l, kind: clothConstraintInternal})
	}
	return out
}
