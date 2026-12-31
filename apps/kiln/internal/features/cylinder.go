package features

import (
	"cmp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"math"
	"slices"
)

const (
	// minFacetRad and maxFacetRad bound the dihedral angle between neighbouring facets of a faceted cylinder: 8 to about 720 sides.
	minFacetRad = 0.5 * math.Pi / 180
	maxFacetRad = 46 * math.Pi / 180
	// axisTolRad is how far an edge may lean from a candidate axis and still run along it.
	axisTolRad = 1.0 * math.Pi / 180
	// maxAxes caps the candidate axis directions tried per part, strongest first.
	maxAxes = 12
	// maxCoverageGapRad is the widest angular gap between facet normals of a full cylinder.
	maxCoverageGapRad = 50 * math.Pi / 180
	// radialMin is the smallest |cos| between a facet normal and the radial direction through it.
	radialMin = 0.9
)

// cylFit is one fitted cylindrical patch before patches of the same cylinder are merged.
type cylFit struct {
	kind       string
	cx, cy, r  float64
	tmin, tmax float64
	angles     []float64
	tris       []int
}

// findCylinders fits full cylinders to groups of triangles whose normals are perpendicular to a common axis, an axis found from the edges between neighbouring facets. It returns them, the arcs that are too short for one, and the triangles the cylinders claim.
func findCylinders(m *Mesh, bvh *cadcore.TriBVH, rd rounder) ([]Cylinder, []Arc, []bool) {
	claimed := make([]bool, len(m.Tris))
	out := []Cylinder{}
	var arcs []Arc
	onArc := make([]bool, len(m.Tris))
	edgesOf := make([][]int, len(m.Tris))
	for ei, e := range m.Edges {
		for _, ti := range e.Tris {
			edgesOf[ti] = append(edgesOf[ti], ei)
		}
	}
	for _, a := range candidateAxes(m) {
		u, v := planeBasis(a)
		cand := make([]bool, len(m.Tris))
		for i, n := range m.Normal {
			cand[i] = !claimed[i] && math.Abs(n.Dot(a)) < math.Sin(2*axisTolRad)
		}
		uf := newUnionFind(len(m.Tris))
		cosAxis := math.Cos(axisTolRad)
		for _, e := range m.Edges {
			if len(e.Tris) != 2 || !cand[e.Tris[0]] || !cand[e.Tris[1]] {
				continue
			}
			dih := m.Dihedral(e)
			d := m.Pos[e.B].Sub(m.Pos[e.A]).Norm()
			if dih < coplanarRad || (dih <= maxFacetRad && math.Abs(d.Dot(a)) >= cosAxis) {
				uf.union(e.Tris[0], e.Tris[1])
			}
		}
		var fits []cylFit
		for _, g := range uf.groups(func(i int) bool { return cand[i] }) {
			if f, ok := fitCylinder(m, g, a, u, v, edgesOf); ok {
				fits = append(fits, f)
				continue
			}
			for _, g := range withoutWalls(m, g, a, edgesOf) {
				if f, ok := fitCylinder(m, g, a, u, v, edgesOf); ok {
					fits = append(fits, f)
				}
			}
		}
		for _, f := range mergeFits(fits, m.Diag) {
			if coverageGap(f.angles) > maxCoverageGapRad {
				if arc, ok := f.arc(a, u, v, rd); ok && !slices.ContainsFunc(f.tris, func(ti int) bool { return onArc[ti] }) {
					arcs = append(arcs, arc)
					for _, ti := range f.tris {
						onArc[ti] = true
					}
				}
				continue
			}
			for _, ti := range f.tris {
				claimed[ti] = true
			}
			mid := (f.tmin + f.tmax) / 2
			center := u.Scale(f.cx).Add(v.Scale(f.cy)).Add(a.Scale(mid))
			c := Cylinder{
				Kind: f.kind, Axis: rd.dir(a), Center: rd.v(center),
				Radius: rd.f(f.r), Diameter: rd.f(2 * f.r), Depth: rd.f(f.tmax - f.tmin),
				Facets: distinctAngles(f.angles),
			}
			if f.kind == Bore {
				// A broken edge at the foot of a counterbore keeps its ledge a little way off.
				reach := (f.tmax-f.tmin)/2 + max(1e-3*m.Diag, 0.1*f.r, 1e-9)
				through := openAlong(bvh, center, a, u, v, f.r, reach)
				c.Through = &through
				c.Countersink = f.countersink(m, a, u, v, edgesOf, rd)
			}
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(x, y Cylinder) int {
		return cmp.Or(cmp.Compare(x.Kind, y.Kind), cmp.Compare(y.Diameter, x.Diameter), cmpVec(x.Axis, y.Axis), cmpVec(x.Center, y.Center))
	})
	slices.SortStableFunc(arcs, func(x, y Arc) int {
		return cmp.Or(cmp.Compare(x.Kind, y.Kind), cmp.Compare(y.Radius, x.Radius), cmpVec(x.Axis, y.Axis), cmpVec(x.Center, y.Center))
	})
	return out, arcs, claimed
}

// withoutWalls splits a group of facets round the axis a, which no single cylinder fits, at its flat walls: the facets much wider than a facet next to them, such as the sides of a slot between its round ends.
func withoutWalls(m *Mesh, g []int, a cadcore.Vec3, edgesOf [][]int) [][]int {
	const wider = 1.6
	at := make(map[int]int, len(g))
	for i, ti := range g {
		at[ti] = i
	}
	flat, round := newUnionFind(len(g)), newUnionFind(len(g))
	type pair struct{ i, j int }
	var next []pair
	for i, ti := range g {
		for _, ei := range edgesOf[ti] {
			e := m.Edges[ei]
			if len(e.Tris) != 2 || e.Tris[0] != ti {
				continue
			}
			j, ok := at[e.Tris[1]]
			if !ok {
				continue
			}
			if m.Dihedral(e) < coplanarRad {
				flat.union(i, j)
			} else {
				next = append(next, pair{i, j})
			}
		}
	}
	lo, hi := make([]float64, len(g)), make([]float64, len(g))
	for i := range g {
		lo[i], hi[i] = math.Inf(1), math.Inf(-1)
	}
	for i, ti := range g {
		f := flat.find(i)
		across := m.Normal[g[f]].Cross(a)
		for _, vi := range m.Tris[ti] {
			d := m.Pos[vi].Dot(across)
			lo[f], hi[f] = min(lo[f], d), max(hi[f], d)
		}
	}
	wall := make([]bool, len(g))
	for _, p := range next {
		i, j := flat.find(p.i), flat.find(p.j)
		if hi[i]-lo[i] > wider*(hi[j]-lo[j]) {
			wall[i] = true
		} else if hi[j]-lo[j] > wider*(hi[i]-lo[i]) {
			wall[j] = true
		}
	}
	for i := range g {
		if f := flat.find(i); !wall[f] {
			round.union(i, f)
		}
	}
	for _, p := range next {
		if !wall[flat.find(p.i)] && !wall[flat.find(p.j)] {
			round.union(p.i, p.j)
		}
	}
	out := round.groups(func(i int) bool { return !wall[flat.find(i)] })
	for _, s := range out {
		for k, i := range s {
			s[k] = g[i]
		}
	}
	return out
}

// openAlong reports whether a hole of radius r about center is open for reach both ways along a, over its middle and near its wall: the ledge of a counterbore stops only the rays near the wall. A ray or two may meet something else, as a pin across the hole.
func openAlong(bvh *cadcore.TriBVH, center, a, u, v cadcore.Vec3, r, reach float64) bool {
	if bvh.Raycast(center, a, 0, reach).Hit || bvh.Raycast(center, a.Neg(), 0, reach).Hit {
		return false
	}
	const rays = 8
	for _, dir := range []cadcore.Vec3{a, a.Neg()} {
		hits := 0
		for k := range rays {
			sin, cos := math.Sincos(2 * math.Pi * (float64(k) + 0.31) / rays)
			if bvh.Raycast(center.Add(u.Scale(0.9*r*cos)).Add(v.Scale(0.9*r*sin)), dir, 0, reach).Hit {
				hits++
			}
		}
		if hits > rays/2 {
			return false
		}
	}
	return true
}

// countersink finds the cone that widens from an end of the bore f: the facets next to the bore that share one slope to its axis, start at its radius and go all the way round. One that widens the bore by less than two fifths is a broken edge.
func (f *cylFit) countersink(m *Mesh, a, u, v cadcore.Vec3, edgesOf [][]int, rd rounder) *Countersink {
	const flattest, steepest = 0.17, 0.985 // sines of 10 and 80 degrees
	var out *Countersink
	for _, end := range []float64{1, -1} {
		sloped := func(ti int) bool {
			s := end * m.Normal[ti].Dot(a)
			return s > flattest && s < steepest
		}
		seen := map[int]bool{}
		var cone []int
		reach := func(ti int, slope float64) {
			for _, ei := range edgesOf[ti] {
				for _, tj := range m.Edges[ei].Tris {
					if !seen[tj] && sloped(tj) && (slope == 0 || math.Abs(end*m.Normal[tj].Dot(a)-slope) < 0.02) {
						seen[tj] = true
						cone = append(cone, tj)
					}
				}
			}
		}
		for _, ti := range f.tris {
			reach(ti, 0)
		}
		for i := 0; i < len(cone); i++ {
			reach(cone[i], end*m.Normal[cone[i]].Dot(a))
		}
		var angles []float64
		near, far := math.Inf(1), 0.0
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, ti := range cone {
			n := m.Normal[ti]
			angles = append(angles, math.Atan2(n.Dot(v), n.Dot(u)))
			for _, vi := range m.Tris[ti] {
				p := m.Pos[vi]
				r := math.Hypot(p.Dot(u)-f.cx, p.Dot(v)-f.cy)
				near, far = min(near, r), max(far, r)
				lo, hi = min(lo, p.Dot(a)), max(hi, p.Dot(a))
			}
		}
		if len(cone) == 0 || coverageGap(angles) > maxCoverageGapRad || math.Abs(near-f.r) > 0.05*f.r || far < 1.4*f.r || out != nil && rd.f(2*far) <= out.Diameter {
			continue
		}
		angle := math.Round(2*math.Atan2(far-f.r, hi-lo)*180/math.Pi*10) / 10
		for _, usual := range []float64{60, 82, 90, 100, 118, 120} {
			// The facets of a cone lean a little from it.
			if math.Abs(angle-usual) < 1 {
				angle = usual
			}
		}
		out = &Countersink{Diameter: rd.f(2 * far), Angle: angle}
	}
	return out
}

// arc describes a fit that covers too little of the turn for a cylinder: at least a twelfth of it, over four facets.
func (f *cylFit) arc(a, u, v cadcore.Vec3, rd rounder) (Arc, bool) {
	const least = 30 * math.Pi / 180
	facets := distinctAngles(f.angles)
	if facets < 4 {
		return Arc{}, false
	}
	// The arc is what the widest gap between the facets' directions leaves, and a facet more, for each stands for its own width.
	s := slices.Clone(f.angles)
	slices.Sort(s)
	gap, from := s[0]+2*math.Pi-s[len(s)-1], s[0]
	for i := 1; i < len(s); i++ {
		if d := s[i] - s[i-1]; d > gap {
			gap, from = d, s[i]
		}
	}
	span := 2*math.Pi - gap
	if span < least {
		return Arc{}, false
	}
	middle := from + span/2
	span *= float64(facets) / float64(facets-1)
	if f.kind == Bore {
		// A hollow surface faces its axis.
		middle += math.Pi
	}
	sin, cos := math.Sincos(middle)
	center := u.Scale(f.cx).Add(v.Scale(f.cy)).Add(a.Scale((f.tmin + f.tmax) / 2))
	return Arc{
		Kind: f.kind, Axis: rd.dir(a), Center: rd.v(center), Middle: rd.v(center.Add(u.Scale(f.r * cos)).Add(v.Scale(f.r * sin))),
		Radius: rd.f(f.r), Depth: rd.f(f.tmax - f.tmin), Angle: math.Round(span*180/math.Pi*10) / 10,
	}, true
}

// candidateAxes returns the directions of edges between facets that meet at a shallow angle, binned to about a degree, clustered and ordered by total edge length.
func candidateAxes(m *Mesh) []cadcore.Vec3 {
	type bin struct {
		key    [3]int64
		sum    cadcore.Vec3
		weight float64
	}
	bins := map[[3]int64]*bin{}
	for _, e := range m.Edges {
		dih := m.Dihedral(e)
		if !(dih >= minFacetRad && dih <= maxFacetRad) {
			continue
		}
		d := m.Pos[e.B].Sub(m.Pos[e.A])
		l := d.Len()
		d = canonicalDir(d.Scale(1 / l))
		k := [3]int64{int64(math.Round(d.X * 60)), int64(math.Round(d.Y * 60)), int64(math.Round(d.Z * 60))}
		b := bins[k]
		if b == nil {
			b = &bin{key: k}
			bins[k] = b
		}
		b.sum = b.sum.Add(d.Scale(l))
		b.weight += l
	}
	sorted := make([]*bin, 0, len(bins))
	for _, b := range bins {
		sorted = append(sorted, b)
	}
	slices.SortFunc(sorted, func(x, y *bin) int {
		return cmp.Or(cmp.Compare(y.weight, x.weight), cmp.Compare(x.key[0], y.key[0]), cmp.Compare(x.key[1], y.key[1]), cmp.Compare(x.key[2], y.key[2]))
	})
	type cluster struct {
		sum    cadcore.Vec3
		weight float64
	}
	var clusters []cluster
	cosTol := math.Cos(2 * axisTolRad)
	for _, b := range sorted {
		d := b.sum.Norm()
		placed := false
		for i := range clusters {
			cd := clusters[i].sum.Norm()
			if dot := cd.Dot(d); math.Abs(dot) >= cosTol {
				if dot < 0 {
					clusters[i].sum = clusters[i].sum.Sub(b.sum)
				} else {
					clusters[i].sum = clusters[i].sum.Add(b.sum)
				}
				clusters[i].weight += b.weight
				placed = true
				break
			}
		}
		if !placed && len(clusters) < maxAxes {
			clusters = append(clusters, cluster{sum: b.sum, weight: b.weight})
		}
	}
	out := make([]cadcore.Vec3, len(clusters))
	for i, c := range clusters {
		out[i] = canonicalDir(c.sum.Norm())
	}
	return out
}

// fitCylinder fits a circle to the corners of the group's facets projected along a, the vertices on the edges between neighbouring facets, and checks that every triangle faces the same way along its radius. Vertices a boolean left on a facet's chord are not on the circle, so they only count towards the extent.
func fitCylinder(m *Mesh, g []int, a, u, v cadcore.Vec3, edgesOf [][]int) (cylFit, bool) {
	in := make(map[int]bool, len(g))
	for _, ti := range g {
		in[ti] = true
	}
	corner := map[int]bool{}
	f := cylFit{tmin: math.Inf(1), tmax: math.Inf(-1), tris: g}
	for _, ti := range g {
		for _, ei := range edgesOf[ti] {
			e := m.Edges[ei]
			if len(e.Tris) == 2 && in[e.Tris[0]] && in[e.Tris[1]] && m.Dihedral(e) >= minFacetRad {
				corner[e.A], corner[e.B] = true, true
			}
		}
		for _, vi := range m.Tris[ti] {
			t := m.Pos[vi].Dot(a)
			f.tmin, f.tmax = math.Min(f.tmin, t), math.Max(f.tmax, t)
		}
	}
	ids := make([]int, 0, len(corner))
	for vi := range corner {
		ids = append(ids, vi)
	}
	slices.Sort(ids)
	pts := make([][2]float64, len(ids))
	for i, vi := range ids {
		pts[i] = [2]float64{m.Pos[vi].Dot(u), m.Pos[vi].Dot(v)}
	}
	cx, cy, r, ok := fitCircle(pts)
	if !ok || r <= 0 {
		return f, false
	}
	tol := max(5e-3*r, 1e-6*m.Diag)
	for _, p := range pts {
		if math.Abs(math.Hypot(p[0]-cx, p[1]-cy)-r) > tol {
			return f, false
		}
	}
	sign := 0
	for _, ti := range g {
		t := m.Tris[ti]
		c := m.Pos[t[0]].Add(m.Pos[t[1]]).Add(m.Pos[t[2]]).Scale(1.0 / 3)
		rx, ry := c.Dot(u)-cx, c.Dot(v)-cy
		rl := math.Hypot(rx, ry)
		n := m.Normal[ti]
		nx, ny := n.Dot(u), n.Dot(v)
		nl := math.Hypot(nx, ny)
		if rl == 0 || nl == 0 {
			return f, false
		}
		s := (rx*nx + ry*ny) / (rl * nl)
		if math.Abs(s) < radialMin {
			return f, false
		}
		ts := 1
		if s < 0 {
			ts = -1
		}
		if sign != 0 && ts != sign {
			return f, false
		}
		sign = ts
		f.angles = append(f.angles, math.Atan2(ny, nx))
	}
	f.cx, f.cy, f.r = cx, cy, r
	f.kind = Boss
	if sign < 0 {
		f.kind = Bore
	}
	return f, true
}

// fitCircle is the algebraic (Kasa) least-squares circle through pts, centred for conditioning.
func fitCircle(pts [][2]float64) (cx, cy, r float64, ok bool) {
	if len(pts) < 3 {
		return 0, 0, 0, false
	}
	var mx, my float64
	for _, p := range pts {
		mx += p[0]
		my += p[1]
	}
	mx /= float64(len(pts))
	my /= float64(len(pts))
	var sxx, sxy, syy, sxz, syz, sz float64
	for _, p := range pts {
		x, y := p[0]-mx, p[1]-my
		z := x*x + y*y
		sxx += x * x
		sxy += x * y
		syy += y * y
		sxz += x * z
		syz += y * z
		sz += z
	}
	// With centred points the system [sxx sxy; sxy syy][D E] = -[sxz syz] decouples from F = -sz/n.
	det := sxx*syy - sxy*sxy
	if math.Abs(det) <= 1e-12*(sxx*syy+1e-300) {
		return 0, 0, 0, false
	}
	d := (-sxz*syy + syz*sxy) / det
	e := (-syz*sxx + sxz*sxy) / det
	fc := -sz / float64(len(pts))
	r2 := (d*d+e*e)/4 - fc
	if r2 <= 0 {
		return 0, 0, 0, false
	}
	return mx - d/2, my - e/2, math.Sqrt(r2), true
}

// mergeFits joins patches of one cylinder split by crossing features: same kind, radius and axis line, with touching extents.
func mergeFits(fits []cylFit, diag float64) []cylFit {
	for merged := true; merged; {
		merged = false
		for i := 0; i < len(fits) && !merged; i++ {
			for j := i + 1; j < len(fits); j++ {
				a, b := &fits[i], &fits[j]
				tol := max(5e-3*max(a.r, b.r), 1e-6*diag)
				if a.kind != b.kind || math.Abs(a.r-b.r) > tol || math.Hypot(a.cx-b.cx, a.cy-b.cy) > tol || a.tmin > b.tmax+tol || b.tmin > a.tmax+tol {
					continue
				}
				a.tmin, a.tmax = math.Min(a.tmin, b.tmin), math.Max(a.tmax, b.tmax)
				a.angles = append(a.angles, b.angles...)
				a.tris = append(slices.Clone(a.tris), b.tris...)
				fits = slices.Delete(fits, j, j+1)
				merged = true
				break
			}
		}
	}
	return fits
}

// coverageGap is the widest angular gap between the facet normal directions around the axis.
func coverageGap(angles []float64) float64 {
	if len(angles) == 0 {
		return 2 * math.Pi
	}
	s := slices.Clone(angles)
	slices.Sort(s)
	gap := s[0] + 2*math.Pi - s[len(s)-1]
	for i := 1; i < len(s); i++ {
		gap = math.Max(gap, s[i]-s[i-1])
	}
	return gap
}

// distinctAngles counts the distinct facet normal directions, to a tenth of a degree.
func distinctAngles(angles []float64) int {
	seen := map[int64]bool{}
	for _, t := range angles {
		k := int64(math.Round(t * 1800 / math.Pi))
		if k == 1800 {
			k = -1800
		}
		seen[k] = true
	}
	return len(seen)
}

// canonicalDir flips d so that its largest component, the first of equals, is positive.
func canonicalDir(d cadcore.Vec3) cadcore.Vec3 {
	ax := 0
	for i := 1; i < 3; i++ {
		if math.Abs(d.Axis(i)) > math.Abs(d.Axis(ax))+1e-12 {
			ax = i
		}
	}
	if d.Axis(ax) < 0 {
		return d.Neg()
	}
	return d
}

// planeBasis returns two unit vectors perpendicular to a and to each other.
func planeBasis(a cadcore.Vec3) (u, v cadcore.Vec3) {
	helper := cadcore.Vec3{X: 1}
	switch {
	case math.Abs(a.Y) < math.Abs(a.X) && math.Abs(a.Y) <= math.Abs(a.Z):
		helper = cadcore.Vec3{Y: 1}
	case math.Abs(a.Z) < math.Abs(a.X) && math.Abs(a.Z) < math.Abs(a.Y):
		helper = cadcore.Vec3{Z: 1}
	}
	u = a.Cross(helper).Norm()
	return u, a.Cross(u)
}
