package scene

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
)

// Object occluder modes: the geometry kiln occluder fits inside each object.
const (
	ObjectOccluderBox       = "box"
	ObjectOccluderInnerHull = "inner-hull"
	ObjectOccluderVoxel     = "voxel"
)

const (
	// DefaultObjectOccluderMinSize is the largest extent in metres below which an object gets no occluder.
	DefaultObjectOccluderMinSize = 2.0
	// boxAutoCells and voxelAutoCells are the number of cells along an object's largest side when the cell size is automatic: a box only starts from the cells and then grows to the surface, while a voxel mesh keeps them, so it uses fewer to stay small.
	boxAutoCells   = 32
	voxelAutoCells = 16
	// innerHullMaxCuts bounds how many times an inner hull is cut back by a surface plane before kiln gives up on it.
	innerHullMaxCuts = 64
	// innerHullMaxCandidates bounds the distinct surface planes weighed for one cut.
	innerHullMaxCandidates = 128
)

// ObjectOccluderOptions configures BuildObjectOccluders.
type ObjectOccluderOptions struct {
	// Mode is ObjectOccluderBox, ObjectOccluderInnerHull or ObjectOccluderVoxel.
	Mode string
	// Shrink is the clearance in metres kept between the occluder and the object's surface.
	Shrink float64
	// MinSize is the largest extent in metres below which an object gets no occluder.
	MinSize float64
	// CellSize is the voxel edge in metres for box and voxel modes; 0 picks 1/32 (box) or 1/16 (voxel) of the object's largest side.
	CellSize float64
	// Skip, when set, returns why an object is left alone, or "" to fit one.
	Skip func(object string) string
}

// ObjectOccluder is the occluder fitted inside one object, in the object's own space, or why it has none.
type ObjectOccluder struct {
	Object string `json:"object"`
	Mode   string `json:"mode"`
	// Skipped says why the object has no occluder; empty when it has one.
	Skipped string `json:"skipped,omitempty"`
	// Extent is the object's largest side in metres.
	Extent float64 `json:"extent"`
	// Center and Size are a box occluder's local-space box.
	Center *[3]float64 `json:"center,omitempty"`
	Size   *[3]float64 `json:"size,omitempty"`
	// Triangles counts the occluder mesh's triangles (12 for a box).
	Triangles int `json:"triangles,omitempty"`
	// Areas and volumes are measured in the object's space; the ratios compare the occluder with the object's surface.
	MeshArea       float64 `json:"meshArea"`
	MeshVolume     float64 `json:"meshVolume"`
	OccluderArea   float64 `json:"occluderArea"`
	OccluderVolume float64 `json:"occluderVolume"`
	AreaRatio      float64 `json:"areaRatio"`
	VolumeRatio    float64 `json:"volumeRatio"`
	// Mesh is the occluder's closed triangle mesh in the object's space; nil when Skipped is set.
	Mesh *OccluderMesh `json:"-"`
}

// NormalizeObjectOccluderOptions checks opts.
func NormalizeObjectOccluderOptions(opts ObjectOccluderOptions) error {
	switch opts.Mode {
	case ObjectOccluderBox, ObjectOccluderInnerHull, ObjectOccluderVoxel:
	default:
		return fmt.Errorf("occluder: mode must be %s, %s or %s, got %q", ObjectOccluderBox, ObjectOccluderInnerHull, ObjectOccluderVoxel, opts.Mode)
	}
	for _, f := range []struct {
		name string
		v    float64
	}{{"shrink", opts.Shrink}, {"min-size", opts.MinSize}, {"cell-size", opts.CellSize}} {
		if math.IsNaN(f.v) || math.IsInf(f.v, 0) || f.v < 0 {
			return fmt.Errorf("occluder: %s must be >= 0 and finite, got %v", f.name, f.v)
		}
	}
	return nil
}

