package scene

import (
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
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
		edges     map[topoEdge]int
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
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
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
					return idx
				}
				v0, v1, v2 := intern(p0), intern(p1), intern(p2)
				if v0 == v1 || v1 == v2 || v2 == v0 {
					continue
				}
				st.tris++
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
		out[id] = TopologyInfo{
			Triangles:        st.tris,
			UniqueVertices:   len(st.verts),
			Edges:            len(st.edges),
			BoundaryEdges:    boundary,
			NonManifoldEdges: nonManifold,
			SurfaceArea:      round4Topo(st.area),
			Volume:           round4Topo(st.signedVol),
			Watertight:       watertight,
			InvertedWinding:  inverted,
		}
	}
	return out
}

func round4Topo(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}
