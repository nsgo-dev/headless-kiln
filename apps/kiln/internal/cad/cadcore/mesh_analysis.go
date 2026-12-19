package cadcore

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshrepair"
)

// MeshAnalysisOptions chooses which of Blender's Mesh Analysis measures AnalyzeMesh computes.
type MeshAnalysisOptions struct {
	Overhang   bool
	Thickness  bool
	Intersect  bool
	Distortion bool
	Sharp      bool
	// Axis is the direction overhang angles are measured from; it need not be unit length.
	Axis Vec3
	// ThicknessSamples is how many points of each triangle cast a thickness ray; the smallest distance wins.
	ThicknessSamples int
}

// MeshIntersection is a pair of triangles of one mesh that cross each other, with a point on both.
type MeshIntersection struct {
	A, B  int
	Point Vec3
}

// MeshEdgeAngle is the angle between the normals of the two triangles meeting at a manifold edge.
type MeshEdgeAngle struct {
	A, B  int
	Mid   Vec3
	Angle float64
}

// MeshAnalysis holds per-triangle measures, indexed like the triangles AnalyzeMesh took. Unmeasured values are NaN.
type MeshAnalysis struct {
	// Overhang is the angle in degrees between each triangle's normal and the axis: 0 faces straight along it.
	Overhang []float64
	// Thickness is the distance from each triangle, against its normal, to the nearest surface behind it.
	Thickness []float64
	// Intersecting marks triangles that cross another triangle of the mesh.
	Intersecting  []bool
	Intersections []MeshIntersection
	// Distortion is the angle in degrees between the two triangles of each quad the triangulation implies, 0 for planar quads.
	Distortion []float64
	// Sharp is the largest angle in degrees of the edges of each triangle.
	Sharp []float64
	Edges []MeshEdgeAngle
}

type analysisTri struct {
	v      [3]Vec3
	n      Vec3
	ok     bool
	weld   [3]int
	center Vec3
}

// AnalyzeMesh measures a triangle soup the way Blender's Mesh Analysis overlay does. Vertices closer than the meshrepair tolerance count as one, so meshes split at UV or normal seams keep their topology. Intersections use a BVH, never all pairs.
func AnalyzeMesh(tris [][3]Vec3, opts MeshAnalysisOptions) MeshAnalysis {
	n := len(tris)
	at := make([]analysisTri, n)
	box := EmptyBBox()
	for _, t := range tris {
		for _, p := range t {
			box.Expand(p)
		}
	}
	tol := meshrepair.Tolerance(box.Size().Len())
	welds := map[[3]int64]int{}
	weld := func(p Vec3) int {
		k := [3]int64{int64(math.Round(p.X / tol)), int64(math.Round(p.Y / tol)), int64(math.Round(p.Z / tol))}
		id, ok := welds[k]
		if !ok {
			id = len(welds)
			welds[k] = id
		}
		return id
	}
	for i, t := range tris {
		c := t[1].Sub(t[0]).Cross(t[2].Sub(t[0]))
		a := &at[i]
		a.v = t
		a.center = t[0].Add(t[1]).Add(t[2]).Scale(1.0 / 3)
		if l := c.Len(); l > 1e-30 {
			a.n, a.ok = c.Scale(1/l), true
		}
		for k := range 3 {
			a.weld[k] = weld(t[k])
		}
	}

	var out MeshAnalysis
	if opts.Overhang {
		out.Overhang = nanSlice(n)
		axis := opts.Axis.Norm()
		for i, a := range at {
			if a.ok {
				out.Overhang[i] = angleDeg(a.n.Dot(axis))
			}
		}
	}
	if opts.Thickness {
		out.Thickness = analyzeThickness(at, max(1, opts.ThicknessSamples), tol)
	}
	if opts.Intersect {
		out.Intersecting, out.Intersections = analyzeIntersections(at, tol)
	}
	if opts.Distortion || opts.Sharp {
		edges := analysisEdges(at)
		if opts.Distortion {
			out.Distortion = analyzeDistortion(at, edges)
		}
		if opts.Sharp {
			out.Sharp, out.Edges = analyzeSharp(at, edges)
		}
	}
	return out
}

