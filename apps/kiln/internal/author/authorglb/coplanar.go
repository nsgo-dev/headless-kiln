package authorglb

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// CoplanarRelTolerance is the distance, as a fraction of the drawn geometry's bounding-box diagonal, within which two triangles count as coplanar: 0.2 mm on a 2 m model, so the 2 mm or more kiln decal and kiln gen mesh sign lift their overlays by stays clear of it.
	CoplanarRelTolerance = 1e-4
	// CoplanarMinTolerance and CoplanarMaxTolerance clamp that distance; the maximum is the 8 mm NSGo Game's ResolveStaticCoplanarConflicts treats as coplanar by default (render3d.CoplanarResolveOptions.PlaneTolerance).
	CoplanarMinTolerance = 1e-6
	CoplanarMaxTolerance = 0.008
	// coplanarParallel is the smallest cosine between two triangle normals considered for a coplanar test.
	coplanarParallel = 0.999
)

// coplanarPart is one drawn primitive: its object, the name of its material and the material's NSGo Game depth layer.
type coplanarPart struct {
	object, material string
	layer            float32
}

type coplanarTri struct {
	v    [3]cadcore.Vec3
	n    cadcore.Vec3
	d    float64
	area float64
	part int
}

// coplanarHit sums the overlap of one pair of parts and keeps the centre of its largest triangle overlap.
type coplanarHit struct {
	a, b    int
	area    float64
	largest float64
	at      cadcore.Vec3
}

// CoplanarOverlap is where two different drawn primitives of a scene z-fight.
type CoplanarOverlap struct {
	// ObjectA and MaterialA name the primitive drawn first, ObjectB and MaterialB the one that has to be lifted off it.
	ObjectA, MaterialA, ObjectB, MaterialB string
	// Area is how much of them overlaps in square metres, and At the middle of the largest overlap of two triangles.
	Area float64
	At   cadcore.Vec3
}

// CoplanarOverlaps finds z-fighting: triangles of two different drawn primitives (another material, mesh or object) that lie in one plane, within CoplanarRelTolerance of the geometry's size, face the same way and overlap in area, so the depth test picks between them pixel by pixel. Pairs whose materials carry different glTF extras.depthLayer values are already ordered by NSGo Game and are left out. Candidate pairs come from a cadcore.TriBVH, so the check is O(n log n) in the drawn triangles. tol is the distance within which two triangles count as coplanar.
func CoplanarOverlaps(sc *sceneclothedit1.Scene) (overlaps []CoplanarOverlap, tol float64) {
	if sc == nil || sc.Built == nil {
		return nil, 0
	}
	parts, tris, bounds := coplanarGeometry(sc)
	if len(tris) < 2 || bounds.IsEmpty() {
		return nil, 0
	}
	tol = min(max(bounds.Max.Sub(bounds.Min).Len()*CoplanarRelTolerance, CoplanarMinTolerance), CoplanarMaxTolerance)
	for _, h := range coplanarOverlaps(parts, tris, tol) {
		pa, pb := parts[h.a], parts[h.b]
		overlaps = append(overlaps, CoplanarOverlap{ObjectA: pa.object, MaterialA: pa.material, ObjectB: pb.object, MaterialB: pb.material, Area: h.area, At: h.at})
	}
	return overlaps, tol
}

// CoplanarFindings warns of the CoplanarOverlaps of sc.
func CoplanarFindings(file string, sc *sceneclothedit1.Scene, loc SpatialLocator) []diag.Diagnostic {
	overlaps, tol := CoplanarOverlaps(sc)
	if len(overlaps) == 0 {
		return nil
	}
	ds := make([]diag.Diagnostic, 0, len(overlaps))
	for _, o := range overlaps {
		d := diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeCoplanarOverlap,
			Stage:    diag.StageScene,
			File:     file,
			Object:   o.ObjectB,
			Message: fmt.Sprintf("%q (material %q) and %q (material %q) overlap in one plane over %s around %s, so they z-fight",
				o.ObjectA, o.MaterialA, o.ObjectB, o.MaterialB, cadcore.FormatArea(o.Area, ""), cadcore.FormatPoint(o.At, "")),
			Fix: fmt.Sprintf("lift %q (material %q) at least %s off the surface under it, or give its material a glTF extras.depthLayer above the other's (kiln decal or kiln gen mesh sign -depth-layer 1) so NSGo Game draws it on top",
				o.ObjectB, o.MaterialB, cadcore.FormatLength(2*tol, "")),
		}
		if loc != nil {
			d.Field, d.Line, d.Column = loc(o.ObjectB, o.At)
		}
		ds = append(ds, d)
	}
	return ds
}

