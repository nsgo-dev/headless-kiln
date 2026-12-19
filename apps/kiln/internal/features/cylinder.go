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

// findCylinders fits full cylinders to groups of triangles whose normals are perpendicular to a common axis, an axis found from the edges between neighbouring facets. It returns them with the triangles they claim.
func findCylinders(m *Mesh, bvh *cadcore.TriBVH, rd rounder) ([]Cylinder, []bool) {
	claimed := make([]bool, len(m.Tris))
	out := []Cylinder{}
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
			}
		}
		for _, f := range mergeFits(fits, m.Diag) {
			if coverageGap(f.angles) > maxCoverageGapRad {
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
				reach := (f.tmax-f.tmin)/2 + max(1e-3*m.Diag, 1e-9)
				through := !bvh.Raycast(center, a, 0, reach).Hit && !bvh.Raycast(center, a.Neg(), 0, reach).Hit
				c.Through = &through
			}
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(x, y Cylinder) int {
		return cmp.Or(cmp.Compare(x.Kind, y.Kind), cmp.Compare(y.Diameter, x.Diameter), cmpVec(x.Axis, y.Axis), cmpVec(x.Center, y.Center))
	})
	return out, claimed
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
