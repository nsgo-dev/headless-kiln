package scenelighting

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// BuildObjectOccluders fits an occluder inside every visible object of s that draws triangles, in the order the scene first draws each.
func BuildObjectOccluders(s *sceneclothedit1.Scene, opts sceneobject.ObjectOccluderOptions) ([]sceneobject.ObjectOccluder, error) {
	if s == nil || s.Built == nil {
		return nil, errors.New("scene: nil built scene")
	}
	if err := sceneobject.NormalizeObjectOccluderOptions(opts); err != nil {
		return nil, err
	}
	var out []sceneobject.ObjectOccluder
	for _, m := range sceneclothedit3.WorldMeshes(s) {
		if opts.Skip != nil {
			if why := opts.Skip(m.Object); why != "" {
				out = append(out, sceneobject.ObjectOccluder{Object: m.Object, Mode: opts.Mode, Skipped: why})
				continue
			}
		}
		world := math3d.Mat4Identity()
		if n := s.Built.Objects[m.Object]; n != nil {
			world = n.WorldMatrix()
		}
		toLocal, ok := world.Inverse()
		if !ok {
			out = append(out, sceneobject.ObjectOccluder{Object: m.Object, Mode: opts.Mode, Skipped: "singular transform"})
			continue
		}
		tris := make([][3][3]float64, 0, len(m.Tris))
		for _, t := range m.Tris {
			var lt [3][3]float64
			for k := range 3 {
				v := m.Verts[t[k]]
				p := toLocal.TransformPoint(math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
				lt[k] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			}
			tris = append(tris, lt)
		}
		var scale [3]float64
		for a := range 3 {
			c := world.Col(a)
			scale[a] = math.Sqrt(float64(c.X)*float64(c.X) + float64(c.Y)*float64(c.Y) + float64(c.Z)*float64(c.Z))
		}
		oc, err := BuildObjectOccluder(m.Object, tris, scale, opts)
		if err != nil {
			return nil, err
		}
		out = append(out, oc)
	}
	return out, nil
}

// BuildObjectOccluder fits an occluder of opts.Mode inside the closed surface tris, given in the object's space, where scale is the length in metres of one unit along each local axis. The occluder never reaches outside the surface: each mode verifies its result against it and reports none when it cannot.
func BuildObjectOccluder(object string, tris [][3][3]float64, scale [3]float64, opts sceneobject.ObjectOccluderOptions) (sceneobject.ObjectOccluder, error) {
	if err := sceneobject.NormalizeObjectOccluderOptions(opts); err != nil {
		return sceneobject.ObjectOccluder{}, err
	}
	oc := sceneobject.ObjectOccluder{Object: object, Mode: opts.Mode}
	valid, normals, lo, hi := solidTriangles(tris)
	if len(valid) == 0 {
		oc.Skipped = "no triangles"
		return oc, nil
	}
	minScale, maxScale := math.Inf(1), 0.0
	for a := range 3 {
		oc.Extent = math.Max(oc.Extent, (hi[a]-lo[a])*scale[a])
		minScale = math.Min(minScale, scale[a])
		maxScale = math.Max(maxScale, scale[a])
	}
	oc.MeshArea, oc.MeshVolume = sceneobject.SurfaceAreaVolume(valid)
	if minScale <= 1e-12 {
		oc.Skipped = "zero scale"
		return oc, nil
	}
	if oc.Extent < opts.MinSize {
		oc.Skipped = fmt.Sprintf("smaller than %g m", opts.MinSize)
		return oc, nil
	}

	// Work in local units; the clearance in metres is at least Shrink along every axis.
	g := occluderSolid{tris: valid, normals: normals, bvh: scenecore8.NewSurfaceBVH(valid), lo: lo, hi: hi, shrink: opts.Shrink / minScale}
	side := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	// Scene vertices come through float32 transforms, so rounding is measured at float32 precision.
	g.eps = side * 1e-6
	// Automatic cells tile the largest side, inset by the clearance, exactly, so a box-shaped object loses no partial cell along it.
	cells := float64(sceneobject.BoxAutoCells)
	if opts.Mode == sceneobject.ObjectOccluderVoxel {
		cells = sceneobject.VoxelAutoCells
	}
	cs := side / cells
	if inner := side - 2*g.shrink; inner > 0 {
		cs = inner / cells
	}
	if opts.CellSize > 0 {
		cs = opts.CellSize / maxScale
	}

	var (
		mesh *sceneobject.OccluderMesh
		why  string
		err  error
	)
	switch opts.Mode {
	case sceneobject.ObjectOccluderBox:
		var blo, bhi [3]float64
		blo, bhi, why, err = g.inscribedBox(cs)
		if why == "" && err == nil {
			mesh = sceneobject.BoxOccluderMesh(blo, bhi)
			c := [3]float64{(blo[0] + bhi[0]) / 2, (blo[1] + bhi[1]) / 2, (blo[2] + bhi[2]) / 2}
			sz := scenecore3.Sub3(bhi, blo)
			oc.Center, oc.Size = &c, &sz
		}
	case sceneobject.ObjectOccluderVoxel:
		mesh, why, err = g.voxelMesh(cs)
	case sceneobject.ObjectOccluderInnerHull:
		mesh, why = g.innerHull()
	}
	if err != nil {
		return oc, err
	}
	if why == "" && !g.verticesInside(mesh) {
		why = "occluder could not be verified inside the surface"
	}
	if why != "" {
		oc.Skipped = why
		return oc, nil
	}
	oc.Mesh = mesh
	oc.Triangles = len(mesh.Indices) / 3
	oc.OccluderArea, oc.OccluderVolume = sceneobject.SurfaceAreaVolume(mesh.Triangles())
	if oc.MeshArea > 0 {
		oc.AreaRatio = oc.OccluderArea / oc.MeshArea
	}
	if oc.MeshVolume > 0 {
		oc.VolumeRatio = oc.OccluderVolume / oc.MeshVolume
	}
	return oc, nil
}

// occluderSolid is the closed surface an occluder is fitted inside, in local units.
type occluderSolid struct {
	tris    [][3][3]float64
	normals [][3]float64
	bvh     *scenecore7.SurfaceBVH
	lo, hi  [3]float64
	shrink  float64
	eps     float64
}

func (g *occluderSolid) inside(p [3]float64) bool {
	return isPointInsideSolid(g.bvh, g.normals, p)
}

// verticesInside reports whether every vertex of m lies inside the surface.
func (g *occluderSolid) verticesInside(m *sceneobject.OccluderMesh) bool {
	if m == nil || len(m.Indices) < 3 {
		return false
	}
	for _, p := range m.Positions {
		if !g.inside(p) {
			return false
		}
	}
	return true
}

// interiorCells lays cells of edge cs over the surface's bounds inset by the clearance and returns those wholly inside the surface that keep the clearance from every triangle, with the grid's origin and size; dims is zero when the inset bounds are empty.
func (g *occluderSolid) interiorCells(cs float64) (cells []bool, origin [3]float64, dims [3]int, err error) {
	for a := range 3 {
		origin[a] = g.lo[a] + g.shrink
		span := g.hi[a] - g.lo[a] - 2*g.shrink
		if span <= 0 {
			return nil, origin, [3]int{}, nil
		}
		dims[a] = max(1, int(math.Ceil(span/cs-1e-9)))
	}
	if n := int64(dims[0]) * int64(dims[1]) * int64(dims[2]); n > maxPortalGridVoxels {
		return nil, origin, dims, fmt.Errorf("occluder: voxel grid %dx%dx%d (%d voxels) exceeds limit %d; increase -cell-size", dims[0], dims[1], dims[2], n, maxPortalGridVoxels)
	}
	v := classifySolidVoxels(g.tris, g.normals, g.bvh, origin, dims, cs, g.shrink)
	cells = v.solid
	for y := range dims[1] {
		for z := range dims[2] {
			for x := range dims[0] {
				i := (y*dims[2]+z)*dims[0] + x
				if !cells[i] {
					continue
				}
				lo := [3]float64{origin[0] + float64(x)*cs, origin[1] + float64(y)*cs, origin[2] + float64(z)*cs}
				cells[i] = !v.surface[i] && g.boxClear(lo, scenecore1.Add3(lo, [3]float64{cs, cs, cs}))
			}
		}
	}
	return cells, origin, dims, nil
}

// voxelMesh greedy-meshes the interior cells with the portal occluder's mesher; the cells already keep the clearance, so their faces are not eroded.
func (g *occluderSolid) voxelMesh(cs float64) (*sceneobject.OccluderMesh, string, error) {
	cells, origin, dims, err := g.interiorCells(cs)
	if err != nil {
		return nil, "", err
	}
	if !slices.Contains(cells, true) {
		return nil, "no interior cells", nil
	}
	m, _ := greedyMeshOccluder(cells, dims[0], dims[1], dims[2], origin, cs, 0)
	return m, "", nil
}

// inscribedBox returns the largest box of interior cells, then grows each face while the box, grown by the clearance, still meets no triangle.
func (g *occluderSolid) inscribedBox(cs float64) (lo, hi [3]float64, why string, err error) {
	cells, origin, dims, err := g.interiorCells(cs)
	if err != nil {
		return lo, hi, "", err
	}
	c0, c1, ok := sceneobject.LargestCellBox(cells, dims)
	if !ok {
		return lo, hi, "no interior cells", nil
	}
	for a := range 3 {
		lo[a] = origin[a] + float64(c0[a])*cs
		hi[a] = origin[a] + float64(c1[a]+1)*cs
	}
	if !g.boxClear(lo, hi) {
		return lo, hi, "occluder could not be verified inside the surface", nil
	}
	for face := range 6 {
		a, sign := face/2, float64(1-2*(face%2))
		lower, upper := 0.0, cs
		for range 12 {
			mid := (lower + upper) / 2
			lo2, hi2 := lo, hi
			if sign < 0 {
				hi2[a] += mid
			} else {
				lo2[a] -= mid
			}
			if g.boxClear(lo2, hi2) {
				lower = mid
			} else {
				upper = mid
			}
		}
		if sign < 0 {
			hi[a] += lower
		} else {
			lo[a] -= lower
		}
	}
	return lo, hi, "", nil
}

// boxClear reports whether the box [lo, hi], grown by the clearance less rounding, meets no triangle and has its center inside the surface.
func (g *occluderSolid) boxClear(lo, hi [3]float64) bool {
	var c, h [3]float64
	for a := range 3 {
		c[a] = (lo[a] + hi[a]) / 2
		h[a] = (hi[a]-lo[a])/2 + math.Max(0, g.shrink-g.eps)
	}
	if !g.inside(c) {
		return false
	}
	blo, bhi := scenecore3.Sub3(c, h), scenecore1.Add3(c, h)
	hit := false
	g.bvh.Visit(func(nlo, nhi [3]float64) bool {
		return !hit && sceneobject.AabbOverlap(nlo, nhi, blo, bhi)
	}, func(ti int32) bool {
		if triIntersectsAABB(g.tris[ti], c, h) {
			hit = true
			return false
		}
		return true
	})
	return !hit
}

// innerHull shrinks the surface's convex hull by the clearance and cuts it back by the plane of every triangle that still meets it, choosing each time the cut that keeps the most volume.
func (g *occluderSolid) innerHull() (*sceneobject.OccluderMesh, string) {
	seen := make(map[[3]float64]bool)
	var pts []cadcore.Vec3
	for _, t := range g.tris {
		for _, v := range t {
			if !seen[v] {
				seen[v] = true
				pts = append(pts, cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]})
			}
		}
	}
	hull, err := cadcore.ConvexHullTriangles(pts)
	if err != nil {
		return nil, "surface spans no volume"
	}
	pad := [3]float64{1, 1, 1}
	p := sceneobject.BoxPolytope(scenecore3.Sub3(g.lo, pad), scenecore1.Add3(g.hi, pad))
	for _, h := range hull {
		a, b, c := pts[h[0]], pts[h[1]], pts[h[2]]
		pa, pb, pc := [3]float64{a.X, a.Y, a.Z}, [3]float64{b.X, b.Y, b.Z}, [3]float64{c.X, c.Y, c.Z}
		n, ok := sceneobject.UnitNormal(pa, pb, pc)
		if !ok {
			continue
		}
		p = p.Clip(n, scenecore3.Dot3(n, pa)-g.shrink, g.eps)
		if p.Empty() {
			return nil, "interior thinner than -shrink"
		}
	}
	for range sceneobject.InnerHullMaxCuts {
		cands := g.cutCandidates(p)
		if len(cands) == 0 {
			return p.Mesh(), ""
		}
		bestVol := -1.0
		var best sceneobject.Polytope
		for _, c := range cands {
			q := p.Clip(c.N, c.D, g.eps)
			if q.Empty() {
				continue
			}
			if v := q.Volume(); v > bestVol {
				bestVol, best = v, q
			}
		}
		if bestVol <= 0 {
			return nil, "no convex region fits inside the surface"
		}
		p = best
	}
	return nil, "no convex region fits inside the surface"
}

