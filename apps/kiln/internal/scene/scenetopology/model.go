package scenetopology

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// modelDegenerateArea is the area in square metres under which a triangle counts as degenerate, as one whose corners weld together does at any area.
	modelDegenerateArea = 1e-10
	// modelUnitUVEps is how far a UV may leave [0,1] before it counts as outside.
	modelUnitUVEps = 1e-6
)

// ModelTopology is the topology of every visible mesh together, as one surface: vertices at one world position are one vertex across parts and objects, so a body split into parts by material is closed when the parts meet, where TopologyInfo judges each object alone.
type ModelTopology struct {
	Parts             int `json:"parts"`
	Vertices          int `json:"vertices"`
	UniqueVertices    int `json:"uniqueVertices"`
	NonFiniteVertices int `json:"nonFiniteVertices"`
	Triangles         int `json:"triangles"`
	// DegenerateTriangles counts the triangles without area, with corners that weld together or with a vertex that is not finite. One without area still joins its neighbours, so its edges count when its corners are apart.
	DegenerateTriangles int `json:"degenerateTriangles"`
	// DuplicateTriangles counts the triangles whose three vertices an earlier triangle has too, in any order.
	DuplicateTriangles int `json:"duplicateTriangles"`
	Edges              int `json:"edges"`
	BoundaryEdges      int `json:"boundaryEdges"`
	NonManifoldEdges   int `json:"nonManifoldEdges"`
	// InconsistentEdges counts the edges two triangles run along in the same direction, so their faces turn opposite ways.
	InconsistentEdges   int     `json:"inconsistentEdges"`
	Shells              int     `json:"shells"`
	EulerCharacteristic int     `json:"eulerCharacteristic"`
	SurfaceArea         float64 `json:"surfaceArea"`
	Volume              float64 `json:"volume"`
	// Watertight is a surface without boundary or non-manifold edges; Manifold one without non-manifold or inconsistent edges, which may be open.
	Watertight bool `json:"watertight"`
	Manifold   bool `json:"manifold"`
	// HasNormals, HasUVs and HasVertexColors report whether any part has them.
	HasNormals      bool `json:"hasNormals"`
	HasUVs          bool `json:"hasUVs"`
	HasVertexColors bool `json:"hasVertexColors"`
	// UVsOutsideUnit counts the vertices whose UV0 lies outside [0,1].
	UVsOutsideUnit int `json:"uvsOutsideUnit"`
}

// AnalyzeModel measures the visible meshes of b as one surface welded by position.
func AnalyzeModel(b *scenemodel.Built) *ModelTopology {
	if b == nil {
		return nil
	}
	t := &ModelTopology{}
	ids := map[scenecore3.QuantVert]int32{}
	var pos [][3]float64
	var tris [][3]int32
	var area, volume float64
	scenecore4.VisibleParts(b, func(d *scenemodel.Drawable, pi int) {
		p := &d.Parts[pi]
		m := &p.Mesh
		if len(m.Positions) == 0 {
			return
		}
		t.Parts++
		t.Vertices += len(m.Positions)
		t.HasNormals = t.HasNormals || len(m.Normals) > 0
		t.HasUVs = t.HasUVs || len(m.UVs) > 0
		t.HasVertexColors = t.HasVertexColors || len(p.VertexColors) > 0
		for _, uv := range m.UVs {
			if !unitCoord(uv.X) || !unitCoord(uv.Y) {
				t.UVsOutsideUnit++
			}
		}
		wm := d.Node.WorldMatrix()
		world := make([]math3d.Vec3, len(m.Positions))
		weld := make([]int32, len(m.Positions))
		for i, lp := range m.Positions {
			w := wm.TransformPoint(lp)
			world[i], weld[i] = w, -1
			if !finite(w) {
				t.NonFiniteVertices++
				continue
			}
			k := scenecore5.QuantizeWorld(w)
			id, ok := ids[k]
			if !ok {
				id = int32(len(pos))
				ids[k] = id
				pos = append(pos, [3]float64{float64(w.X), float64(w.Y), float64(w.Z)})
			}
			weld[i] = id
		}
		// A mirroring node turns the winding of its triangles.
		mirrored := wm.Det() < 0
		eachTriangle(m, func(i0, i1, i2 int) {
			t.Triangles++
			if mirrored {
				i1, i2 = i2, i1
			}
			if n := len(weld); i0 >= n || i1 >= n || i2 >= n {
				t.DegenerateTriangles++
				return
			}
			w0, w1, w2 := weld[i0], weld[i1], weld[i2]
			if w0 < 0 || w1 < 0 || w2 < 0 {
				t.DegenerateTriangles++
				return
			}
			a, v := areaVolume(world[i0], world[i1], world[i2])
			collapsed := w0 == w1 || w1 == w2 || w2 == w0
			if collapsed || a < modelDegenerateArea {
				t.DegenerateTriangles++
			}
			area += a
			volume += v
			if !collapsed {
				tris = append(tris, [3]int32{w0, w1, w2})
			}
		})
	})
	t.UniqueVertices = len(pos)
	t.SurfaceArea, t.Volume = Sig6Topo(area), Sig6Topo(volume)
	ec := CountEdges(tris)
	t.Edges, t.BoundaryEdges, t.NonManifoldEdges, t.InconsistentEdges, t.DuplicateTriangles = ec.Edges, ec.Boundary, ec.NonManifold, ec.Inconsistent, ec.Duplicates
	shells, _ := WeldShells(pos, tris)
	t.Shells = len(shells)
	used := 0
	for i := range shells {
		used += shells[i].verts
	}
	t.EulerCharacteristic = used - t.Edges + len(tris)
	t.Watertight = len(tris) > 0 && t.BoundaryEdges == 0 && t.NonManifoldEdges == 0
	t.Manifold = len(tris) > 0 && t.NonManifoldEdges == 0 && t.InconsistentEdges == 0
	return t
}

