package features

import (
	"cmp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"math"
	"slices"
)

// Vec is a rounded 3D vector in the report.
type Vec [3]float64

// Box is an axis-aligned bounding box with its size.
type Box struct {
	Min  Vec `json:"min"`
	Max  Vec `json:"max"`
	Size Vec `json:"size"`
}

// Topology is the part's Euler characteristic and genus, computed by the CAD kernel on the welded triangles.
type Topology struct {
	EulerChar  int  `json:"eulerChar"`
	Genus      int  `json:"genus"`
	Shells     int  `json:"shells"`
	Watertight bool `json:"watertight"`
}

// Plane is one connected planar region: its outward unit normal, offset along the normal (normal·p = offset) and area.
type Plane struct {
	Normal    Vec     `json:"normal"`
	Offset    float64 `json:"offset"`
	Area      float64 `json:"area"`
	Triangles int     `json:"triangles"`
}

// Cylinder kinds.
const (
	Bore = "bore"
	Boss = "boss"
)

// Cylinder is a full cylindrical bore (surface facing the axis) or boss (facing away), faceted or smooth.
type Cylinder struct {
	Kind string `json:"kind"`
	// Axis is the unit direction, with its largest component positive; Center is the axis point midway along Depth.
	Axis     Vec     `json:"axis"`
	Center   Vec     `json:"center"`
	Radius   float64 `json:"radius"`
	Diameter float64 `json:"diameter"`
	Depth    float64 `json:"depth"`
	// Through is set for bores: true when the whole hole goes on or leaves the part at both ends, false for a blind bore and for a counterbore, whose floor its smaller hole leaves open only in the middle.
	Through *bool `json:"through,omitempty"`
	// Facets is the number of flat sides around the axis for a faceted cylinder, 0 when they are too fine to count.
	Facets int `json:"facets,omitempty"`
	// Countersink is the cone an end of a bore opens into, the wider one when both do.
	Countersink *Countersink `json:"countersink,omitempty"`
}

// Countersink is the conical mouth of a bore: its widest diameter and its included angle.
type Countersink struct {
	Diameter float64 `json:"diameter"`
	Angle    float64 `json:"angleDeg"`
}

// Arc is part of a cylinder, such as the rounded end of a lug or the fillet between two walls: at least a twelfth of a turn, but too little for a Cylinder.
type Arc struct {
	// Kind is Boss for a surface that bulges, as a rounded corner, and Bore for one that is hollow, as a fillet.
	Kind string `json:"kind"`
	// Axis is the unit direction, with its largest component positive; Center is the axis point midway along Depth and Middle the point of the surface halfway along the arc there.
	Axis   Vec     `json:"axis"`
	Center Vec     `json:"center"`
	Middle Vec     `json:"middle"`
	Radius float64 `json:"radius"`
	Depth  float64 `json:"depth"`
	Angle  float64 `json:"angleDeg"`
}

// Symmetry is a mirror plane perpendicular to a world axis through the part's centroid.
type Symmetry struct {
	Axis   string  `json:"axis"`
	Offset float64 `json:"offset"`
}

// Part is every fact recognised on one part.
type Part struct {
	Name      string `json:"name"`
	Triangles int    `json:"triangles"`
	Bounds    Box    `json:"bounds"`
	// PrincipalDimensions are the bounding box's extents from largest to smallest.
	PrincipalDimensions Vec        `json:"principalDimensions"`
	Centroid            Vec        `json:"centroid"`
	Topology            Topology   `json:"topology"`
	Planes              []Plane    `json:"planes"`
	Cylinders           []Cylinder `json:"cylinders"`
	Arcs                []Arc      `json:"arcs,omitempty"`
	Symmetry            []Symmetry `json:"symmetry"`
}

// Report is the features of every part of a file, in its declared units.
type Report struct {
	Units  string `json:"units"`
	Bounds Box    `json:"bounds"`
	Parts  []Part `json:"parts"`
}