// BuildObjectOccluders fits an occluder inside every visible object of s that draws triangles, in the order the scene first draws each.
func BuildObjectOccluders(s *Scene, opts ObjectOccluderOptions) ([]ObjectOccluder, error) {
	if s == nil || s.Built == nil {
		return nil, errors.New("scene: nil built scene")
	}
	if err := NormalizeObjectOccluderOptions(opts); err != nil {
		return nil, err
	}
	var out []ObjectOccluder
	for _, m := range WorldMeshes(s) {
		if opts.Skip != nil {
			if why := opts.Skip(m.Object); why != "" {
				out = append(out, ObjectOccluder{Object: m.Object, Mode: opts.Mode, Skipped: why})
				continue
			}
		}
		world := math3d.Mat4Identity()
		if n := s.Built.Objects[m.Object]; n != nil {
			world = n.WorldMatrix()
		}
		toLocal, ok := world.Inverse()
		if !ok {
			out = append(out, ObjectOccluder{Object: m.Object, Mode: opts.Mode, Skipped: "singular transform"})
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
func BuildObjectOccluder(object string, tris [][3][3]float64, scale [3]float64, opts ObjectOccluderOptions) (ObjectOccluder, error) {
	if err := NormalizeObjectOccluderOptions(opts); err != nil {
		return ObjectOccluder{}, err
	}
	oc := ObjectOccluder{Object: object, Mode: opts.Mode}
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
	oc.MeshArea, oc.MeshVolume = surfaceAreaVolume(valid)
	if minScale <= 1e-12 {
		oc.Skipped = "zero scale"
		return oc, nil
	}
	if oc.Extent < opts.MinSize {
		oc.Skipped = fmt.Sprintf("smaller than %g m", opts.MinSize)
		return oc, nil
	}

	// Work in local units; the clearance in metres is at least Shrink along every axis.
	g := occluderSolid{tris: valid, normals: normals, bvh: newSurfaceBVH(valid), lo: lo, hi: hi, shrink: opts.Shrink / minScale}
	side := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	// Scene vertices come through float32 transforms, so rounding is measured at float32 precision.
	g.eps = side * 1e-6
	// Automatic cells tile the largest side, inset by the clearance, exactly, so a box-shaped object loses no partial cell along it.
	cells := float64(boxAutoCells)
	if opts.Mode == ObjectOccluderVoxel {
		cells = voxelAutoCells
	}
	cs := side / cells
	if inner := side - 2*g.shrink; inner > 0 {
		cs = inner / cells
	}
	if opts.CellSize > 0 {
		cs = opts.CellSize / maxScale
	}

	var (
		mesh *OccluderMesh
		why  string
		err  error
	)
	switch opts.Mode {
	case ObjectOccluderBox:
		var blo, bhi [3]float64
		blo, bhi, why, err = g.inscribedBox(cs)
		if why == "" && err == nil {
			mesh = boxOccluderMesh(blo, bhi)
			c := [3]float64{(blo[0] + bhi[0]) / 2, (blo[1] + bhi[1]) / 2, (blo[2] + bhi[2]) / 2}
			sz := sub3(bhi, blo)
			oc.Center, oc.Size = &c, &sz
		}
	case ObjectOccluderVoxel:
		mesh, why, err = g.voxelMesh(cs)
	case ObjectOccluderInnerHull:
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
	oc.OccluderArea, oc.OccluderVolume = surfaceAreaVolume(mesh.triangles())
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
	bvh     *surfaceBVH
	lo, hi  [3]float64
	shrink  float64
	eps     float64
}

func (g *occluderSolid) inside(p [3]float64) bool {
	return isPointInsideSolid(g.bvh, g.normals, p)
}

// verticesInside reports whether every vertex of m lies inside the surface.
func (g *occluderSolid) verticesInside(m *OccluderMesh) bool {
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
				cells[i] = !v.surface[i] && g.boxClear(lo, add3(lo, [3]float64{cs, cs, cs}))
			}
		}
	}
	return cells, origin, dims, nil
}

// voxelMesh greedy-meshes the interior cells with the portal occluder's mesher; the cells already keep the clearance, so their faces are not eroded.
func (g *occluderSolid) voxelMesh(cs float64) (*OccluderMesh, string, error) {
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
	c0, c1, ok := largestCellBox(cells, dims)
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
	blo, bhi := sub3(c, h), add3(c, h)
	hit := false
	g.bvh.visit(func(nlo, nhi [3]float64) bool {
		return !hit && aabbOverlap(nlo, nhi, blo, bhi)
	}, func(ti int32) bool {
		if triIntersectsAABB(g.tris[ti], c, h) {
			hit = true
			return false
		}
		return true
	})
	return !hit
}

// largestCellBox returns the inclusive cell corners of the axis-aligned box of set cells with the most cells, the first found on a tie.
func largestCellBox(cells []bool, dims [3]int) (c0, c1 [3]int, ok bool) {
	nx, ny, nz := dims[0], dims[1], dims[2]
	best := 0
	mask := make([]bool, nx*nz)
	heights := make([]int, nx)
	stack := make([]int, 0, nx+1)
	for y0 := range ny {
		for i := range mask {
			mask[i] = true
		}
		for y1 := y0; y1 < ny; y1++ {
			some := false
			for z := range nz {
				for x := range nx {
					i := z*nx + x
					mask[i] = mask[i] && cells[(y1*nz+z)*nx+x]
					some = some || mask[i]
				}
			}
			if !some {
				break
			}
			layers := y1 - y0 + 1
			if nx*nz*layers <= best {
				continue
			}
			clear(heights)
			for z := range nz {
				for x := range nx {
					if mask[z*nx+x] {
						heights[x]++
					} else {
						heights[x] = 0
					}
				}
				// Largest rectangle in the histogram of heights ending at row z.
				stack = stack[:0]
				for x := 0; x <= nx; x++ {
					h := 0
					if x < nx {
						h = heights[x]
					}
					for len(stack) > 0 && heights[stack[len(stack)-1]] >= h {
						top := stack[len(stack)-1]
						stack = stack[:len(stack)-1]
						left := 0
						if len(stack) > 0 {
							left = stack[len(stack)-1] + 1
						}
						w := x - left
						if vol := heights[top] * w * layers; heights[top] > 0 && vol > best {
							best = vol
							c0 = [3]int{left, y0, z - heights[top] + 1}
							c1 = [3]int{x - 1, y1, z}
						}
					}
					if x < nx {
						stack = append(stack, x)
					}
				}
			}
		}
	}
	return c0, c1, best > 0
}

// innerHull shrinks the surface's convex hull by the clearance and cuts it back by the plane of every triangle that still meets it, choosing each time the cut that keeps the most volume.
func (g *occluderSolid) innerHull() (*OccluderMesh, string) {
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
	p := boxPolytope(sub3(g.lo, pad), add3(g.hi, pad))
	for _, h := range hull {
		a, b, c := pts[h[0]], pts[h[1]], pts[h[2]]
		pa, pb, pc := [3]float64{a.X, a.Y, a.Z}, [3]float64{b.X, b.Y, b.Z}, [3]float64{c.X, c.Y, c.Z}
		n, ok := unitNormal(pa, pb, pc)
		if !ok {
			continue
		}
		p = p.clip(n, dot3(n, pa)-g.shrink, g.eps)
		if p.empty() {
			return nil, "interior thinner than -shrink"
		}
	}
	for range innerHullMaxCuts {
		cands := g.cutCandidates(p)
		if len(cands) == 0 {
			return p.mesh(), ""
		}
		bestVol := -1.0
		var best polytope
		for _, c := range cands {
			q := p.clip(c.n, c.d, g.eps)
			if q.empty() {
				continue
			}
			if v := q.volume(); v > bestVol {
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

// plane is the half-space n·x <= d.
type plane struct {
	n [3]float64
	d float64
}

// cutCandidates returns, in triangle order, the distinct planes of the triangles that meet p, each moved the clearance inward.
func (g *occluderSolid) cutCandidates(p polytope) []plane {
	plo, phi := p.bounds()
	seen := make(map[[4]float64]bool)
	var out []plane
	var hits []int32
	g.bvh.visit(func(nlo, nhi [3]float64) bool {
		return aabbOverlap(nlo, nhi, plo, phi) && !p.separatesBox(nlo, nhi, g.eps)
	}, func(ti int32) bool {
		if p.meetsTriangle(g.tris[ti], g.eps) {
			hits = append(hits, ti)
		}
		return true
	})
	slices.Sort(hits)
	for _, ti := range hits {
		n := g.normals[ti]
		d := dot3(n, g.tris[ti][0]) - g.shrink - g.eps*16
		key := [4]float64{quantize(n[0], 1e-6), quantize(n[1], 1e-6), quantize(n[2], 1e-6), quantize(d, g.eps*1e3)}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, plane{n: n, d: d})
		if len(out) == innerHullMaxCandidates {
			break
		}
	}
	return out
}

func quantize(v, step float64) float64 {
	if step <= 0 {
		return v
	}
	return math.Round(v / step)
}

func unitNormal(a, b, c [3]float64) ([3]float64, bool) {
	cr := cross3(sub3(b, a), sub3(c, a))
	l := norm3(cr)
	if l <= 1e-18 {
		return cr, false
	}
	return scale3(cr, 1/l), true
}

func aabbOverlap(alo, ahi, blo, bhi [3]float64) bool {
	for a := range 3 {
		if alo[a] > bhi[a] || blo[a] > ahi[a] {
			return false
		}
	}
	return true
}

// visit walks the hierarchy, entering a node when enter accepts its box and calling leaf with each triangle of an entered leaf; leaf returning false stops the walk.
func (b *surfaceBVH) visit(enter func(lo, hi [3]float64) bool, leaf func(ti int32) bool) {
	if len(b.nodes) == 0 {
		return
	}
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		n := &b.nodes[stack[sp]]
		if !enter(n.lo, n.hi) {
			continue
		}
		if n.left < 0 {
			for _, ti := range b.order[n.start : n.start+n.count] {
				if !leaf(ti) {
					return
				}
			}
			continue
		}
		stack[sp], stack[sp+1] = n.right, n.left
		sp += 2
	}
}

// polytope is a convex polyhedron as its faces, each a convex polygon wound counterclockwise seen from outside on its plane.
type polytope struct {
	faces []polyFace
}

type polyFace struct {
	plane
	pts [][3]float64
}

func boxPolytope(lo, hi [3]float64) polytope {
	var p polytope
	for a := range 3 {
		u, v := (a+1)%3, (a+2)%3
		for _, s := range [2]float64{-1, 1} {
			var n [3]float64
			n[a] = s
			at := hi[a]
			if s < 0 {
				at = lo[a]
			}
			corner := func(cu, cv float64) [3]float64 {
				var q [3]float64
				q[a], q[u], q[v] = at, cu, cv
				return q
			}
			pts := [][3]float64{corner(lo[u], lo[v]), corner(hi[u], lo[v]), corner(hi[u], hi[v]), corner(lo[u], hi[v])}
			if s < 0 {
				slices.Reverse(pts)
			}
			p.faces = append(p.faces, polyFace{plane: plane{n: n, d: dot3(n, pts[0])}, pts: pts})
		}
	}
	return p
}

func (p polytope) empty() bool { return len(p.faces) < 4 }

// clip returns the part of p on the side n·x <= d, with points within eps of the plane counted on it.
func (p polytope) clip(n [3]float64, d, eps float64) polytope {
	outside, inside := false, false
	for _, f := range p.faces {
		for _, q := range f.pts {
			if s := dot3(n, q) - d; s > eps {
				outside = true
			} else if s < -eps {
				inside = true
			}
		}
	}
	if !outside {
		return p
	}
	if !inside {
		return polytope{}
	}
	var out polytope
	var cap [][3]float64
	for _, f := range p.faces {
		var poly [][3]float64
		k := len(f.pts)
		for i := range k {
			a, b := f.pts[i], f.pts[(i+1)%k]
			da, db := dot3(n, a)-d, dot3(n, b)-d
			if math.Abs(da) <= eps {
				da = 0
			}
			if math.Abs(db) <= eps {
				db = 0
			}
			if da <= 0 {
				poly = append(poly, a)
			}
			if da == 0 {
				cap = append(cap, a)
			}
			if (da < 0 && db > 0) || (da > 0 && db < 0) {
				t := da / (da - db)
				x := add3(a, scale3(sub3(b, a), t))
				poly = append(poly, x)
				cap = append(cap, x)
			}
		}
		poly = dedupLoop(poly, eps)
		if len(poly) >= 3 {
			out.faces = append(out.faces, polyFace{plane: f.plane, pts: poly})
		}
	}
	cap = orderOnPlane(cap, n, eps)
	if len(cap) >= 3 {
		out.faces = append(out.faces, polyFace{plane: plane{n: n, d: d}, pts: cap})
	}
	if out.empty() || out.volume() <= eps*eps*eps {
		return polytope{}
	}
	return out
}

// dedupLoop drops consecutive points of a closed loop that lie within eps of each other.
func dedupLoop(pts [][3]float64, eps float64) [][3]float64 {
	out := pts[:0:0]
	for _, q := range pts {
		if len(out) > 0 && norm3(sub3(q, out[len(out)-1])) <= eps {
			continue
		}
		out = append(out, q)
	}
	for len(out) > 1 && norm3(sub3(out[0], out[len(out)-1])) <= eps {
		out = out[:len(out)-1]
	}
	return out
}

// orderOnPlane removes duplicate points and orders the rest counterclockwise about n around their centroid.
func orderOnPlane(pts [][3]float64, n [3]float64, eps float64) [][3]float64 {
	var uniq [][3]float64
	for _, q := range pts {
		dup := false
		for _, u := range uniq {
			if norm3(sub3(q, u)) <= eps {
				dup = true
				break
			}
		}
		if !dup {
			uniq = append(uniq, q)
		}
	}
	if len(uniq) < 3 {
		return uniq
	}
	var c [3]float64
	for _, q := range uniq {
		c = add3(c, q)
	}
	c = scale3(c, 1/float64(len(uniq)))
	ref := [3]float64{1, 0, 0}
	if math.Abs(n[0]) > 0.9 {
		ref = [3]float64{0, 1, 0}
	}
	u := cross3(n, ref)
	u = scale3(u, 1/norm3(u))
	v := cross3(n, u)
	angle := func(q [3]float64) float64 {
		d := sub3(q, c)
		return math.Atan2(dot3(d, v), dot3(d, u))
	}
	slices.SortStableFunc(uniq, func(a, b [3]float64) int {
		aa, ab := angle(a), angle(b)
		switch {
		case aa < ab:
			return -1
		case aa > ab:
			return 1
		}
		return 0
	})
	return uniq
}

func (p polytope) bounds() (lo, hi [3]float64) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, f := range p.faces {
		for _, q := range f.pts {
			for a := range 3 {
				lo[a] = math.Min(lo[a], q[a])
				hi[a] = math.Max(hi[a], q[a])
			}
		}
	}
	return lo, hi
}

func (p polytope) volume() float64 {
	v := 0.0
	for _, f := range p.faces {
		for i := 1; i+1 < len(f.pts); i++ {
			v += dot3(f.pts[0], cross3(f.pts[i], f.pts[i+1]))
		}
	}
	return v / 6
}

// separatesBox reports whether one face plane of p has the whole box [lo, hi] beyond it.
func (p polytope) separatesBox(lo, hi [3]float64, eps float64) bool {
	for _, f := range p.faces {
		// The box corner least far along the face normal.
		var q [3]float64
		for a := range 3 {
			q[a] = hi[a]
			if f.n[a] > 0 {
				q[a] = lo[a]
			}
		}
		if dot3(f.n, q)-f.d > eps {
			return true
		}
	}
	return false
}

// meetsTriangle reports whether triangle t touches p: what is left of it after clipping by every face plane, grown by eps, is not empty.
func (p polytope) meetsTriangle(t [3][3]float64, eps float64) bool {
	poly := [][3]float64{t[0], t[1], t[2]}
	for _, f := range p.faces {
		var next [][3]float64
		k := len(poly)
		for i := range k {
			a, b := poly[i], poly[(i+1)%k]
			da, db := dot3(f.n, a)-f.d-eps, dot3(f.n, b)-f.d-eps
			if da <= 0 {
				next = append(next, a)
			}
			if (da < 0 && db > 0) || (da > 0 && db < 0) {
				next = append(next, add3(a, scale3(sub3(b, a), da/(da-db))))
			}
		}
		if len(next) == 0 {
			return false
		}
		poly = next
	}
	return true
}

// mesh triangulates p's faces as fans with flat normals.
func (p polytope) mesh() *OccluderMesh {
	m := &OccluderMesh{}
	for _, f := range p.faces {
		base := uint32(len(m.Positions))
		for _, q := range f.pts {
			m.Positions = append(m.Positions, q)
			m.Normals = append(m.Normals, f.n)
		}
		for i := 1; i+1 < len(f.pts); i++ {
			m.Indices = append(m.Indices, base, base+uint32(i), base+uint32(i+1))
		}
	}
	return m
}

// boxOccluderMesh is the closed box [lo, hi] as 6 quads with outward normals.
func boxOccluderMesh(lo, hi [3]float64) *OccluderMesh {
	return boxPolytope(lo, hi).mesh()
}

// triangles returns m's triangles.
func (m *OccluderMesh) triangles() [][3][3]float64 {
	out := make([][3][3]float64, 0, len(m.Indices)/3)
	for i := 0; i+2 < len(m.Indices); i += 3 {
		out = append(out, [3][3]float64{m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]})
	}
	return out
}

// surfaceAreaVolume returns the area of tris and the volume they enclose, by the divergence theorem, unsigned.
func surfaceAreaVolume(tris [][3][3]float64) (area, volume float64) {
	for _, t := range tris {
		area += norm3(cross3(sub3(t[1], t[0]), sub3(t[2], t[0]))) / 2
		volume += dot3(t[0], cross3(t[1], t[2])) / 6
	}
	return area, math.Abs(volume)
}

// OccluderPart is m as a part with a flat grey material, for a glTF node that a model-mode occluder draws.
func OccluderPart(m *OccluderMesh, meshID, materialID uint32) scenemodel.Part {
	pos := make([]math3d.Vec3, len(m.Positions))
	nrm := make([]math3d.Vec3, len(m.Normals))
	for i, p := range m.Positions {
		pos[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	for i, n := range m.Normals {
		nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
	return scenemodel.Part{
		Mesh:       render3d.Mesh{Positions: pos, Normals: nrm, Indices: slices.Clone(m.Indices)},
		MeshID:     meshID,
		MaterialID: materialID,
		Material: scenemodel.Material{
			Name:      "occluder",
			BaseColor: math3d.Vec4{X: 0.45, Y: 0.48, Z: 0.55, W: 1},
			Roughness: 0.9,
		},
	}
}

// EncodeObjectOccluderGLB encodes m alone as a binary glTF whose one node, name, holds it at the origin.
func EncodeObjectOccluderGLB(name string, m *OccluderMesh) ([]byte, error) {
	if m == nil || len(m.Indices) == 0 {
		return nil, errors.New("occluder: empty occluder mesh")
	}
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	if err := root.AddChild(n); err != nil {
		return nil, err
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: name, Parts: []scenemodel.Part{OccluderPart(m, 1, 1)}}},
		Meshes:    1,
		Materials: 1,
	}
	return EncodeGLBFull(b, nil)
}

// AddOccluderNode adds m as a child node named name of the node of object in b, in that object's space, and returns the function that removes it again.
func AddOccluderNode(b *scenemodel.Built, object, name string, m *OccluderMesh) (func(), error) {
	if b == nil {
		return nil, errors.New("scene: nil built scene")
	}
	parent := b.Objects[object]
	if parent == nil {
		return nil, fmt.Errorf("occluder: no object %q", object)
	}
	var taken bool
	var walk func(n *scene3d.Node)
	walk = func(n *scene3d.Node) {
		if n.Name == name {
			taken = true
		}
		for _, c := range n.Children() {
			walk(c)
		}
	}
	walk(parent)
	if taken {
		return nil, fmt.Errorf("occluder: a node is already named %q", name)
	}
	var nextMesh, nextMat uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			nextMesh = max(nextMesh, p.MeshID+1)
			nextMat = max(nextMat, p.MaterialID+1)
		}
	}
	node := scene3d.NewNode(name)
	node.Layer = parent.Layer
	if err := parent.AddChild(node); err != nil {
		return nil, err
	}
	d := &scenemodel.Drawable{Node: node, Object: object, Parts: []scenemodel.Part{OccluderPart(m, nextMesh, nextMat)}}
	b.Drawables = append(b.Drawables, d)
	return func() {
		parent.RemoveChild(node)
		if i := slices.Index(b.Drawables, d); i >= 0 {
			b.Drawables = slices.Delete(b.Drawables, i, i+1)
		}
	}, nil
}

