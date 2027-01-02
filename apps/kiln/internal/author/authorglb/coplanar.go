package authorglb

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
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
	// underReach is how far over the ground, in metres and as a share of the model's height, a face that looks down is out of sight.
	underReach = 0.02
)

// coplanarPart is one drawn primitive, or what one of the materials that became one covers of it: its object, the name of its material and the material's NSGo Game depth layer.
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
	// src is the triangle's place in the list it was gathered in.
	src int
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

// CoplanarOverlaps finds z-fighting: triangles of two different drawn primitives (another material, mesh or object) that lie in one plane, within CoplanarRelTolerance of the geometry's size, face the same way and overlap in area, so the depth test picks between them pixel by pixel. Pairs whose materials carry different glTF extras.depthLayer values are already ordered by NSGo Game and are left out, and so is what nobody can see: overlaps inside a solid, under a face that lies on them, and on the underside the model stands on. Candidate pairs come from a cadcore.TriBVH, so the check is O(n log n) in the drawn triangles. tol is the distance within which two triangles count as coplanar.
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
		at := math3d.Vec3{X: float32(o.At.X), Y: float32(o.At.Y), Z: float32(o.At.Z)}
		if in := partnodes.At(sc.Built, at, float32(tol)); len(in) > 0 {
			d.Message += "; the parts there are " + strings.Join(in, ", ")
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
	// Materials that were made one still fight where their colours differ.
	tints := map[*scenemodel.Part][]partnodes.Tint{}
	for _, d := range sc.Built.Drawables {
		if d == nil {
			continue
		}
		if of := partnodes.Tints(d.Node); len(of) > 0 {
			for i := range d.Parts {
				p := &d.Parts[i]
				name := fromGLTF[p].name
				tints[p] = slices.DeleteFunc(slices.Clone(of), func(t partnodes.Tint) bool { return t.In != name })
			}
		}
	}
	tintOf := func(p *scenemodel.Part, corners [3]int32) int {
		return slices.IndexFunc(tints[p], func(t partnodes.Tint) bool {
			return !slices.ContainsFunc(corners[:], func(v int32) bool { return int(v) >= len(p.VertexColors) || !t.Has(p.VertexColors[v]) })
		})
	}
	meshes, triParts, triCorners := sceneclothedit3.WorldMeshesCorners(sc)
	var (
		parts  []coplanarPart
		tris   []coplanarTri
		bounds = cadcore.EmptyBBox()
	)
	type tinted struct {
		p    *scenemodel.Part
		tint int
	}
	index := map[tinted]int{}
	coats := map[*scenemodel.Part]bool{}
	for mi, m := range meshes {
		for ti, t := range m.Tris {
			p := triParts[mi][ti]
			// Fur runs out flat on the skin it grows on.
			coat, seen := coats[p]
			if !seen {
				coat = furcoat.Shells(p) > 0
				coats[p] = coat
			}
			if coat {
				continue
			}
			key := tinted{p, tintOf(p, triCorners[mi][ti])}
			pi, ok := index[key]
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
				if key.tint >= 0 {
					cp.material = tints[p][key.tint].Name
				}
				pi = len(parts)
				index[key] = pi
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
			tri.d, tri.src = tri.n.Dot(tri.v[0]), len(tris)
			tris = append(tris, tri)
		}
	}
	return parts, tris, bounds
}

// coplanarOverlaps returns every pair of parts with coplanar overlapping triangles in sight, ordered by part.
func coplanarOverlaps(parts []coplanarPart, tris []coplanarTri, tol float64) []coplanarHit {
	type key struct{ a, b int }
	byPair := map[key]*coplanarHit{}
	eachCoplanarPair(parts, tris, tol, func(ti, tj *coplanarTri, area float64, at cadcore.Vec3) {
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
	})
	out := make([]coplanarHit, 0, len(byPair))
	for _, h := range byPair {
		out = append(out, *h)
	}
	slices.SortFunc(out, func(x, y coplanarHit) int { return cmp.Or(cmp.Compare(x.a, y.a), cmp.Compare(x.b, y.b)) })
	return out
}

