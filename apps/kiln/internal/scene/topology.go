package scene

import (
	"math"
	"slices"
	"strconv"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

// TopologyInfo holds watertightness, manifoldness and geometric printability metrics for one object's visible world-space mesh.
type TopologyInfo struct {
	Triangles        int     `json:"triangles"`
	UniqueVertices   int     `json:"uniqueVertices"`
	Edges            int     `json:"edges"`
	BoundaryEdges    int     `json:"boundaryEdges"`
	NonManifoldEdges int     `json:"nonManifoldEdges"`
	SurfaceArea      float64 `json:"surfaceArea"`
	Volume           float64 `json:"volume"`
	Watertight       bool    `json:"watertight"`
	InvertedWinding  bool    `json:"invertedWinding"`
	// Shells is the number of connected pieces of the mesh, over vertices welded by position, and ShellList those pieces sorted by triangle count, largest first (ties in the order of their first vertex), so a watertight mesh of several shells shows which piece is the body and which the stray fragments.
	Shells    int             `json:"shells"`
	ShellList []TopologyShell `json:"shellList,omitempty"`
	// GameTopology holds quad-pairing, pole, sliver and GPU post-transform vertex cache (ACMR) health metrics.
	GameTopology *GameTopologyInfo `json:"gameTopology,omitempty"`
}

// TopologyShell is one connected piece of an object's mesh: its triangles, world bounds and the mean of its welded vertices.
type TopologyShell struct {
	Triangles int `json:"triangles"`
	Bounds    Box `json:"bounds"`
	Centroid  Vec `json:"centroid"`
}

type quantVert struct {
	x, y, z int64
}

type topoEdge struct {
	a, b int
}

func makeTopoEdge(u, v int) topoEdge {
	if u < v {
		return topoEdge{u, v}
	}
	return topoEdge{v, u}
}

func quantizeWorld(p math3d.Vec3) quantVert {
	return quantVert{
		x: int64(math.Round(float64(p.X) * 1e5)),
		y: int64(math.Round(float64(p.Y) * 1e5)),
		z: int64(math.Round(float64(p.Z) * 1e5)),
	}
}

// AnalyzeTopology computes world-space mesh topology and printability metrics (surface area, signed volume, boundary edges, non-manifold edges, watertightness and inverted winding) for every visible drawable object in s.
func AnalyzeTopology(s *Scene) map[string]TopologyInfo {
	if s == nil || s.Built == nil {
		return nil
	}
	type acc struct {
		verts     map[quantVert]int
		pos       [][3]float64
		tris3     [][3]int32
		edges     map[topoEdge]int
		parts     []render3d.Mesh
		tris      int
		area      float64
		signedVol float64
	}
	byObj := make(map[string]*acc)

	for _, d := range s.Built.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		id := d.Object
		if id == "" {
			id = d.Node.Name
		}
		if id == "" {
			continue
		}
		st := byObj[id]
		if st == nil {
			st = &acc{
				verts: make(map[quantVert]int),
				edges: make(map[topoEdge]int),
			}
			byObj[id] = st
		}
		wm := d.Node.WorldMatrix()
		var nMat math3d.Mat4
		hasNMat := false
		if inv, ok := wm.Inverse(); ok {
			nMat = inv.Transpose()
			hasNMat = true
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			wPart := render3d.Mesh{
				Positions: make([]math3d.Vec3, len(m.Positions)),
				UVs:       m.UVs,
				Indices:   m.Indices,
			}
			for vi, p := range m.Positions {
				wPart.Positions[vi] = wm.TransformPoint(p)
			}
			if len(m.Normals) == len(m.Positions) {
				wPart.Normals = make([]math3d.Vec3, len(m.Normals))
				for vi, n := range m.Normals {
					if hasNMat {
						wPart.Normals[vi] = nMat.TransformDir(n)
					} else {
						wPart.Normals[vi] = wm.TransformDir(n)
					}
				}
			}
			st.parts = append(st.parts, wPart)
			indexed := len(m.Indices) >= 3
			triCount := len(m.Positions) / 3
			if indexed {
				triCount = len(m.Indices) / 3
			}
			for ti := range triCount {
				var i0, i1, i2 int
				if indexed {
					i0, i1, i2 = int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
				} else {
					i0, i1, i2 = ti*3, ti*3+1, ti*3+2
				}
				if i0 >= len(m.Positions) || i1 >= len(m.Positions) || i2 >= len(m.Positions) {
					continue
				}
				p0 := wm.TransformPoint(m.Positions[i0])
				p1 := wm.TransformPoint(m.Positions[i1])
				p2 := wm.TransformPoint(m.Positions[i2])

				intern := func(p math3d.Vec3) int {
					k := quantizeWorld(p)
					if idx, ok := st.verts[k]; ok {
						return idx
					}
					idx := len(st.verts)
					st.verts[k] = idx
					st.pos = append(st.pos, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
					return idx
				}
				v0, v1, v2 := intern(p0), intern(p1), intern(p2)
				if v0 == v1 || v1 == v2 || v2 == v0 {
					continue
				}
				st.tris++
				st.tris3 = append(st.tris3, [3]int32{int32(v0), int32(v1), int32(v2)})
				st.edges[makeTopoEdge(v0, v1)]++
				st.edges[makeTopoEdge(v1, v2)]++
				st.edges[makeTopoEdge(v2, v0)]++

				// Compute area and signed tetrahedron volume in float64.
				ax, ay, az := float64(p0.X), float64(p0.Y), float64(p0.Z)
				bx, by, bz := float64(p1.X), float64(p1.Y), float64(p1.Z)
				cx, cy, cz := float64(p2.X), float64(p2.Y), float64(p2.Z)

				e1x, e1y, e1z := bx-ax, by-ay, bz-az
				e2x, e2y, e2z := cx-ax, cy-ay, cz-az
				crx := e1y*e2z - e1z*e2y
				cry := e1z*e2x - e1x*e2z
				crz := e1x*e2y - e1y*e2x
				st.area += 0.5 * math.Sqrt(crx*crx+cry*cry+crz*crz)

				// v0 . (v1 x v2) / 6
				bcx := by*cz - bz*cy
				bcy := bz*cx - bx*cz
				bcz := bx*cy - by*cx
				st.signedVol += (ax*bcx + ay*bcy + az*bcz) / 6.0
			}
		}
	}

	if len(byObj) == 0 {
		return nil
	}
	out := make(map[string]TopologyInfo, len(byObj))
	for id, st := range byObj {
		var boundary, nonManifold int
		for _, cnt := range st.edges {
			if cnt == 1 {
				boundary++
			} else if cnt > 2 {
				nonManifold++
			}
		}
		watertight := st.tris >= 4 && boundary == 0 && nonManifold == 0
		inverted := watertight && st.signedVol < -1e-6
		shells, _ := weldShells(st.pos, st.tris3)
		list := make([]TopologyShell, len(shells))
		for k, sh := range shells {
			list[k] = sh.info()
		}
		var gameTopo *GameTopologyInfo
		if st.tris > 0 {
			gt := auditGameTopologyParts(st.parts)
			gameTopo = &gt
		}
		out[id] = TopologyInfo{
			Shells:           len(shells),
			ShellList:        list,
			GameTopology:     gameTopo,
			Triangles:        st.tris,
			UniqueVertices:   len(st.verts),
			Edges:            len(st.edges),
			BoundaryEdges:    boundary,
			NonManifoldEdges: nonManifold,
			SurfaceArea:      sig6Topo(st.area),
			Volume:           sig6Topo(st.signedVol),
			Watertight:       watertight,
			InvertedWinding:  inverted,
		}
	}
	return out
}

// sig6Topo rounds an area or volume to 6 significant digits, so a millimetre part's square and cubic metres keep their precision.
func sig6Topo(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 6, 64), 64)
	if r == 0 {
		return 0
	}
	return r
}

