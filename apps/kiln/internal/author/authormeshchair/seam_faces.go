package authormeshchair

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// SeamFace is a face of a SeamMesh that keeps its polygons: its corners in winding order and the run of triangles it is split into.
type SeamFace struct {
	Verts []uint32
	// Pids are the position IDs of Verts.
	Pids []uint32
	// Tri is the face's first triangle and Tris how many it has.
	Tri, Tris int
}

// Polygons returns every face of sm, or nil when sm keeps no polygons, so that its triangles are all there is to tell faces by. posID gives the position of each vertex. A polygon with several corners at one position gives its triangles instead, once neighbouring ones are taken for one corner.
func (sm *SeamMesh) Polygons(posID []uint32) []SeamFace {
	if len(sm.Faces) == 0 {
		return nil
	}
	m := render3d.Mesh{Positions: sm.Positions, Indices: make([]uint32, 0, 3*len(sm.Tris)), Faces: sm.Faces}
	for _, t := range sm.Tris {
		m.Indices = append(m.Indices, t[:]...)
	}
	kept := meshfaces.Read(&m)
	if kept.Polygons == 0 {
		return nil
	}
	out := make([]SeamFace, 0, kept.Len())
	add := func(verts []uint32, tri, tris int) {
		f := SeamFace{Verts: verts, Pids: make([]uint32, len(verts)), Tri: tri, Tris: tris}
		for i, v := range verts {
			f.Pids[i] = posID[v]
		}
		out = append(out, f)
	}
	for i := range kept.Len() {
		from, to := kept.Tris(i)
		verts := kept.Corners(nil, i)
		if to-from > 1 {
			verts = slices.CompactFunc(verts, func(a, b uint32) bool { return posID[a] == posID[b] })
			for len(verts) > 1 && posID[verts[0]] == posID[verts[len(verts)-1]] {
				verts = verts[:len(verts)-1]
			}
			seen := map[uint32]bool{}
			for _, v := range verts {
				seen[posID[v]] = true
			}
			if len(verts) < 3 || len(seen) != len(verts) {
				for t := from; t < to; t++ {
					add(slices.Clone(sm.Tris[t][:]), t, 1)
				}
				continue
			}
		}
		add(verts, from, to-from)
	}
	return out
}