// OccluderNodeName names the glTF node that holds an occluder mesh in the models kiln occluder writes.
const OccluderNodeName = "occluder"

// OccluderChildSuffix ends the ID of the child object kiln occluder adds to draw a model-mode occluder.
const OccluderChildSuffix = "_occluder"

// findObjectDoc returns the object of doc with id, searching children too.
func findObjectDoc(doc *sceneformat.SceneDoc, id string) *sceneformat.ObjectDoc {
	var walk func(objs []sceneformat.ObjectDoc) *sceneformat.ObjectDoc
	walk = func(objs []sceneformat.ObjectDoc) *sceneformat.ObjectDoc {
		for i := range objs {
			if objs[i].ID == id {
				return &objs[i]
			}
			if o := walk(objs[i].Children); o != nil {
				return o
			}
		}
		return nil
	}
	for li := range doc.Layers {
		if o := walk(doc.Layers[li].Objects); o != nil {
			return o
		}
	}
	return nil
}

// ExistingOccluder returns, for ObjectOccluderOptions.Skip, why an object of doc keeps the occluder it has: it declares one, or has the child a previous run added.
func ExistingOccluder(doc *sceneformat.SceneDoc) func(object string) string {
	return func(object string) string {
		if doc == nil {
			return ""
		}
		o := findObjectDoc(doc, object)
		if o == nil {
			return ""
		}
		if o.Occluder != nil {
			return "already has an occluder"
		}
		for _, c := range o.Children {
			if c.ID == object+OccluderChildSuffix {
				return "already has an occluder"
			}
		}
		return ""
	}
}