// eachCoplanarPair calls fn with every two triangles of different parts that lie in one plane, face the same way and overlap where someone can see it, and with the area and the middle of the overlap.
func eachCoplanarPair(parts []coplanarPart, all []coplanarTri, tol float64, fn func(a, b *coplanarTri, area float64, at cadcore.Vec3)) {
	tris := trisNearOtherParts(parts, all, tol)
	sight := &coplanarSight{tris: all, tol: tol}
	bt, part := make([]cadcore.BVHTri, len(tris)), make([]int32, len(tris))
	for i, t := range tris {
		part[i] = int32(t.part)
		bb := cadcore.EmptyBBox()
		for _, v := range t.v {
			bb.Expand(v)
		}
		bt[i] = cadcore.BVHTri{V: t.v, Normal: t.n, Bounds: bb, Index: i}
	}
	near := cadcore.NewFacingIndex(cadcore.NewTriBVH(bt), part)
	// Unit normals whose cosine is at least c are at most √(2 - 2c) apart.
	turn := math.Sqrt(2-2*coplanarParallel) + 1e-9
	var cands []int
	for i := range tris {
		ti := &tris[i]
		cands = near.After(i, tol, turn, cands[:0])
		for _, j := range cands {
			tj := &tris[j]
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
			area, at, outline := planarOverlap(ti, tj)
			if area <= tol*tol || area <= 1e-6*min(ti.area, tj.area) {
				continue
			}
			if !sight.sees(ti.n, at, outline) {
				continue
			}
			fn(ti, tj, area, at)
		}
	}
}

// coplanarSight tells whether an overlap can be seen.
type coplanarSight struct {
	tris []coplanarTri
	tol  float64
	bvh  *cadcore.TriBVH
	// floor is the lowest point, and stand the height up to which nobody sees the underside of what stands on it.
	floor, stand float64
	cands        []int
}

// sees reports whether the overlap with the normal n, the middle at and the corners outline is in sight anywhere.
func (s *coplanarSight) sees(n, at cadcore.Vec3, outline []cadcore.Vec3) bool {
	if s.bvh == nil {
		bt := make([]cadcore.BVHTri, len(s.tris))
		s.floor = math.Inf(1)
		top := math.Inf(-1)
		for i := range s.tris {
			t := &s.tris[i]
			bb := cadcore.EmptyBBox()
			for _, v := range t.v {
				bb.Expand(v)
			}
			bt[i] = cadcore.BVHTri{V: t.v, Normal: t.n, Bounds: bb, Index: i}
			s.floor, top = min(s.floor, bb.Min.Y), max(top, bb.Max.Y)
		}
		s.stand = s.floor + max(s.tol, min(underReach, underReach*(top-s.floor)))
		s.bvh = cadcore.NewTriBVH(bt)
	}
	if n.Y < -coplanarParallel && at.Y <= s.stand {
		return false
	}
	if s.open(n, at) {
		return true
	}
	for _, p := range outline {
		if s.open(n, p.Add(at).Scale(.5)) {
			return true
		}
	}
	return false
}

// open reports whether p, on a surface with the normal n, is neither covered by a face that lies on it nor inside a solid.
func (s *coplanarSight) open(n, p cadcore.Vec3) bool {
	s.cands = s.bvh.QueryPoint(p, s.tol, s.cands[:0])
	for _, i := range s.cands {
		if t := &s.tris[i]; n.Dot(t.n) < -coplanarParallel && math.Abs(t.n.Dot(p)-t.d) <= s.tol && t.covers(p) {
			return false
		}
	}
	// Inside a solid every way out leads through the back of a face.
	side := n.Cross(cadcore.Vec3{X: 1})
	if side.Len() < .5 {
		side = n.Cross(cadcore.Vec3{Z: 1})
	}
	side = side.Norm()
	from := p.Add(n.Scale(2 * s.tol))
	for _, dir := range [3]cadcore.Vec3{n, n.Add(side.Scale(.7)).Norm(), n.Add(side.Scale(-.6)).Add(n.Cross(side).Scale(.3)).Norm()} {
		if h := s.bvh.Raycast(from, dir, 0, math.Inf(1)); !h.Hit || h.Normal.Dot(dir) <= 0 {
			return true
		}
	}
	return false
}

// covers reports whether p, in the plane of t, lies in t.
func (t *coplanarTri) covers(p cadcore.Vec3) bool {
	for e := range 3 {
		a, b := t.v[e], t.v[(e+1)%3]
		if b.Sub(a).Cross(p.Sub(a)).Dot(t.n) < 0 {
			return false
		}
	}
	return true
}