// EdgeCounts are the edges of a welded triangle mesh and the triangles it repeats.
type EdgeCounts struct {
	Edges, Boundary, NonManifold, Inconsistent, Duplicates int
}

// CountEdges counts the edges of tris: those one triangle has, those more than two have, those two triangles run along in the same direction, and the triangles that repeat another's three vertices.
func CountEdges(tris [][3]int32) EdgeCounts {
	// uses are the triangles that run along an edge from its lower vertex up and from its higher vertex down.
	type uses struct{ up, down int32 }
	edges := make(map[[2]int32]uses, len(tris)*3/2)
	seen := make(map[[3]int32]struct{}, len(tris))
	var c EdgeCounts
	for _, t := range tris {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			if a < b {
				u := edges[[2]int32{a, b}]
				u.up++
				edges[[2]int32{a, b}] = u
			} else {
				u := edges[[2]int32{b, a}]
				u.down++
				edges[[2]int32{b, a}] = u
			}
		}
		s := [3]int32{min(t[0], t[1], t[2]), 0, max(t[0], t[1], t[2])}
		s[1] = t[0] + t[1] + t[2] - s[0] - s[2]
		if _, ok := seen[s]; ok {
			c.Duplicates++
		}
		seen[s] = struct{}{}
	}
	c.Edges = len(edges)
	for _, u := range edges {
		switch n := u.up + u.down; {
		case n == 1:
			c.Boundary++
		case n > 2:
			c.NonManifold++
		}
		if u.up > 1 || u.down > 1 {
			c.Inconsistent++
		}
	}
	return c
}

// eachTriangle calls fn with the vertex indices of every triangle of m, indexed or not.
func eachTriangle(m *render3d.Mesh, fn func(i0, i1, i2 int)) {
	if len(m.Indices) >= 3 {
		for i := 0; i+2 < len(m.Indices); i += 3 {
			fn(int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2]))
		}
		return
	}
	for i := 0; i+2 < len(m.Positions); i += 3 {
		fn(i, i+1, i+2)
	}
}

// areaVolume returns the area of triangle abc and the signed volume of the tetrahedron it spans with the origin.
func areaVolume(a, b, c math3d.Vec3) (area, volume float64) {
	ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
	bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
	cx, cy, cz := float64(c.X), float64(c.Y), float64(c.Z)
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	nx, ny, nz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
	return 0.5 * math.Sqrt(nx*nx+ny*ny+nz*nz), (ax*(by*cz-bz*cy) + ay*(bz*cx-bx*cz) + az*(bx*cy-by*cx)) / 6
}

// HasArea reports whether the triangle abc, in metres, has an area; one that has none, or a corner that is not finite, is what ModelTopology.DegenerateTriangles counts.
func HasArea(a, b, c math3d.Vec3) bool {
	if !finite(a) || !finite(b) || !finite(c) {
		return false
	}
	if qa, qb, qc := scenecore5.QuantizeWorld(a), scenecore5.QuantizeWorld(b), scenecore5.QuantizeWorld(c); qa == qb || qb == qc || qc == qa {
		return false
	}
	area, _ := areaVolume(a, b, c)
	return area >= modelDegenerateArea
}

func finite(v math3d.Vec3) bool {
	s := float64(v.X) + float64(v.Y) + float64(v.Z)
	return !math.IsNaN(s) && !math.IsInf(s, 0)
}

// unitCoord reports whether the UV coordinate v is in [0,1]; NaN is not.
func unitCoord(v float32) bool {
	return float64(v) >= -modelUnitUVEps && float64(v) <= 1+modelUnitUVEps
}