// ApplyObjectOccluders declares the occluders of occs in doc and returns the objects it wrote: a box as the object's own occluder {mode: box, center, size}, and a mesh as a child object <id>_occluder drawing the model modelRef names for it with occluder {mode: model}. Objects without an occluder, or that doc does not hold (such as those of an instanced scene), are left out.
func ApplyObjectOccluders(doc *sceneformat.SceneDoc, occs []ObjectOccluder, modelRef func(object string) string) ([]string, error) {
	if doc == nil {
		return nil, errors.New("scene: nil document")
	}
	if doc.Version < 2 {
		return nil, fmt.Errorf("occluder: an occluder needs scene version 2 or later, the scene is version %d", doc.Version)
	}
	var written []string
	for _, oc := range occs {
		if oc.Skipped != "" || oc.Mesh == nil {
			continue
		}
		o := findObjectDoc(doc, oc.Object)
		if o == nil {
			continue
		}
		if oc.Mode == ObjectOccluderBox {
			c := [3]float32{float32(oc.Center[0]), float32(oc.Center[1]), float32(oc.Center[2])}
			sz := [3]float32{float32(oc.Size[0]), float32(oc.Size[1]), float32(oc.Size[2])}
			o.Occluder = &sceneformat.OccluderDoc{Mode: sceneformat.OccluderBox, Center: &c, Size: &sz}
		} else {
			o.Children = append(o.Children, sceneformat.ObjectDoc{
				ID:       oc.Object + OccluderChildSuffix,
				Model:    modelRef(oc.Object),
				Occluder: &sceneformat.OccluderDoc{Mode: sceneformat.OccluderModel},
			})
		}
		written = append(written, oc.Object)
	}
	return written, nil
}