// cutCandidates returns, in triangle order, the distinct planes of the triangles that meet p, each moved the clearance inward.
func (g *occluderSolid) cutCandidates(p sceneobject.Polytope) []sceneobject.Plane {
	plo, phi := p.Bounds()
	seen := make(map[[4]float64]bool)
	var out []sceneobject.Plane
	var hits []int32
	g.bvh.Visit(func(nlo, nhi [3]float64) bool {
		return sceneobject.AabbOverlap(nlo, nhi, plo, phi) && !p.SeparatesBox(nlo, nhi, g.eps)
	}, func(ti int32) bool {
		if p.MeetsTriangle(g.tris[ti], g.eps) {
			hits = append(hits, ti)
		}
		return true
	})
	slices.Sort(hits)
	for _, ti := range hits {
		n := g.normals[ti]
		d := scenecore3.Dot3(n, g.tris[ti][0]) - g.shrink - g.eps*16
		key := [4]float64{sceneobject.Quantize(n[0], 1e-6), sceneobject.Quantize(n[1], 1e-6), sceneobject.Quantize(n[2], 1e-6), sceneobject.Quantize(d, g.eps*1e3)}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, sceneobject.Plane{N: n, D: d})
		if len(out) == sceneobject.InnerHullMaxCandidates {
			break
		}
	}
	return out
}