func round4Topo(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

// weldShell is one connected piece of a welded mesh: its triangle count, lowest vertex index, vertex count, bounds and the sum of its vertices.
type weldShell struct {
	tris, minV, verts int
	lo, hi, sum       [3]float64
}

// centroid is the mean of the shell's vertices.
func (s *weldShell) centroid() [3]float64 {
	n := float64(max(s.verts, 1))
	return [3]float64{s.sum[0] / n, s.sum[1] / n, s.sum[2] / n}
}

// size is the longest side of the shell's bounds.
func (s *weldShell) size() float64 {
	return math.Max(s.hi[0]-s.lo[0], math.Max(s.hi[1]-s.lo[1], s.hi[2]-s.lo[2]))
}

func (s *weldShell) info() TopologyShell {
	c := s.centroid()
	r := func(v [3]float64) Vec { return Vec{round4Topo(v[0]), round4Topo(v[1]), round4Topo(v[2])} }
	return TopologyShell{Triangles: s.tris, Bounds: Box{Min: r(s.lo), Max: r(s.hi)}, Centroid: r(c)}
}

// weldShells splits the triangles tris over the welded vertices pos into connected shells with a union-find, sorted by triangle count descending and then by lowest vertex index, so the order is the same on every run; shellOf gives each triangle's index into that order. A vertex no triangle uses belongs to no shell.
func weldShells(pos [][3]float64, tris [][3]int32) (shells []weldShell, shellOf []int) {
	parent := make([]int32, len(pos))
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(v int32) int32 {
		for parent[v] != v {
			parent[v] = parent[parent[v]]
			v = parent[v]
		}
		return v
	}
	union := func(a, b int32) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		// The lower index becomes the root, so a root is its shell's lowest vertex.
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}
	for _, t := range tris {
		union(t[0], t[1])
		union(t[1], t[2])
	}
	byRoot := map[int32]int{}
	shellOf = make([]int, len(tris))
	for ti, t := range tris {
		r := find(t[0])
		k, ok := byRoot[r]
		if !ok {
			k = len(shells)
			byRoot[r] = k
			shells = append(shells, weldShell{minV: int(r), lo: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, hi: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}})
		}
		shells[k].tris++
		shellOf[ti] = k
	}
	for v := range pos {
		k, ok := byRoot[find(int32(v))]
		if !ok {
			continue
		}
		s := &shells[k]
		s.verts++
		for c := range 3 {
			s.lo[c] = math.Min(s.lo[c], pos[v][c])
			s.hi[c] = math.Max(s.hi[c], pos[v][c])
			s.sum[c] += pos[v][c]
		}
	}
	order := make([]int, len(shells))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		if shells[a].tris != shells[b].tris {
			return shells[b].tris - shells[a].tris
		}
		return shells[a].minV - shells[b].minV
	})
	rank := make([]int, len(shells))
	sorted := make([]weldShell, len(shells))
	for r, k := range order {
		rank[k] = r
		sorted[r] = shells[k]
	}
	for ti := range shellOf {
		shellOf[ti] = rank[shellOf[ti]]
	}
	return sorted, shellOf
}