// Input is one named part as triangles in the file's units.
type Input struct {
	Name string
	Tris [][3]cadcore.Vec3
}

const (
	// minPlaneShare is the smallest share of a part's area a planar region needs to be reported.
	minPlaneShare = 0.005
	// maxPlanes caps the planar regions reported per part, largest first.
	maxPlanes = 64
	// coplanarRad is the largest dihedral angle between triangles of one planar region.
	coplanarRad = 0.5 * math.Pi / 180
	// symmetryTol is the largest distance, as a share of the bounding diagonal, between a mirrored sample and the surface.
	symmetryTol = 5e-4
)

// Analyze recognises the features of each part and the bounds of them all.
func Analyze(units string, parts []Input) Report {
	rd := rounderFor(units)
	rep := Report{Units: units, Parts: make([]Part, 0, len(parts))}
	all := cadcore.EmptyBBox()
	for _, in := range parts {
		m := Weld(in.Tris)
		if len(m.Tris) == 0 {
			continue
		}
		all.ExpandBox(m.Bounds)
		rep.Parts = append(rep.Parts, analyzePart(in.Name, m, rd))
	}
	if !all.IsEmpty() {
		rep.Bounds = rd.box(all)
	}
	return rep
}

// AnalyzeMesh recognises the features of one welded mesh measured in units.
func AnalyzeMesh(name, units string, m *Mesh) Part {
	return analyzePart(name, m, rounderFor(units))
}

func analyzePart(name string, m *Mesh, rd rounder) Part {
	p := Part{Name: name, Triangles: len(m.Tris), Bounds: rd.box(m.Bounds)}
	sz := m.Bounds.Size()
	dims := []float64{sz.X, sz.Y, sz.Z}
	slices.SortFunc(dims, func(a, b float64) int { return cmp.Compare(b, a) })
	p.PrincipalDimensions = Vec{rd.f(dims[0]), rd.f(dims[1]), rd.f(dims[2])}
	centroid := m.centroid()
	p.Centroid = rd.v(centroid)
	t := m.topology()
	p.Topology = Topology{EulerChar: t.EulerChar, Genus: t.Genus, Shells: t.Shells, Watertight: t.Watertight}
	bvh := m.BVH()
	cyls, arcs, claimed := findCylinders(m, bvh, rd)
	p.Cylinders, p.Arcs = cyls, arcs
	p.Planes = findPlanes(m, claimed, rd)
	p.Symmetry = findSymmetry(m, bvh, centroid, rd)
	return p
}

// centroid is the area-weighted centroid of m's surface.
func (m *Mesh) centroid() cadcore.Vec3 {
	var c cadcore.Vec3
	var total float64
	for i, t := range m.Tris {
		tc := m.Pos[t[0]].Add(m.Pos[t[1]]).Add(m.Pos[t[2]]).Scale(1.0 / 3)
		c = c.Add(tc.Scale(m.Area[i]))
		total += m.Area[i]
	}
	if total == 0 {
		return m.Bounds.Center()
	}
	return c.Scale(1 / total)
}

// findPlanes groups the triangles no cylinder claimed into connected coplanar regions and keeps those holding at least minPlaneShare of the area.
func findPlanes(m *Mesh, claimed []bool, rd rounder) []Plane {
	uf := newUnionFind(len(m.Tris))
	cosTol := math.Cos(coplanarRad)
	var total float64
	for _, a := range m.Area {
		total += a
	}
	for _, e := range m.Edges {
		if len(e.Tris) != 2 || claimed[e.Tris[0]] || claimed[e.Tris[1]] {
			continue
		}
		if m.Normal[e.Tris[0]].Dot(m.Normal[e.Tris[1]]) >= cosTol {
			uf.union(e.Tris[0], e.Tris[1])
		}
	}
	planes := []Plane{}
	for _, g := range uf.groups(func(i int) bool { return !claimed[i] }) {
		var n, c cadcore.Vec3
		var area float64
		for _, ti := range g {
			t := m.Tris[ti]
			n = n.Add(m.Normal[ti].Scale(m.Area[ti]))
			c = c.Add(m.Pos[t[0]].Add(m.Pos[t[1]]).Add(m.Pos[t[2]]).Scale(m.Area[ti] / 3))
			area += m.Area[ti]
		}
		if area < minPlaneShare*total || n.Len() == 0 {
			continue
		}
		n = n.Norm()
		c = c.Scale(1 / area)
		planes = append(planes, Plane{Normal: rd.dir(n), Offset: rd.f(n.Dot(c)), Area: rd.area(area), Triangles: len(g)})
	}
	slices.SortStableFunc(planes, func(a, b Plane) int {
		return cmp.Or(cmp.Compare(b.Area, a.Area), cmpVec(a.Normal, b.Normal), cmp.Compare(a.Offset, b.Offset))
	})
	if len(planes) > maxPlanes {
		planes = planes[:maxPlanes]
	}
	return planes
}