const (
	// partGridSide is how many cells trisNearOtherParts lays along the longest side of the geometry, and partGridMin how many triangles make the grid worth filling.
	partGridSide = 160
	partGridMin  = 4096
	// partGridReach is the most cells one triangle may cover: a surface of small triangles, such as a sculpt's, keeps far below it, and geometry with larger ones is searched whole.
	partGridReach = 4096
)

// trisNearOtherParts returns, in order, the triangles whose box, grown by tol, shares a cell of a grid over the geometry with another part's, the only ones that can overlap another part. A sculpt's millions of small triangles meet another part's along narrow seams alone, so the BVH need not hold them all.
func trisNearOtherParts(parts []coplanarPart, tris []coplanarTri, tol float64) []coplanarTri {
	if len(tris) < partGridMin || len(parts) >= math.MaxInt16 {
		return tris
	}
	bounds := cadcore.EmptyBBox()
	for i := range tris {
		for _, v := range tris[i].v {
			bounds.Expand(v)
		}
	}
	bounds.Min, bounds.Max = bounds.Min.Sub(cadcore.Vec3{X: tol, Y: tol, Z: tol}), bounds.Max.Add(cadcore.Vec3{X: tol, Y: tol, Z: tol})
	size := bounds.Max.Sub(bounds.Min)
	cell := max(size.X, size.Y, size.Z) / partGridSide
	if !(cell > 0) || math.IsInf(cell, 0) {
		return tris
	}
	n := [3]int{int(size.X/cell) + 1, int(size.Y/cell) + 1, int(size.Z/cell) + 1}
	// owner is each cell's part plus one, 0 while empty and -1 once two parts reach it.
	owner := make([]int16, n[0]*n[1]*n[2])
	cells := func(t *coplanarTri) (lo, hi [3]int) {
		at := func(v, base float64, c int) int { return min(max(int((v-base)/cell), 0), n[c]-1) }
		a, b, c := t.v[0], t.v[1], t.v[2]
		lo = [3]int{at(min(a.X, b.X, c.X)-tol, bounds.Min.X, 0), at(min(a.Y, b.Y, c.Y)-tol, bounds.Min.Y, 1), at(min(a.Z, b.Z, c.Z)-tol, bounds.Min.Z, 2)}
		hi = [3]int{at(max(a.X, b.X, c.X)+tol, bounds.Min.X, 0), at(max(a.Y, b.Y, c.Y)+tol, bounds.Min.Y, 1), at(max(a.Z, b.Z, c.Z)+tol, bounds.Min.Z, 2)}
		return lo, hi
	}
	for i := range tris {
		lo, hi := cells(&tris[i])
		if (hi[0]-lo[0]+1)*(hi[1]-lo[1]+1)*(hi[2]-lo[2]+1) > partGridReach {
			return tris
		}
		id := int16(tris[i].part + 1)
		for z := lo[2]; z <= hi[2]; z++ {
			for y := lo[1]; y <= hi[1]; y++ {
				row := owner[(z*n[1]+y)*n[0]:]
				for x := lo[0]; x <= hi[0]; x++ {
					if row[x] == 0 {
						row[x] = id
					} else if row[x] != id {
						row[x] = -1
					}
				}
			}
		}
	}
	shared := func(t *coplanarTri) bool {
		lo, hi := cells(t)
		for z := lo[2]; z <= hi[2]; z++ {
			for y := lo[1]; y <= hi[1]; y++ {
				if slices.Contains(owner[(z*n[1]+y)*n[0]+lo[0]:(z*n[1]+y)*n[0]+hi[0]+1], -1) {
					return true
				}
			}
		}
		return false
	}
	var out []coplanarTri
	for i := range tris {
		if shared(&tris[i]) {
			out = append(out, tris[i])
		}
	}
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

// planarOverlap returns the area where b, projected into a's plane, overlaps a, and the centre and corners of that overlap in a's plane.
func planarOverlap(a, b *coplanarTri) (float64, cadcore.Vec3, []cadcore.Vec3) {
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
			return 0, cadcore.Vec3{}, nil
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
		return 0, cadcore.Vec3{}, nil
	}
	cx, cy = cx/(3*area2), cy/(3*area2)
	at := func(x, y float64) cadcore.Vec3 { return a.v[0].Add(u.Scale(x)).Add(w.Scale(y)) }
	outline := make([]cadcore.Vec3, len(poly))
	for k, p := range poly {
		outline[k] = at(p[0], p[1])
	}
	return math.Abs(area2) / 2, at(cx, cy), outline
}
