package sceneclothedit2

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// AnalyzeTopology computes world-space mesh topology and printability metrics (surface area, signed volume, boundary edges, non-manifold edges, watertightness and inverted winding) for every visible drawable object in s.
func AnalyzeTopology(s *sceneclothedit1.Scene) map[string]scenetopology.TopologyInfo {
	if s == nil || s.Built == nil {
		return nil
	}
	type acc struct {
		verts     map[scenecore3.QuantVert]int
		pos       [][3]float64
		tris3     [][3]int32
		edges     map[scenecore3.TopoEdge]int
		parts     []render3d.Mesh
		tris      int
		area      float64
		signedVol float64
	}
	byObj := make(map[string]*acc)

	for _, d := range s.Built.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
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
				verts: make(map[scenecore3.QuantVert]int),
				edges: make(map[scenecore3.TopoEdge]int),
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
					k := scenecore5.QuantizeWorld(p)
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
				st.edges[scenecore5.MakeTopoEdge(v0, v1)]++
				st.edges[scenecore5.MakeTopoEdge(v1, v2)]++
				st.edges[scenecore5.MakeTopoEdge(v2, v0)]++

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
	out := make(map[string]scenetopology.TopologyInfo, len(byObj))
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
		shells, _ := scenetopology.WeldShells(st.pos, st.tris3)
		list := make([]scenetopology.TopologyShell, len(shells))
		for k, sh := range shells {
			list[k] = sh.Info()
		}
		var gameTopo *scenecore2.GameTopologyInfo
		if st.tris > 0 {
			gt := scenemesh.AuditGameTopologyParts(st.parts)
			gameTopo = &gt
		}
		out[id] = scenetopology.TopologyInfo{
			Shells:           len(shells),
			ShellList:        list,
			GameTopology:     gameTopo,
			Triangles:        st.tris,
			UniqueVertices:   len(st.verts),
			Edges:            len(st.edges),
			BoundaryEdges:    boundary,
			NonManifoldEdges: nonManifold,
			SurfaceArea:      scenetopology.Sig6Topo(st.area),
			Volume:           scenetopology.Sig6Topo(st.signedVol),
			Watertight:       watertight,
			InvertedWinding:  inverted,
		}
	}
	return out
}