// findSymmetry tests the mirror planes perpendicular to X, Y and Z through c: every vertex and triangle centroid, mirrored, must lie on the surface.
func findSymmetry(m *Mesh, bvh *cadcore.TriBVH, c cadcore.Vec3, rd rounder) []Symmetry {
	tol := max(symmetryTol*m.Diag, 1e-12)
	samples := make([]cadcore.Vec3, 0, len(m.Pos)+len(m.Tris))
	used := make([]bool, len(m.Pos))
	for _, t := range m.Tris {
		for _, vi := range t {
			used[vi] = true
		}
		samples = append(samples, m.Pos[t[0]].Add(m.Pos[t[1]]).Add(m.Pos[t[2]]).Scale(1.0/3))
	}
	for i, p := range m.Pos {
		if used[i] {
			samples = append(samples, p)
		}
	}
	out := []Symmetry{}
	var hits []int
	for axis, name := range []string{"x", "y", "z"} {
		mid := c.Axis(axis)
		ok := true
		for _, s := range samples {
			r := s
			r.SetAxis(axis, 2*mid-s.Axis(axis))
			hits = bvh.QueryPoint(r, tol, hits[:0])
			near := false
			for _, ti := range hits {
				t := m.Tris[ti]
				if closestOnTriangle(r, m.Pos[t[0]], m.Pos[t[1]], m.Pos[t[2]]).Sub(r).Len() <= tol {
					near = true
					break
				}
			}
			if !near {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, Symmetry{Axis: name, Offset: rd.f(mid)})
		}
	}
	return out
}

// rounder rounds lengths of a report to about a micrometre or finer in its units, areas to about a thousandth of a square millimetre, and directions to 6 decimals, without negative zero; float32 meshes carry noise below that.
type rounder struct{ dec, areaDec int }

func rounderFor(units string) rounder {
	switch units {
	case "mm":
		return rounder{dec: 4, areaDec: 3}
	case "cm", "in":
		return rounder{dec: 5, areaDec: 5}
	}
	return rounder{dec: 6, areaDec: 9}
}

func roundDec(v float64, dec int) float64 {
	p := math.Pow(10, float64(dec))
	r := math.Round(v*p) / p
	if r == 0 {
		return 0
	}
	return r
}

func (r rounder) f(v float64) float64    { return roundDec(v, r.dec) }
func (r rounder) area(v float64) float64 { return roundDec(v, r.areaDec) }
func (r rounder) dir(v cadcore.Vec3) Vec {
	return Vec{roundDec(v.X, 6), roundDec(v.Y, 6), roundDec(v.Z, 6)}
}
func (r rounder) v(v cadcore.Vec3) Vec { return Vec{r.f(v.X), r.f(v.Y), r.f(v.Z)} }
func (r rounder) box(b cadcore.BBox) Box {
	return Box{Min: r.v(b.Min), Max: r.v(b.Max), Size: r.v(b.Size())}
}

func cmpVec(a, b Vec) int {
	return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1]), cmp.Compare(a[2], b[2]))
}