// coplanarGeometry gathers the world triangles of every visible drawn primitive with the part each comes from, and their bounds.
func coplanarGeometry(sc *sceneclothedit1.Scene) ([]coplanarPart, []coplanarTri, cadcore.BBox) {
	type gltfInfo struct {
		name  string
		layer float32
	}
	fromGLTF := map[*scenemodel.Part]gltfInfo{}
	scenelod.WalkGLTFPartMaterials(sc.Built, func(string) {}, func(_ string, p *scenemodel.Part, mi int, mat *gltf.Material) {
		name := mat.Name
		if name == "" {
			name = fmt.Sprintf("material_%d", mi)
		}
		// An invalid depthLayer is gltfcheck's and NSGo Game's loader's to report; here it orders nothing.
		layer, _ := mat.DepthLayer()
		fromGLTF[p] = gltfInfo{name: name, layer: layer}
	})
	meshes, triParts := sceneclothedit3.WorldMeshesParts(sc, "", true)
	var (
		parts  []coplanarPart
		tris   []coplanarTri
		bounds = cadcore.EmptyBBox()
	)
	index := map[*scenemodel.Part]int{}
	for mi, m := range meshes {
		for ti, t := range m.Tris {
			p := triParts[mi][ti]
			pi, ok := index[p]
			if !ok {
				cp := coplanarPart{object: m.Object, material: p.Material.Name}
				if g, ok := fromGLTF[p]; ok {
					cp.material, cp.layer = g.name, g.layer
				}
				if cp.material == "" {
					// The names a CAD file, a sculpt or an assembly gives its materials, or those of the model a part came from.
					cp.material = sceneexportmesh.MaterialName(p, sc.MaterialNames)
				}
				if cp.material == "" {
					cp.material = fmt.Sprintf("material_%d", p.MaterialID)
				}
				pi = len(parts)
				index[p] = pi
				parts = append(parts, cp)
			}
			var tri coplanarTri
			for e, vi := range t {
				v := m.Verts[vi]
				tri.v[e] = cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]}
				bounds.Expand(tri.v[e])
			}
			c := tri.v[1].Sub(tri.v[0]).Cross(tri.v[2].Sub(tri.v[0]))
			l := c.Len()
			if !(l > 0) || math.IsInf(l, 0) {
				continue
			}
			tri.n, tri.area, tri.part = c.Scale(1/l), l/2, pi
			tri.d = tri.n.Dot(tri.v[0])
			tris = append(tris, tri)
		}
	}
	return parts, tris, bounds
}