func nanSlice(n int) []float64 {
	s := make([]float64, n)
	for i := range s {
		s[i] = math.NaN()
	}
	return s
}

func angleDeg(cos float64) float64 {
	return math.Acos(math.Max(-1, math.Min(1, cos))) * 180 / math.Pi
}

// thicknessSamples returns barycentric sample points inside a triangle: the centroid first, then an R2 low-discrepancy sequence folded into the triangle, so every run casts the same rays.
func thicknessSamples(n int) [][3]float64 {
	out := [][3]float64{{1.0 / 3, 1.0 / 3, 1.0 / 3}}
	const g = 1.32471795724474602596
	a1, a2 := 1/g, 1/(g*g)
	for i := 1; len(out) < n; i++ {
		u := math.Mod(0.5+a1*float64(i), 1)
		v := math.Mod(0.5+a2*float64(i), 1)
		if u+v > 1 {
			u, v = 1-u, 1-v
		}
		// Keep points off the edges, where a ray could slip between neighbouring triangles.
		u, v = 0.05+0.9*u, 0.05+0.9*v
		out = append(out, [3]float64{1 - u - v, u, v})
	}
	return out
}

func analyzeThickness(at []analysisTri, samples int, tol float64) []float64 {
	bt := make([]BVHTri, 0, len(at))
	for i, a := range at {
		if !a.ok {
			continue
		}
		bb := EmptyBBox()
		for _, p := range a.v {
			bb.Expand(p)
		}
		bt = append(bt, BVHTri{V: a.v, Normal: a.n, Bounds: bb, Index: i})
	}
	bvh := NewTriBVH(bt)
	pts := thicknessSamples(samples)
	out := nanSlice(len(at))
	for i, a := range at {
		if !a.ok {
			continue
		}
		dir := a.n.Neg()
		best := math.Inf(1)
		for _, w := range pts {
			p := a.v[0].Scale(w[0]).Add(a.v[1].Scale(w[1])).Add(a.v[2].Scale(w[2]))
			hit := bvh.Raycast(p, dir, tol, math.Inf(1))
			if hit.Hit && bt[hit.TriIndex].Index != i && hit.Dist < best {
				best = hit.Dist
			}
		}
		if !math.IsInf(best, 1) {
			out[i] = best
		}
	}
	return out
}

func analyzeIntersections(at []analysisTri, tol float64) ([]bool, []MeshIntersection) {
	bt := make([]BVHTri, 0, len(at))
	for i, a := range at {
		if !a.ok {
			continue
		}
		bb := EmptyBBox()
		for _, p := range a.v {
			bb.Expand(p)
		}
		bt = append(bt, BVHTri{V: a.v, Normal: a.n, Bounds: bb, Index: i})
	}
	bvh := NewTriBVH(bt)
	flags := make([]bool, len(at))
	var hits []MeshIntersection
	eps := tol * 1e-3
	for _, pr := range bvh.OverlapPairs(bvh, tol) {
		ia, ib := bt[pr[0]].Index, bt[pr[1]].Index
		if ia >= ib || shareVertex(at[ia].weld, at[ib].weld) {
			continue
		}
		if p, ok := trisCross(&at[ia], &at[ib], eps); ok {
			flags[ia], flags[ib] = true, true
			hits = append(hits, MeshIntersection{A: ia, B: ib, Point: p})
		}
	}
	slices.SortFunc(hits, func(x, y MeshIntersection) int { return cmp.Or(cmp.Compare(x.A, y.A), cmp.Compare(x.B, y.B)) })
	return flags, hits
}

func shareVertex(a, b [3]int) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

// trisCross reports where an edge of one triangle passes through the other: its ends lie strictly on opposite sides of the other's plane. Triangles that only touch, or lie in one plane, do not cross.
func trisCross(a, b *analysisTri, eps float64) (Vec3, bool) {
	if p, ok := edgePierces(a, b, eps); ok {
		return p, true
	}
	return edgePierces(b, a, eps)
}

