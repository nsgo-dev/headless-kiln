package authorsolidify

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
)

// bevelFoldCos is the cosine between a triangle's normal and its polygon's below which the polygon is too folded for the inset of a flat one, so its triangles bevel on their own.
const bevelFoldCos = 0.7

// keptPolygons returns kept, the polygons sm keeps, for reconstructPolygons, which guesses them from flat triangles where it keeps none.
func keptPolygons(sm *authormeshchair.SeamMesh, kept []authormeshchair.SeamFace, posID []uint32, posP [][3]float64, tagOf func(ti int) int32) []polyFace {
	faces := make([]polyFace, 0, len(kept))
	add := func(verts, pids []uint32, normal [3]float64, tri int) {
		faces = append(faces, polyFace{verts: verts, pids: pids, normal: normal, planeD: authormeshchair.Dot64(normal, posP[pids[0]]), tag: tagOf(tri)})
	}
	for _, f := range kept {
		pts := make([][3]float64, len(f.Pids))
		for k, p := range f.Pids {
			pts[k] = posP[p]
		}
		normal, size := vec3Norm64(meshfaces.Newell(pts))
		if size <= 2*bevelMinArea {
			continue
		}
		whole := true
		for t := f.Tri; whole && t < f.Tri+f.Tris; t++ {
			n, area := authormeshchair.TriNormal64(sm.Positions[sm.Tris[t][0]], sm.Positions[sm.Tris[t][1]], sm.Positions[sm.Tris[t][2]])
			whole = area <= bevelMinArea || authormeshchair.Dot64(n, normal) > bevelFoldCos
		}
		if whole {
			add(f.Verts, f.Pids, normal, f.Tri)
			continue
		}
		for t := f.Tri; t < f.Tri+f.Tris; t++ {
			v := sm.Tris[t]
			n, area := authormeshchair.TriNormal64(sm.Positions[v[0]], sm.Positions[v[1]], sm.Positions[v[2]])
			if area > bevelMinArea {
				add([]uint32{v[0], v[1], v[2]}, []uint32{posID[v[0]], posID[v[1]], posID[v[2]]}, n, t)
			}
		}
	}
	return faces
}
