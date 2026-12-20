package scenescatter

import (
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"path"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// ScatterZone is an area in the XZ plane: exactly one of Layer, Node, Spline, Mesh, NavMesh or Polygon, grown by Distance metres.
type ScatterZone struct {
	Distance float64 `yaml:"distance"`
	// Layer is an earlier layer's instances, each grown by its footprint times its scale.
	Layer string `yaml:"layer"`
	// Node globs the names of the surface's objects, whose triangles make the zone.
	Node string `yaml:"node"`
	// Spline is Catmull-Rom control points [x, z] or [x, y, z], as kiln road -points takes them, Width metres wide.
	Spline [][]float64 `yaml:"spline"`
	Closed bool        `yaml:"closed"`
	Width  float64     `yaml:"width"`
	// Mesh is a model file, such as a kiln road output, whose triangles make the zone.
	Mesh string `yaml:"mesh"`
	// NavMesh is a kiln navmesh JSON file; Areas picks its polygons by area type, unwalkable picks its left-out outlines, and none picks every polygon.
	NavMesh string   `yaml:"navmesh"`
	Areas   []string `yaml:"areas"`
	// Polygon is an outline of [x, z] or [x, y, z] points.
	Polygon [][]float64 `yaml:"polygon"`
}

// ScatterLayerResult is one rules layer's placement.
type ScatterLayerResult struct {
	Name   string         `json:"name"`
	Assets []string       `json:"assets,omitempty"`
	Stats  ScatterStats   `json:"stats"`
	Points []ScatterPoint `json:"-"`
}

func (z ScatterZone) Validate() error {
	sources := 0
	for _, set := range []bool{z.Layer != "", z.Node != "", len(z.Spline) > 0, z.Mesh != "", z.NavMesh != "", len(z.Polygon) > 0} {
		if set {
			sources++
		}
	}
	if sources != 1 {
		return errors.New("a zone takes exactly one of layer, node, spline, mesh, navmesh or polygon")
	}
	if !FiniteNonNeg(z.Distance) {
		return fmt.Errorf("distance must be finite and >= 0, got %v", z.Distance)
	}
	if !FiniteNonNeg(z.Width) {
		return fmt.Errorf("width must be finite and >= 0, got %v", z.Width)
	}
	if (z.Width != 0 || z.Closed) && len(z.Spline) == 0 {
		return errors.New("width and closed go with spline")
	}
	if len(z.Areas) > 0 && z.NavMesh == "" {
		return errors.New("areas go with navmesh")
	}
	if z.Node != "" {
		if _, err := path.Match(z.Node, ""); err != nil {
			return fmt.Errorf("node %q: %w", z.Node, err)
		}
	}
	if len(z.Spline) > 0 {
		if len(z.Spline) < 2 {
			return fmt.Errorf("spline needs at least 2 points, got %d", len(z.Spline))
		}
		if _, err := ZonePointsXZ(z.Spline); err != nil {
			return fmt.Errorf("spline: %w", err)
		}
	}
	if len(z.Polygon) > 0 {
		if len(z.Polygon) < 3 {
			return fmt.Errorf("polygon needs at least 3 points, got %d", len(z.Polygon))
		}
		if _, err := ZonePointsXZ(z.Polygon); err != nil {
			return fmt.Errorf("polygon: %w", err)
		}
	}
	return nil
}

func FiniteNonNeg(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0
}

// zonePointsXZ reads [x, z] or [x, y, z] points as XZ pairs.
func ZonePointsXZ(pts [][]float64) ([][2]float64, error) {
	out := make([][2]float64, len(pts))
	for i, p := range pts {
		switch len(p) {
		case 2:
			out[i] = [2]float64{p[0], p[1]}
		case 3:
			out[i] = [2]float64{p[0], p[2]}
		default:
			return nil, fmt.Errorf("point %d has %d values, want [x, z] or [x, y, z]", i, len(p))
		}
		if math.IsNaN(out[i][0]) || math.IsInf(out[i][0], 0) || math.IsNaN(out[i][1]) || math.IsInf(out[i][1], 0) {
			return nil, fmt.Errorf("point %d is not finite", i)
		}
	}
	return out, nil
}

func ScatterLayerSeed(seed int64, name string) int64 {
	h := fnv.New64a()
	h.Write([]byte(name))
	return seed ^ int64(h.Sum64()&0x7fffffffffffffff)
}

// navMeshZonePrims selects the polygons of the named areas; unwalkable selects the outlines the mesh left out, and no areas select every polygon.
func NavMeshZonePrims(nm *NavMeshData, areas []string, d float64) ([]ScatterZonePrim, error) {
	want := map[string]bool{}
	known := map[string]bool{"unwalkable": true}
	for _, a := range nm.Areas {
		known[a.Name] = true
	}
	for _, a := range areas {
		if !known[a] {
			return nil, fmt.Errorf("navmesh has no area %q", a)
		}
		want[a] = true
	}
	var out []ScatterZonePrim
	for _, p := range nm.Polys {
		if len(areas) > 0 && !want[p.AreaType] {
			continue
		}
		poly := make([][2]float64, 0, len(p.Vertices))
		for _, vi := range p.Vertices {
			if vi < 0 || vi >= len(nm.Vertices) {
				return nil, fmt.Errorf("navmesh polygon %d indexes vertex %d of %d", p.ID, vi, len(nm.Vertices))
			}
			v := nm.Vertices[vi]
			poly = append(poly, [2]float64{v[0], v[2]})
		}
		if len(poly) >= 3 {
			out = append(out, NewScatterPolyPrim(poly, d))
		}
	}
	if want["unwalkable"] {
		for _, outline := range nm.Excluded {
			poly := make([][2]float64, len(outline))
			for i, v := range outline {
				poly[i] = [2]float64{v[0], v[2]}
			}
			if len(poly) >= 3 {
				out = append(out, NewScatterPolyPrim(poly, d))
			}
		}
	}
	return out, nil
}

// scatterZonePrim is a disc, segment or polygon in XZ grown by margin.
type ScatterZonePrim struct {
	disc     *ScatterDisc
	poly     [][2]float64
	seg      [2][2]float64
	isSeg    bool
	margin   float64
	min, max [2]float64
}

func NewScatterDiscPrim(d ScatterDisc, margin float64) ScatterZonePrim {
	r := d.Radius + margin
	return ScatterZonePrim{disc: &d, margin: margin, min: [2]float64{d.X - r, d.Z - r}, max: [2]float64{d.X + r, d.Z + r}}
}

func NewScatterSegmentPrim(a, b [2]float64, margin float64) ScatterZonePrim {
	p := ScatterZonePrim{seg: [2][2]float64{a, b}, isSeg: true}
	p.setBounds([][2]float64{a, b}, margin)
	return p
}

func NewScatterPolyPrim(poly [][2]float64, margin float64) ScatterZonePrim {
	p := ScatterZonePrim{poly: poly}
	p.setBounds(poly, margin)
	return p
}

func (p *ScatterZonePrim) setBounds(pts [][2]float64, margin float64) {
	p.margin = margin
	p.min = [2]float64{math.Inf(1), math.Inf(1)}
	p.max = [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, q := range pts {
		p.min = [2]float64{math.Min(p.min[0], q[0]-margin), math.Min(p.min[1], q[1]-margin)}
		p.max = [2]float64{math.Max(p.max[0], q[0]+margin), math.Max(p.max[1], q[1]+margin)}
	}
}

// Parts returns what the primitive is, for writing it in another format: a disc, a segment, or a polygon (poly non-nil), and the margin it is grown by.
func (p ScatterZonePrim) Parts() (disc *ScatterDisc, seg *[2][2]float64, poly [][2]float64, margin float64) {
	switch {
	case p.disc != nil:
		d := *p.disc
		return &d, nil, nil, p.margin
	case p.isSeg:
		s := p.seg
		return nil, &s, nil, p.margin
	}
	return nil, nil, p.poly, p.margin
}

func WithScatterMargin(base []ScatterZonePrim, margin float64) []ScatterZonePrim {
	out := make([]ScatterZonePrim, len(base))
	for i, p := range base {
		out[i] = NewScatterPolyPrim(p.poly, margin)
	}
	return out
}

// hit reports whether (x, z) lies inside the primitive or closer than its margin to it.
func (p *ScatterZonePrim) Hit(x, z float64) bool {
	if x < p.min[0] || x > p.max[0] || z < p.min[1] || z > p.max[1] {
		return false
	}
	if p.disc != nil {
		return p.disc.Within(x, z, p.margin)
	}
	q := [2]float64{x, z}
	if p.isSeg {
		return segDistSqXZ(q, p.seg[0], p.seg[1]) < p.margin*p.margin
	}
	inside := false
	n := len(p.poly)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		a, b := p.poly[i], p.poly[j]
		if (a[1] > z) != (b[1] > z) && x < (b[0]-a[0])*(z-a[1])/(b[1]-a[1])+a[0] {
			inside = !inside
		}
	}
	if inside {
		return true
	}
	if p.margin <= 0 {
		return false
	}
	m2 := p.margin * p.margin
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		if segDistSqXZ(q, p.poly[j], p.poly[i]) < m2 {
			return true
		}
	}
	return false
}