func edgePierces(a, b *analysisTri, eps float64) (Vec3, bool) {
	for k := range 3 {
		p, q := a.v[k], a.v[(k+1)%3]
		dp, dq := b.n.Dot(p.Sub(b.v[0])), b.n.Dot(q.Sub(b.v[0]))
		if !(dp > eps && dq < -eps) && !(dp < -eps && dq > eps) {
			continue
		}
		x := p.Add(q.Sub(p).Scale(dp / (dp - dq)))
		if pointInTri(x, b) {
			return x, true
		}
	}
	return Vec3{}, false
}

func pointInTri(x Vec3, t *analysisTri) bool {
	for k := range 3 {
		e := t.v[(k+1)%3].Sub(t.v[k])
		if e.Cross(x.Sub(t.v[k])).Dot(t.n) < -1e-12*e.LenSq() {
			return false
		}
	}
	return true
}

// analysisEdge is a welded edge and the triangles that use it.
type analysisEdge struct {
	a, b int
	tris []int
	len  float64
}

func analysisEdges(at []analysisTri) []analysisEdge {
	index := map[[2]int]int{}
	var edges []analysisEdge
	for i, t := range at {
		if !t.ok {
			continue
		}
		for k := range 3 {
			u, v := t.weld[k], t.weld[(k+1)%3]
			if u == v {
				continue
			}
			key := [2]int{min(u, v), max(u, v)}
			ei, ok := index[key]
			if !ok {
				ei = len(edges)
				index[key] = ei
				edges = append(edges, analysisEdge{a: key[0], b: key[1], len: t.v[k].Sub(t.v[(k+1)%3]).Len()})
			}
			edges[ei].tris = append(edges[ei].tris, i)
		}
	}
	return edges
}

// analyzeDistortion pairs each triangle with the neighbour across its longest edge when that edge is the neighbour's longest too, which recovers the quads a quad mesh was triangulated from, and measures how far each pair bends.
func analyzeDistortion(at []analysisTri, edges []analysisEdge) []float64 {
	out := nanSlice(len(at))
	longest := make([]int, len(at))
	for i := range longest {
		longest[i] = -1
	}
	best := make([]float64, len(at))
	for ei, e := range edges {
		for _, t := range e.tris {
			// Strictly longer, so the first of equal edges wins in a stable order.
			if longest[t] < 0 || e.len > best[t]*(1+1e-9) {
				longest[t], best[t] = ei, e.len
			}
		}
	}
	for i, t := range at {
		if t.ok {
			out[i] = 0
		}
	}
	for ei, e := range edges {
		if len(e.tris) != 2 {
			continue
		}
		a, b := e.tris[0], e.tris[1]
		if longest[a] != ei || longest[b] != ei {
			continue
		}
		d := angleDeg(at[a].n.Dot(at[b].n))
		out[a], out[b] = d, d
	}
	return out
}

func analyzeSharp(at []analysisTri, edges []analysisEdge) ([]float64, []MeshEdgeAngle) {
	out := nanSlice(len(at))
	for i, t := range at {
		if t.ok {
			out[i] = 0
		}
	}
	var list []MeshEdgeAngle
	for _, e := range edges {
		if len(e.tris) != 2 {
			continue
		}
		a, b := e.tris[0], e.tris[1]
		d := angleDeg(at[a].n.Dot(at[b].n))
		out[a], out[b] = math.Max(out[a], d), math.Max(out[b], d)
		mid := edgeMid(&at[a], e)
		list = append(list, MeshEdgeAngle{A: a, B: b, Mid: mid, Angle: d})
	}
	return out, list
}

func edgeMid(t *analysisTri, e analysisEdge) Vec3 {
	var pts []Vec3
	for k := range 3 {
		if t.weld[k] == e.a || t.weld[k] == e.b {
			pts = append(pts, t.v[k])
		}
	}
	if len(pts) < 2 {
		return t.center
	}
	return pts[0].Add(pts[1]).Scale(0.5)
}