// coplanarOverlaps returns every pair of parts with coplanar overlapping triangles, ordered by part.
func coplanarOverlaps(parts []coplanarPart, tris []coplanarTri, tol float64) []coplanarHit {
	bt := make([]cadcore.BVHTri, len(tris))
	for i, t := range tris {
		bb := cadcore.EmptyBBox()
		for _, v := range t.v {
			bb.Expand(v)
		}
		bt[i] = cadcore.BVHTri{V: t.v, Normal: t.n, Bounds: bb, Index: i}
	}
	bvh := cadcore.NewTriBVH(bt)
	type key struct{ a, b int }
	byPair := map[key]*coplanarHit{}
	var cands []int
	for i := range tris {
		ti := &tris[i]
		cands = bvh.QueryBox(bt[i].Bounds, tol, cands[:0])
		for _, j := range cands {
			if j <= i {
				continue
			}
			tj := &tris[j]
			if ti.part == tj.part {
				continue
			}
			pa, pb := &parts[ti.part], &parts[tj.part]
			if pa.layer != pb.layer {
				continue
			}
			cos := ti.n.Dot(tj.n)
			// Coplanar faces turned away from each other are, nearly always, where two solids touch (a crate on a table), hidden inside them, so only faces turned the same way count.
			if cos < coplanarParallel {
				continue
			}
			if !withinPlane(tj.v, ti.n, ti.d, tol) || !withinPlane(ti.v, tj.n, tj.d, tol) {
				continue
			}
			area, at := planarOverlap(ti, tj)
			if area <= tol*tol || area <= 1e-6*min(ti.area, tj.area) {
				continue
			}
			k := key{min(ti.part, tj.part), max(ti.part, tj.part)}
			h := byPair[k]
			if h == nil {
				h = &coplanarHit{a: k.a, b: k.b}
				byPair[k] = h
			}
			h.area += area
			if area > h.largest {
				h.largest, h.at = area, at
			}
		}
	}
	out := make([]coplanarHit, 0, len(byPair))
	for _, h := range byPair {
		out = append(out, *h)
	}
	slices.SortFunc(out, func(x, y coplanarHit) int { return cmp.Or(cmp.Compare(x.a, y.a), cmp.Compare(x.b, y.b)) })
	return out
}

func withinPlane(v [3]cadcore.Vec3, n cadcore.Vec3, d, tol float64) bool {
	for _, p := range v {
		if math.Abs(n.Dot(p)-d) > tol {
			return false
		}
	}
	return true
}

// planarOverlap returns the area where b, projected into a's plane, overlaps a, and the centre of that overlap in a's plane.
func planarOverlap(a, b *coplanarTri) (float64, cadcore.Vec3) {
	u := a.v[1].Sub(a.v[0]).Norm()
	w := a.n.Cross(u)
	to2 := func(p cadcore.Vec3) [2]float64 {
		r := p.Sub(a.v[0])
		return [2]float64{r.Dot(u), r.Dot(w)}
	}
	// a is counter-clockwise about its own normal in (u, w), so its interior lies left of every edge.
	clip := [3][2]float64{to2(a.v[0]), to2(a.v[1]), to2(a.v[2])}
	poly := [][2]float64{to2(b.v[0]), to2(b.v[1]), to2(b.v[2])}
	var next [][2]float64
	for e := range 3 {
		p, q := clip[e], clip[(e+1)%3]
		side := func(s [2]float64) float64 { return (q[0]-p[0])*(s[1]-p[1]) - (q[1]-p[1])*(s[0]-p[0]) }
		next = next[:0]
		for k := range poly {
			s, t := poly[k], poly[(k+1)%len(poly)]
			ss, st := side(s), side(t)
			if ss >= 0 {
				next = append(next, s)
			}
			if (ss >= 0) != (st >= 0) {
				f := ss / (ss - st)
				next = append(next, [2]float64{s[0] + f*(t[0]-s[0]), s[1] + f*(t[1]-s[1])})
			}
		}
		poly, next = next, poly
		if len(poly) < 3 {
			return 0, cadcore.Vec3{}
		}
	}
	var area2, cx, cy float64
	for k := range poly {
		s, t := poly[k], poly[(k+1)%len(poly)]
		c := s[0]*t[1] - t[0]*s[1]
		area2 += c
		cx += (s[0] + t[0]) * c
		cy += (s[1] + t[1]) * c
	}
	// b keeps its own winding, which is clockwise here when it faces away from a, so the signed area is negative; the centroid's sign cancels.
	if area2 == 0 {
		return 0, cadcore.Vec3{}
	}
	cx, cy = cx/(3*area2), cy/(3*area2)
	return math.Abs(area2) / 2, a.v[0].Add(u.Scale(cx)).Add(w.Scale(cy))
}