func segDistSqXZ(p, a, b [2]float64) float64 {
	abx, abz := b[0]-a[0], b[1]-a[1]
	apx, apz := p[0]-a[0], p[1]-a[1]
	l2 := abx*abx + abz*abz
	t := 0.0
	if l2 > 0 {
		t = scenesculpt.ClampF64((apx*abx+apz*abz)/l2, 0, 1)
	}
	dx, dz := apx-t*abx, apz-t*abz
	return dx*dx + dz*dz
}

// scatterZoneSet buckets primitives in a uniform XZ grid so a query tests only the primitives whose grown bounds cover its cell.
type ScatterZoneSet struct {
	prims  []ScatterZonePrim
	origin [2]float64
	cell   float64
	nx, nz int
	cells  [][]int32
}

const scatterZoneGridCells = 128

func NewScatterZoneSet(prims []ScatterZonePrim) *ScatterZoneSet {
	if len(prims) == 0 {
		return &ScatterZoneSet{}
	}
	lo := [2]float64{math.Inf(1), math.Inf(1)}
	hi := [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, p := range prims {
		lo = [2]float64{math.Min(lo[0], p.min[0]), math.Min(lo[1], p.min[1])}
		hi = [2]float64{math.Max(hi[0], p.max[0]), math.Max(hi[1], p.max[1])}
	}
	cell := math.Max(math.Max(hi[0]-lo[0], hi[1]-lo[1])/scatterZoneGridCells, 1e-3)
	s := &ScatterZoneSet{prims: prims, origin: lo, cell: cell}
	s.nx = int((hi[0]-lo[0])/cell) + 1
	s.nz = int((hi[1]-lo[1])/cell) + 1
	s.cells = make([][]int32, s.nx*s.nz)
	for i, p := range prims {
		x0, z0 := s.CellOf(p.min[0], p.min[1])
		x1, z1 := s.CellOf(p.max[0], p.max[1])
		for cz := z0; cz <= z1; cz++ {
			for cx := x0; cx <= x1; cx++ {
				s.cells[cz*s.nx+cx] = append(s.cells[cz*s.nx+cx], int32(i))
			}
		}
	}
	return s
}

func (s *ScatterZoneSet) CellOf(x, z float64) (int, int) {
	cx := min(max(int((x-s.origin[0])/s.cell), 0), s.nx-1)
	cz := min(max(int((z-s.origin[1])/s.cell), 0), s.nz-1)
	return cx, cz
}

// hit reports whether (x, z) falls in any primitive of the set.
func (s *ScatterZoneSet) Hit(x, z float64) bool {
	if len(s.prims) == 0 {
		return false
	}
	cx, cz := s.CellOf(x, z)
	for _, i := range s.cells[cz*s.nx+cx] {
		if s.prims[i].Hit(x, z) {
			return true
		}
	}
	return false
}
